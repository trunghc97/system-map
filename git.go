package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Đọc metadata Git trực tiếp từ file, không cần cài git và không chạy lệnh nào.

type gitInfo struct{ Top, Remote, Branch, Commit string }

var (
	urlRe = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://(?:[^@/]*@)?([^/:]+)(?::\d+)?/(.+)$`)
	scpRe = regexp.MustCompile(`^(?:[^@/\s]+@)?([^/:\s]+):([^/].*)$`)
)

// normRemote đưa ssh://git@h:22/a/b.git, git@h:a/b.git và https://h/a/b về h/a/b.
func normRemote(u string) string {
	u = strings.TrimSpace(u)
	m := urlRe.FindStringSubmatch(u)
	if m == nil {
		m = scpRe.FindStringSubmatch(u)
	}
	if m == nil || len(m[1]) < 2 { // C:\... không phải remote
		return ""
	}
	return strings.ToLower(m[1]) + "/" + strings.TrimSuffix(strings.Trim(m[2], "/"), ".git")
}

func readGit(top string) (gitInfo, error) {
	g := gitInfo{Top: top}
	dot := filepath.Join(top, ".git")
	fi, err := os.Stat(dot)
	if err != nil {
		return g, err
	}
	gitdir := dot
	if !fi.IsDir() { // worktree và submodule: .git là file trỏ tới thư mục thật
		b, err := os.ReadFile(dot)
		if err != nil {
			return g, err
		}
		gitdir = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
		if !filepath.IsAbs(gitdir) {
			gitdir = filepath.Join(top, gitdir)
		}
	}
	head, err := os.ReadFile(filepath.Join(gitdir, "HEAD"))
	if err != nil {
		return g, err
	}
	common := gitdir
	if b, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil {
		common = strings.TrimSpace(string(b))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitdir, common)
		}
	}
	h := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(h, "ref: "); ok {
		g.Branch = strings.TrimPrefix(ref, "refs/heads/")
		if b, err := os.ReadFile(filepath.Join(common, filepath.FromSlash(ref))); err == nil {
			g.Commit = strings.TrimSpace(string(b))
		} else if b, err := os.ReadFile(filepath.Join(common, "packed-refs")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if sha, ok := strings.CutSuffix(strings.TrimSpace(l), " "+ref); ok {
					g.Commit = sha
				}
			}
		}
	} else {
		g.Branch, g.Commit = "(detached)", h
	}
	cfg, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return g, err
	}
	in := false
	for _, l := range strings.Split(string(cfg), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = strings.EqualFold(l, `[remote "origin"]`)
		} else if k, v, ok := strings.Cut(l, "="); ok && in && strings.TrimSpace(k) == "url" && g.Remote == "" {
			g.Remote = strings.TrimSpace(v)
		}
	}
	return g, nil
}

var skipDirs = map[string]bool{"node_modules": true, "target": true, "build": true, "dist": true, "vendor": true, "bin": true, "out": true}

// scanRepos tìm mọi repo Git dưới các thư mục gốc, kể cả repo lồng nhau và worktree.
func scanRepos(roots []string) (out []gitInfo) {
	const maxDepth = 5
	for _, root := range roots {
		base := strings.Count(filepath.Clean(root), string(filepath.Separator))
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if p != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) ||
				strings.Count(p, string(filepath.Separator))-base > maxDepth {
				return filepath.SkipDir
			}
			if g, err := readGit(p); err == nil {
				out = append(out, g)
			}
			return nil
		})
	}
	return out
}

// realPath mở symlink của phần đường dẫn đã tồn tại, để file sắp tạo cũng kiểm tra được.
func realPath(p string) string {
	rest := ""
	for d := filepath.Clean(p); ; {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			return filepath.Join(r, rest)
		}
		up := filepath.Dir(d)
		if up == d {
			return filepath.Clean(p)
		}
		rest, d = filepath.Join(filepath.Base(d), rest), up
	}
}

func inside(root, p string) bool {
	if runtime.GOOS == "windows" {
		root, p = strings.ToLower(root), strings.ToLower(p)
	}
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func gitTop(p string) (gitInfo, error) {
	for d := p; ; {
		if g, err := readGit(d); err == nil {
			return g, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return gitInfo{}, errors.New("không nằm trong repo Git nào")
		}
		d = up
	}
}
