package platform

import (
	"fmt"
	"slices"
	"sync"

	"github.com/graphif/project-graph/internal/base"
)

type ID = base.ID
type Release func()

type Group []Release

func (g *Group) Add(r Release) { *g = append(*g, r) }
func (g *Group) Close() {
	for i := len(*g) - 1; i >= 0; i-- {
		(*g)[i]()
	}
	*g = nil
}

type entry[T any] struct {
	value   T
	version uint64
}
type Registry[T any] struct {
	mu      sync.RWMutex
	items   map[ID]entry[T]
	order   []ID
	version uint64
}

func (r *Registry[T]) Register(owner string, id ID, v T) (Release, error) {
	if err := id.Validate(); err != nil {
		return nil, err
	}
	if owner != id.Owner() {
		return nil, fmt.Errorf("%s 无权注册 %s", owner, id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.items == nil {
		r.items = make(map[ID]entry[T])
	}
	if _, exists := r.items[id]; exists {
		return nil, fmt.Errorf("重复注册 %s", id)
	}
	r.version++
	version := r.version
	r.items[id] = entry[T]{v, version}
	r.order = append(r.order, id)
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.items[id].version != version {
			return
		}
		delete(r.items, id)
		i := slices.Index(r.order, id)
		r.order = slices.Delete(r.order, i, i+1)
		r.version++
	}, nil
}
func (r *Registry[T]) Get(id ID) (T, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.items[id]
	return e.value, ok
}
func (r *Registry[T]) IDs() []ID       { r.mu.RLock(); defer r.mu.RUnlock(); return slices.Clone(r.order) }
func (r *Registry[T]) Version() uint64 { r.mu.RLock(); defer r.mu.RUnlock(); return r.version }

type Scope struct {
	Parent       *Scope
	Values       map[ID]any
	Capabilities map[ID]bool
}

func (s *Scope) Lookup(id ID) any {
	for ; s != nil; s = s.Parent {
		if v, ok := s.Values[id]; ok {
			return v
		}
	}
	return nil
}
func (s *Scope) Can(id ID) bool {
	for ; s != nil; s = s.Parent {
		if v, ok := s.Capabilities[id]; ok {
			return v
		}
	}
	return false
}
