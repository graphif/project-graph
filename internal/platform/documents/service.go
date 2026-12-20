package documents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

type Format interface {
	Decode(context.Context, []byte) (g.Snapshot, error)
	Encode(context.Context, g.Snapshot, io.Writer) error
}
type Codec struct {
	Name, MediaType, Extension string
	Format                     Format
	ReadManifest               func(context.Context, io.ReaderAt, int64) (g.Props, error)
}

func (s *Service) Manifest(ctx context.Context, u r.URI) (g.Props, error) {
	codec, ok := s.Formats.Get(s.FormatFor(u))
	if !ok || codec.ReadManifest == nil {
		return nil, nil
	}
	src, info, err := s.Resources.Open(ctx, u)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	if reader, ok := src.(io.ReaderAt); ok && info.Size > 0 {
		return codec.ReadManifest(ctx, reader, info.Size)
	}
	raw, err := io.ReadAll(io.LimitReader(r.Reader{Context: ctx, Source: src}, (1<<30)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 1<<30 {
		return nil, fmt.Errorf("文件过大")
	}
	return codec.ReadManifest(ctx, bytes.NewReader(raw), int64(len(raw)))
}

type Session interface {
	Snapshot(context.Context) (g.Snapshot, error)
	Capabilities(context.Context) (r.Caps, error)
	Changes() <-chan g.ChangeSet
	Submit(context.Context, g.ChangeSet) error
	Flush(context.Context) error
	Close() error
}
type Provider struct {
	Scheme   string
	Identity func(r.URI) (string, string, error)
	Open     func(context.Context, r.URI) (Session, error)
}
type Service struct {
	Resources *r.Service
	Types     *g.Types
	Formats   p.Registry[Codec]
	Providers p.Registry[Provider]
	Default   p.ID
	mu        sync.Mutex
	open      map[string]*Handle
	loading   map[string]chan struct{}
	recent    []r.URI
}
type Binding struct {
	URI                 r.URI
	Key, Title, Version string
	Format              p.ID
}
type Handle struct {
	Document *g.Document
	service  *Service
	mu       sync.RWMutex
	write    sync.Mutex
	bound    Binding
	users    int
	closed   bool
	session  Session
	sent     uint64
}

func (h *Handle) Binding() Binding { h.mu.RLock(); defer h.mu.RUnlock(); return h.bound }
func (h *Handle) LastView() bool {
	h.service.mu.Lock()
	defer h.service.mu.Unlock()
	return h.users == 1
}
func (h *Handle) Capabilities(ctx context.Context) (r.Caps, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return nil, fmt.Errorf("文档已关闭")
	}
	if h.session != nil {
		return h.session.Capabilities(ctx)
	}
	return h.service.Resources.Capabilities(ctx, h.bound.URI)
}
func (s *Service) identify(u r.URI, format p.ID) (Binding, *Provider, error) {
	u = u.WithFragment("")
	if format == "" {
		format = s.Default
	}
	for _, id := range s.Providers.IDs() {
		item, ok := s.Providers.Get(id)
		if ok && item.Scheme == u.Scheme() {
			key, name, err := item.Identity(u)
			return Binding{URI: u, Key: string(id) + ":" + key, Title: name, Format: format}, &item, err
		}
	}
	resource, err := s.Resources.Lookup(u)
	if err != nil {
		return Binding{}, nil, err
	}
	return Binding{URI: resource.URI, Key: resource.Key, Title: resource.Title, Format: format}, nil, nil
}
func (s *Service) reserve(ctx context.Context, key string) (*Handle, func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		s.mu.Lock()
		if s.open == nil {
			s.open = map[string]*Handle{}
			s.loading = map[string]chan struct{}{}
		}
		if wait := s.loading[key]; wait != nil {
			s.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}
		current := s.open[key]
		wait := make(chan struct{})
		s.loading[key] = wait
		s.mu.Unlock()
		return current, func() { s.mu.Lock(); delete(s.loading, key); close(wait); s.mu.Unlock() }, nil
	}
}
func (s *Service) remember(u r.URI) {
	s.recent = slices.DeleteFunc(s.recent, func(item r.URI) bool { return item.String() == u.String() })
	s.recent = append([]r.URI{u}, s.recent...)
	s.recent = s.recent[:min(len(s.recent), 20)]
}
func (s *Service) Recent() []r.URI { s.mu.Lock(); defer s.mu.Unlock(); return slices.Clone(s.recent) }
func (s *Service) Create(ctx context.Context, u r.URI) (*Handle, error) {
	return s.acquire(ctx, u, s.Default, true)
}
func (s *Service) Open(ctx context.Context, u r.URI) (*Handle, error) {
	return s.acquire(ctx, u, s.FormatFor(u), false)
}
func (s *Service) FormatFor(u r.URI) p.ID {
	suffix := strings.TrimPrefix(path.Ext(u.Path()), ".")
	for _, id := range s.Formats.IDs() {
		codec, ok := s.Formats.Get(id)
		if ok && suffix != "" && strings.EqualFold(suffix, codec.Extension) {
			return id
		}
	}
	return s.Default
}
func (s *Service) OpenAs(ctx context.Context, u r.URI, format p.ID) (*Handle, error) {
	return s.acquire(ctx, u, format, false)
}
func (s *Service) acquire(ctx context.Context, u r.URI, format p.ID, create bool) (*Handle, error) {
	b, provider, err := s.identify(u, format)
	if err != nil {
		return nil, err
	}
	other, release, err := s.reserve(ctx, b.Key)
	if err != nil {
		return nil, err
	}
	defer release()
	if other != nil {
		if create {
			return nil, r.ErrConflict
		}
		s.mu.Lock()
		other.users++
		s.mu.Unlock()
		return other, nil
	}
	h := &Handle{service: s, bound: b, users: 1}
	var snap g.Snapshot
	if provider != nil {
		if create {
			return nil, fmt.Errorf("此会话不支持直接创建")
		}
		h.session, err = provider.Open(ctx, b.URI)
		if err != nil {
			return nil, err
		}
		snap, err = h.session.Snapshot(ctx)
	} else if create {
		if _, ok := s.Formats.Get(b.Format); !ok {
			return nil, fmt.Errorf("文档格式未注册")
		}
		caps, err := s.Resources.Capabilities(ctx, b.URI)
		if err != nil {
			return nil, err
		}
		if !caps[r.Write] {
			return nil, r.ErrReadOnly
		}
		h.Document = g.New(s.Types)
	} else {
		codec, ok := s.Formats.Get(b.Format)
		if !ok {
			return nil, fmt.Errorf("文档格式 %s 未注册", b.Format)
		}
		src, info, err := s.Resources.Open(ctx, b.URI)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r.Reader{Context: ctx, Source: src}, (1<<30)+1))
		closeErr := src.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if len(data) > 1<<30 {
			return nil, fmt.Errorf("文件过大")
		}
		h.bound.Version = info.Version
		snap, err = codec.Format.Decode(ctx, data)
		if err != nil {
			return nil, err
		}
	}
	if err == nil && h.Document == nil {
		h.Document, err = g.Load(s.Types, snap)
		h.sent = snap.Revision
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if h.session != nil {
			h.session.Close()
		}
		return nil, err
	}
	s.mu.Lock()
	s.open[b.Key] = h
	if !create {
		s.remember(b.URI)
	}
	s.mu.Unlock()
	return h, nil
}
func (h *Handle) Refresh(ctx context.Context) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.session == nil {
		return nil
	}
	stream := h.session.Changes()
	for {
		select {
		case cs, open := <-stream:
			if !open {
				return io.EOF
			}
			if err := h.Document.Receive(cs); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
}
func (h *Handle) Save(ctx context.Context) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.closed {
		return fmt.Errorf("文档已关闭")
	}
	if h.session != nil {
		caps, err := h.session.Capabilities(ctx)
		if err != nil {
			return err
		}
		if !caps[r.Write] {
			return r.ErrReadOnly
		}
		sets, ok := h.Document.Since(h.sent)
		if !ok {
			return fmt.Errorf("变更记录已过期，请另存副本")
		}
		for _, cs := range sets {
			if !cs.External {
				if err := h.session.Submit(ctx, cs); err != nil {
					return err
				}
			}
			h.sent = cs.Revision
		}
		if err := h.session.Flush(ctx); err != nil {
			return err
		}
		h.Document.MarkSaved(h.sent)
		return nil
	}
	return h.persist(ctx, h.Binding(), false, false)
}
func (h *Handle) SaveAs(ctx context.Context, u r.URI, format p.ID, replace bool) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.closed {
		return fmt.Errorf("文档已关闭")
	}
	b, provider, err := h.service.identify(u, format)
	if err != nil {
		return err
	}
	if provider != nil {
		return fmt.Errorf("无法向现有文档会话另存")
	}
	if b.Key == h.Binding().Key {
		if h.Binding().Format != b.Format {
			return fmt.Errorf("切换格式时请选择其他文件")
		}
		return h.persist(ctx, h.Binding(), false, false)
	}
	return h.persist(ctx, b, true, replace)
}

// Export writes a snapshot without changing the binding or the saved revision.
func (h *Handle) Export(ctx context.Context, u r.URI, format p.ID, replace bool) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.closed {
		return fmt.Errorf("文档已关闭")
	}
	s := h.service
	b, provider, err := s.identify(u, format)
	if err != nil {
		return err
	}
	if provider != nil {
		return fmt.Errorf("请选择文件目标")
	}
	other, release, err := s.reserve(ctx, b.Key)
	if err != nil {
		return err
	}
	defer release()
	if other != nil {
		return r.ErrConflict
	}
	codec, ok := s.Formats.Get(b.Format)
	if !ok || codec.Format == nil {
		return fmt.Errorf("导出格式不可用")
	}
	var data bytes.Buffer
	if err := codec.Format.Encode(ctx, h.Document.Snapshot(), &data); err != nil {
		return err
	}
	_, err = s.Resources.Write(ctx, b.URI, &data, r.Options{ExpectedKey: b.Key, CreateOnly: !replace, ContentType: codec.MediaType})
	return err
}
func (h *Handle) persist(ctx context.Context, b Binding, rebind, replace bool) error {
	s := h.service
	current, release, err := s.reserve(ctx, b.Key)
	if err != nil {
		return err
	}
	defer release()
	if current != nil && current != h {
		return r.ErrConflict
	}
	codec, ok := s.Formats.Get(b.Format)
	if !ok {
		return fmt.Errorf("文档格式不可用")
	}
	snap := h.Document.Snapshot()
	var buf bytes.Buffer
	if err := codec.Format.Encode(ctx, snap, &buf); err != nil {
		return err
	}
	opts := r.Options{ExpectedKey: b.Key, Expected: b.Version, CreateOnly: b.Version == "" && !replace, ContentType: codec.MediaType}
	info, err := s.Resources.Write(ctx, b.URI, &buf, opts)
	if err != nil {
		return err
	}
	b.Version = info.Version
	s.mu.Lock()
	h.mu.Lock()
	old := h.bound
	session := h.session
	h.bound = b
	if rebind {
		delete(s.open, old.Key)
		s.open[b.Key] = h
		h.session = nil
	}
	s.remember(b.URI)
	h.mu.Unlock()
	s.mu.Unlock()
	h.Document.MarkSaved(snap.Revision)
	if rebind && session != nil {
		return session.Close()
	}
	return nil
}
func (h *Handle) Recovery(ctx context.Context, u r.URI) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.closed {
		return fmt.Errorf("文档已关闭")
	}
	s := h.service
	target, err := s.Resources.Lookup(u)
	if err != nil {
		return err
	}
	if target.Key == h.Binding().Key {
		return r.ErrConflict
	}
	other, release, err := s.reserve(ctx, target.Key)
	if err != nil {
		return err
	}
	defer release()
	if other != nil {
		return r.ErrConflict
	}
	codec, ok := s.Formats.Get(s.Default)
	if !ok {
		return fmt.Errorf("恢复格式不可用")
	}
	snap := h.Document.Snapshot()
	snap.Manifest.Set("source", h.Binding().URI.String())
	snap.Manifest.Set("recoveredAt", time.Now().UTC().Format(time.RFC3339Nano))
	if err := snap.Manifest.Put("sourceRevision", snap.Revision); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := codec.Format.Encode(ctx, snap, &buf); err != nil {
		return err
	}
	_, err = s.Resources.Write(ctx, u, &buf, r.Options{ContentType: codec.MediaType})
	return err
}

var ErrDirty = errors.New("文档仍有未保存的更改")

func (h *Handle) Close(discard bool) error {
	h.write.Lock()
	defer h.write.Unlock()
	if h.closed {
		return nil
	}
	s := h.service
	_, release, err := s.reserve(context.Background(), h.bound.Key)
	if err != nil {
		return err
	}
	defer release()
	s.mu.Lock()
	if h.users > 1 {
		h.users--
		s.mu.Unlock()
		return nil
	}
	if h.Document.Dirty() && !discard {
		s.mu.Unlock()
		return ErrDirty
	}
	delete(s.open, h.bound.Key)
	s.mu.Unlock()
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	if h.session != nil {
		return h.session.Close()
	}
	return nil
}
