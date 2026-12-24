package editor

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

type Gesture struct {
	Button                             int
	Start, At, World, Origin           Point
	Hit, Parent                        string
	Sources, Selection                 []string
	Track                              []Point
	Dragging, Pan, Resize, Extend      bool
	Mod, Shift                         bool
	DragTool                           ID
	Handle                             int
	Failure                            error
	Original                           map[string]Rect
	Revision, Types, Presets, Bindings uint64
}
type Plan struct {
	Name       string
	Action     p.Action
	From       []string
	To, Parent string
	At         Point
	Ask        bool
	Attachment *Attachment
	Anchors    g.Props
	Track      []Point
}
type Attachment struct {
	Name string
	Data []byte
	Size Point
}

func (v *View) Resolve(name string) (Binding, bool) {
	var winner Binding
	var matched bool
	scope := v.Invocation("gesture").Scope
	consider := func(b Binding) {
		if b.Gesture != name || !b.When.Allows(scope) {
			return
		}
		for _, key := range b.Held {
			if !v.Keys.Down(key) {
				return
			}
		}
		if matched && (len(b.Held) < len(winner.Held) || len(b.Held) == len(winner.Held) && b.Priority < winner.Priority) {
			return
		}
		winner = b
		matched = true
	}
	for _, id := range v.Catalog.Gestures.IDs() {
		if b, ok := v.Catalog.Gestures.Get(id); ok {
			consider(b)
		}
	}
	for _, b := range v.Rules {
		if b.Gesture == name {
			if b.Base != "" {
				base, ok := v.Catalog.Gestures.Get(b.Base)
				if !ok {
					continue
				}
				b.When = base.When
			}
			b.Priority += 10000
			consider(b)
		}
	}
	return winner, matched && !winner.Disabled
}
func (v *View) hit(screen Point) (string, string) {
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	return v.Scene.Hit(v.Camera.World(screen), 5/v.Camera.Zoom(), router)
}
func (v *View) EndHandles(id string) ([2]Point, bool) {
	item := v.Scene.Edges.Get(id)
	if item == nil || len(item.Object.Ends) != 2 || !v.Catalog.Types.Can(item.Object, Reconnectable) {
		return [2]Point{}, false
	}
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	path := v.Scene.Route(item.Object, 1, router, r.Full, nil)
	if len(path) < 2 {
		return [2]Point{}, false
	}
	return [2]Point{path[0], path[len(path)-1]}, true
}
func (v *View) sources(ids []string) []string {
	var out []string
	for _, id := range ids {
		if e := v.Scene.Get(id); e != nil && v.Catalog.Types.Can(e.Object, Connectable) {
			out = append(out, id)
		}
	}
	return out
}
func (v *View) Press(ctx context.Context, at Point, button, clicks int, extend bool) error {
	return v.PressModified(ctx, at, button, clicks, false, extend)
}
func (v *View) PressModified(ctx context.Context, at Point, button, clicks int, mod, shift bool) error {
	extend := mod || shift
	v.Update()
	v.Cursor = at
	v.Camera.Stop()
	v.Animation = nil
	v.Scene.Preview = nil
	id, parent := v.hit(at)
	world := v.Camera.World(at)
	if v.Editing != "" {
		return nil
	}
	pan := button == 2 || !v.Behavior.NoSpacePan && v.Keys.Down("space")
	if button == 0 && !pan && v.Tool != "" {
		tool, ok := v.Catalog.Tools.Get(v.Tool)
		if !ok {
			return fmt.Errorf("工具已卸载")
		}
		if v.ReadOnly {
			return nil
		}
		active, err := tool.Begin(v, world)
		if err == nil {
			v.Active = active
			v.toolVersion = v.Catalog.Tools.Version()
		}
		return err
	}
	if button == 0 && clicks == 2 && !pan {
		v.Gesture = nil
		if id != "" {
			v.Select(id)
			name := "primary.double.object"
			if mod {
				name = "primary.double.modified"
			}
			if binding, ok := v.Resolve(name); ok {
				return v.Execute(ctx, "gesture", binding.Action)
			}
			if !v.ReadOnly && v.Catalog.Types.Can(v.Scene.Get(id).Object, Editable) {
				return v.BeginEdit(id)
			}
			return nil
		}
		if v.ReadOnly {
			return nil
		}
		name := "primary.double.empty"
		b, ok := v.Resolve(name)
		if !ok {
			return nil
		}
		return v.Create(ctx, &Plan{Name: name, At: world, Parent: parent, Action: b.Action, Ask: b.Ask})
	}
	gest := &Gesture{Button: button, Start: at, At: at, World: world, Origin: v.Camera.Center, Hit: id, Parent: parent, Pan: pan, Extend: extend, Selection: v.Selected(), Revision: v.Scene.Revision(), Types: v.Catalog.Types.Version(), Presets: v.Catalog.Presets.Version(), Bindings: v.Catalog.Gestures.Version()}
	v.Gesture = gest
	gest.Mod, gest.Shift = mod, shift
	if pan {
		return nil
	}
	if !v.ReadOnly {
		for _, key := range v.Catalog.Tools.IDs() {
			tool, ok := v.Catalog.Tools.Get(key)
			if ok && tool.MatchDrag != nil && tool.MatchDrag(v, gest) {
				gest.DragTool = key
				v.toolVersion = v.Catalog.Tools.Version()
				break
			}
		}
	}
	if button == 1 {
		if v.Selection[id] {
			gest.Sources = v.sources(gest.Selection)
		} else {
			gest.Sources = v.sources([]string{id})
		}
		if len(gest.Sources) > 0 {
			gest.Track = []Point{world}
		}
		return nil
	}
	if gest.DragTool != "" {
		gest.Track = []Point{world}
	}
	if len(v.Selection) == 1 && !v.ReadOnly && gest.DragTool == "" {
		e := v.Scene.Get(gest.Selection[0])
		r := e.Bounds
		resize := v.Camera.Screen(Point{X: r[0] + r[2], Y: r[1] + r[3]}).Sub(at).Length() < 9
		if v.Catalog.Types.Can(e.Object, WidthMode) {
			resize = e.Object.Properties.Number("width", 0) > 0 && (Rect{r[0] + r[2], r[1], 25, r[3]}).Contains(world)
		}
		if resize && v.Catalog.Types.Can(e.Object, Resizable) {
			gest.Resize = true
			gest.Hit = e.Object.ID
			gest.Original = map[string]Rect{e.Object.ID: r}
			return nil
		}
	}
	id = gest.Hit
	if id == "" {
		if !extend {
			v.Select()
		}
		return nil
	}
	if gest.DragTool != "" && (mod || gest.Handle != 0) {
		if !v.Selection[id] {
			v.Select(id)
		}
	} else if extend {
		if v.Selection[id] {
			delete(v.Selection, id)
		} else if v.Catalog.Types.Can(v.Scene.Get(id).Object, Selectable) {
			v.Selection[id] = true
		}
		v.Keys.Clear()
	} else if !v.Selection[id] {
		v.Select(id)
	}
	gest.Original = map[string]Rect{}
	var capture func(string)
	capture = func(id string) {
		if _, ok := gest.Original[id]; ok {
			return
		}
		e := v.Scene.Get(id)
		if e == nil || !v.Catalog.Types.Can(e.Object, Movable) {
			return
		}
		gest.Original[id] = e.Bounds
		if v.Catalog.Types.Can(e.Object, Container) {
			for _, child := range v.Doc.Related(id) {
				if member := v.Scene.Get(child); member != nil && member.Object.Parent == id {
					capture(child)
				}
			}
		}
	}
	for id := range v.Selection {
		capture(id)
	}
	return nil
}

// Keep the current tip even between samples so release and preview use the same path.
func (gest *Gesture) sample(world Point) {
	n := len(gest.Track)
	if n == 0 || gest.Track[n-1] == world {
		return
	}
	if n > 1 && gest.Track[n-1].Sub(gest.Track[n-2]).Length() <= 5 {
		gest.Track[n-1] = world
		return
	}
	gest.Track = append(gest.Track, world)
}

func (v *View) Move(at Point) {
	v.Cursor = at
	if v.Gesture != nil {
		v.Gesture.At = at
		v.Gesture.sample(v.Camera.World(at))
	}
	if v.Active != nil {
		if v.toolVersion != v.Catalog.Tools.Version() {
			v.Cancel()
			return
		}
		v.Active.Move(v.Camera.World(at))
		return
	}
	gest := v.Gesture
	if gest == nil {
		return
	}
	delta := at.Sub(gest.Start)
	if !gest.Dragging && delta.Length() < 4 {
		return
	}
	gest.Dragging = true
	if gest.Button == 1 && gest.Hit == "" && v.Behavior.DisableCut {
		gest.Pan = true
	}
	if gest.DragTool != "" {
		tool, ok := v.Catalog.Tools.Get(gest.DragTool)
		if !ok || v.ReadOnly || v.toolVersion != v.Catalog.Tools.Version() {
			v.Cancel()
			return
		}
		active, err := tool.Begin(v, gest.World)
		if err != nil {
			gest.Failure = err
			return
		}
		v.Active = active
		active.Move(v.Camera.World(at))
		return
	}
	delta = delta.Mul(1 / v.Camera.Zoom())
	if gest.Pan {
		v.Camera.Center = gest.Origin.Sub(delta)
		return
	}
	if gest.Button != 0 || gest.Hit == "" || v.ReadOnly {
		return
	}
	if v.Scene.Preview == nil {
		v.Scene.Preview = map[string]Rect{}
	}
	if snap := float64(v.Behavior.SnapSpacing); snap > 0 && !gest.Resize {
		r := gest.Original[gest.Hit]
		delta.X = math.Round((r[0]+delta.X)/snap)*snap - r[0]
		delta.Y = math.Round((r[1]+delta.Y)/snap)*snap - r[1]
	}
	for id, r := range gest.Original {
		if gest.Resize {
			r[2] = max(8, r[2]+delta.X)
			r[3] = max(8, r[3]+delta.Y)
			if entry := v.Scene.Nodes.Get(id); entry != nil && v.Catalog.Types.Can(entry.Object, WidthMode) {
				if def, _ := v.Catalog.Types.Resolve(entry.Object.Type); def.Resize != nil {
					if box, err := def.Resize(entry.Object.Clone(), r); err == nil {
						r = box
					}
				}
			}
		} else {
			r = r.Move(delta)
		}
		v.Scene.Preview[id] = r
	}
}
func (v *View) Preview() (*Plan, error) {
	gest := v.Gesture
	if gest == nil || gest.Pan || gest.Button != 1 || v.ReadOnly {
		return nil, nil
	}
	if gest.Types != v.Catalog.Types.Version() || gest.Presets != v.Catalog.Presets.Version() || gest.Bindings != v.Catalog.Gestures.Version() || gest.Revision != v.Doc.Revision() {
		return nil, fmt.Errorf("手势期间创建条件已改变")
	}
	id, parent := v.hit(gest.At)
	from := gest.Sources
	name := "secondary.drag.target"
	if !gest.Dragging {
		if gest.Hit == "" || v.Selection[gest.Hit] || len(gest.Selection) == 0 {
			return nil, nil
		}
		id = gest.Hit
		from = v.sources(gest.Selection)
		name = "secondary.click.target"
	} else if id == "" {
		name = "secondary.drag.empty"
	}
	if len(from) == 0 {
		return nil, nil
	}
	if id != "" && (slices.Contains(from, id) || len(v.sources([]string{id})) == 0) {
		if gest.Dragging {
			return nil, fmt.Errorf("无法连接到该目标")
		}
		return nil, nil
	}
	b, ok := v.Resolve(name)
	if !ok {
		return nil, nil
	}
	plan := &Plan{Name: name, From: from, To: id, Parent: parent, At: v.Camera.World(gest.At), Action: b.Action, Ask: b.Ask}
	preset, ok := v.Catalog.Presets.Get(ID(b.Action.Args["preset"]))
	if !ok && !plan.Ask {
		return nil, fmt.Errorf("请重新选择创建预设")
	}
	if gest.Dragging {
		if plan.Ask {
			plan.Track = slices.Clone(gest.Track)
		}
		if preset.Trace != nil {
			plan.Anchors = preset.Trace(v, plan, gest.Track)
		}
	}
	return plan, nil
}

func (v *View) Relation(preset ID, plan *Plan, source, target g.Object) (g.Object, error) {
	link, _, err := v.Instantiate(preset, Point{}, "")
	if err != nil {
		return g.Object{}, err
	}
	link.Ends = []string{source.ID, target.ID}
	link.Bounds = source.Bounds.Union(target.Bounds)
	if len(plan.Anchors) > 0 {
		maps.Copy(link.Properties, plan.Anchors.Clone())
	}
	return link, nil
}
func (v *View) Create(ctx context.Context, plan *Plan) error {
	preset, _ := v.Catalog.Presets.Get(ID(plan.Action.Args["preset"]))
	if plan.Ask || preset.AssetKey != "" && plan.Attachment == nil {
		if v.Ask == nil {
			return fmt.Errorf("需要选择预设或附件")
		}
		v.Ask(plan)
		return nil
	}
	if len(plan.Track) > 0 {
		plan.Anchors = nil
		if preset.Trace != nil {
			plan.Anchors = preset.Trace(v, plan, plan.Track)
		}
	}
	in := v.Invocation("gesture")
	From(in).Plan = plan
	return v.Run(ctx, in, plan.Action)
}
func (v *View) Release(ctx context.Context, at Point) (bool, error) {
	if v.Active == nil && v.Gesture != nil {
		v.Move(at)
	}
	if v.Active != nil {
		active := v.Active
		if v.Gesture != nil {
			v.Gesture.sample(v.Camera.World(at))
		}
		v.Active = nil
		defer func() { v.Gesture = nil; v.Guide = nil; v.Scene.Preview = nil }()
		if v.toolVersion != v.Catalog.Tools.Version() {
			active.Cancel()
			return false, fmt.Errorf("工具已改变")
		}
		if ctx.Err() != nil {
			active.Cancel()
			return false, ctx.Err()
		}
		if v.Gesture != nil && (v.Gesture.Types != v.Catalog.Types.Version() || v.Gesture.Revision != v.Doc.Revision()) {
			active.Cancel()
			return false, fmt.Errorf("拖动期间对象已改变")
		}
		if v.ReadOnly {
			active.Cancel()
			return false, fmt.Errorf("文档已变为只读")
		}
		err := active.Commit(v.Camera.World(at))
		v.Update()
		return false, err
	}
	gest := v.Gesture
	if gest == nil {
		return false, nil
	}
	defer func() { v.Gesture = nil; v.Scene.Preview = nil; v.Update() }()
	if gest.Failure != nil {
		return false, gest.Failure
	}
	if gest.Pan {
		return false, nil
	}
	if gest.Button == 1 {
		plan, err := v.Preview()
		if err != nil {
			return false, err
		}
		if plan == nil {
			return !gest.Dragging, nil
		}
		return false, v.Create(ctx, plan)
	}
	if !gest.Dragging {
		return false, nil
	}
	if gest.Hit == "" {
		area := g.Between(gest.World, v.Camera.World(at))
		contain := v.Behavior.ContainRight
		if at.X < gest.Start.X {
			contain = !v.Behavior.IntersectLeft
		}
		var ids []string
		if gest.Extend {
			ids = gest.Selection
		}
		for _, edge := range []bool{false, true} {
			for _, e := range v.Scene.Query(edge, area, nil) {
				if v.Scene.Covered(e.Object) {
					continue
				}
				if contain && (!area.Contains(Point{X: e.Bounds[0], Y: e.Bounds[1]}) || !area.Contains(Point{X: e.Bounds[0] + e.Bounds[2], Y: e.Bounds[1] + e.Bounds[3]})) {
					continue
				}
				if edge && (!area.Contains(e.Bounds.Center()) || e.Bounds[2] > area[2] || e.Bounds[3] > area[3]) {
					continue
				}
				ids = append(ids, e.Object.ID)
			}
		}
		v.Select(ids...)
		return false, nil
	}
	if v.ReadOnly || len(v.Scene.Preview) == 0 {
		return false, nil
	}
	return false, v.Doc.Apply(gest.Revision, true, func(tx *g.Tx) error {
		for id, r := range v.Scene.Preview {
			o, ok := tx.Get(id)
			cap := Movable
			if gest.Resize {
				cap = Resizable
			}
			if !ok || !v.Catalog.Types.Can(o, cap) {
				return fmt.Errorf("对象已不可修改")
			}
			if gest.Resize {
				if def, _ := v.Catalog.Types.Resolve(o.Type); def.Resize != nil {
					next, err := def.Resize(o, r)
					if err != nil {
						return err
					}
					r = next
				}
			}
			o.Bounds = r
			tx.Put(o)
		}
		return nil
	})
}
func (v *View) Instantiate(preset ID, at Point, parent string) (g.Object, bool, error) {
	def, ok := v.Catalog.Presets.Get(preset)
	if !ok {
		return g.Object{}, false, fmt.Errorf("预设 %s 不可用", preset)
	}
	o, err := v.Catalog.Types.Create(def.Type, at)
	if err != nil {
		return o, false, err
	}
	maps.Copy(o.Properties, def.Properties.Clone())
	if overrides := v.PresetDefaults[preset]; len(overrides) > 0 {
		maps.Copy(o.Properties, overrides.Clone())
	}
	if parent != "" && v.Catalog.Types.Can(o, Containable) {
		e := v.Scene.Get(parent)
		if e == nil || !v.Catalog.Types.Can(e.Object, Container) {
			return o, false, fmt.Errorf("容器已失效")
		}
		o.Parent = parent
	}
	if t, _ := v.Catalog.Types.Resolve(o.Type); t.Measure != nil {
		o.Bounds = t.Measure(o)
	}
	o.Bounds = o.Bounds.Move(at.Sub(o.Bounds.Center()))
	return o, def.Edit, nil
}

type Transition struct {
	From, To map[string]Rect
	Start    time.Time
	Duration time.Duration
	Revision uint64
}

func (v *View) Advance(now time.Time) bool {
	active := v.Camera.Advance(now, v.ReduceMotion)
	if v.ZoomVelocity != 0 {
		if !v.Last.IsZero() {
			v.Camera.Wheel(v.Camera.Size.Mul(.5), v.ZoomVelocity*min(.05, max(0, now.Sub(v.Last).Seconds())), now)
		}
		active = true
	}
	if v.PanVelocity != (Point{}) {
		if !v.Last.IsZero() {
			v.Camera.Pan(v.PanVelocity.Mul(min(.05, max(0, now.Sub(v.Last).Seconds()))))
		}
		active = true
	}
	v.Last = now
	if a := v.Animation; a != nil {
		if a.Revision != v.Doc.Revision() || v.ReduceMotion || now.Sub(a.Start) >= a.Duration {
			v.Animation = nil
			v.Scene.Preview = nil
			return active
		}
		t := max(0, float64(now.Sub(a.Start))/float64(a.Duration))
		if ease, ok := v.Catalog.Motions.Get(v.Motion); ok {
			t = ease(t)
		}
		if v.Scene.Preview == nil {
			v.Scene.Preview = map[string]Rect{}
		}
		for id, r := range a.From {
			for i := range r {
				r[i] += (a.To[id][i] - r[i]) * t
			}
			v.Scene.Preview[id] = r
		}
		return true
	}
	return active
}
