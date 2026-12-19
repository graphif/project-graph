package filesystem

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/graphif/project-graph/internal/base"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

type Local struct {
	Root string
	mu   sync.Mutex
}

func URI(path string) (r.URI, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return r.URI{}, err
	}
	path = filepath.ToSlash(abs)
	if strings.HasPrefix(path, "//") {
		host, rest, _ := strings.Cut(path[2:], "/")
		return base.NewURI("file", host, "/"+rest)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base.NewURI("file", "", path)
}
func (l *Local) path(u r.URI) (string, error) {
	name := u.Path()
	if strings.ContainsRune(name, 0) || u.Query() != "" {
		return "", fmt.Errorf("无效路径")
	}
	if l.Root != "" {
		name = strings.TrimPrefix(name, "/")
		if u.Authority() != "" || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || name == "." {
			return "", fmt.Errorf("无效草稿名")
		}
		return filepath.Join(l.Root, name), nil
	}
	if u.Authority() != "" && u.Authority() != "localhost" {
		if runtime.GOOS != "windows" {
			return "", fmt.Errorf("不支持网络主机")
		}
		name = "//" + u.Authority() + name
	}
	if runtime.GOOS == "windows" && len(name) > 2 && name[0] == '/' && name[2] == ':' {
		name = name[1:]
	}
	name = filepath.FromSlash(name)
	if !filepath.IsAbs(name) {
		return "", fmt.Errorf("需要绝对路径")
	}
	return filepath.Clean(name), nil
}
func (l *Local) Identity(u r.URI) (string, error) {
	path, err := l.path(u)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path, err
}
func (l *Local) Name(u r.URI) string { return filepath.Base(u.Path()) }
func (l *Local) Capabilities(ctx context.Context, u r.URI) (r.Caps, error) {
	name, err := l.path(u)
	if err != nil {
		return nil, err
	}
	writable := true
	if info, err := os.Stat(name); err == nil {
		writable = info.Mode().Perm()&0222 != 0
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return r.Caps{r.Read: true, r.Write: writable, r.Atomic: true, r.Directory: true}, ctx.Err()
}
func (l *Local) Open(ctx context.Context, u r.URI) (io.ReadCloser, r.Info, error) {
	path, err := l.path(u)
	if err != nil {
		return nil, r.Info{}, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, r.Info{}, r.ErrMissing
	}
	if err != nil {
		return nil, r.Info{}, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, r.Info{}, err
	}
	if !st.Mode().IsRegular() {
		f.Close()
		return nil, r.Info{}, fmt.Errorf("需要普通文件")
	}
	h := sha256.New()
	if _, err = io.Copy(h, r.Reader{Context: ctx, Source: f}); err == nil {
		_, err = f.Seek(0, 0)
	}
	if err != nil {
		f.Close()
		return nil, r.Info{}, err
	}
	return f, r.Info{URI: u, Name: l.Name(u), Version: fmt.Sprintf("%x", h.Sum(nil)), Modified: st.ModTime(), Size: st.Size()}, nil
}
func (l *Local) Stat(ctx context.Context, u r.URI) (r.Info, error) {
	f, info, err := l.Open(ctx, u)
	if err != nil {
		return info, err
	}
	return info, f.Close()
}
func (l *Local) Write(ctx context.Context, u r.URI, in io.Reader, opt r.Options) (r.Info, error) {
	path, err := l.path(u)
	if err != nil {
		return r.Info{}, err
	}
	if l.Root != "" {
		if err := os.MkdirAll(l.Root, 0700); err != nil {
			return r.Info{}, err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pg-*")
	if err != nil {
		return r.Info{}, err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), r.Reader{Context: ctx, Source: in})
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return r.Info{}, err
	}
	if closeErr != nil {
		return r.Info{}, closeErr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if opt.Expected != "" || opt.CreateOnly {
		prev, err := l.Stat(ctx, u)
		if err != nil && !errors.Is(err, r.ErrMissing) {
			return r.Info{}, err
		}
		if opt.CreateOnly && err == nil || opt.Expected != "" && prev.Version != opt.Expected {
			return r.Info{}, r.ErrConflict
		}
	}
	if err := ctx.Err(); err != nil {
		return r.Info{}, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return r.Info{}, err
	}
	return r.Info{URI: u, Name: l.Name(u), Size: n, Version: fmt.Sprintf("%x", hash.Sum(nil))}, nil
}
func (l *Local) List(ctx context.Context, u r.URI) ([]r.Info, error) {
	dir := l.Root
	if dir == "" {
		var err error
		dir, err = l.path(u)
		if err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []r.Info
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".pg-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		var ref r.URI
		if l.Root != "" {
			ref, err = base.NewURI(u.Scheme(), "", "/"+entry.Name())
		} else {
			ref, err = URI(filepath.Join(dir, entry.Name()))
		}
		if err != nil {
			return nil, err
		}
		files = append(files, r.Info{Name: entry.Name(), URI: ref, Size: info.Size(), Modified: info.ModTime()})
	}
	return files, nil
}
func (l *Local) Resolve(u r.URI, relative string) (r.URI, error) {
	raw, err := url.Parse(u.String())
	if err != nil {
		return r.URI{}, err
	}
	other, err := raw.Parse(relative)
	if err != nil {
		return r.URI{}, err
	}
	return base.ParseURI(other.String())
}
func Register(s *r.Service, root string) (p.Release, error) {
	var group p.Group
	for _, entry := range []struct{ scheme, root string }{{"file", ""}, {"draft", root}} {
		l := &Local{Root: entry.root}
		stop, err := s.Register("prg", r.ID("prg:fs."+entry.scheme), r.Registration{Scheme: entry.scheme, Provider: l, List: l.List, Resolve: l.Resolve, Stat: l.Stat})
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	return group.Close, nil
}
