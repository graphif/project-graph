package render

import (
	"cmp"
	"math"
	"slices"

	g "github.com/graphif/project-graph/internal/graph"
)

type ID = g.ID
type Point = g.Point
type Rect = g.Rect
type Object = g.Object

const Summarizable ID = "prg:summarizable"

type Scene struct {
	Doc          *g.Document
	Nodes, Edges g.Spatial
	// The camera sets the threshold in world units for this view only.
	SummaryLimit float64
	HideContents bool
	revision     uint64
	initialized  bool
	order        map[string]int
	candidates   []*g.Entry
	Preview      map[string]Rect
	updated      map[string]bool
}

func (s *Scene) Revision() uint64 { return s.revision }
func (s *Scene) Get(id string) *g.Entry {
	if e := s.Nodes.Get(id); e != nil {
		return e
	}
	return s.Edges.Get(id)
}
func (s *Scene) Bounds(id string) Rect {
	if r, ok := s.Preview[id]; ok {
		return r
	}
	if e := s.Get(id); e != nil {
		return e.Bounds
	}
	return Rect{}
}
func (s *Scene) relationBounds(o Object) Rect {
	r := s.Bounds(o.Ends[0])
	for _, id := range o.Ends[1:] {
		r = r.Union(s.Bounds(id))
	}
	return s.Doc.Types().Envelope(o, r).Expand(max(r[2], r[3])*.3 + 8)
}
func (s *Scene) put(o Object) {
	n, exists := s.order[o.ID]
	if !exists {
		n = len(s.order)
		s.order[o.ID] = n
	}
	item := &g.Entry{Object: o, Bounds: o.Bounds, Order: n}
	if len(o.Ends) == 0 {
		s.Nodes.Set(item)
		return
	}
	item.Bounds = s.relationBounds(o)
	s.Edges.Set(item)
}
func (s *Scene) Sync() bool {
	if s.initialized && s.Doc.Revision() == s.revision {
		return false
	}
	var sets []g.ChangeSet
	var ok bool
	if s.initialized {
		sets, ok = s.Doc.Since(s.revision)
	}
	previews := s.Preview
	s.Preview = nil
	defer func() { s.Preview = previews }()
	if !ok {
		snap := s.Doc.Snapshot()
		s.order = make(map[string]int, len(snap.Objects))
		s.Nodes = g.Spatial{}
		s.Edges = g.Spatial{}
		for i, o := range snap.Objects {
			s.order[o.ID] = i
			if len(o.Ends) == 0 {
				s.put(o)
			}
		}
		for _, o := range snap.Objects {
			if len(o.Ends) > 0 {
				s.put(o)
			}
		}
		s.initialized = true
		s.revision = snap.Revision
		return true
	}
	touched := map[string]bool{}
	for _, cs := range sets {
		for _, c := range cs.Changes {
			id := c.ID()
			if c.After.ID == "" || len(c.After.Ends) > 0 {
				s.Nodes.Delete(id)
			}
			if c.After.ID == "" || len(c.After.Ends) == 0 {
				s.Edges.Delete(id)
			}
			if c.After.ID != "" {
				s.put(c.After)
			}
			if len(c.After.Ends) > 0 {
				touched[id] = true
			} else {
				for _, dep := range s.Doc.Related(id) {
					touched[dep] = true
				}
			}
		}
		s.revision = cs.Revision
	}
	for id := range touched {
		if e := s.Edges.Get(id); e != nil {
			s.put(e.Object)
		}
	}
	return true
}
func (s *Scene) IsVisible(o Object) bool {
	for parent := o.Parent; parent != ""; {
		item := s.Nodes.Get(parent)
		if item == nil || item.Object.Properties.Flag("collapsed") {
			return false
		}
		parent = item.Object.Parent
	}
	return true
}
func (s *Scene) summarized(o Object) bool {
	return max(o.Bounds[2], o.Bounds[3]) < s.SummaryLimit && s.Doc.Types().Can(o, Summarizable)
}

// In a single-parent tree, endpoints share a summarized ancestor exactly
// when the outermost summarized ancestor is the same for all of them.
func (s *Scene) outerSummary(o Object) string {
	var id string
	for o.Parent != "" {
		parent := s.Nodes.Get(o.Parent)
		if parent == nil {
			break
		}
		o = parent.Object
		o.Bounds = s.Bounds(o.ID)
		if s.summarized(o) {
			id = o.ID
		}
	}
	return id
}

// Covered objects are drawn under the summary by default. Input targets
// the visible container, including when a wire leaves the container.
func (s *Scene) Covered(o Object) bool {
	if s.SummaryLimit <= 0 {
		return false
	}
	for _, id := range o.Ends {
		if node := s.Nodes.Get(id); node != nil && s.outerSummary(node.Object) != "" {
			return true
		}
	}
	return s.outerSummary(o) != ""
}

func (s *Scene) insideSummary(o Object) bool {
	if len(o.Ends) == 0 {
		return s.outerSummary(o) != ""
	}
	var common string
	for _, id := range o.Ends {
		n := s.Nodes.Get(id)
		if n == nil {
			return false
		}
		parent := s.outerSummary(n.Object)
		if parent == "" || common != "" && common != parent {
			return false
		}
		common = parent
	}
	return true
}

func (s *Scene) Query(edges bool, area Rect, out []*g.Entry) []*g.Entry {
	idx := &s.Nodes
	if edges {
		idx = &s.Edges
	}
	out = idx.Query(area, out[:0])
	if len(s.Preview) > 0 {
		if s.updated == nil {
			s.updated = map[string]bool{}
		}
		clear(s.updated)
		for id := range s.Preview {
			if edges {
				for _, other := range s.Doc.Related(id) {
					s.updated[other] = true
				}
			} else {
				s.updated[id] = true
			}
		}
		for id := range s.updated {
			e := idx.Get(id)
			if e == nil || e.Bounds.Intersects(area) {
				continue
			}
			r := s.Bounds(id)
			if edges {
				r = s.relationBounds(e.Object)
			}
			if r.Intersects(area) {
				out = append(out, e)
			}
		}
		slices.SortFunc(out, func(a, b *g.Entry) int { return cmp.Compare(a.Order, b.Order) })
	}
	return slices.DeleteFunc(out, func(e *g.Entry) bool {
		if s.HideContents && s.SummaryLimit > 0 && s.insideSummary(e.Object) {
			return true
		}
		if edges {
			for _, id := range e.Object.Ends {
				n := s.Nodes.Get(id)
				if n == nil || !s.IsVisible(n.Object) {
					return true
				}
			}
		}
		return !s.IsVisible(e.Object) || !edges && !s.Bounds(e.Object.ID).Intersects(area)
	})
}
func (s *Scene) Hit(p Point, precision float64, router Router) (target, parent string) {
	area := Rect{p.X, p.Y, 0, 0}.Expand(precision)
	s.candidates = s.Query(false, area, s.candidates)
	for _, e := range slices.Backward(s.candidates) {
		o := e.Object
		o.Bounds = s.Bounds(o.ID)
		if !o.Bounds.Contains(p) || s.Covered(o) {
			continue
		}
		def, ok := s.Doc.Types().Resolve(o.Type)
		if ok && def.Hit != nil && !def.Hit(o, p) {
			continue
		}
		if ok && def.Interior != nil && def.Interior(o, p) && !s.summarized(o) {
			if parent == "" {
				parent = o.ID
			}
			continue
		}
		return o.ID, parent
	}
	s.candidates = s.Query(true, area, s.candidates)
	for _, e := range slices.Backward(s.candidates) {
		if s.Covered(e.Object) {
			continue
		}
		for i := 1; i < len(e.Object.Ends); i++ {
			path := s.Route(e.Object, i, router, Full, nil)
			for j := 1; j < len(path); j++ {
				if Distance(p, path[j-1], path[j]) <= precision {
					return e.Object.ID, parent
				}
			}
		}
	}
	return "", parent
}
func Distance(p, a, b Point) float64 {
	v := b.Sub(a)
	w := p.Sub(a)
	t := (v.X*w.X + v.Y*w.Y) / math.Max(v.X*v.X+v.Y*v.Y, 1e-12)
	return w.Sub(v.Mul(min(1, max(0, t)))).Length()
}

type Router func(Object, Point, Point, Detail, []Point) []Point

func (s *Scene) Route(o Object, i int, router Router, level Detail, dst []Point) []Point {
	src, tgt := s.Nodes.Get(o.Ends[0]), s.Nodes.Get(o.Ends[i])
	if src == nil || tgt == nil || !s.IsVisible(src.Object) || !s.IsVisible(tgt.Object) {
		return dst
	}
	a, b := src.Object, tgt.Object
	a.Bounds = s.Bounds(a.ID)
	b.Bounds = s.Bounds(b.ID)
	return s.RouteBetween(o, a, b, router, level, dst)
}

func (s *Scene) RouteBetween(o, a, b Object, router Router, level Detail, dst []Point) []Point {
	start, end := a.Bounds.Center(), b.Bounds.Center()
	from, to := s.Doc.Types().Directions(o, a.Bounds, b.Bounds)
	var ok bool
	if port := s.Doc.Types().Port(a); port != nil {
		start, ok = port(a, from, true)
		if !ok {
			return dst
		}
	}
	if port := s.Doc.Types().Port(b); port != nil {
		end, ok = port(b, to, false)
		if !ok {
			return dst
		}
	}
	o, start, end = s.Doc.Types().PrepareRoute(o, a, b, start, end)
	if router != nil {
		return router(o, start, end, level, dst)
	}
	return append(dst, start, end)
}
