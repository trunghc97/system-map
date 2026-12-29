package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed ask.html
var askPage []byte

// Hub gom kho của mọi team. Mỗi người chỉ thấy phần token của mình được đọc.
type Hub struct {
	cfg    *Config
	log    *slog.Logger
	tokens map[string]*TokenCfg
	mu     sync.RWMutex
	packs  map[string]*Pack
	views  map[string]*Index // index theo tập team được đọc
}

func NewHub(cfg *Config, log *slog.Logger) (*Hub, error) {
	h := &Hub{cfg: cfg, log: log, tokens: map[string]*TokenCfg{}, packs: map[string]*Pack{}, views: map[string]*Index{}}
	for i := range cfg.Tokens {
		t := &cfg.Tokens[i]
		if b, err := hex.DecodeString(t.SHA256); err != nil || len(b) != 32 {
			return nil, fmt.Errorf("token %q: sha256 không hợp lệ", t.Name)
		}
		if t.Expires.IsZero() {
			return nil, fmt.Errorf("token %q: thiếu expires", t.Name)
		}
		h.tokens[strings.ToLower(t.SHA256)] = t
	}
	if len(h.tokens) == 0 {
		return nil, errors.New("chưa khai báo token nào, server sẽ không ai dùng được")
	}
	dir := filepath.Join(cfg.DataDir, "packs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	for _, f := range files {
		if strings.HasSuffix(f, ".prev.json.gz") {
			continue
		}
		p := &Pack{}
		if err := readGzFile(f, maxPackSize, p); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		h.packs[p.Team] = p
	}
	return h, nil
}

func (h *Hub) verify(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	sum := sha256.Sum256([]byte(token)) // so theo băm nên không lộ thời gian so sánh token gốc
	t := h.tokens[hex.EncodeToString(sum[:])]
	if t == nil {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{UserID: t.Name, Expiration: t.Expires, Extra: map[string]any{"cfg": t}}, nil
}

func caller(ti *auth.TokenInfo) *TokenCfg {
	if ti == nil {
		return nil
	}
	t, _ := ti.Extra["cfg"].(*TokenCfg)
	return t
}

func canRead(t *TokenCfg, p *Pack) bool {
	return slices.Contains(t.Read, p.Team) || slices.Contains(t.Publish, p.Team) ||
		p.Visibility == "group" && slices.Contains(t.Read, "*")
}

func (h *Hub) visible(t *TokenCfg) (ps []*Pack) {
	for _, p := range h.packs {
		if canRead(t, p) {
			ps = append(ps, p)
		}
	}
	return sortPacks(ps)
}

func viewKey(ps []*Pack) string {
	var names []string
	for _, p := range ps {
		names = append(names, p.Team)
	}
	return strings.Join(names, ",")
}

func (h *Hub) view(t *TokenCfg) *Index {
	h.mu.RLock()
	ix := h.views[viewKey(h.visible(t))]
	h.mu.RUnlock()
	if ix != nil {
		return ix
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ps := h.visible(t) // tính lại trong khóa: kho có thể vừa đổi, không được gắn index vào sai tập quyền
	key := viewKey(ps)
	if ix = h.views[key]; ix == nil {
		ix = h.cfg.index(ps)
		if len(h.views) > 64 {
			clear(h.views)
		}
		h.views[key] = ix
	}
	return ix
}

// publish thay toàn bộ kho của một team bằng bản mới. Lỗi thì bản cũ giữ nguyên.
func (h *Hub) publish(w http.ResponseWriter, r *http.Request) {
	t, team := caller(auth.TokenInfoFromContext(r.Context())), r.PathValue("team")
	fail := func(code int, msg string) {
		h.log.Warn("publish từ chối", "by", t.Name, "team", team, "code", code)
		writeJSON(w, code, map[string]string{"error": msg})
	}
	if !slices.Contains(t.Publish, team) {
		fail(403, "token không có quyền import cho team này")
		return
	}
	p := &Pack{}
	if err := readGz(http.MaxBytesReader(w, r.Body, 16<<20), maxPackSize, p); err != nil {
		fail(400, "không đọc được dữ liệu: "+err.Error())
		return
	}
	if p.Team != team {
		fail(400, "team trong kho khác team trên đường dẫn")
		return
	}
	if err := p.Validate(); err != nil {
		fail(422, err.Error())
		return
	}
	p.PublishedAt, p.PublishedBy = time.Now().UTC(), t.Name // server tự ghi, không tin giá trị gửi lên
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, o := range h.packs {
		if o.Team == team {
			continue
		}
		theirs := o.remotes()
		for rm, name := range p.remotes() {
			if theirs[rm] != "" { // một repo chỉ thuộc một team
				fail(409, fmt.Sprintf("repo %s đã được team khác khai báo; hai bên thống nhất owner trước", name))
				return
			}
		}
	}
	file := filepath.Join(h.cfg.DataDir, "packs", team+".json.gz")
	if _, err := os.Stat(file); err == nil {
		os.Rename(file, strings.TrimSuffix(file, ".json.gz")+".prev.json.gz") // giữ bản liền trước để khôi phục tay
	}
	if err := writeGz(file, p); err != nil {
		os.Rename(strings.TrimSuffix(file, ".json.gz")+".prev.json.gz", file)
		h.log.Error("ghi đĩa lỗi", "err", err)
		fail(500, "không ghi được dữ liệu")
		return
	}
	if p.DocsInternal { // bản liền trước có thể còn tài liệu từ hồi chưa đánh dấu nội bộ
		if err := os.Remove(strings.TrimSuffix(file, ".json.gz") + ".prev.json.gz"); err != nil && !os.IsNotExist(err) {
			h.log.Error("không xóa được bản cũ còn tài liệu nội bộ", "team", team, "err", err)
		}
	}
	h.packs[team] = p
	clear(h.views)
	h.log.Info("publish", "by", t.Name, "team", team, "commit", p.Commit, "entities", len(p.Entities), "docs", len(p.Docs))
	writeJSON(w, 200, map[string]any{"status": "ok", "team": team, "entities": len(p.Entities), "docs": len(p.Docs)})
}

func (h *Hub) bundle(w http.ResponseWriter, r *http.Request) {
	t := caller(auth.TokenInfoFromContext(r.Context()))
	h.mu.RLock()
	ps := h.visible(t)
	h.mu.RUnlock()
	lite := make([]Pack, len(ps)) // máy dev chỉ nhận catalog; tài liệu nằm lại ở hub và được hỏi qua /v1/search
	for i, p := range ps {
		lite[i] = *p
		lite[i].Docs = nil
	}
	b, _ := json.Marshal(lite)
	sum := sha256.Sum256(b)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(304)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func (h *Hub) search(w http.ResponseWriter, r *http.Request) {
	var in searchIn
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in) != nil {
		writeJSON(w, 400, map[string]string{"error": "yêu cầu không đúng định dạng"})
		return
	}
	writeJSON(w, 200, h.view(caller(auth.TokenInfoFromContext(r.Context()))).Search(in))
}

func (h *Hub) ask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Question string `json:"question"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in) != nil || strings.TrimSpace(in.Question) == "" {
		writeJSON(w, 400, map[string]string{"error": "thiếu question"})
		return
	}
	writeJSON(w, 200, h.answer(r.Context(), caller(auth.TokenInfoFromContext(r.Context())), in.Question))
}

func (h *Hub) answer(ctx context.Context, t *TokenCfg, q string) Answer {
	start := time.Now()
	a := h.cfg.LLM.Ask(ctx, h.view(t), q)
	h.log.Info("ask", "by", t.Name, "status", a.Status, "sources", len(a.Sources), "ms", time.Since(start).Milliseconds()) // không ghi nội dung câu hỏi
	return a
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (h *Hub) Handler() http.Handler {
	b := Backend{Index: func(r *mcp.CallToolRequest) (*Index, error) {
		if r.Extra != nil {
			if t := caller(r.Extra.TokenInfo); t != nil {
				return h.view(t), nil
			}
		}
		return nil, errors.New("chưa xác thực")
	}}
	if h.cfg.LLM.BaseURL != "" {
		b.Ask = func(ctx context.Context, r *mcp.CallToolRequest, q string) Answer {
			if r.Extra != nil {
				if t := caller(r.Extra.TokenInfo); t != nil {
					return h.answer(ctx, t, q)
				}
			}
			return Answer{Status: "llm_error", Answer: "chưa xác thực", Sources: []Passage{}}
		}
	}
	srv := NewServer(b)
	api := http.NewServeMux()
	api.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	api.HandleFunc("PUT /v1/packs/{team}", h.publish)
	api.HandleFunc("GET /v1/bundle", h.bundle)
	api.HandleFunc("POST /v1/search", h.search)
	if h.cfg.LLM.BaseURL != "" {
		api.HandleFunc("POST /v1/ask", h.ask)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		w.Write(askPage)
	})
	mux.Handle("/", auth.RequireBearerToken(h.verify, nil)(api))
	return mux
}

func runHub(cfg *Config) error {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	h, err := NewHub(cfg, log)
	if err != nil {
		return err
	}
	s := &http.Server{Addr: cfg.Listen, Handler: h.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.Shutdown(c)
	}()
	log.Info("hub chạy", "listen", cfg.Listen, "teams", len(h.packs), "tokens", len(h.tokens))
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
