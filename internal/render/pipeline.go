package render

import (
	"fmt"
	"math"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

type Detail uint8

const (
	Density Detail = iota
	Dot
	Silhouette
	Title
	Full
)

type Metrics struct {
	Height      float64
	Count       int
	Previous    Detail
	HasPrevious bool
	Hysteresis  float64
}
type Policy struct {
	Title    string
	Evaluate func(Object, Metrics) Detail
}
type Rule struct {
	Type      ID
	MaxHeight float64
	Level     Detail
}
type Shape struct {
	Text, Color, Stroke, Image  string
	Font, Marker                string
	Weight                      int
	Padding, LineHeight, Header float64
	FontSize, Radius, Width     float64
	Circle, Arrow               bool
	StartArrow, Dashed          bool
	Double, Wrap, LeftAligned   bool
	Transparent, EndAtPoint     bool
	CornerBrackets, Locked      bool
	ExpandedSize                Point
	GroupWidth                  float64
	TextPosition                float64
	Points                      []Point
}
type Renderer func(Object, Detail) Shape
type Pass struct {
	Before, After []ID
	Draw          func(*Frame)
}
type Registry struct {
	Renderers p.Registry[Renderer]
	Routers   p.Registry[Router]
	Policies  p.Registry[Policy]
	passes    p.Registry[Pass]
	ordered   []Pass
}

func (r *Registry) PassIDs() []ID           { return r.passes.IDs() }
func (r *Registry) Pass(id ID) (Pass, bool) { return r.passes.Get(id) }

func (r *Registry) Versions() [4]uint64 {
	return [4]uint64{r.Renderers.Version(), r.Routers.Version(), r.Policies.Version(), r.passes.Version()}
}

func (r *Registry) sortPasses() error {
	visited := map[ID]bool{}
	visiting := map[ID]bool{}
	prereqs := map[ID][]ID{}
	ids := r.passes.IDs()
	for _, id := range ids {
		pass, _ := r.passes.Get(id)
		prereqs[id] = append(prereqs[id], pass.After...)
		for _, before := range pass.Before {
			prereqs[before] = append(prereqs[before], id)
		}
	}
	var result []Pass
	var visit func(ID) error
	visit = func(id ID) error {
		pass, ok := r.passes.Get(id)
		if !ok || visited[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("绘制层依赖循环 %s", id)
		}
		visiting[id] = true
		for _, dep := range prereqs[id] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		visited[id] = true
		result = append(result, pass)
		return nil
	}
	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	r.ordered = result
	return nil
}
func (r *Registry) RegisterPass(owner string, id ID, pass Pass) (p.Release, error) {
	if pass.Draw == nil {
		return nil, fmt.Errorf("绘制层 %s 缺少绘制函数", id)
	}
	release, err := r.passes.Register(owner, id, pass)
	if err != nil {
		return nil, err
	}
	if err := r.sortPasses(); err != nil {
		release()
		return nil, err
	}
	return func() { release(); r.sortPasses() }, nil
}

type Config struct {
	Disabled                    bool
	MinText, MinLabel, MinImage float64
	Policy, Router, Renderer    ID
	Overrides                   map[ID]ID
	Rules                       []Rule
	Hysteresis                  float64
	PreserveSelection           bool
}
type Stats struct {
	Nodes, Edges, Clusters int
	Levels                 [5]int
}
type Item struct {
	Object   Object
	Shape    Shape
	Level    Detail
	Selected bool
	Summary  bool
	Path     []Point
}
type Canvas interface {
	Draw(Item)
	Cluster(Point, int)
}
type Frame struct {
	Overrides map[string]Object
	Scene     *Scene
	Canvas    Canvas
	Area      Rect
	Scale     float64
	Selection map[string]bool
	Editing   string
	Stats     Stats
	engine    *Pipeline
}
type resolvedType struct {
	rendererID   ID
	renderer     Renderer
	rules        []Rule
	known        bool
	canSummarize bool
	version      int
}
type cacheEntry struct {
	item  *g.Entry
	level Detail
	shape Shape
	paths [][]Point
}
type Pipeline struct {
	Registry   *Registry
	Config     Config
	types      map[ID]resolvedType
	cached     map[string]cacheEntry
	buckets    map[[2]int]int
	visible    []*g.Entry
	paths      []Point
	version    [4]uint64
	policy     Policy
	router     Router
	Generation uint64
}

func (r *Pipeline) Configure(c Config) { r.Config = c; r.types = nil; r.Generation++ }
func (r *Pipeline) Draw(f *Frame) {
	reg := r.Registry
	s := f.Scene
	s.Sync()
	v := [4]uint64{s.Doc.Types().Version(), reg.Renderers.Version(), reg.Policies.Version(), reg.Routers.Version()}
	if r.types == nil || r.version != v {
		r.version = v
		r.types = map[ID]resolvedType{}
		r.cached = map[string]cacheEntry{}
		r.buckets = map[[2]int]int{}
		r.policy, _ = reg.Policies.Get(r.Config.Policy)
		r.router, _ = reg.Routers.Get(r.Config.Router)
	}
	if len(r.cached) > max(8192, 2*(s.Edges.Len()+s.Nodes.Len())) {
		clear(r.cached)
	}
	f.Stats = Stats{}
	f.engine = r
	for _, pass := range reg.ordered {
		pass.Draw(f)
	}
}
func (r *Pipeline) resolve(s *Scene, kind ID) resolvedType {
	if info, ok := r.types[kind]; ok {
		return info
	}
	var info resolvedType
	info.rendererID = r.Config.Overrides[kind]
	info.renderer, _ = r.Registry.Renderers.Get(info.rendererID)
	for id := kind; id != ""; {
		def, known := s.Doc.Types().Resolve(id)
		if !known {
			break
		}
		if id == kind {
			info.known = true
			info.canSummarize = def.Caps[Summarizable]
			info.version = def.Version
		}
		if info.renderer == nil {
			info.rendererID = def.Renderer
			info.renderer, _ = r.Registry.Renderers.Get(def.Renderer)
		}
		for _, rule := range r.Config.Rules {
			if rule.Type == id {
				info.rules = append(info.rules, rule)
			}
		}
		id = def.Parent
	}
	if info.renderer == nil && info.known {
		info.rendererID = r.Config.Renderer
		info.renderer, _ = r.Registry.Renderers.Get(r.Config.Renderer)
	}
	r.types[kind] = info
	return info
}
func (r *Pipeline) detail(info resolvedType, o Object, m Metrics) Detail {
	if r.Config.Disabled || r.policy.Evaluate == nil {
		return Full
	}
	for _, rule := range info.rules {
		if m.Height < rule.MaxHeight && rule.Level <= Full {
			return rule.Level
		}
	}
	return min(Full, r.policy.Evaluate(o, m))
}
func (f *Frame) Objects(edges bool, filter func(Object) bool) {
	f.objects(edges, filter, "", nil)
}

func (f *Frame) Relations(renderer ID, style func(Shape, Object, Object, Object) Shape) {
	f.objects(true, nil, renderer, style)
}

func (f *Frame) objects(edges bool, filter func(Object) bool, renderer ID, style func(Shape, Object, Object, Object) Shape) {
	r := f.engine
	r.visible = f.Scene.Query(edges, f.Area, r.visible)
	if !edges {
		clear(r.buckets)
	}
	for _, e := range r.visible {
		o := e.Object
		preview, overridden := f.Overrides[o.ID]
		if overridden {
			o = preview
		}
		if filter != nil && !filter(o) {
			continue
		}
		if edges {
			f.Stats.Edges++
			o.Bounds = e.Bounds
		} else {
			f.Stats.Nodes++
			o.Bounds = f.Scene.Bounds(o.ID)
		}
		info := r.resolve(f.Scene, o.Type)
		old, hit := r.cached[o.ID]
		selected := f.Selection[o.ID]
		m := Metrics{Height: o.Bounds[3] * f.Scale, Count: len(r.visible), Previous: old.level, HasPrevious: hit, Hysteresis: r.Config.Hysteresis}
		if edges {
			// A long wire can span the viewport even when both endpoints are tiny.
			m.Height = 0
			for _, end := range o.Ends {
				m.Height = max(m.Height, f.Scene.Bounds(end)[3]*f.Scale)
			}
		}
		level := r.detail(info, o, m)
		summary := info.canSummarize && f.Scene.summarized(o)
		if summary {
			level = max(level, Title)
		}
		preserved := f.Editing == o.ID || selected && r.Config.PreserveSelection
		if preserved {
			level = Full
		}
		f.Stats.Levels[level]++
		if level == Density {
			if !edges {
				center := o.Bounds.Center()
				size := f.Scale / 8
				r.buckets[[2]int{int(math.Floor((center.X - f.Area[0]) * size)), int(math.Floor((center.Y - f.Area[1]) * size))}]++
			}
			continue
		}
		rebuild := overridden || !hit || old.item != e || old.level != level || edges && old.paths == nil && len(f.Scene.Preview) == 0
		if rebuild {
			old = cacheEntry{item: e, level: level}
			if info.renderer != nil && o.Version == info.version {
				data := e.Object
				if overridden {
					data = preview
				}
				old.shape = info.renderer(data, level)
				if style != nil && info.rendererID == renderer && len(o.Ends) == 2 {
					source, target := f.Scene.Nodes.Get(o.Ends[0]), f.Scene.Nodes.Get(o.Ends[1])
					if source != nil && target != nil {
						old.shape = style(old.shape, data, source.Object, target.Object)
					}
				}
			} else {
				old.shape = Shape{Text: string(o.Type), Color: "#fff1cf", Stroke: "#a36724", Width: 2, Radius: 8, FontSize: 16}
			}
			if edges && len(f.Scene.Preview) == 0 {
				old.paths = make([][]Point, len(o.Ends)-1)
				for i := range old.paths {
					old.paths[i] = f.Scene.Route(o, i+1, r.router, level, nil)
				}
			}
			if !overridden {
				r.cached[o.ID] = old
			}
		}
		item := Item{Object: o, Level: level, Shape: old.shape, Selected: selected, Summary: summary}
		if !preserved && !summary && !r.Config.Disabled && r.policy.Evaluate != nil {
			threshold := r.Config.MinText
			if edges {
				threshold = r.Config.MinLabel
			}
			if item.Shape.FontSize*f.Scale < threshold {
				item.Shape.Text = ""
			}
			if m.Height < r.Config.MinImage {
				item.Shape.Image = ""
			}
		}
		if edges {
			for i := 1; i < len(o.Ends); i++ {
				if len(f.Scene.Preview) == 0 && len(old.paths) > 0 {
					item.Path = old.paths[i-1]
				} else {
					r.paths = f.Scene.Route(o, i, r.router, level, r.paths[:0])
					item.Path = r.paths
				}
				if len(item.Path) > 1 {
					f.Canvas.Draw(item)
				}
			}
		} else {
			f.Canvas.Draw(item)
		}
	}
	if !edges {
		for bucket, count := range r.buckets {
			f.Stats.Clusters++
			f.Canvas.Cluster(Point{X: f.Area[0] + float64(bucket[0]*8+4)/f.Scale, Y: f.Area[1] + float64(bucket[1]*8+4)/f.Scale}, count)
		}
	}
}
func (r *Pipeline) Release() {
	r.Generation++
	r.cached = nil
	r.types = nil
	r.buckets = nil
	r.visible = nil
	r.paths = nil
}
