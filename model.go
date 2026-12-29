package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/parser"
)

const (
	ann         = "system-map.local/" // tiền tố annotation riêng, đặt trong catalog Backstage
	maxPackSize = 64 << 20            // kích thước tối đa của một kho sau giải nén
	maxDocSize  = 1 << 20
)

// Entity theo định dạng catalog-info.yaml của Backstage, chỉ lấy các trường cần dùng.
type Entity struct {
	Kind     string `yaml:"kind" json:"kind"`
	Metadata struct {
		Name        string            `yaml:"name" json:"name"`
		Namespace   string            `yaml:"namespace" json:"namespace,omitempty"`
		Description string            `yaml:"description" json:"description,omitempty"`
		Annotations map[string]string `yaml:"annotations" json:"annotations,omitempty"`
	} `yaml:"metadata" json:"metadata"`
	Spec struct {
		Type         string   `yaml:"type" json:"type,omitempty"`
		Lifecycle    string   `yaml:"lifecycle" json:"lifecycle,omitempty"`
		Owner        string   `yaml:"owner" json:"owner,omitempty"`
		System       string   `yaml:"system" json:"system,omitempty"`
		Domain       string   `yaml:"domain" json:"domain,omitempty"`
		ProvidesApis []string `yaml:"providesApis" json:"providesApis,omitempty"`
		ConsumesApis []string `yaml:"consumesApis" json:"consumesApis,omitempty"`
		DependsOn    []string `yaml:"dependsOn" json:"dependsOn,omitempty"`
	} `yaml:"spec" json:"spec"`
}

func (e *Entity) ann(k string) string { return strings.TrimSpace(e.Metadata.Annotations[ann+k]) }

type Doc struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// Pack là toàn bộ kho tri thức của một team, đơn vị import nhỏ nhất.
type Pack struct {
	Team       string `json:"team"`
	Title      string `json:"title,omitempty"`
	Visibility string `json:"visibility"` // group: cả tập đoàn đọc được; restricted: chỉ token được chỉ định
	SourceURL  string `json:"source_url,omitempty"`
	Commit     string `json:"commit,omitempty"`
	// Tài liệu không được rời khỏi team; push chỉ gửi danh mục
	DocsInternal bool      `json:"docs_internal,omitempty"`
	PublishedAt  time.Time `json:"published_at,omitzero"`
	PublishedBy  string    `json:"published_by,omitempty"`
	Entities     []*Entity `json:"entities"`
	Docs         []Doc     `json:"docs"`
}

type teamFile struct {
	Team       string `yaml:"team"`
	Title      string `yaml:"title"`
	Visibility string `yaml:"visibility"`
	SourceURL  string `yaml:"source_url"`
	Docs       string `yaml:"docs"` // shared (mặc định) hoặc internal
}

var (
	teamRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	nameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	secretRe = []*regexp.Regexp{
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.`),
		regexp.MustCompile(`(?i)\b(password|passwd|secret|api[_-]?key|access[_-]?token)\b["']?\s*[:=]\s*["']?[^\s"'<>{}$*,;|]{8,}`),
	}
)

// LoadDir đọc thư mục kho của một team: team.yaml, catalog/*.yaml, docs/**/*.md
func LoadDir(dir string) (*Pack, error) {
	b, err := os.ReadFile(filepath.Join(dir, "team.yaml"))
	if err != nil {
		return nil, fmt.Errorf("thiếu team.yaml: %w", err)
	}
	var tf teamFile
	// Strict: gõ sai tên khóa thì báo lỗi, nếu không "doc: internal" sẽ bị bỏ qua và tài liệu bị đẩy đi
	if err := yaml.UnmarshalWithOptions(b, &tf, yaml.Strict()); err != nil {
		return nil, fmt.Errorf("team.yaml: %w", err)
	}
	if tf.Docs != "" && tf.Docs != "shared" && tf.Docs != "internal" {
		return nil, fmt.Errorf("team.yaml: docs phải là shared hoặc internal, không phải %q", tf.Docs)
	}
	p := &Pack{Team: tf.Team, Title: tf.Title, Visibility: tf.Visibility, SourceURL: tf.SourceURL, DocsInternal: tf.Docs == "internal"}
	if p.Visibility == "" {
		p.Visibility = "group"
	}
	if r, err := readGit(dir); err == nil {
		p.Commit = r.Commit
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() { // không đi theo symlink ra ngoài kho
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(rel))
		isCat := strings.HasPrefix(rel, "catalog/") && (ext == ".yaml" || ext == ".yml")
		isDoc := strings.HasPrefix(rel, "docs/") && ext == ".md"
		if !isCat && !isDoc {
			return nil
		}
		if fi, err := d.Info(); err != nil || fi.Size() > maxDocSize {
			return fmt.Errorf("%s: lớn hơn 1 MB hoặc không đọc được", rel)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if isDoc {
			p.Docs = append(p.Docs, Doc{rel, string(b)})
			return nil
		}
		f, err := parser.ParseBytes(b, 0)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		for _, node := range f.Docs {
			if node.Body == nil {
				continue
			}
			e := &Entity{}
			if err := yaml.NodeToValue(node.Body, e); err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			p.Entities = append(p.Entities, e)
		}
		return nil
	})
	return p, err
}

// Validate trả mọi lỗi cùng lúc để team sửa một lượt. Chạy ở cả máy team và server.
func (p *Pack) Validate() error {
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if !teamRe.MatchString(p.Team) {
		bad("team %q không hợp lệ: chỉ dùng chữ thường, số và dấu gạch", p.Team)
	}
	if p.Visibility != "group" && p.Visibility != "restricted" {
		bad("visibility phải là group hoặc restricted")
	}
	seen, comps := map[string]bool{}, 0
	for _, e := range p.Entities {
		id := e.Kind + " " + e.Metadata.Name
		if !nameRe.MatchString(e.Metadata.Name) {
			bad("%s: metadata.name không hợp lệ", id)
		}
		if e.Metadata.Namespace != "" && e.Metadata.Namespace != p.Team {
			bad("%s: namespace %q khác team %q", id, e.Metadata.Namespace, p.Team)
		}
		if k := strings.ToLower(id); seen[k] {
			bad("%s: khai báo hai lần", id)
		} else {
			seen[k] = true
		}
		if e.Kind != "Component" {
			continue
		}
		comps++
		if e.Spec.Owner == "" {
			bad("%s: thiếu spec.owner", id)
		}
		if d := e.Metadata.Description; len([]rune(d)) < 15 || strings.Contains(d, "TODO") {
			bad("%s: description phải mô tả nghiệp vụ, ít nhất 15 ký tự", id)
		}
		r := e.ann("remote")
		if normRemote(r) == "" {
			bad("%s: annotation %sremote thiếu hoặc sai", id, ann)
		}
		if u, err := url.Parse(r); err == nil && u.User != nil {
			if _, has := u.User.Password(); has {
				bad("%s: remote chứa mật khẩu", id)
			}
		}
		if e.ann("keywords") == "" {
			bad("%s: annotation %skeywords thiếu, agent sẽ khó tìm ra repo", id, ann)
		}
	}
	if comps == 0 {
		bad("kho chưa có Component nào")
	}
	b, _ := json.Marshal(p.Entities)
	scan := append([]Doc{{"catalog/", string(b)}}, p.Docs...)
	for _, d := range scan {
		for n, line := range strings.Split(d.Text, "\n") {
			for _, re := range secretRe {
				if re.MatchString(line) && !strings.Contains(line, "system-map:allow") {
					bad("%s dòng %d: có vẻ chứa bí mật; xóa đi, hoặc thêm chú thích system-map:allow nếu là ví dụ giả", d.Path, n+1)
					break
				}
			}
		}
	}
	return errors.Join(errs...)
}

// Repos trả các remote mà kho này nhận sở hữu.
func (p *Pack) remotes() map[string]string {
	m := map[string]string{}
	for _, e := range p.Entities {
		if e.Kind == "Component" {
			m[normRemote(e.ann("remote"))] = e.Metadata.Name
		}
	}
	return m
}

func writeGz(path string, v any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	zw := gzip.NewWriter(tmp)
	err = errors.Join(json.NewEncoder(zw).Encode(v), zw.Close(), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path) // thay nguyên file, không bao giờ để lại bản dở dang
}

func readGz(r io.Reader, limit int64, v any) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	lr := &io.LimitedReader{R: zr, N: limit + 1} // chặn bom nén
	if err := json.NewDecoder(lr).Decode(v); err != nil {
		if lr.N <= 0 {
			return fmt.Errorf("dữ liệu lớn hơn %d MB sau giải nén", limit>>20)
		}
		return err
	}
	return nil
}

func readGzFile(path string, limit int64, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return readGz(f, limit, v)
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
