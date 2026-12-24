package resources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/graphif/project-graph/internal/base"
	p "github.com/graphif/project-graph/internal/platform"
)

type URI = base.URI
type ID = base.ID

const (
	Read        ID = "prg:resource.read"
	Write       ID = "prg:resource.write"
	Conditional ID = "prg:resource.conditional-write"
	Atomic      ID = "prg:resource.atomic-replace"
	Directory   ID = "prg:resource.directory"
)

var ErrConflict = errors.New("目标已被修改，请另存副本")
var ErrReadOnly = errors.New("资源只读")
var ErrMissing = errors.New("资源不存在")

type Caps map[ID]bool
type Info struct {
	Name, Version string
	Directory     bool
	Size          int64
	Modified      time.Time
	URI           URI
}
type Location struct {
	Title    string
	Root     URI
	ReadOnly bool
}
type Options struct {
	ExpectedKey string
	Expected    string
	CreateOnly  bool
	ContentType string
}

func (o Options) CheckKey(key string) error {
	if o.ExpectedKey != "" && o.ExpectedKey != key {
		return fmt.Errorf("保存位置已改变，请重新选择目标文件")
	}
	return nil
}

func Key(scheme, identity string) string { return scheme + ":" + identity }

type Provider interface {
	Identity(URI) (string, error)
	Name(URI) string
	Capabilities(context.Context, URI) (Caps, error)
	Open(context.Context, URI) (io.ReadCloser, Info, error)
	Write(context.Context, URI, io.Reader, Options) (Info, error)
}
type Registration struct {
	Provider  Provider
	Scheme    string
	Aliases   []string
	Resolve   func(URI, string) (URI, error)
	List      func(context.Context, URI) ([]Info, error)
	Locations func() []Location
	Stat      func(context.Context, URI) (Info, error)
}
type Service struct {
	mu        sync.RWMutex
	providers map[string]*Registration
	ids       p.Registry[Registration]
}

var validScheme = regexp.MustCompile(`^[a-z][a-z0-9+.\-]*$`)

func (s *Service) RegistrationIDs() []ID                   { return s.ids.IDs() }
func (s *Service) Registration(id ID) (Registration, bool) { return s.ids.Get(id) }

func (s *Service) Register(owner string, id ID, r Registration) (p.Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.providers == nil {
		s.providers = map[string]*Registration{}
	}
	if r.Provider == nil {
		return nil, fmt.Errorf("缺少资源提供者")
	}
	schemes := append([]string{r.Scheme}, r.Aliases...)
	checked := map[string]bool{}
	for _, key := range schemes {
		if !validScheme.MatchString(key) || s.providers[key] != nil || checked[key] {
			return nil, fmt.Errorf("协议 %s 重复或无效", key)
		}
		checked[key] = true
	}
	stop, err := s.ids.Register(owner, id, r)
	if err != nil {
		return nil, err
	}
	for _, key := range schemes {
		s.providers[key] = &r
	}
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, key := range schemes {
			delete(s.providers, key)
		}
		stop()
	}), nil
}

type Resource struct {
	Registration
	URI        URI
	Key, Title string
}

func (s *Service) Lookup(u URI) (Resource, error) {
	s.mu.RLock()
	r := s.providers[u.Scheme()]
	s.mu.RUnlock()
	if r == nil {
		return Resource{}, fmt.Errorf("未注册资源协议 %q", u.Scheme())
	}
	u = u.WithScheme(r.Scheme).WithFragment("")
	k, err := r.Provider.Identity(u)
	if err != nil {
		return Resource{}, err
	}
	if k == "" {
		return Resource{}, fmt.Errorf("资源缺少规范地址")
	}
	return Resource{Registration: *r, URI: u, Key: Key(r.Scheme, k), Title: r.Provider.Name(u)}, nil
}
func (s *Service) Locations() []Location {
	var result []Location
	for _, id := range s.ids.IDs() {
		reg, ok := s.ids.Get(id)
		if ok && reg.Locations != nil {
			result = append(result, reg.Locations()...)
		}
	}
	slices.SortStableFunc(result, func(a, b Location) int { return strings.Compare(a.Title, b.Title) })
	return result
}
func (s *Service) List(ctx context.Context, dir URI) ([]Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resource, err := s.Lookup(dir)
	if err != nil {
		return nil, err
	}
	caps, err := resource.Provider.Capabilities(ctx, resource.URI)
	if err != nil {
		return nil, err
	}
	if !caps[Read] || !caps[Directory] || resource.List == nil {
		return nil, fmt.Errorf("无法浏览此文件夹")
	}
	return resource.List(ctx, resource.URI)
}
func (s *Service) Capabilities(ctx context.Context, u URI) (Caps, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, err := s.Lookup(u)
	if err != nil {
		return nil, err
	}
	return r.Provider.Capabilities(ctx, r.URI)
}
func (s *Service) Open(ctx context.Context, u URI) (io.ReadCloser, Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, Info{}, err
	}
	r, err := s.Lookup(u)
	if err != nil {
		return nil, Info{}, err
	}
	caps, err := r.Provider.Capabilities(ctx, r.URI)
	if err != nil {
		return nil, Info{}, err
	}
	if !caps[Read] {
		return nil, Info{}, fmt.Errorf("禁止读取资源")
	}
	return r.Provider.Open(ctx, r.URI)
}
func (s *Service) Write(ctx context.Context, u URI, data io.Reader, opt Options) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	r, err := s.Lookup(u)
	if err != nil {
		return Info{}, err
	}
	if err := opt.CheckKey(r.Key); err != nil {
		return Info{}, err
	}
	caps, err := r.Provider.Capabilities(ctx, r.URI)
	if err != nil {
		return Info{}, err
	}
	if !caps[Write] {
		return Info{}, ErrReadOnly
	}
	return r.Provider.Write(ctx, r.URI, Reader{ctx, data}, opt)
}

type Reader struct {
	Context context.Context
	Source  io.Reader
}

func (r Reader) Read(buf []byte) (int, error) {
	if err := r.Context.Err(); err != nil {
		return 0, err
	}
	return r.Source.Read(buf)
}
func (s *Service) Copy(ctx context.Context, from, to URI, opt Options) (Info, error) {
	in, _, err := s.Open(ctx, from)
	if err != nil {
		return Info{}, err
	}
	defer in.Close()
	return s.Write(ctx, to, in, opt)
}
