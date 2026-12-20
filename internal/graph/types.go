package graph

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"

	"github.com/graphif/project-graph/internal/base"
)

type ID = base.ID

type Point struct{ X, Y float64 }
type Rect [4]float64

func (p Point) Add(q Point) Point       { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) Sub(q Point) Point       { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) Mul(scale float64) Point { return Point{p.X * scale, p.Y * scale} }
func (p Point) Length() float64         { return math.Hypot(p.X, p.Y) }
func (r Rect) Move(delta Point) Rect    { r[0] += delta.X; r[1] += delta.Y; return r }
func (r Rect) Expand(m float64) Rect    { return Rect{r[0] - m, r[1] - m, r[2] + 2*m, r[3] + 2*m} }
func Between(a, b Point) Rect {
	return Rect{min(a.X, b.X), min(a.Y, b.Y), math.Abs(a.X - b.X), math.Abs(a.Y - b.Y)}
}

func (r Rect) Center() Point { return Point{r[0] + r[2]/2, r[1] + r[3]/2} }
func (r Rect) Contains(p Point) bool {
	return p.X >= r[0] && p.Y >= r[1] && p.X <= r[0]+r[2] && p.Y <= r[1]+r[3]
}
func (r Rect) Intersects(q Rect) bool {
	return r[0] <= q[0]+q[2] && r[1] <= q[1]+q[3] && q[0] <= r[0]+r[2] && q[1] <= r[1]+r[3]
}
func (r Rect) Union(q Rect) Rect {
	x, y := min(r[0], q[0]), min(r[1], q[1])
	return Rect{x, y, max(r[0]+r[2], q[0]+q[2]) - x, max(r[1]+r[3], q[1]+q[3]) - y}
}
func (r Rect) Valid() bool {
	for _, v := range r {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return r[2] >= 0 && r[3] >= 0 && !math.IsInf(r[0]+r[2], 0) && !math.IsInf(r[1]+r[3], 0)
}

type Props map[string]json.RawMessage

func (p Props) Clone() Props {
	out := make(Props, len(p))
	for k, v := range p {
		out[k] = slices.Clone(v)
	}
	return out
}
func (p Props) String(key string) string {
	var result string
	if json.Unmarshal(p[key], &result) != nil {
		return ""
	}
	return result
}
func (p Props) Number(key string, fallback float64) float64 {
	var result float64
	if json.Unmarshal(p[key], &result) != nil {
		return fallback
	}
	return result
}
func (p Props) Set(key, value string) { b, _ := json.Marshal(value); p[key] = b }
func (p Props) Flag(key string) bool  { return string(p[key]) == "true" }
func (p Props) Put(key string, value any) error {
	b, err := json.Marshal(value)
	if err == nil {
		p[key] = b
	}
	return err
}

type Object struct {
	ID         string   `json:"id"`
	Type       ID       `json:"type"`
	Version    int      `json:"version"`
	Bounds     Rect     `json:"bounds"`
	Style      string   `json:"style,omitempty"`
	Parent     string   `json:"parent,omitempty"`
	Ends       []string `json:"ends,omitempty"`
	Properties Props    `json:"properties"`
	Extra      Props    `json:"-"`
}

func (o Object) Clone() Object {
	o.Ends = slices.Clone(o.Ends)
	o.Properties = o.Properties.Clone()
	o.Extra = o.Extra.Clone()
	return o
}

type record Object

func (o Object) MarshalJSON() ([]byte, error) {
	main, err := json.Marshal(record(o))
	if err != nil || len(o.Extra) == 0 {
		return main, err
	}
	var fields Props
	if err = json.Unmarshal(main, &fields); err != nil {
		return nil, err
	}
	for k, v := range o.Extra {
		if _, present := fields[k]; !present {
			fields[k] = v
		}
	}
	return json.Marshal(fields)
}
func (o *Object) UnmarshalJSON(data []byte) error {
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	var fields Props
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, key := range []string{"id", "type", "version", "bounds", "style", "parent", "ends", "properties"} {
		delete(fields, key)
	}
	*o = Object(r)
	o.Extra = fields
	if o.Properties == nil {
		o.Properties = Props{}
	}
	return nil
}

type Type struct {
	ID, Parent   ID
	Title        string
	TextKey      string
	Allows       func(Object, ID) bool
	Port         func(Object, Point, bool) (Point, bool)
	Directions   func(Object, Rect, Rect) (Point, Point)
	PrepareRoute func(edge, source, target Object, start, end Point) (Object, Point, Point)
	Envelope     func(Object, Rect) Rect
	Resize       func(Object, Rect) (Rect, error)
	Connect      func([]Object, Object) error
	Interior     func(Object, Point) bool
	Hidden       bool
	Version      int
	Schema       map[string]string
	Defaults     Props
	Caps         map[ID]bool
	Renderer     ID
	Hit          func(Object, Point) bool
	Measure      func(Object) Rect
	Check        func(Object) error
	Migrate      map[int]func(*Object) error
}

func (t Type) clone() Type {
	t.Schema = maps.Clone(t.Schema)
	t.Caps = maps.Clone(t.Caps)
	t.Defaults = t.Defaults.Clone()
	t.Migrate = maps.Clone(t.Migrate)
	return t
}
func (t Type) validate(o Object) error {
	for k, v := range o.Properties {
		if !json.Valid(v) {
			return fmt.Errorf("%s.%s 不是 JSON", o.ID, k)
		}
		if kind := t.Schema[k]; kind != "" {
			var value any
			if err := json.Unmarshal(v, &value); err != nil {
				return err
			}
			actual := "null"
			switch value.(type) {
			case string:
				actual = "string"
			case bool:
				actual = "boolean"
			case float64:
				actual = "number"
			case []any:
				actual = "array"
			case map[string]any:
				actual = "object"
			}
			if actual != kind {
				return fmt.Errorf("%s.%s 需要 %s", o.ID, k, kind)
			}
		}
	}
	if t.Check != nil {
		return t.Check(o.Clone())
	}
	return nil
}

type Types struct {
	mu          sync.RWMutex
	definitions map[ID]*Type
	resolved    map[ID]Type
	version     uint64
}

func (t *Types) Version() uint64 { t.mu.RLock(); defer t.mu.RUnlock(); return t.version }
func (t *Types) Resolve(id ID) (Type, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	v, ok := t.resolved[id]
	if !ok {
		return Type{}, false
	}
	return v.clone(), true
}
func (t *Types) Can(o Object, cap ID) bool {
	t.mu.RLock()
	v, ok := t.resolved[o.Type]
	t.mu.RUnlock()
	return ok && o.Version == v.Version && v.Caps[cap] && (v.Allows == nil || v.Allows(o, cap))
}
func (t *Types) Port(o Object) func(Object, Point, bool) (Point, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	def, ok := t.resolved[o.Type]
	if !ok || o.Version != def.Version {
		return nil
	}
	return def.Port
}
func (t *Types) Directions(o Object, a, b Rect) (Point, Point) {
	t.mu.RLock()
	def := t.resolved[o.Type]
	t.mu.RUnlock()
	if def.Version == o.Version && def.Directions != nil {
		return def.Directions(o, a, b)
	}
	return b.Center(), a.Center()
}

// Route inputs are view-local. A relation can refine its anchors and supply
// geometry-dependent router hints without changing the document.
func (t *Types) PrepareRoute(edge, source, target Object, start, end Point) (Object, Point, Point) {
	t.mu.RLock()
	def := t.resolved[edge.Type]
	t.mu.RUnlock()
	if def.Version == edge.Version && def.PrepareRoute != nil {
		return def.PrepareRoute(edge, source, target, start, end)
	}
	return edge, start, end
}
func (t *Types) Envelope(o Object, bounds Rect) Rect {
	t.mu.RLock()
	def := t.resolved[o.Type]
	t.mu.RUnlock()
	if def.Version == o.Version && def.Envelope != nil {
		return def.Envelope(o, bounds)
	}
	return bounds
}
func (t *Types) IDs() []ID {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return slices.Sorted(maps.Keys(t.resolved))
}
func (t *Types) IsA(id, parent ID) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for id != "" {
		d, ok := t.resolved[id]
		if !ok {
			return false
		}
		if id == parent {
			return true
		}
		id = d.Parent
	}
	return false
}
func (t *Types) Create(id ID, at Point) (Object, error) {
	def, ok := t.Resolve(id)
	if !ok {
		return Object{}, fmt.Errorf("类型 %s 未注册", id)
	}
	o := Object{ID: NewID(), Type: id, Version: def.Version, Bounds: Rect{at.X, at.Y, 1, 1}, Properties: def.Defaults}
	if def.Measure != nil {
		o.Bounds = def.Measure(o)
	}
	return o, nil
}

// Resolve a whole contribution before publishing any of its types.
func (t *Types) Register(owner string, defs ...Type) (func(), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.definitions == nil {
		t.definitions = map[ID]*Type{}
	}
	next := maps.Clone(t.definitions)
	owned := map[ID]*Type{}
	for _, d := range defs {
		if err := d.ID.Validate(); err != nil {
			return nil, err
		}
		if d.ID.Owner() != owner || next[d.ID] != nil || d.Version < 1 {
			return nil, fmt.Errorf("类型 %s 所有者、版本或唯一性无效", d.ID)
		}
		for cap := range d.Caps {
			if err := cap.Validate(); err != nil {
				return nil, err
			}
		}
		for key, kind := range d.Schema {
			if key == "" || !slices.Contains([]string{"number", "string", "boolean", "array", "object", "null"}, kind) {
				return nil, fmt.Errorf("属性 %s 定义无效", key)
			}
		}
		if d.Renderer != "" && d.Renderer.Validate() != nil {
			return nil, fmt.Errorf("渲染器 %s 名称无效", d.Renderer)
		}
		def := d.clone()
		next[d.ID] = &def
		owned[d.ID] = &def
	}
	resolved, err := flatten(next)
	if err != nil {
		return nil, err
	}
	for id := range owned {
		if _, ok := resolved[id]; !ok {
			return nil, fmt.Errorf("类型 %s 缺少父类型", id)
		}
	}
	t.definitions, t.resolved = next, resolved
	t.version++
	return sync.OnceFunc(func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		for id, d := range owned {
			if t.definitions[id] == d {
				delete(t.definitions, id)
			}
		}
		t.resolved, _ = flatten(t.definitions)
		t.version++
	}), nil
}
func flatten(defs map[ID]*Type) (map[ID]Type, error) {
	resolved := map[ID]Type{}
	visiting := map[ID]bool{}
	var visit func(ID) error
	visit = func(id ID) error {
		if visiting[id] {
			return fmt.Errorf("类型继承循环 %s", id)
		}
		if _, ok := resolved[id]; ok || defs[id] == nil {
			return nil
		}
		visiting[id] = true
		defer delete(visiting, id)
		d := defs[id].clone()
		if d.Parent != "" {
			if err := visit(d.Parent); err != nil {
				return err
			}
			parent, ok := resolved[d.Parent]
			if !ok {
				return nil
			}
			for key, kind := range d.Schema {
				if old := parent.Schema[key]; old != "" && old != kind {
					return fmt.Errorf("属性 %s 的类型冲突", key)
				}
			}
			schema := map[string]string{}
			maps.Copy(schema, parent.Schema)
			maps.Copy(schema, d.Schema)
			d.Schema = schema
			caps := map[ID]bool{}
			maps.Copy(caps, parent.Caps)
			maps.Copy(caps, d.Caps)
			d.Caps = caps
			defaults := parent.Defaults.Clone()
			maps.Copy(defaults, d.Defaults)
			d.Defaults = defaults
			if d.Hit == nil {
				d.Hit = parent.Hit
			}
			if d.TextKey == "" {
				d.TextKey = parent.TextKey
			}
			if d.Port == nil {
				d.Port = parent.Port
			}
			if d.Directions == nil {
				d.Directions = parent.Directions
			}
			if d.PrepareRoute == nil {
				d.PrepareRoute = parent.PrepareRoute
			}
			if d.Envelope == nil {
				d.Envelope = parent.Envelope
			}
			if d.Resize == nil {
				d.Resize = parent.Resize
			}
			if d.Connect == nil {
				d.Connect = parent.Connect
			}
			if d.Interior == nil {
				d.Interior = parent.Interior
			}
			if d.Allows == nil {
				d.Allows = parent.Allows
			}
			if d.Measure == nil {
				d.Measure = parent.Measure
			}
			if d.Check == nil {
				d.Check = parent.Check
			}
			if d.Renderer == "" {
				d.Renderer = parent.Renderer
			}
		}
		schemaCheck := Type{Schema: d.Schema}
		if err := schemaCheck.validate(Object{ID: string(d.ID), Properties: d.Defaults}); err != nil {
			return fmt.Errorf("默认值无效: %w", err)
		}
		resolved[id] = d
		return nil
	}
	for id := range defs {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return resolved, nil
}
