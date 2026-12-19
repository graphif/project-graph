package objects

import (
	"fmt"
	"math"
	"slices"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

func validateConnection(types *g.Types, tx *g.Tx, source, target, edge g.Object) error {
	if source.ID == target.ID || !types.Can(source, e.Connectable) || !types.Can(target, e.Connectable) {
		return fmt.Errorf("连接端点不可用")
	}
	from, to := target.Bounds.Center(), source.Bounds.Center()
	if edge.Type != "" {
		from, to = types.Directions(edge, source.Bounds, target.Bounds)
	}
	if port := types.Port(source); port != nil {
		if _, ok := port(source, from, true); !ok {
			return fmt.Errorf("无效输出端口")
		}
	}
	if port := types.Port(target); port != nil {
		if _, ok := port(target, to, false); !ok {
			return fmt.Errorf("无效输入端口")
		}
	}
	for _, id := range tx.Related(source.ID) {
		if id == edge.ID {
			continue
		}
		existing, ok := tx.Get(id)
		if ok && len(existing.Ends) > 1 && existing.Ends[0] == source.ID && slices.Contains(existing.Ends[1:], target.ID) {
			return fmt.Errorf("目标已连接")
		}
	}
	return nil
}

func reshapeStarts(v *e.View, gesture *e.Gesture) bool {
	if gesture.Button != 0 {
		return false
	}
	if len(gesture.Selection) == 1 {
		id := gesture.Selection[0]
		if ends, ok := v.EndHandles(id); ok {
			for i, pt := range ends {
				if v.Camera.Screen(pt).Sub(gesture.Start).Length() <= 8 {
					gesture.Hit = id
					gesture.Handle = i + 1
					break
				}
			}
		}
	}
	item := v.Scene.Edges.Get(gesture.Hit)
	return item != nil && len(item.Object.Ends) == 2 && v.Catalog.Types.Can(item.Object, e.Reconnectable) && !protected(v, item.Object)
}

type reshape struct {
	view     *e.View
	original g.Object
	start    g.Point
	guide    e.Guide
	branch   map[string]g.Rect
	invalid  error
}

func beginReshape(v *e.View, start g.Point) (e.Interaction, error) {
	if v.Gesture == nil {
		return nil, fmt.Errorf("请从连线开始拖动")
	}
	item := v.Scene.Edges.Get(v.Gesture.Hit)
	if item == nil || len(item.Object.Ends) != 2 || !v.Catalog.Types.Can(item.Object, e.Reconnectable) || protected(v, item.Object) {
		return nil, fmt.Errorf("连线已不可编辑")
	}
	drag := &reshape{view: v, original: item.Object, start: start, guide: e.Guide{Highlight: map[string]bool{}, Objects: map[string]g.Object{}}}
	v.Guide = &drag.guide
	return drag, nil
}
func (d *reshape) Cancel() { d.view.Guide = nil; d.view.Scene.Preview = nil }
func (d *reshape) Move(at g.Point) {
	v := d.view
	gest := v.Gesture
	v.Scene.Preview = nil
	clear(d.guide.Objects)
	clear(d.guide.Highlight)
	d.guide.Points = nil
	d.guide.Danger = false
	d.invalid = nil
	if gest == nil || gest.Revision != v.Scene.Revision() {
		return
	}
	edge := d.original.Clone()
	a, b := v.Scene.Bounds(edge.Ends[0]).Center(), v.Scene.Bounds(edge.Ends[1]).Center()
	chord := b.Sub(a)
	delta := at.Sub(d.start)
	arc := edge.Properties.String("route") == "arc"
	if gest.Handle != 0 || gest.Mod {
		index := 1
		if gest.Handle == 1 || gest.Handle == 0 && gest.Shift {
			index = 0
		}
		router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
		id, _ := v.Scene.Hit(at, 5/v.Camera.Zoom(), router)
		node := v.Scene.Nodes.Get(id)
		if node != nil {
			d.guide.Highlight[id] = true
			if id == edge.Ends[1-index] || !v.Catalog.Types.Can(node.Object, e.Connectable) || protected(v, node.Object) {
				d.guide.Danger = true
				d.invalid = fmt.Errorf("此节点不能用作连接端点")
				return
			}
			if id == edge.Ends[index] && gest.Handle != 0 {
				setAnchor(&edge, index, node.Bounds, at)
			}
			edge.Ends[index] = id
			edge.Bounds = v.Scene.Bounds(edge.Ends[0]).Union(v.Scene.Bounds(edge.Ends[1]))
			if len(v.Scene.Route(edge, 1, router, r.Full, nil)) < 2 {
				d.guide.Danger = true
				d.invalid = fmt.Errorf("连接端口无效")
				return
			}
		} else if arc && gest.Handle == 0 && !gest.Shift && chord.Length() > 0 {
			change := (chord.X*delta.X + chord.Y*delta.Y) / (chord.X*chord.X + chord.Y*chord.Y)
			d.invalid = edge.Properties.Put("textPosition", min(1, max(0, edge.Properties.Number("textPosition", .5)+change)))
		} else {
			ends, ok := v.EndHandles(edge.ID)
			if ok {
				d.guide.Points = []g.Point{ends[1-index], at}
			}
			return
		}
	} else if arc && chord.Length() > 0 {
		ends, ok := v.EndHandles(edge.ID)
		if !ok {
			return
		}
		base := edge.Properties.Number("offset", .18*ends[1].Sub(ends[0]).Length())
		d.invalid = edge.Properties.Put("offset", base+(chord.X*delta.Y-chord.Y*delta.X)/chord.Length())
	} else {
		d.rotate(a, at)
		return
	}
	d.guide.Objects[edge.ID] = edge
}
func setAnchor(edge *g.Object, index int, box g.Rect, at g.Point) {
	key := []string{"sourcePort", "targetPort"}[index]
	delta := at.Sub(box.Center())
	x, y := delta.X/max(1, box[2]), delta.Y/max(1, box[3])
	side := "auto"
	if math.Max(math.Abs(x), math.Abs(y)) > .15 {
		if math.Abs(x) > math.Abs(y) {
			side = "right"
			if x < 0 {
				side = "left"
			}
		} else {
			side = "down"
			if y < 0 {
				side = "up"
			}
		}
	}
	if edge.Properties.String("endpoint") == "down" {
		edge.Properties.Set("sourcePort", "down")
		edge.Properties.Set("targetPort", "down")
	}
	delete(edge.Properties, "endpoint")
	edge.Properties.Set(key, side)
}
func (d *reshape) rotate(origin, at g.Point) {
	v := d.view
	if d.branch == nil {
		d.branch = map[string]g.Rect{}
		pending := []string{d.original.Ends[1]}
		for len(pending) > 0 {
			id := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if _, seen := d.branch[id]; seen || id == d.original.Ends[0] {
				continue
			}
			node := v.Scene.Nodes.Get(id)
			if node == nil || !v.Catalog.Types.Can(node.Object, e.Movable) || protected(v, node.Object) {
				continue
			}
			d.branch[id] = node.Bounds
			for _, rel := range v.Doc.Related(id) {
				item := v.Scene.Get(rel)
				if item == nil {
					continue
				}
				if item.Object.Parent == id {
					pending = append(pending, rel)
				} else if len(item.Object.Ends) > 1 && item.Object.Ends[0] == id {
					pending = append(pending, item.Object.Ends[1:]...)
				}
			}
		}
	}
	start, end := d.start.Sub(origin), at.Sub(origin)
	if start.Length() < 1e-6 || end.Length() < 1e-6 {
		return
	}
	sin, cos := math.Sincos(math.Atan2(end.Y, end.X) - math.Atan2(start.Y, start.X))
	preview := make(map[string]g.Rect, len(d.branch))
	for id, box := range d.branch {
		rel := box.Center().Sub(origin)
		next := g.Point{X: cos*rel.X - sin*rel.Y, Y: sin*rel.X + cos*rel.Y}
		preview[id] = box.Move(next.Sub(rel))
	}
	v.Scene.Preview = preview
}
func (d *reshape) Commit(at g.Point) error {
	defer d.Cancel()
	d.Move(at)
	if d.invalid != nil {
		return d.invalid
	}
	v := d.view
	return v.Doc.Apply(v.Gesture.Revision, true, func(tx *g.Tx) error {
		if edge, ok := d.guide.Objects[d.original.ID]; ok {
			if !v.Catalog.Types.Can(edge, e.Reconnectable) || protected(v, edge) {
				return fmt.Errorf("连线已锁定")
			}
			source, _ := tx.Get(edge.Ends[0])
			target, _ := tx.Get(edge.Ends[1])
			if err := validateConnection(v.Catalog.Types, tx, source, target, edge); err != nil {
				return err
			}
			def, _ := v.Catalog.Types.Resolve(edge.Type)
			if def.Connect != nil {
				if err := def.Connect([]g.Object{source}, target); err != nil {
					return err
				}
			}
			tx.Put(edge)
		}
		for id, box := range v.Scene.Preview {
			node, ok := tx.Get(id)
			if !ok || !v.Catalog.Types.Can(node, e.Movable) {
				return fmt.Errorf("节点无法移动")
			}
			node.Bounds = box
			tx.Put(node)
		}
		return nil
	})
}
