package objects

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

type shortcuts struct {
	catalog  *e.Catalog
	group    *p.Group
	register func(g.ID, string, string, string, bool, handler)
	err      error
}

const (
	canvasFocus   = "prg:editor.focus"
	keyboardFocus = canvasFocus + " && prg:keyboard-only"
	selectedNodes = "prg:selection.connectable > 0"
	selectedText  = "prg:selection.width-mode > 0"
)

func (s *shortcuts) bind(id g.ID, key, when, group string, hold bool) {
	if s.err != nil || key == "" {
		return
	}
	release, err := s.catalog.Bindings.Register("prg", id, p.Binding{Key: key, Condition: when, Group: group, Continuous: hold, Action: p.Action{Command: id}})
	if err != nil {
		s.err = err
		return
	}
	s.group.Add(release)
}

func (s *shortcuts) edit(id g.ID, title, icon, key, when string, run handler) {
	s.register(id, title, icon, when, true, run)
	s.bind(id, key, canvasFocus, "", false)
}

func (s *shortcuts) camera(id g.ID, title, key string, run func(*e.View)) {
	s.register(id, title, "center", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error { run(e.From(in).View); return nil })
	s.bind(id, key, canvasFocus, "", false)
}

func (s *shortcuts) motion(id g.ID, title, key string, delta g.Point, zoom float64) {
	if s.err != nil {
		return
	}
	step := func(v *e.View) {
		if zoom != 0 {
			v.Camera.Wheel(v.Camera.Size.Mul(.5), zoom, time.Now())
		} else {
			v.Camera.Pan(delta.Mul(48))
		}
	}
	release, err := s.catalog.Commands.Register("prg", id, p.Command{Title: title, Icon: "center", Run: func(_ context.Context, in p.Invocation, _ p.Args) error { step(e.From(in).View); return nil }, Hold: func(in p.Invocation, _ p.Args) (p.Release, error) {
		v := e.From(in).View
		if zoom != 0 {
			step(v)
		}
		speed := delta.Mul(720)
		v.PanVelocity = v.PanVelocity.Add(speed)
		v.ZoomVelocity += zoom * 8
		return func() { v.PanVelocity = v.PanVelocity.Sub(speed); v.ZoomVelocity -= zoom * 8 }, nil
	}})
	if err != nil {
		s.err = err
		return
	}
	s.group.Add(release)
	s.bind(id, key, canvasFocus, "", true)
}

func (s *shortcuts) navigation() {
	for _, d := range []struct {
		name, label, key, page, number string
		vector                         g.Point
	}{
		{"up", "上", "w", "pageup", "8", g.Point{Y: -1}}, {"down", "下", "s", "pagedown", "2", g.Point{Y: 1}},
		{"left", "左", "a", "home", "4", g.Point{X: -1}}, {"right", "右", "d", "end", "6", g.Point{X: 1}},
	} {
		// The original W, WW and T22 bindings retain their persistent registry IDs.
		key := d.key
		if key == "w" {
			key = ""
		}
		s.motion(g.ID("prg:camera.move-"+d.name), "向"+d.label+"移动相机", key, d.vector.Mul(-1), 0)
		s.camera(g.ID("prg:camera.page-"+d.name), "向"+d.label+"翻页", d.page, func(v *e.View) {
			v.Camera.Pan(g.Point{X: -d.vector.X * v.Camera.Size.X, Y: -d.vector.Y * v.Camera.Size.Y})
		})
		direction := g.ID("prg:tree.direction-" + d.name)
		s.register(direction, "向"+d.label+"创建分支", d.name, selectedNodes, false, func(_ context.Context, in p.Invocation, _ p.Args) error {
			e.From(in).View.Direction = d.name
			return nil
		})
		if d.name != "up" {
			s.bind(direction, d.key+" "+d.key, keyboardFocus, "", false)
		}
		layout := g.ID("prg:tree.layout-" + d.name)
		s.register(layout, "子树向"+d.label+"排列", "tree", selectedNodes, true, tree(d.name))
		if d.name != "down" {
			s.bind(layout, "t "+d.number+" "+d.number, canvasFocus, "", false)
		}
		for _, op := range []struct {
			name, title, key, when string
			write                  bool
			run                    handler
		}{
			{"select-", "选择", d.name, "", false, selectDirection(d.vector, false)},
			{"extend-", "增选", "shift+" + d.name, "", false, selectDirection(d.vector, true)},
			{"move-", "移动", "mod+" + d.name, "prg:selection.alignable > 0", true, translate(d.vector)},
			{"jump-", "跳移", "mod+alt+" + d.name, "prg:selection.alignable > 0", true, translate(d.vector.Mul(100))},
			{"create-", "创建文本节点并连接", "alt+" + d.name, "prg:selection.connectable == 1", true, branchFromSelection(d.name, false)},
		} {
			id := g.ID("prg:editor." + op.name + d.name)
			s.register(id, "向"+d.label+op.title, d.name, op.when, op.write, op.run)
			s.bind(id, op.key, keyboardFocus, "", false)
		}
	}
	s.motion("prg:camera.zoom-in", "放大视图", "[", g.Point{}, 1)
	s.motion("prg:camera.zoom-out", "缩小视图", "]", g.Point{}, -1)
	s.camera("prg:camera.restore", "还原上次视角", "shift+f", func(v *e.View) {
		if prev := v.PreviousCamera; prev != nil {
			v.Camera.Set(prev.Center, prev.Zoom())
		}
	})
	s.camera("prg:camera.reset-scale", "重置缩放比例", "mod+alt+r", func(v *e.View) { v.Camera.Set(v.Camera.Center, 1) })
	s.camera("prg:camera.origin", "移动到原点", "", func(v *e.View) { v.Camera.Set(g.Point{}, v.Camera.Zoom()) })
	s.camera("prg:camera.stop", "停止相机移动", "", func(v *e.View) { v.Keys.Cancel(); v.Camera.Stop() })
	s.camera("prg:camera.fit-all", "适应全部节点", "", func(v *e.View) { v.Camera.Fit(v.Scene.Nodes.Bounds(), 280*time.Millisecond, time.Now()) })
	s.camera("prg:camera.random", "聚焦随机节点", "", func(v *e.View) {
		nodes := v.Scene.Nodes.Query(v.Scene.Nodes.Bounds(), nil)
		nodes = slices.DeleteFunc(nodes, func(entry *g.Entry) bool { return !v.Scene.IsVisible(entry.Object) })
		if len(nodes) > 0 {
			v.Camera.Fit(nodes[rand.IntN(len(nodes))].Object.Bounds, 280*time.Millisecond, time.Now())
		}
	})
	s.register("prg:camera.center-selection", "居中显示选区", "center", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		if len(in.Selection) == 0 {
			v.Camera.Set(g.Point{}, v.Camera.Zoom())
			return nil
		}
		box := v.Scene.Bounds(in.Selection[0])
		for _, id := range in.Selection[1:] {
			box = box.Union(v.Scene.Bounds(id))
		}
		v.Camera.Set(box.Center(), v.Camera.Zoom())
		return nil
	})
	s.bind("prg:camera.center-selection", "q f", canvasFocus, "", false)
	for _, item := range []struct {
		id         g.ID
		title, key string
		toggle     bool
	}{
		{"prg:editor.crosshair", "选中准星处节点", "q q", false}, {"prg:editor.crosshair-add", "增选或取消准星处节点", "shift+q", true},
	} {
		s.register(item.id, item.title, "select", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
			v := e.From(in).View
			router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
			id, _ := v.Scene.Hit(v.Camera.Center, 5/v.Camera.Zoom(), router)
			if node := v.Scene.Nodes.Get(id); node != nil && !protected(v, node.Object) {
				if !item.toggle {
					v.Select(id)
				} else if v.Selection[id] {
					v.Select(slices.DeleteFunc(in.Selection, func(key string) bool { return key == id })...)
				} else {
					v.Select(append(in.Selection, id)...)
				}
			}
			return nil
		})
		s.bind(item.id, item.key, keyboardFocus, "", false)
	}
	for _, item := range []struct {
		id                 g.ID
		title, key, preset string
	}{
		{"prg:editor.insert-center", "在视图中心创建文本节点", "insert", "prg:create.text"},
		{"prg:editor.insert-text", "在鼠标位置创建文本节点", "shift+insert", "prg:create.text"},
		{"prg:editor.insert-point", "在鼠标位置创建连接点", "shift+.", "prg:create.point"},
	} {
		s.edit(item.id, item.title, "plus", item.key, "", func(ctx context.Context, in p.Invocation, _ p.Args) error {
			t := e.From(in)
			if item.key == "insert" {
				t.Plan = &e.Plan{At: t.View.Camera.Center}
			}
			return create(ctx, in, p.Args{"preset": item.preset})
		})
	}
	for _, item := range []struct {
		id         g.ID
		title, key string
		sibling    bool
	}{
		{"prg:tree.child", "创建并编辑子节点", "tab", false}, {"prg:tree.sibling", "创建并编辑同级节点", "\\", true},
	} {
		s.register(item.id, item.title, "tree", "prg:selection.connectable == 1", true, branchFromSelection("", item.sibling))
		s.bind(item.id, item.key, keyboardFocus, "", false)
	}
	for _, mode := range []struct {
		suffix, title, key string
		reverse, keep      bool
	}{
		{"forward", "顺向扩选", "mod+w", false, false}, {"reverse", "逆向扩选", "mod+shift+w", true, false},
		{"forward-add", "顺向增选", "mod+alt+w", false, true}, {"reverse-add", "逆向增选", "mod+alt+shift+w", true, true},
	} {
		for _, edges := range []bool{false, true} {
			id, title, key := "prg:editor.expand-"+mode.suffix, mode.title, mode.key
			if edges {
				id += "-edges"
				title += "（逐边）"
				key = "e " + key
			}
			s.register(g.ID(id), title, "select", "prg:selection.count > 0", false, expandSelection(mode.reverse, mode.keep, edges))
			s.bind(g.ID(id), key, keyboardFocus, "", false)
		}
	}
	s.register("prg:editor.select-edges", "选择视口内全部连线", "select", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		var ids []string
		for _, entry := range v.Scene.Query(true, v.Camera.Visible(), nil) {
			ids = append(ids, entry.Object.ID)
		}
		v.Select(ids...)
		return nil
	})
	s.bind("prg:editor.select-edges", "shift+= e d g e", canvasFocus, "", false)
}

func branchFromSelection(direction string, sibling bool) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		for _, id := range in.Selection {
			node, ok := t.Tx.Get(id)
			if !ok || !t.View.Catalog.Types.Can(node, e.Connectable) {
				continue
			}
			dir := direction
			if dir == "" {
				dir = t.View.Direction
			}
			if sibling {
				var parent string
				for _, key := range t.Tx.Related(id) {
					edge, _ := t.Tx.Get(key)
					if len(edge.Ends) == 2 && edge.Ends[1] == id && edge.Type != Multiple && edge.Type != "prg:edge.sync" {
						if parent != "" && parent != edge.Ends[0] {
							return nil
						}
						parent = edge.Ends[0]
					}
				}
				if parent == "" {
					return nil
				}
				node, _ = t.Tx.Get(parent)
			}
			if protected(t.View, node) {
				return nil
			}
			return addChild(ctx, in, p.Args{}, node, dir)
		}
		return nil
	}
}

func selectDirection(dir g.Point, keep bool) handler {
	return func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		center := v.Camera.Center
		var parent string
		var chosen string
		best := math.Inf(1)
		if len(in.Selection) > 0 {
			// Use the leading selected node so repeated Shift+Arrow advances the frontier.
			leading := math.Inf(-1)
			for _, id := range in.Selection {
				o := v.Scene.Get(id).Object
				pos := o.Bounds.Center()
				projection := pos.X*dir.X + pos.Y*dir.Y
				if projection > leading {
					center = pos
					leading = projection
					parent = o.Parent
					if dir.Y > 0 && v.Catalog.Types.Can(o, e.Container) && !o.Properties.Flag("collapsed") {
						parent = o.ID
					}
				}
			}
		}
		for _, entry := range v.Scene.Nodes.Query(v.Scene.Nodes.Bounds(), nil) {
			o := entry.Object
			if v.Selection[o.ID] || o.Parent != parent || !v.Scene.IsVisible(o) || !v.Catalog.Types.Can(o, e.Selectable) {
				continue
			}
			delta := o.Bounds.Center().Sub(center)
			forward := delta.X*dir.X + delta.Y*dir.Y
			side := math.Abs(delta.X*dir.Y - delta.Y*dir.X)
			score := math.Hypot(delta.X, delta.Y)
			if len(in.Selection) > 0 && !v.Selection[parent] {
				if forward <= 0 || side > forward {
					continue
				}
				score += side
			}
			if score < best {
				best = score
				chosen = o.ID
			}
		}
		if chosen == "" && dir.Y <= 0 {
			chosen = parent
		}
		if chosen != "" {
			ids := []string{chosen}
			if keep {
				ids = append(ids, in.Selection...)
			}
			v.Select(ids...)
		}
		return nil
	}
}

func expandSelection(reverse, keep, edges bool) handler {
	return func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		var ids []string
		for _, id := range in.Selection {
			o, _ := v.Doc.Get(id)
			related := []string{id}
			if len(o.Ends) == 0 {
				related = v.Doc.Related(id)
			}
			for _, key := range related {
				edge, ok := v.Doc.Get(key)
				if !ok || len(edge.Ends) < 2 || !v.Scene.IsVisible(edge) {
					continue
				}
				from, to := edge.Ends[:1], edge.Ends[1:]
				if reverse {
					from, to = to, from
				}
				if id != key && !slices.Contains(from, id) {
					continue
				}
				if edges && id != key {
					ids = append(ids, key)
					continue
				}
				for _, next := range to {
					if node := v.Scene.Get(next); node != nil && v.Scene.IsVisible(node.Object) {
						ids = append(ids, next)
					}
				}
			}
		}
		if len(ids) > 0 {
			if keep {
				ids = append(ids, in.Selection...)
			}
			v.Select(ids...)
		}
		return nil
	}
}
