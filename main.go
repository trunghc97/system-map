// system-map: một chương trình cho ba vai trò. Máy dev chạy "serve", team chạy "push", tập đoàn chạy "hub".
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var version = "0.1.0"

const usage = `system-map <lệnh> [tùy chọn]

  serve               MCP server cho agent trên máy dev (stdio)
  sync                tải kho tri thức từ server tổng hợp về cache
  ask "câu hỏi"       hỏi đáp từ dòng lệnh

  init THƯ_MỤC        tạo khung kho cho một team, quét repo có sẵn để điền nháp
  validate THƯ_MỤC    kiểm tra kho của team, dùng trong CI
  scan THƯ_MỤC        đọc code đã clone, đề xuất API còn thiếu trong kho (chỉ in, không sửa)
  push THƯ_MỤC        import kho của team lên server tổng hợp
                      (docs: internal trong team.yaml thì chỉ gửi danh mục)

  hub                 chạy server tổng hợp
  token TÊN           sinh token mới và mã băm để khai báo ở hub

Tùy chọn chung: -config FILE (mặc định ~/.system-map/config.yaml)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "Lỗi:", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	conf := fs.String("config", "~/.system-map/config.yaml", "file cấu hình")
	team := fs.String("team", "", "tên team (init)")
	scan := fs.String("scan", "", "thư mục chứa các repo để điền nháp (init)")
	withDocs := fs.Bool("with-docs", false, "đẩy cả tài liệu dù team.yaml ghi docs: internal; chỉ dùng cho hub riêng của team (push)")
	code := fs.String("code", "", "thư mục chứa các repo đã clone; bỏ trống thì dùng workspace_roots (scan)")
	fs.Parse(args)
	arg := fs.Arg(0)
	if strings.Contains("init validate push token ask scan", cmd) && arg == "" {
		return fmt.Errorf("thiếu tham số; đặt tùy chọn trước tham số, ví dụ: system-map %s -config FILE THAM_SỐ", cmd)
	}
	switch cmd {
	case "init":
		return scaffold(arg, *team, expand(*scan))
	case "validate":
		p, err := LoadDir(arg)
		if err == nil {
			err = p.Validate()
		}
		if err == nil {
			fmt.Printf("OK: team %s, %d mục catalog, %d tài liệu\n", p.Team, len(p.Entities), len(p.Docs))
			if p.DocsInternal {
				fmt.Println("Tài liệu là nội bộ: push chỉ gửi danh mục")
			}
			for _, w := range warnings(p) {
				fmt.Println("Lưu ý:", w)
			}
		}
		return err
	case "token":
		b := make([]byte, 32)
		rand.Read(b)
		tok := "smap_" + base64.RawURLEncoding.EncodeToString(b)
		fmt.Printf("Token (chỉ hiện một lần, đưa cho người dùng): %s\n\nThêm vào cấu hình hub:\n  - name: %s\n    sha256: %x\n    read: [\"*\"]\n    publish: []\n    expires: %s\n",
			tok, arg, sha256.Sum256([]byte(tok)), time.Now().AddDate(0, 6, 0).Format("2006-01-02T00:00:00Z"))
		return nil
	case "version":
		fmt.Println(version)
		return nil
	case "serve", "sync", "ask", "push", "hub", "scan":
	default:
		return fmt.Errorf("không có lệnh %q\n\n%s", cmd, usage)
	}
	cfg, err := loadConfig(*conf, cmd != "serve" && cmd != "scan")
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch cmd {
	case "hub":
		return runHub(cfg)
	case "scan":
		return scanCmd(ctx, cfg, arg, *code)
	case "push":
		return push(ctx, cfg, arg, *withDocs)
	case "sync":
		changed, err := syncHub(ctx, cfg)
		if err == nil {
			fmt.Println(map[bool]string{true: "Đã cập nhật cache.", false: "Cache đã mới nhất."}[changed])
		}
		return err
	case "ask":
		a := localAsk(ctx, cfg, func() (*Index, error) { return localIndex(cfg) }, strings.Join(fs.Args(), " "))
		fmt.Printf("%s\n\n[%s]\n", a.Answer, a.Status)
		for _, s := range a.Sources {
			fmt.Printf("[%d] %s · %s · %s %s\n", s.N, s.Team, s.Source, s.Heading, s.URL)
		}
		return nil
	}
	return serve(ctx, cfg)
}

// localIndex gộp cache từ hub với kho đang sửa trên máy; kho trên máy được ưu tiên.
func localIndex(cfg *Config) (*Index, error) {
	packs := map[string]*Pack{}
	var c cached
	if err := readGzFile(cacheFile(cfg), maxPackSize*8, &c); err == nil {
		for _, p := range c.Packs {
			packs[p.Team] = p
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("cache hỏng, chạy lại system-map sync: %w", err)
	}
	for _, d := range cfg.Packs {
		p, err := LoadDir(d)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d, err)
		}
		packs[p.Team] = p
	}
	var ps []*Pack
	for _, k := range sortedKeys(packs) {
		ps = append(ps, packs[k])
	}
	return cfg.index(ps), nil
}

func serve(ctx context.Context, cfg *Config) error {
	var cur atomic.Pointer[Index]
	ix, err := localIndex(cfg)
	if err != nil {
		return err
	}
	cur.Store(ix)
	if cfg.Hub.URL != "" { // trả lời ngay bằng cache, làm mới ở nền; mất mạng vẫn dùng được
		go func() {
			for ; ; time.Sleep(30 * time.Minute) {
				if ok, err := syncHub(ctx, cfg); err != nil {
					fmt.Fprintln(os.Stderr, "system-map: chưa đồng bộ được với hub, dùng cache:", err)
				} else if ok {
					if ix, err := localIndex(cfg); err == nil {
						cur.Store(ix)
					}
				}
			}
		}()
	}
	b := Backend{Roots: cfg.WorkspaceRoots, Index: func(*mcp.CallToolRequest) (*Index, error) { return cur.Load(), nil }}
	if cfg.Hub.URL != "" {
		b.Remote = func(ctx context.Context, ix *Index, in searchIn) Found { return remoteSearch(ctx, cfg, ix, in) }
	}
	if cfg.LLM.BaseURL != "" || cfg.Hub.URL != "" {
		b.Ask = func(ctx context.Context, _ *mcp.CallToolRequest, q string) Answer {
			return localAsk(ctx, cfg, func() (*Index, error) { return cur.Load(), nil }, q)
		}
	}
	return NewServer(b).Run(ctx, &mcp.StdioTransport{})
}

// remoteSearch tìm ở hub; hub không trả lời được thì dùng phần có trên máy và nói rõ.
func remoteSearch(ctx context.Context, cfg *Config, ix *Index, in searchIn) Found {
	body, _ := json.Marshal(in)
	resp, err := hubCall(ctx, cfg, "POST", "/v1/search", bytes.NewReader(body), "")
	if err == nil {
		defer resp.Body.Close()
		var f Found
		if err = json.NewDecoder(resp.Body).Decode(&f); err == nil {
			return f
		}
	}
	f := ix.Search(in)
	f.Warning = strings.TrimSpace("Không hỏi được hub, kết quả chỉ gồm dữ liệu trên máy này. " + f.Warning)
	return f
}

// localAsk ưu tiên hub vì hub có đủ tài liệu và giữ khóa LLM; không có hub thì dùng LLM khai báo trên máy.
func localAsk(ctx context.Context, cfg *Config, index func() (*Index, error), q string) Answer {
	fail := func(s string) Answer { return Answer{Status: "llm_error", Answer: s, Sources: []Passage{}} }
	if cfg.Hub.URL == "" {
		if cfg.LLM.BaseURL == "" {
			return fail("chưa cấu hình llm hoặc hub")
		}
		ix, err := index()
		if err != nil {
			return fail(err.Error())
		}
		return cfg.LLM.Ask(ctx, ix, q)
	}
	body, _ := json.Marshal(map[string]string{"question": q})
	resp, err := hubCall(ctx, cfg, "POST", "/v1/ask", bytes.NewReader(body), "")
	if err != nil {
		return fail(err.Error())
	}
	defer resp.Body.Close()
	var a Answer
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		return fail("hub trả dữ liệu không đúng định dạng")
	}
	return a
}

type cached struct {
	Hub   string  `json:"hub"`
	ETag  string  `json:"etag"`
	Packs []*Pack `json:"packs"`
}

func cacheFile(cfg *Config) string { return filepath.Join(cfg.Cache, "bundle.json.gz") }

var client = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func hubCall(ctx context.Context, cfg *Config, method, path string, body io.Reader, etag string) (*http.Response, error) {
	if cfg.Hub.URL == "" {
		return nil, errors.New("chưa khai báo hub.url")
	}
	tok := os.Getenv(cfg.Hub.TokenEnv)
	if tok == "" {
		return nil, fmt.Errorf("chưa đặt biến môi trường %s", cfg.Hub.TokenEnv)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.Hub.URL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 && resp.StatusCode != 304 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		var e struct{ Error string }
		if json.Unmarshal(b, &e); e.Error == "" {
			e.Error = strings.TrimSpace(string(b))
		}
		return nil, fmt.Errorf("hub trả mã %d: %s", resp.StatusCode, e.Error)
	}
	return resp, nil
}

func syncHub(ctx context.Context, cfg *Config) (bool, error) {
	var old cached
	if readGzFile(cacheFile(cfg), maxPackSize*8, &old) != nil || old.Hub != cfg.Hub.URL {
		old = cached{}
	}
	resp, err := hubCall(ctx, cfg, "GET", "/v1/bundle", nil, old.ETag)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 304 {
		return false, nil
	}
	c := cached{Hub: cfg.Hub.URL, ETag: resp.Header.Get("ETag")}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPackSize*8)).Decode(&c.Packs); err != nil {
		return false, err
	}
	if err := os.MkdirAll(cfg.Cache, 0o700); err != nil {
		return false, err
	}
	return true, writeGz(cacheFile(cfg), c)
}

func push(ctx context.Context, cfg *Config, dir string, withDocs bool) error {
	p, err := LoadDir(dir)
	if err != nil {
		return err
	}
	if err := p.Validate(); err != nil {
		return err
	}
	kept := 0
	if p.DocsInternal && !withDocs {
		kept, p.Docs = len(p.Docs), nil
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if err := errors.Join(json.NewEncoder(zw).Encode(p), zw.Close()); err != nil {
		return err
	}
	resp, err := hubCall(ctx, cfg, "PUT", "/v1/packs/"+p.Team, &b, "")
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Printf("Đã import kho %s: %d mục catalog, %d tài liệu\n", p.Team, len(p.Entities), len(p.Docs))
	if kept > 0 {
		fmt.Printf("Giữ lại %d tài liệu ở team (docs: internal)\n", kept)
	}
	return nil
}

func scanCmd(ctx context.Context, cfg *Config, dir, code string) error {
	p, err := LoadDir(dir)
	if err != nil {
		return err
	}
	roots := cfg.WorkspaceRoots
	if code != "" {
		roots = []string{realPath(expand(code))}
	}
	if len(roots) == 0 {
		return errors.New("chưa biết code ở đâu; thêm -code THƯ_MỤC hoặc khai workspace_roots")
	}
	for _, r := range roots {
		if fi, err := os.Stat(r); err != nil || !fi.IsDir() {
			return fmt.Errorf("không đọc được thư mục code %s", r)
		}
	}
	if cfg.Hub.URL != "" { // cần danh mục mới nhất của team khác để nhận ra lời gọi chéo team
		if _, err := syncHub(ctx, cfg); err != nil {
			fmt.Println("Lưu ý: chưa đồng bộ được với hub, dùng bản đã lưu trên máy:", err)
		}
	}
	cfg.Packs = append(cfg.Packs, dir) // kho đang sửa được ưu tiên hơn bản trên hub
	ix, err := localIndex(cfg)
	if err != nil {
		return err
	}
	if ix.partial {
		fmt.Println("Lưu ý: không có danh mục của team khác, nên lời gọi sang team khác sẽ hiện là chưa khớp.")
	}
	_, err = ix.Scan(p.Team, roots, os.Stdout)
	return err
}

func warnings(p *Pack) (out []string) {
	ix := BuildIndex([]*Pack{p})
	for _, id := range sortedKeys(ix.Repos) {
		_, miss := ix.providers(ix.Repos[id])
		for _, m := range miss {
			if !strings.Contains(m, "/") {
				out = append(out, fmt.Sprintf("%s dùng %q nhưng chưa repo nào trong team cung cấp; của team khác thì ghi dạng team/ten", id, m))
			}
		}
	}
	return out
}

func scaffold(dir, team, scan string) error {
	if !teamRe.MatchString(team) {
		return errors.New("cần -team với chữ thường, số và dấu gạch")
	}
	if _, err := os.Stat(filepath.Join(dir, "team.yaml")); err == nil {
		return errors.New("thư mục đã có team.yaml, không ghi đè")
	}
	for _, d := range []string{"catalog", "docs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.yaml"), []byte("team: "+team+"\ntitle: \"\"\nvisibility: group        # group: cả tập đoàn đọc được; restricted: chỉ token được chỉ định\ndocs: shared              # shared: đẩy cả tài liệu lên hub; internal: chỉ đẩy danh mục\nsource_url: \"\"           # đường dẫn web tới kho này, để câu trả lời có link nguồn\n"), 0o644); err != nil {
		return err
	}
	n := 0
	if scan != "" {
		for _, g := range scanRepos([]string{scan}) {
			name := strings.ToLower(filepath.Base(g.Top))
			if g.Remote == "" || !nameRe.MatchString(name) || g.Top == realPath(dir) {
				continue
			}
			typ, build := "service", ""
			has := func(f string) bool { _, err := os.Stat(filepath.Join(g.Top, f)); return err == nil }
			switch {
			case has("pom.xml"):
				build = "mvn -q verify"
			case has("build.gradle"), has("build.gradle.kts"):
				build = "./gradlew build"
			case has("angular.json"):
				typ, build = "website", "npm ci && npm run build"
			case has("package.json"):
				build = "npm ci && npm test"
			case has("go.mod"):
				build = "go test ./..."
			}
			remote := "https://" + normRemote(g.Remote) + ".git"
			y := fmt.Sprintf("apiVersion: backstage.io/v1alpha1\nkind: Component\nmetadata:\n  name: %s\n  description: TODO mô tả repo này phục vụ nghiệp vụ gì\n  annotations:\n    %[2]sremote: %[3]q\n    %[2]sdefault-branch: develop\n    %[2]skeywords: \"\"   # TODO từ khóa nghiệp vụ, cách nhau bằng dấu phẩy\n    %[2]sbuild: %[4]q\nspec:\n  type: %[5]s\n  lifecycle: production\n  owner: %[6]s\n  system: \"\"\n  providesApis: []\n  consumesApis: []\n", name, ann, remote, build, typ, team)
			f, err := os.OpenFile(filepath.Join(dir, "catalog", name+".yaml"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				continue // trùng tên thư mục: giữ bản đầu
			}
			f.WriteString(y)
			f.Close()
			n++
		}
	}
	fmt.Printf("Đã tạo kho nháp ở %s với %d repo. Điền các chỗ TODO rồi chạy: system-map validate %s\n", dir, n, dir)
	return nil
}
