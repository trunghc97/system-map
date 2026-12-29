package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// Quét code đã clone để đề xuất providesApis và consumesApis. Chỉ đọc, không ghi kho, không gửi gì ra ngoài.
// Dò theo mẫu chữ nên có thể sót (địa chỉ ghép lúc chạy, config server, Kafka) và cần người xem lại.

var (
	feignRe   = regexp.MustCompile(`(?s)@FeignClient\s*\(([^)]*)\)`)
	feignName = regexp.MustCompile(`(?:^|[\s,(])(?:name|value|serviceId)\s*=\s*"([^"]+)"`)
	feignOnly = regexp.MustCompile(`^\s*"([^"]+)"`)
	callRe    = regexp.MustCompile(`(?i)\b(?:https?|lb|grpc|dns|static)://(?:/)?(?:[^\s"'/@]*@)?([a-z0-9][a-z0-9._-]*)`)
	envRe     = regexp.MustCompile(`\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*?)_(?:SERVICE_|API_|BASE_)?(?:URL|URI|HOST|ENDPOINT|ADDR|ADDRESS)\b`)
	specRe    = regexp.MustCompile(`(?m)^\s*["']?(?:openapi|swagger)["']?\s*:`)
	testRe    = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|__mocks__|testdata|fixtures|wiremock)/|(Tests?|IT)\.(java|kt|cs)$|_test\.(go|py)$|\.(test|spec)\.[jt]sx?$`)
	codeExt   = map[string]bool{".java": true, ".kt": true, ".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".py": true, ".cs": true}
	confExt   = map[string]bool{".yaml": true, ".yml": true, ".properties": true, ".json": true, ".toml": true}
)

type scanHit struct {
	names []string // tên có thể có của service được gọi
	team  string   // team đoán từ namespace, có thể rỗng
	at    string   // file:dòng
	sure  bool     // chắc chắn là lời gọi service nội bộ, kể cả khi không khớp tên nào
}

type scanned struct {
	provides map[string]string // tên API -> file
	hits     []scanHit
	skipped  int
}

func apiSlug(s string) string { return strings.Join(words(s), "-") }

// maskComments thay chú thích cả dòng bằng khoảng trắng, giữ nguyên số dòng.
func maskComments(text, ext string) string {
	lines, block := strings.Split(text, "\n"), false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		drop := block
		switch {
		case block:
			block = !strings.Contains(t, "*/")
		case confExt[ext] || ext == ".py":
			drop = strings.HasPrefix(t, "#")
		case strings.HasPrefix(t, "//"):
			drop = true
		case strings.HasPrefix(t, "/*"):
			drop, block = true, !strings.Contains(t, "*/")
		}
		if drop {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// hostHit đổi tên máy trong URL thành tên service; trả false nếu là địa chỉ ngoài hoặc máy cục bộ.
func hostHit(raw, host string) (scanHit, bool) {
	host = strings.ToLower(strings.Trim(host, "."))
	parts := strings.Split(host, ".")
	if parts[0] == "localhost" || strings.Trim(host, "0123456789.") == "" {
		return scanHit{}, false
	}
	h := scanHit{names: []string{parts[0]}}
	k8s := len(parts) > 2 && parts[2] == "svc"
	if len(parts) == 2 || k8s { // service.namespace[.svc.cluster.local]
		h.team = parts[1]
	}
	h.sure = len(parts) == 1 || k8s || strings.HasPrefix(strings.ToLower(raw), "lb:")
	return h, true
}

func scanTree(top string, skip []string) (*scanned, error) {
	s := &scanned{provides: map[string]string{}}
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			s.skipped++
			return nil
		}
		if d.IsDir() {
			_, sub := os.Stat(filepath.Join(p, ".git"))
			if p != top && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || sub == nil || slices.Contains(skip, p)) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(top, p)
		rel = filepath.ToSlash(rel)
		ext, base := strings.ToLower(filepath.Ext(p)), strings.ToLower(d.Name())
		if !d.Type().IsRegular() || !codeExt[ext] && !confExt[ext] || testRe.MatchString(rel) ||
			strings.HasPrefix(base, "package") && ext == ".json" || base == "tsconfig.json" || strings.HasSuffix(base, "-lock.yaml") {
			return nil
		}
		if fi, err := d.Info(); err != nil || fi.Size() > maxDocSize {
			s.skipped++
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			s.skipped++
			return nil
		}
		text := string(b)
		if confExt[ext] && specRe.MatchString(text) {
			var spec struct {
				OpenAPI string `yaml:"openapi"`
				Swagger string `yaml:"swagger"`
				Info    struct {
					Title string `yaml:"title"`
				} `yaml:"info"`
			}
			if yaml.Unmarshal(b, &spec) == nil && spec.OpenAPI+spec.Swagger != "" {
				if t := apiSlug(spec.Info.Title); t != "" {
					s.provides[t] = rel
				}
				return nil // servers trong đặc tả không phải lời gọi
			}
		}
		text = maskComments(text, ext)
		at := func(i int) string { return fmt.Sprintf("%s:%d", rel, 1+strings.Count(text[:i], "\n")) }
		for _, m := range feignRe.FindAllStringSubmatchIndex(text, -1) {
			args := text[m[2]:m[3]]
			n := feignName.FindStringSubmatch(args)
			if n == nil {
				n = feignOnly.FindStringSubmatch(args)
			}
			if n != nil && !strings.Contains(n[1], "${") {
				s.hits = append(s.hits, scanHit{names: []string{strings.ToLower(n[1])}, at: at(m[0]), sure: true})
			}
		}
		for _, m := range callRe.FindAllStringSubmatchIndex(text, -1) {
			if h, ok := hostHit(text[m[0]:m[1]], text[m[2]:m[3]]); ok {
				h.at = at(m[0])
				s.hits = append(s.hits, h)
			}
		}
		for _, m := range envRe.FindAllStringSubmatchIndex(text, -1) {
			n := strings.ToLower(strings.ReplaceAll(text[m[2]:m[3]], "_", "-"))
			s.hits = append(s.hits, scanHit{names: []string{n}, at: at(m[0])})
		}
		return nil
	})
	return s, err
}

// target tìm các repo mà một tên service có thể chỉ tới.
func (ix *Index) target(h scanHit) (out []*Repo) {
	for _, n := range h.names {
		base := n
		for _, suf := range []string{"-api", "-service", "-svc"} {
			base = strings.TrimSuffix(base, suf)
		}
		for _, try := range []string{n, base, base + "-service"} {
			out = append(out, ix.byName[try]...)
		}
		for _, id := range sortedKeys(ix.provides) {
			if a := id[strings.Index(id, "/")+1:]; a == n || a == base+"-api" {
				out = append(out, ix.provides[id]...)
			}
		}
	}
	var uniq []*Repo
	for _, r := range out {
		if !slices.Contains(uniq, r) {
			uniq = append(uniq, r)
		}
	}
	for _, r := range uniq {
		if h.team != "" && r.Team == h.team {
			return []*Repo{r}
		}
	}
	return uniq
}

// apiOf là chuỗi nên ghi vào consumesApis của repo from để trỏ tới to; rỗng nếu to chưa khai API nào.
func apiOf(from, to *Repo) string {
	var as []string
	for _, a := range to.Spec.ProvidesApis {
		if from.Team != to.Team {
			a = to.Team + "/" + a
		}
		as = append(as, a)
	}
	return strings.Join(as, " hoặc ")
}

type scanReport struct{ repos, notCloned, missing, unseen, unclear int }

// Scan so code đã clone với khai báo của một team, in đề xuất ra w.
func (ix *Index) Scan(team string, roots []string, w io.Writer) (scanReport, error) {
	var rep scanReport
	clones := map[string][]gitInfo{}
	for _, g := range scanRepos(roots) {
		rm := strings.ToLower(normRemote(g.Remote))
		if !slices.ContainsFunc(clones[rm], func(o gitInfo) bool { return o.Top == g.Top }) {
			clones[rm] = append(clones[rm], g)
		}
	}
	for _, id := range sortedKeys(ix.Repos) {
		r := ix.Repos[id]
		if r.Team != team {
			continue
		}
		rm := strings.ToLower(normRemote(r.ann("remote")))
		gs := clones[rm]
		if len(gs) == 0 {
			rep.notCloned++
			fmt.Fprintf(w, "%s: chưa clone trên máy này, không quét\n", id)
			continue
		}
		g := gs[0]
		sub := strings.Trim(r.ann("path"), "/")
		top := filepath.Join(g.Top, filepath.FromSlash(sub))
		if !inside(g.Top, top) {
			return rep, fmt.Errorf("%s: path %q nằm ngoài repo", id, sub)
		}
		var skip []string // phần của component khác trong cùng monorepo
		for _, o := range ix.byRemote[rm] {
			if s := strings.Trim(o.ann("path"), "/"); o != r && s != "" && s != sub {
				skip = append(skip, filepath.Join(g.Top, filepath.FromSlash(s)))
			}
		}
		s, err := scanTree(top, skip)
		if err != nil {
			return rep, err
		}
		rep.repos++
		var out []string
		line := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
		if b := r.ann("default-branch"); b != "" && b != g.Branch {
			line("lưu ý: đang quét nhánh %s, nhánh mặc định là %s", g.Branch, b)
		}
		if len(gs) > 1 {
			line("lưu ý: có %d bản clone, chỉ quét %s", len(gs), g.Top)
		}
		if s.skipped > 0 {
			line("lưu ý: bỏ qua %d file quá lớn hoặc không đọc được", s.skipped)
		}

		for _, t := range sortedKeys(s.provides) {
			mine := slices.ContainsFunc(r.Spec.ProvidesApis, func(a string) bool { return apiSlug(a) == t })
			if mine {
				continue
			}
			// Đặc tả trùng API của repo khác thường là bản sao để sinh client, tức là lời gọi
			if h := (scanHit{names: []string{t}, at: s.provides[t]}); slices.ContainsFunc(ix.target(h), func(o *Repo) bool { return o != r }) {
				s.hits = append(s.hits, h)
				continue
			}
			rep.missing++
			line("+ providesApis: %s   (%s)", t, s.provides[t])
		}

		declared, _ := ix.providers(r)
		seen, done := map[*Repo]bool{}, map[string]bool{}
		for _, h := range s.hits {
			ts := ix.target(h)
			if slices.Contains(ts, r) { // tự gọi chính mình, hoặc địa chỉ của chính service này
				continue
			}
			hit := false
			for _, t := range ts {
				for _, e := range declared {
					if e.repo == t {
						seen[t], hit = true, true
					}
				}
			}
			key := strings.Join(ids(ts), ",")
			if key == "" {
				key = "?" + h.names[0]
			}
			if hit || done[key] || len(ts) == 0 && !h.sure {
				continue
			}
			done[key] = true
			switch {
			case len(ts) == 0:
				rep.unclear++
				line("? gọi %q nhưng không khớp service nào trong danh mục   (%s)", h.names[0], h.at)
			case len(ts) > 1:
				rep.unclear++
				line("? gọi %q, có thể là %s   (%s)", h.names[0], strings.Join(ids(ts), " hoặc "), h.at)
			case apiOf(r, ts[0]) == "":
				rep.missing++
				line("+ dependsOn: %s, repo này chưa khai API nào   (%s)", ts[0].ID, h.at)
			default:
				rep.missing++
				line("+ consumesApis: %s   (%s)", apiOf(r, ts[0]), h.at)
			}
		}
		var unseen []string
		for _, e := range declared {
			if e.repo != r && !seen[e.repo] && !slices.Contains(unseen, e.repo.ID) {
				unseen = append(unseen, e.repo.ID)
			}
		}
		if rep.unseen += len(unseen); len(unseen) > 0 {
			line("- đã khai nhưng không thấy trong code: %s", strings.Join(unseen, ", "))
		}
		if len(out) == 0 {
			out = []string{"khớp"}
		}
		fmt.Fprintf(w, "%s\n  %s\n", id, strings.Join(out, "\n  "))
	}
	fmt.Fprintf(w, "\nĐã quét %d repo, %d chưa clone. Thiếu khai: %d. Khai nhưng không thấy trong code: %d. Chưa rõ: %d.\n",
		rep.repos, rep.notCloned, rep.missing, rep.unseen, rep.unclear)
	fmt.Fprintln(w, "Đây là đề xuất, kho chưa bị sửa. Dấu + là nên thêm vào catalog sau khi xem lại.")
	fmt.Fprintln(w, "Dấu - có thể là gọi theo cách chưa dò được (địa chỉ ghép lúc chạy, Kafka); hỏi người giữ repo trước khi xóa.")
	return rep, nil
}
