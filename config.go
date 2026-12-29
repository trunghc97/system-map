package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

type LLM struct {
	BaseURL   string `yaml:"base_url"` // mọi máy chủ theo chuẩn OpenAI: LLM nội bộ, vLLM, Ollama, LM Studio
	Model     string `yaml:"model"`
	APIKeyEnv string `yaml:"api_key_env"`
}

type TokenCfg struct {
	Name    string    `yaml:"name"`
	SHA256  string    `yaml:"sha256"`
	Read    []string  `yaml:"read"`    // "*" = mọi kho visibility group; tên team = cả khi restricted
	Publish []string  `yaml:"publish"` // team được phép import
	Expires time.Time `yaml:"expires"`
}

type Config struct {
	// Máy dev
	Packs          []string `yaml:"packs"`
	WorkspaceRoots []string `yaml:"workspace_roots"`
	Cache          string   `yaml:"cache"`
	Hub            struct {
		URL      string `yaml:"url"`
		TokenEnv string `yaml:"token_env"`
	} `yaml:"hub"`
	// Server tổng hợp
	Listen  string     `yaml:"listen"`
	DataDir string     `yaml:"data_dir"`
	Tokens  []TokenCfg `yaml:"tokens"`
	// Dùng chung
	Scope string `yaml:"scope"` // "team": chỉ có một phần hệ thống, mọi kết quả kèm cảnh báo
	LLM   LLM    `yaml:"llm"`
}

func expand(p string) string {
	if h, err := os.UserHomeDir(); err == nil && (p == "~" || strings.HasPrefix(p, "~/")) {
		p = filepath.Join(h, p[1:])
	}
	return p
}

// index dựng index và đánh dấu nếu đây chỉ là một phần hệ thống.
func (c *Config) index(ps []*Pack) *Index {
	ix := BuildIndex(ps)
	ix.partial = c.Scope == "team" || len(ps) == 1
	return ix
}

func loadConfig(path string, must bool) (*Config, error) {
	c := &Config{}
	b, err := os.ReadFile(expand(path))
	if err != nil {
		if must || !os.IsNotExist(err) {
			return nil, err
		}
	} else if err := yaml.UnmarshalWithOptions(b, c, yaml.Strict()); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i, p := range c.Packs {
		c.Packs[i] = expand(p)
	}
	for i, p := range c.WorkspaceRoots {
		c.WorkspaceRoots[i] = realPath(expand(p))
	}
	if c.Cache = expand(c.Cache); c.Cache == "" {
		c.Cache = expand("~/.system-map/cache")
	}
	if c.DataDir = expand(c.DataDir); c.DataDir == "" {
		c.DataDir = "data"
	}
	if c.Scope != "" && c.Scope != "team" {
		return nil, fmt.Errorf("%s: scope chỉ nhận giá trị team", path)
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	if c.Hub.TokenEnv == "" {
		c.Hub.TokenEnv = "SYSTEM_MAP_TOKEN"
	}
	if u := c.Hub.URL; u != "" {
		p, err := url.Parse(u)
		if err != nil || p.Host == "" {
			return nil, fmt.Errorf("hub.url không hợp lệ")
		}
		if h := p.Hostname(); p.Scheme != "https" && h != "localhost" && h != "127.0.0.1" {
			return nil, fmt.Errorf("hub.url phải dùng https, vì token đi kèm mọi lời gọi")
		}
		c.Hub.URL = strings.TrimRight(u, "/")
	}
	return c, nil
}
