package objects

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

// Only an empty press can turn into a cut. A right click is still a context request.
func cutStarts(v *e.View, gesture *e.Gesture) bool {
	return !v.Behavior.DisableCut && gesture.Button == 1 && gesture.Hit == ""
}

type cutter struct {
	view       *e.View
	start      g.Point
	guide      e.Guide
	candidates []*g.Entry
	path       []g.Point
}

func beginCut(v *e.View, start g.Point) (e.Interaction, error) {
	c := &cutter{view: v, start: start, guide: e.Guide{Danger: true, Points: []g.Point{start, start}, Highlight: map[string]bool{}}}
	v.Guide = &c.guide
	return c, nil
}
func (c *cutter) Cancel() { c.view.Guide = nil }
func (c *cutter) Move(end g.Point) {
	v := c.view
	c.guide.Points[1] = end
	clear(c.guide.Highlight)
	if c.start == end {
		return
	}
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	area := g.Between(c.start, end).Expand(3)
	for _, edges := range []bool{false, true} {
		c.candidates = v.Scene.Query(edges, area, c.candidates)
		for _, item := range c.candidates {
			o := item.Object
			if v.Scene.Covered(o) || !v.Catalog.Types.Can(o, "prg:cuttable") || protected(v, o) || o.Properties.Flag("isBackground") {
				continue
			}
			if edges {
				for i := 1; i < len(o.Ends); i++ {
					c.path = v.Scene.Route(o, i, router, r.Full, c.path[:0])
					if crossesPath(c.start, end, c.path, o.Properties.Number("strokeWidth", 2)/2) {
						c.guide.Highlight[o.ID] = true
						break
					}
				}
			} else if c.crosses(o, end) {
				c.guide.Highlight[o.ID] = true
			}
		}
	}
}
func protected(v *e.View, o g.Object) bool {
	locked := func(id string) bool {
		for id != "" {
			item := v.Scene.Get(id)
			if item == nil || item.Object.Properties.Flag("locked") {
				return true
			}
			id = item.Object.Parent
		}
		return false
	}
	if locked(o.ID) {
		return true
	}
	for _, id := range o.Ends {
		if locked(id) {
			return true
		}
	}
	return false
}
func (c *cutter) crosses(o g.Object, end g.Point) bool {
	box := o.Bounds
	switch o.Type {
	case Point:
		return r.Distance(box.Center(), c.start, end) <= box[2]/2
	case Ink:
		var points []g.Point
		if json.Unmarshal(o.Properties["points"], &points) != nil {
			return false
		}
		origin := g.Point{X: box[0], Y: box[1]}
		return crossesPath(c.start.Sub(origin), end.Sub(origin), points, o.Properties.Number("strokeWidth", 5)/2)
	case Section:
		if !o.Properties.Flag("collapsed") && c.start.Y > box[1]+48 && end.Y > box[1]+48 && box.Expand(-5).Contains(c.start) && box.Expand(-5).Contains(end) {
			return false
		}
	}
	a, b := c.start, end.Sub(c.start)
	lo, hi := 0., 1.
	for i, d := range []float64{b.X, b.Y} {
		start := a.X
		if i == 1 {
			start = a.Y
		}
		left, right := box[i]-start, box[i]+box[i+2]-start
		if d == 0 {
			if left > 0 || right < 0 {
				return false
			}
			continue
		}
		u, w := left/d, right/d
		lo, hi = max(lo, min(u, w)), min(hi, max(u, w))
		if lo > hi {
			return false
		}
	}
	return true
}
func crossesPath(a, b g.Point, path []g.Point, margin float64) bool {
	cross := func(u, v g.Point) float64 { return u.X*v.Y - u.Y*v.X }
	ab := b.Sub(a)
	for i := 1; i < len(path); i++ {
		c, d := path[i-1], path[i]
		cd := d.Sub(c)
		if cross(ab, c.Sub(a))*cross(ab, d.Sub(a)) < 0 && cross(cd, a.Sub(c))*cross(cd, b.Sub(c)) < 0 {
			return true
		}
		if min(r.Distance(c, a, b), r.Distance(d, a, b), r.Distance(a, c, d), r.Distance(b, c, d)) <= margin {
			return true
		}
	}
	return false
}
func (c *cutter) Commit(end g.Point) error {
	defer c.Cancel()
	c.Move(end)
	if len(c.guide.Highlight) == 0 {
		return nil
	}
	v := c.view
	ids := slices.Sorted(maps.Keys(c.guide.Highlight))
	in := v.Invocation("gesture")
	e.From(in).Plan = &e.Plan{Name: "secondary.cut", From: ids}
	return v.Run(context.Background(), in, p.Action{Command: "prg:editor.cut-path"})
}
func cutPath(ctx context.Context, in p.Invocation, _ p.Args) error {
	t := e.From(in)
	if t.Plan == nil || t.Plan.Name != "secondary.cut" {
		return fmt.Errorf("请从画布空白处开始右键拖动")
	}
	points := map[string]bool{}
	collect := func(o g.Object) {
		for _, end := range o.Ends {
			if node, ok := t.Tx.Get(end); ok && node.Type == Point {
				points[end] = true
			}
		}
	}
	for _, id := range t.Plan.From {
		o, exists := t.Tx.Get(id)
		if !exists || !t.View.Catalog.Types.Can(o, "prg:cuttable") || protected(t.View, o) || o.Properties.Flag("isBackground") {
			return fmt.Errorf("切割目标已改变")
		}
		collect(o)
		for _, rel := range t.Tx.Related(id) {
			edge, _ := t.Tx.Get(rel)
			collect(edge)
		}
	}
	if err := removeObjects(t.Tx, t.Plan.From); err != nil {
		return err
	}
	for id := range points {
		if point, ok := t.Tx.Get(id); ok && !protected(t.View, point) && len(t.Tx.Related(id)) == 0 {
			t.Tx.Delete(id)
		}
	}
	return ctx.Err()
}
