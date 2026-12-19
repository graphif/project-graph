package filesystem

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"sync"
	"time"

	r "github.com/graphif/project-graph/internal/platform/resources"
)

type file struct {
	data []byte
	info r.Info
}
type Memory struct {
	mu       sync.Mutex
	files    map[string]file
	seq      uint64
	ReadOnly bool
}

func (m *Memory) Identity(u r.URI) (string, error) { return u.WithFragment("").String(), nil }
func (m *Memory) Name(u r.URI) string              { return path.Base(u.Path()) }
func (m *Memory) Capabilities(ctx context.Context, u r.URI) (r.Caps, error) {
	return r.Caps{r.Read: true, r.Write: !m.ReadOnly, r.Conditional: true, r.Atomic: true}, ctx.Err()
}
func (m *Memory) Open(ctx context.Context, u r.URI) (io.ReadCloser, r.Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[u.String()]
	if !ok {
		return nil, r.Info{}, r.ErrMissing
	}
	return io.NopCloser(bytes.NewReader(f.data)), f.info, nil
}
func (m *Memory) Write(ctx context.Context, u r.URI, in io.Reader, opt r.Options) (r.Info, error) {
	data, err := io.ReadAll(r.Reader{Context: ctx, Source: in})
	if err != nil {
		return r.Info{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ReadOnly {
		return r.Info{}, r.ErrReadOnly
	}
	if m.files == nil {
		m.files = map[string]file{}
	}
	prev, ok := m.files[u.String()]
	if ok && opt.CreateOnly || opt.Expected != "" && prev.info.Version != opt.Expected {
		return r.Info{}, r.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return r.Info{}, err
	}
	m.seq++
	info := r.Info{URI: u, Name: m.Name(u), Version: fmt.Sprint(m.seq), Size: int64(len(data)), Modified: time.Now()}
	m.files[u.String()] = file{data, info}
	return info, nil
}
