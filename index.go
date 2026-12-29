package main

import (
	"maps"
	"math"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"
)

type Repo struct {
	ID, Team string // ID = team/tên, duy nhất trong tập đoàn
	*Entity
	Domain string
}

type chunk struct {
	Team, Path, Heading, Text string
	URL                       string
	repo                      *Repo // khác nil nếu đoạn này là mục catalog
	n                         float32
}

type posting struct {
	c  uint32 // vị trí trong chunks
	tf float32
}

// Index là toàn bộ tri thức mà một người đọc được phép thấy. Bất biến sau khi tạo.
type Index struct {
	Packs    []*Pack
	Repos    map[string]*Repo
	byName   map[string][]*Repo
	byRemote map[string][]*Repo
	provides map[string][]*Repo // API → repo cung cấp
	systems  map[string]*Entity // team/system
	domains  map[string]*Entity
	chunks   []*chunk
	post     map[string][]posting // chỉ mục đảo: từ → các đoạn chứa từ đó
	avg      float64
	partial  bool // chỉ là một phần hệ thống
}

// warning khác rỗng khi kết quả có thể thiếu repo của team khác.
func (ix *Index) warning() string {
	if !ix.partial {
		return ""
	}
	var teams []string
	for _, p := range ix.Packs {
		teams = append(teams, p.Team)
	}
	return "Chỉ có dữ liệu của team " + strings.Join(teams, ", ") + ", chưa tính team khác. Hỏi thêm system-map hệ thống trước khi kết luận; không có thì báo người dùng."
}

// ref chuẩn hóa tham chiếu Backstage [kind:][namespace/]name về namespace/name.
func ref(team, s string) string {
	if _, r, ok := strings.Cut(s, ":"); ok {
		s = r
	}
	if !strings.Contains(s, "/") {
		s = team + "/" + s
	}
	return strings.ToLower(s)
}

func BuildIndex(packs []*Pack) *Index {
	ix := &Index{Packs: packs, Repos: map[string]*Repo{}, byName: map[string][]*Repo{}, byRemote: map[string][]*Repo{},
		provides: map[string][]*Repo{}, systems: map[string]*Entity{}, domains: map[string]*Entity{}, post: map[string][]posting{}}
	for _, p := range packs {
		for _, e := range p.Entities {
			switch e.Kind {
			case "System":
				ix.systems[ref(p.Team, e.Metadata.Name)] = e
			case "Domain":
				ix.domains[ref(p.Team, e.Metadata.Name)] = e
			}
		}
	}
	for _, p := range packs {
		for _, e := range p.Entities {
			if e.Kind != "Component" {
				continue
			}
			r := &Repo{ID: ref(p.Team, e.Metadata.Name), Team: p.Team, Entity: e}
			if e.Spec.System != "" {
				if s := ix.systems[ref(p.Team, e.Spec.System)]; s != nil && s.Spec.Domain != "" {
					r.Domain = s.Spec.Domain
				}
			}
			ix.Repos[r.ID] = r
			n := strings.ToLower(e.Metadata.Name)
			ix.byName[n] = append(ix.byName[n], r)
			rm := strings.ToLower(normRemote(e.ann("remote")))
			ix.byRemote[rm] = append(ix.byRemote[rm], r)
			for _, a := range e.Spec.ProvidesApis {
				ix.provides[ref(p.Team, a)] = append(ix.provides[ref(p.Team, a)], r)
			}
			c := &chunk{Team: p.Team, Path: "catalog/" + e.Metadata.Name, Heading: e.Metadata.Name, repo: r,
				Text: e.Metadata.Name + ": " + e.Metadata.Description + "\nTừ khóa: " + e.ann("keywords") + "\nOwner: " + e.Spec.Owner +
					"\nSystem: " + e.Spec.System + "\nCung cấp API: " + strings.Join(e.Spec.ProvidesApis, ", ") + "\nSử dụng API: " + strings.Join(e.Spec.ConsumesApis, ", ")}
			ix.put(c, field{e.Metadata.Name + " " + e.ann("keywords"), 3}, field{e.Metadata.Description, 2},
				field{e.Spec.System + " " + r.Domain + " " + strings.Join(e.Spec.ProvidesApis, " "), 1})
		}
		for _, d := range p.Docs {
			for _, c := range split(d) {
				c.Team = p.Team
				if p.SourceURL != "" {
					c.URL = strings.TrimRight(p.SourceURL, "/") + "/" + d.Path
				}
				ix.put(c, field{c.Heading + " " + path.Base(d.Path), 2}, field{c.Text, 1})
			}
		}
	}
	if len(ix.chunks) > 0 {
		ix.avg /= float64(len(ix.chunks))
	}
	return ix
}

type field struct {
	text string
	w    float32
}

func (ix *Index) put(c *chunk, fs ...field) {
	tf := map[string]float32{}
	for _, f := range fs {
		for _, t := range tokens(f.text) {
			tf[t] += f.w
			c.n += f.w
		}
	}
	n := uint32(len(ix.chunks))
	ix.chunks = append(ix.chunks, c)
	for t, f := range tf {
		ix.post[t] = append(ix.post[t], posting{n, f})
	}
	ix.avg += float64(c.n)
}

// split cắt tài liệu theo tiêu đề Markdown, mỗi đoạn tối đa khoảng 1.600 ký tự.
func split(d Doc) (out []*chunk) {
	head, buf, fence := path.Base(d.Path), strings.Builder{}, false
	flush := func() {
		if t := strings.TrimSpace(buf.String()); t != "" {
			out = append(out, &chunk{Path: d.Path, Heading: head, Text: t})
		}
		buf.Reset()
	}
	for _, l := range strings.Split(d.Text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		}
		if h := strings.TrimLeft(l, "#"); !fence && h != l && strings.HasPrefix(h, " ") {
			flush()
			head = strings.TrimSpace(h)
			continue
		}
		if buf.Len()+len(l) > 1600 {
			flush()
		}
		buf.WriteString(l + "\n")
	}
	flush()
	return out
}

var fold = func() map[rune]rune {
	m := map[rune]rune{'đ': 'd'}
	for k, v := range map[rune]string{'a': "àáạảãâầấậẩẫăằắặẳẵ", 'e': "èéẹẻẽêềếệểễ", 'i': "ìíịỉĩ",
		'o': "òóọỏõôồốộổỗơờớợởỡ", 'u': "ùúụủũưừứựửữ", 'y': "ỳýỵỷỹ"} {
		for _, r := range v {
			m[r] = k
		}
	}
	return m
}()

var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("va la cua cho cac mot nhung trong khi de duoc voi tren nao gi the co khong o thi ma nay do toi ban can lam sao hay hoac cung den ra vao the a an of to in on for and or is are how what which") {
		m[w] = true
	}
	return m
}()

// words tách từ, bỏ dấu tiếng Việt và tách camelCase.
func words(s string) (out []string) {
	var b strings.Builder
	end := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	var prev rune
	for _, r := range s {
		if r >= 0x300 && r <= 0x36f { // dấu tổ hợp (chữ gõ kiểu NFD)
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			end()
			prev = 0
			continue
		}
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			end()
		}
		prev = r
		r = unicode.ToLower(r)
		if f, ok := fold[r]; ok {
			r = f
		}
		b.WriteRune(r)
	}
	end()
	return out
}

// tokens thêm cặp từ liền nhau, vì từ tiếng Việt thường gồm hai âm tiết.
func tokens(s string) (out []string) {
	ws := words(s)
	for i, w := range ws {
		if !stop[w] {
			out = append(out, w)
			if i+1 < len(ws) && !stop[ws[i+1]] {
				out = append(out, w+"_"+ws[i+1])
			}
		}
	}
	return out
}

type hit struct {
	c     *chunk
	score float64
	terms []string
}

// search xếp hạng bằng BM25, chỉ duyệt những đoạn có chứa từ cần tìm.
func (ix *Index) search(q string, keep func(*chunk) bool, limit int) (hits []hit) {
	n, found := float64(len(ix.chunks)), map[uint32]*hit{}
	qs := tokens(q)
	sort.Strings(qs)
	for _, t := range slices.Compact(qs) {
		ps := ix.post[t]
		idf := math.Log(1 + (n-float64(len(ps))+0.5)/(float64(len(ps))+0.5))
		for _, p := range ps {
			c := ix.chunks[p.c]
			if !keep(c) {
				continue
			}
			h := found[p.c]
			if h == nil {
				h = &hit{c: c}
				found[p.c] = h
			}
			f := float64(p.tf)
			h.score += idf * f * 2.2 / (f + 1.2*(0.25+0.75*float64(c.n)/ix.avg))
			h.terms = append(h.terms, strings.ReplaceAll(t, "_", " "))
		}
	}
	for _, k := range slices.Sorted(maps.Keys(found)) { // thứ tự cố định khi điểm bằng nhau
		hits = append(hits, *found[k])
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func containsSeq(hay, needle []string) bool {
	for i := 0; len(needle) > 0 && i+len(needle) <= len(hay); i++ {
		ok := true
		for j := range needle {
			ok = ok && hay[i+j] == needle[j]
		}
		if ok {
			return true
		}
	}
	return false
}

// find tìm repo theo repo_id đầy đủ hoặc tên ngắn; tên ngắn trùng ở nhiều team thì trả tất cả.
func (ix *Index) find(id string) []*Repo {
	id = strings.ToLower(strings.TrimSpace(id))
	if r := ix.Repos[id]; r != nil {
		return []*Repo{r}
	}
	return ix.byName[id]
}

type edge struct {
	repo *Repo
	via  string
}

func (ix *Index) providers(r *Repo) (out []edge, missing []string) {
	for _, a := range r.Spec.ConsumesApis {
		ps := ix.provides[ref(r.Team, a)]
		if len(ps) == 0 {
			missing = append(missing, a)
		}
		for _, p := range ps {
			out = append(out, edge{p, a})
		}
	}
	for _, d := range r.Spec.DependsOn {
		if strings.HasPrefix(d, "resource:") {
			continue
		}
		if p := ix.Repos[ref(r.Team, d)]; p != nil {
			out = append(out, edge{p, "dependsOn"})
		} else {
			missing = append(missing, d)
		}
	}
	return out, missing
}

func (ix *Index) consumers(r *Repo) (out []edge) {
	for _, id := range sortedKeys(ix.Repos) {
		o := ix.Repos[id]
		if o == r {
			continue
		}
		es, _ := ix.providers(o)
		for _, e := range es {
			if e.repo == r {
				out = append(out, edge{o, e.via})
			}
		}
	}
	return out
}
