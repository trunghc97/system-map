package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func examples(t *testing.T, names ...string) *Index {
	t.Helper()
	var ps []*Pack
	for _, n := range names {
		p, err := LoadDir("examples/" + n)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		ps = append(ps, p)
	}
	return (&Config{}).index(ps)
}

func eq[T comparable](t *testing.T, got, want T, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: được %v, cần %v", what, got, want)
	}
}

func TestRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@Git.x.vn:cob/auth.git": "git.x.vn/cob/auth", "ssh://git@git.x.vn:7999/cob/auth.git": "git.x.vn/cob/auth",
		"https://u:p@git.x.vn/cob/auth/": "git.x.vn/cob/auth", `C:\work\auth`: "", "": "",
	} {
		eq(t, normRemote(in), want, in)
	}
}

func TestResolve(t *testing.T) {
	ix := examples(t, "identity", "channels", "risk")
	for task, want := range map[string]struct{ status, top string }{
		"sửa lỗi timeout ở auth-api":                          {"ok", "identity/auth-api"},
		"Chấm điểm giao dịch gian lận bị chậm":                {"ok", "risk/fraud-engine"},
		"cham diem giao dich gian lan bi cham":                {"ok", "risk/fraud-engine"}, // gõ không dấu
		"cho phép chuyển đổi người dùng trên ứng dụng mobile": {"ambiguous", ""},
		"đổi API giữa auth-api và mobile-bff":                 {"ambiguous", ""},
		"nấu phở bò": {"not_found", ""},
	} {
		r := ix.Resolve(task)
		eq(t, r.Status, want.status, task)
		if want.top != "" && (len(r.Candidates) == 0 || r.Candidates[0].RepoID != want.top) {
			t.Errorf("%s: ứng viên đầu sai: %+v", task, r.Candidates)
		}
	}
	r := ix.Resolve("cho phép chuyển đổi người dùng trên ứng dụng mobile")
	var got []string
	for _, c := range r.Candidates {
		got = append(got, c.RepoID)
	}
	if !slices.Contains(got, "identity/auth-api") || !slices.Contains(got, "channels/mobile-bff") {
		t.Errorf("thiếu ứng viên: %v", got)
	}
}

func TestAskRelated(t *testing.T) {
	text := func(ix *Index, q string) (s string) {
		for i, p := range ix.related(q, nil) {
			eq(t, p.N, i+1, "số nguồn liên tục")
			s += p.Text + "\n"
		}
		return s
	}
	got := text(examples(t, "identity", "channels"), "Đổi API của auth-api thì ảnh hưởng ai?")
	for _, want := range []string{"channels/mobile-bff", "channels/web-app", "identity/user-profile"} {
		if !strings.Contains(got, want) {
			t.Errorf("thiếu repo bị ảnh hưởng %s:\n%s", want, got)
		}
	}
	// Người chỉ đọc kho identity không được thấy repo của team khác
	if got := text(examples(t, "identity"), "Đổi API của auth-api thì ảnh hưởng ai?"); strings.Contains(got, "channels/") {
		t.Errorf("lộ repo ngoài quyền:\n%s", got)
	}
}

func TestDeps(t *testing.T) {
	ix := examples(t, "identity", "channels")
	d := ix.Deps("auth-api", 2)
	eq(t, strings.Join(d.EditOrder, " "), "identity/auth-api channels/mobile-bff channels/web-app identity/user-profile", "thứ tự sửa")
	d = ix.Deps("web-app", 1)
	eq(t, len(d.Uses), 1, "web-app gọi auth-api")
	only := examples(t, "channels")
	eq(t, len(only.Deps("web-app", 1).Unresolved), 1, "API của team chưa có kho phải báo unresolved")
}

func sh(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", args, b)
	}
}

func repo(t *testing.T, dir, remote, branch string) {
	os.MkdirAll(dir, 0o755)
	sh(t, dir, "git", "init", "-q", "-b", branch)
	sh(t, dir, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "i")
	sh(t, dir, "git", "remote", "add", "origin", remote)
}

func TestWorkspace(t *testing.T) {
	ix := examples(t, "identity", "channels")
	root := realPath(t.TempDir())
	a, b := filepath.Join(root, "ws1"), filepath.Join(root, "ws2")
	repo(t, a+"/ten-khac", "git@git.example.local:identity/auth-api.git", "feature/X-1") // tên thư mục khác tên repo
	repo(t, b+"/auth-api", "git@git.example.local:retail/auth-api.git", "main")          // trùng tên, khác remote
	repo(t, b+"/la", "https://git.example.local/x/la.git", "main")
	os.MkdirAll(b+"/trong", 0o755)
	roots := []string{a, b}

	l := ix.Locate("auth-api", roots)
	eq(t, l.Status, "ok", "locate")
	eq(t, l.Clones[0].Path, a+"/ten-khac", "đường dẫn")
	eq(t, l.Clones[0].Branch, "feature/X-1", "nhánh")
	eq(t, len(l.WrongClone), 1, "bản trùng tên khác remote")
	eq(t, ix.Locate("web-app", roots).Status, "not_cloned", "chưa clone")
	eq(t, ix.Locate("khong-co", roots).Status, "not_found", "không có")

	sh(t, a+"/ten-khac", "git", "worktree", "add", "-q", "-b", "wt", b+"/wt")
	eq(t, ix.Locate("auth-api", roots).Status, "multiple_clones", "worktree là bản thứ hai")

	os.Symlink(b+"/auth-api", a+"/lnk")
	for p, want := range map[string]string{
		a + "/ten-khac/src/moi/A.java": "ok", b + "/wt/B.java": "ok", b + "/auth-api/x": "remote_mismatch",
		a + "/lnk/x": "remote_mismatch", b + "/la/x": "not_in_catalog", b + "/trong/x": "not_a_repo",
		root + "/ngoai/x": "outside_workspace", a + "/../ngoai": "outside_workspace", "src/A.java": "invalid_path",
	} {
		eq(t, ix.Where(p, roots).Status, want, p)
	}
	w := ix.Where(b+"/wt/src/B.java", roots)
	eq(t, w.RepoID[0]+" "+w.Clone.Branch+" "+w.InRepo, "identity/auth-api wt src/B.java", "worktree")
}

func TestMonorepo(t *testing.T) {
	p := examples(t, "identity").Packs[0]
	p.Entities[0].Metadata.Annotations[ann+"path"] = "services/auth"
	p.Entities[2].Metadata.Annotations[ann+"path"] = "services/user"
	for _, i := range []int{0, 2} {
		p.Entities[i].Metadata.Annotations[ann+"remote"] = "https://git.example.local/identity/mono.git"
	}
	root := realPath(t.TempDir())
	repo(t, root+"/mono", "https://git.example.local/identity/mono.git", "main")
	w := BuildIndex([]*Pack{p}).Where(root+"/mono/services/user/A.java", []string{root})
	eq(t, strings.Join(w.RepoID, " "), "identity/user-profile", "monorepo")
}

func TestValidate(t *testing.T) {
	load := func() *Pack { p, _ := LoadDir("examples/identity"); return p }
	for want, f := range map[string]func(*Pack){
		"bí mật":             func(p *Pack) { p.Docs[0].Text += "\npassword: Abc12345xyz" },
		"PRIVATE KEY|bí mật": func(p *Pack) { p.Docs[0].Text += "\n-----BEGIN RSA PRIVATE KEY-----" },
		"remote":             func(p *Pack) { p.Entities[0].Metadata.Annotations[ann+"remote"] = "" },
		"mật khẩu":           func(p *Pack) { p.Entities[0].Metadata.Annotations[ann+"remote"] = "https://u:matkhau@h.vn/a/b" },
		"spec.owner":         func(p *Pack) { p.Entities[0].Spec.Owner = "" },
		"description":        func(p *Pack) { p.Entities[0].Metadata.Description = "TODO mô tả sau này nhé" },
		"namespace":          func(p *Pack) { p.Entities[0].Metadata.Namespace = "risk" },
		"hai lần":            func(p *Pack) { p.Entities = append(p.Entities, p.Entities[0]) },
		"không hợp lệ":       func(p *Pack) { p.Team = "../x" },
	} {
		p := load()
		f(p)
		parts := strings.Split(want, "|")
		if err := p.Validate(); err == nil || !strings.Contains(err.Error(), parts[len(parts)-1]) {
			t.Errorf("%s: phải báo lỗi, được %v", want, err)
		}
	}
	p := load()
	p.Docs[0].Text += "\npassword: Abc12345xyz <!-- system-map:allow -->"
	if err := p.Validate(); err != nil {
		t.Error("ví dụ giả đã đánh dấu phải qua:", err)
	}
}

// ---- Hub ----

type fakeLLM struct {
	sync.Mutex
	reply  string
	code   int
	prompt string
	calls  int
}

func (f *fakeLLM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.Lock()
	defer f.Unlock()
	f.prompt, f.calls = string(b), f.calls+1
	if f.code != 0 {
		w.WriteHeader(f.code)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": f.reply}}}})
}

func newHub(t *testing.T) (*httptest.Server, *fakeLLM, *Config) {
	llm := &fakeLLM{reply: "Phải xác thực OTP trong 15 phút [1]."}
	ls := httptest.NewServer(llm)
	t.Cleanup(ls.Close)
	cfg := &Config{DataDir: t.TempDir(), LLM: LLM{BaseURL: ls.URL, Model: "m"}}
	for _, x := range []TokenCfg{
		{Name: "ci-identity", Publish: []string{"identity"}}, {Name: "ci-channels", Publish: []string{"channels"}},
		{Name: "ci-risk", Publish: []string{"risk"}}, {Name: "dev", Read: []string{"*"}},
		{Name: "auditor", Read: []string{"*", "risk"}}, {Name: "old", Read: []string{"*"}, Expires: time.Now().Add(-time.Hour)},
	} {
		x.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("tok-"+x.Name)))
		if x.Expires.IsZero() {
			x.Expires = time.Now().Add(time.Hour)
		}
		cfg.Tokens = append(cfg.Tokens, x)
	}
	h, err := NewHub(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h.Handler())
	t.Cleanup(s.Close)
	return s, llm, cfg
}

func as(t *testing.T, s *httptest.Server, who string) *Config {
	env := "TOK_" + strings.ToUpper(strings.ReplaceAll(who, "-", "_"))
	t.Setenv(env, "tok-"+who)
	c := &Config{Cache: t.TempDir()}
	c.Hub.URL, c.Hub.TokenEnv = s.URL, env
	return c
}

func call(t *testing.T, s *httptest.Server, who, method, path, body string) (int, string) {
	r, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if who != "" {
		r.Header.Set("Authorization", "Bearer tok-"+who)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestHub(t *testing.T) {
	s, llm, cfg := newHub(t)
	ctx := context.Background()
	for _, team := range []string{"identity", "channels", "risk"} {
		if err := push(ctx, as(t, s, "ci-"+team), "examples/"+team, false); err != nil {
			t.Fatal(err)
		}
	}
	// Quyền import
	if err := push(ctx, as(t, s, "ci-channels"), "examples/identity", false); err == nil || !strings.Contains(err.Error(), "403") {
		t.Error("team này không được ghi đè kho team khác:", err)
	}
	if err := push(ctx, as(t, s, "dev"), "examples/identity", false); err == nil {
		t.Error("token chỉ đọc không được import")
	}
	// Team khác nhận vơ repo
	p, _ := LoadDir("examples/channels")
	p.Entities[0].Metadata.Annotations[ann+"remote"] = "git@git.example.local:identity/auth-api.git"
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	json.NewEncoder(zw).Encode(p)
	zw.Close()
	code, body := call(t, s, "ci-channels", "PUT", "/v1/packs/channels", b.String())
	eq(t, code, 409, "repo trùng owner: "+body)
	// Dữ liệu hỏng, bom nén
	code, _ = call(t, s, "ci-channels", "PUT", "/v1/packs/channels", "rac")
	eq(t, code, 400, "dữ liệu rác")
	b.Reset()
	zw = gzip.NewWriter(&b)
	zw.Write([]byte(`{"team":"`))
	zw.Write(bytes.Repeat([]byte("a"), maxPackSize+10))
	zw.Close()
	code, _ = call(t, s, "ci-channels", "PUT", "/v1/packs/channels", b.String())
	eq(t, code, 400, "bom nén")
	// Xác thực
	for _, who := range []string{"", "sai", "old"} {
		for _, path := range []string{"/v1/bundle", "/mcp"} {
			code, _ = call(t, s, who, "GET", path, "")
			eq(t, code, 401, who+path)
		}
	}
	// Phân quyền đọc: dev không thấy bất cứ dấu vết nào của kho restricted
	_, body = call(t, s, "dev", "GET", "/v1/bundle", "")
	if strings.Contains(body, "fraud") || !strings.Contains(body, "auth-api") {
		t.Error("bundle của dev sai phạm vi")
	}
	_, body = call(t, s, "auditor", "GET", "/v1/bundle", "")
	if !strings.Contains(body, "fraud-engine") {
		t.Error("auditor phải đọc được kho risk")
	}
	_, body = call(t, s, "ci-risk", "GET", "/v1/bundle", "")
	if strings.Contains(body, "mobile-bff") {
		t.Error("token chỉ import không được đọc kho team khác")
	}
	// Hỏi đáp
	ask := func(who, q string) (a Answer) {
		_, body := call(t, s, who, "POST", "/v1/ask", `{"question":"`+q+`"}`)
		json.Unmarshal([]byte(body), &a)
		return a
	}
	a := ask("dev", "Điều kiện chuyển đổi người dùng là gì?")
	eq(t, a.Status, "ok", "hỏi đáp")
	if len(a.Sources) != 1 || a.Sources[0].URL == "" && a.Sources[0].RepoID == "" {
		t.Errorf("nguồn sai: %+v", a.Sources)
	}
	ask("dev", "ngưỡng chấm điểm rủi ro giao dịch")
	if strings.Contains(llm.prompt, "ngưỡng nội bộ") {
		t.Error("nội dung restricted lọt vào prompt LLM")
	}
	ask("auditor", "ngưỡng chấm điểm rủi ro giao dịch")
	if !strings.Contains(llm.prompt, "ngưỡng nội bộ") {
		t.Error("auditor phải có nguồn risk")
	}
	n := llm.calls
	eq(t, ask("dev", "xyzzy plugh").Status, "no_data", "không có nguồn")
	eq(t, llm.calls, n, "không có nguồn thì không gọi LLM")
	llm.reply = "Tôi nghĩ là 30 phút."
	eq(t, ask("dev", "chuyển đổi người dùng").Status, "unverified", "không trích dẫn")
	llm.reply = "Có [1], xem thêm [99]."
	eq(t, ask("dev", "chuyển đổi người dùng").Status, "unverified", "trích dẫn nguồn không tồn tại")
	llm.code = 500
	eq(t, ask("dev", "chuyển đổi người dùng").Status, "llm_error", "LLM lỗi")
	// Đồng bộ về máy dev
	c := as(t, s, "dev")
	ok, err := syncHub(ctx, c)
	eq(t, ok, true, fmt.Sprint("sync lần đầu ", err))
	ok, _ = syncHub(ctx, c)
	eq(t, ok, false, "sync lần hai không tải lại")
	ix, err := localIndex(c)
	if err != nil || len(ix.Repos) != 4 {
		t.Errorf("cache: %v", err)
	}
	// Tài liệu không tải về máy, nhưng vẫn tìm được qua hub; mất hub thì báo rõ
	eq(t, len(ix.Packs[0].Docs), 0, "tài liệu không được tải về máy dev")
	f := remoteSearch(ctx, c, ix, searchIn{Query: "AUTH-409"})
	if f.Status != "ok" || !strings.Contains(f.Passages[0].Text, "lệnh chờ duyệt") || f.Warning != "" {
		t.Errorf("tìm qua hub: %+v", f)
	}
	if f := remoteSearch(ctx, c, ix, searchIn{Query: "ngưỡng nội bộ kiểm tra tay"}); strings.Contains(fmt.Sprint(f), "risk") {
		t.Error("tìm kiếm lộ kho restricted")
	}
	down := *c
	down.Hub.URL = "http://127.0.0.1:1"
	if f := remoteSearch(ctx, &down, ix, searchIn{Query: "chuyển đổi người dùng"}); f.Warning == "" || f.Status != "ok" {
		t.Errorf("mất hub: %+v", f)
	}
	// Khởi động lại hub vẫn còn dữ liệu
	h2, err := NewHub(cfg, slog.Default())
	if err != nil || len(h2.packs) != 3 {
		t.Errorf("khởi động lại: %v", err)
	}
}

func TestHubConcurrent(t *testing.T) {
	s, _, _ := newHub(t)
	push(context.Background(), as(t, s, "ci-risk"), "examples/risk", false)
	cc, ci := as(t, s, "ci-identity"), as(t, s, "ci-channels")
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			switch i % 4 {
			case 0:
				push(context.Background(), cc, "examples/identity", false)
			case 1:
				push(context.Background(), ci, "examples/channels", false)
			default:
				if _, b := call(t, s, "dev", "GET", "/v1/bundle", ""); strings.Contains(b, "fraud") {
					t.Error("lộ kho restricted khi có import song song")
				}
				call(t, s, "dev", "POST", "/v1/ask", `{"question":"rủi ro giao dịch"}`)
			}
		})
	}
	wg.Wait()
}

// ---- MCP thật ----

type bearer struct{ tok string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.tok)
	return http.DefaultTransport.RoundTrip(r)
}

func tool(t *testing.T, cs *mcp.ClientSession, name string, args any) string {
	t.Helper()
	r, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(name, err)
	}
	b, _ := json.Marshal(r.StructuredContent)
	if r.IsError {
		t.Fatalf("%s: %+v", name, r.Content)
	}
	return string(b)
}

func toolNames(t *testing.T, cs *mcp.ClientSession) string {
	l, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var ns []string
	for _, x := range l.Tools {
		ns = append(ns, x.Name)
		if !x.Annotations.ReadOnlyHint {
			t.Error(x.Name, "phải là tool chỉ đọc")
		}
	}
	slices.Sort(ns)
	return strings.Join(ns, " ")
}

func TestMCPOverHTTP(t *testing.T) {
	s, _, _ := newHub(t)
	push(context.Background(), as(t, s, "ci-identity"), "examples/identity", false)
	push(context.Background(), as(t, s, "ci-risk"), "examples/risk", false)
	conn := func(who string) *mcp.ClientSession {
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(context.Background(),
			&mcp.StreamableClientTransport{Endpoint: s.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{"tok-" + who}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cs.Close() })
		return cs
	}
	dev, aud := conn("dev"), conn("auditor")
	eq(t, toolNames(t, dev), "ask get_dependencies get_repo get_system_overview resolve_repo search_knowledge", "tool ở hub")
	for _, c := range []struct{ tool, arg string }{{"get_system_overview", ""}, {"search_knowledge", "query"}, {"resolve_repo", "task"}} {
		args := map[string]any{}
		if c.arg != "" {
			args[c.arg] = "chấm điểm rủi ro giao dịch"
		}
		if out := tool(t, dev, c.tool, args); strings.Contains(out, "fraud") || strings.Contains(out, "risk") {
			t.Errorf("%s lộ kho restricted: %s", c.tool, out)
		}
		if out := tool(t, aud, c.tool, args); !strings.Contains(out, "risk") {
			t.Errorf("%s: auditor phải thấy: %s", c.tool, out)
		}
	}
	if out := tool(t, dev, "get_repo", map[string]any{"repo_id": "risk/fraud-engine"}); !strings.Contains(out, "not_found") {
		t.Error("get_repo lộ kho restricted")
	}
}

func TestMCPOverStdio(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "system-map")
	sh(t, ".", "go", "build", "-o", bin, ".")
	root := realPath(t.TempDir())
	repo(t, root+"/auth", "git@git.example.local:identity/auth-api.git", "develop")
	wd, _ := os.Getwd()
	cfg := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(cfg, []byte(fmt.Sprintf("packs: [%q]\nworkspace_roots: [%q]\ncache: %q\n", wd+"/examples/identity", root, t.TempDir())), 0o600)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(context.Background(),
		&mcp.CommandTransport{Command: exec.Command(bin, "serve", "-config", cfg)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	eq(t, toolNames(t, cs), "get_dependencies get_repo get_system_overview locate_repo resolve_repo search_knowledge where_am_i", "tool ở máy dev, chưa có LLM")
	if out := tool(t, cs, "where_am_i", map[string]any{"path": root + "/auth/src/A.java"}); !strings.Contains(out, `"status":"ok"`) || !strings.Contains(out, "develop") {
		t.Error(out)
	}
	if out := tool(t, cs, "locate_repo", map[string]any{"repo_id": "auth-api"}); !strings.Contains(out, root+"/auth") {
		t.Error(out)
	}
}

func TestScaffold(t *testing.T) {
	src, dst := realPath(t.TempDir()), filepath.Join(t.TempDir(), "kho")
	repo(t, src+"/pay-api", "git@git.example.local:pay/pay-api.git", "main")
	os.WriteFile(src+"/pay-api/pom.xml", nil, 0o644)
	if err := scaffold(dst, "pay", src); err != nil {
		t.Fatal(err)
	}
	p, err := LoadDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, p.Entities[0].ann("build")+" "+p.Entities[0].ann("remote"), "mvn -q verify https://git.example.local/pay/pay-api.git", "điền nháp")
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "description") {
		t.Error("bản nháp chưa điền thì chưa được import:", err)
	}
	if scaffold(dst, "pay", src) == nil {
		t.Error("không được ghi đè kho có sẵn")
	}
}

// copyTeam chép một kho mẫu và ghi thêm dòng vào team.yaml.
func copyTeam(t *testing.T, name, extra string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("examples/"+name)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dir + "/team.yaml")
	if err := os.WriteFile(dir+"/team.yaml", append(b, "\n"+extra+"\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInternalDocs(t *testing.T) {
	s, _, cfg := newHub(t)
	ctx, ci := context.Background(), as(t, s, "ci-identity")
	find := func() string {
		_, body := call(t, s, "dev", "POST", "/v1/search", `{"query":"AUTH-409 lệnh chờ duyệt"}`)
		return body
	}
	const secret = "lệnh chờ duyệt"
	if err := push(ctx, ci, "examples/identity", false); err != nil || !strings.Contains(find(), secret) {
		t.Fatal("kho bình thường phải đẩy cả tài liệu:", err)
	}
	dir := copyTeam(t, "identity", "docs: internal")
	if err := push(ctx, ci, dir, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(find(), secret) {
		t.Error("tài liệu nội bộ lọt lên hub")
	}
	_, body := call(t, s, "dev", "GET", "/v1/bundle", "")
	if !strings.Contains(body, "auth-api") {
		t.Error("danh mục vẫn phải lên hub")
	}
	// Không còn trên đĩa của hub, kể cả bản liền trước
	files, _ := filepath.Glob(cfg.DataDir + "/packs/*")
	for _, f := range files {
		p := &Pack{}
		if err := readGzFile(f, maxPackSize, p); err != nil || len(p.Docs) > 0 {
			t.Errorf("%s còn %d tài liệu, lỗi %v", f, len(p.Docs), err)
		}
	}
	// Hub riêng của team: phải ghi rõ mới đẩy kèm tài liệu
	if err := push(ctx, ci, dir, true); err != nil || !strings.Contains(find(), secret) {
		t.Error("-with-docs phải đẩy tài liệu:", err)
	}
	// Gõ sai thì báo lỗi, không im lặng đẩy hết
	for _, bad := range []string{"docs: interal", "doc: internal"} {
		if err := push(ctx, ci, copyTeam(t, "identity", bad), false); err == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
}

func TestPartialWarning(t *testing.T) {
	one, two := examples(t, "identity"), examples(t, "identity", "channels")
	all := func(ix *Index) map[string]string {
		return map[string]string{"overview": ix.Overview("").Warning, "resolve": ix.Resolve("sửa lỗi timeout ở auth-api").Warning,
			"resolve không thấy": ix.Resolve("nấu phở bò").Warning, "deps": ix.Deps("auth-api", 1).Warning,
			"search": ix.Search(searchIn{Query: "AUTH-409"}).Warning, "search không thấy": ix.Search(searchIn{Query: "xyzzy"}).Warning}
	}
	for k, w := range all(one) {
		if !strings.Contains(w, "identity") {
			t.Errorf("%s: chỉ có một team thì phải cảnh báo, được %q", k, w)
		}
	}
	for k, w := range all(two) {
		eq(t, w, "", k+": nhiều team thì không cảnh báo")
	}
	// Hub của một cụm nhiều team thì khai scope: team
	cfg := &Config{Scope: "team", Cache: t.TempDir(), Packs: []string{"examples/identity", "examples/channels"}}
	ix, err := localIndex(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for k, w := range all(ix) {
		if !strings.Contains(w, "channels, identity") {
			t.Errorf("%s: scope team phải cảnh báo, được %q", k, w)
		}
	}
	// Mất hub: giữ cả hai cảnh báo
	c := &Config{Cache: t.TempDir()}
	c.Hub.URL, c.Hub.TokenEnv = "http://127.0.0.1:1", "TOK_DEV"
	t.Setenv("TOK_DEV", "x")
	if w := remoteSearch(context.Background(), c, one, searchIn{Query: "AUTH-409"}).Warning; !strings.Contains(w, "identity") || !strings.Contains(w, "hub") {
		t.Errorf("mất hub: %q", w)
	}
	f := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(f, []byte("scope: tem\n"), 0o600)
	if _, err := loadConfig(f, true); err == nil {
		t.Error("scope sai phải báo lỗi")
	}
}

func TestScan(t *testing.T) {
	root := realPath(t.TempDir())
	put := func(p, s string) {
		p = filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	comp := func(team, name string, provides, consumes []string) *Entity {
		e := &Entity{Kind: "Component"}
		e.Metadata.Name = name
		e.Metadata.Annotations = map[string]string{ann + "remote": "https://git.x.vn/" + team + "/" + name + ".git"}
		e.Spec.ProvidesApis, e.Spec.ConsumesApis = provides, consumes
		return e
	}
	for _, r := range []string{"a/order", "a/clean"} {
		repo(t, filepath.Join(root, r), "https://git.x.vn/"+r+".git", "main")
	}
	ix := BuildIndex([]*Pack{
		{Team: "a", Entities: []*Entity{comp("a", "order", nil, []string{"legacy-api"}), comp("a", "legacy", []string{"legacy-api"}, nil),
			comp("a", "clean", []string{"clean-api"}, []string{"legacy-api"}), comp("a", "limit", []string{"limit-api"}, nil)}},
		{Team: "b", Entities: []*Entity{comp("b", "billing", []string{"billing-api"}, nil), comp("b", "limit", []string{"limit-api"}, nil),
			comp("b", "ledger", nil, nil), comp("b", "notify", []string{"notify-api"}, nil), comp("b", "party", []string{"party-api"}, nil),
			comp("b", "secret", []string{"secret-api"}, nil), comp("b", "quote", []string{"quote-api"}, nil)}}})
	put("a/order/openapi.yaml", "openapi: 3.0.3\ninfo: {title: Order API, version: 1.0.0}\nservers: [{url: 'http://quote:80'}]\npaths: {}\n")
	put("a/order/client/party.yaml", "openapi: 3.0.3\ninfo: {title: party-api}\npaths: {}\n") // bản sao để sinh client
	put("a/order/src/main/java/C.java", "@FeignClient(\n  contextId = \"x\",\n  name = \"billing\")\ninterface C {}\n// http://quote:8080\n/*\n http://quote:8080\n*/\nString n = \"http://www.w3.org/2001\"; String s = \"http://order:80\";\n")
	put("a/order/src/main/resources/application.yml", "a: ${X:http://ledger.b.svc.cluster.local:8080}\n# b: http://quote\nc: http://u:matkhau99@limit:80\nd: http://localhost:1\ne: lb://la-hoac\n")
	put("a/order/src/app.ts", "const u = process.env.NOTIFY_BASE_URL;\n")
	put("a/order/src/test/java/T.java", "\"http://secret:80\"\n")
	put("a/order/node_modules/x/i.js", "'http://secret:80'\n")
	put("a/clean/openapi.yaml", "openapi: 3.0.3\ninfo: {title: clean-api}\n")
	put("a/clean/app.properties", "legacy.url=http://legacy:80\n")

	var b strings.Builder
	rep, err := ix.Scan("a", []string{root}, &b)
	if err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"+ providesApis: order-api", "+ consumesApis: b/billing-api   (src/main/java/C.java:1)", "+ consumesApis: b/party-api",
		"+ consumesApis: b/notify-api", "+ dependsOn: b/ledger", `? gọi "limit", có thể là a/limit hoặc b/limit   (src/main/resources/application.yml:3)`,
		`? gọi "la-hoac"`, "- đã khai nhưng không thấy trong code: a/legacy", "a/clean\n  khớp", "a/legacy: chưa clone"} {
		if !strings.Contains(out, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	for _, bad := range []string{"quote", "secret", "w3", "localhost", "matkhau99", "a/order-api"} {
		if strings.Contains(out, bad) {
			t.Errorf("không được có %q", bad)
		}
	}
	eq(t, rep, scanReport{repos: 2, notCloned: 2, missing: 5, unseen: 1, unclear: 2}, "tổng kết")
	if t.Failed() {
		t.Log(out)
	}
}
