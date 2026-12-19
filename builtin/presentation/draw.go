package presentation

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/graphif/project-graph/builtin/objects"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

func node(o r.Object, level r.Detail) r.Shape {
	shape := r.Shape{Color: o.Properties.String("color"), FontSize: o.Properties.Number("fontSize", 32), Radius: 16, Width: 2, Stroke: o.Properties.String("stroke")}
	if level <= r.Dot {
		shape.Width = 0
		shape.Radius = 0
		return shape
	}
	if o.Type == objects.Point {
		shape.Circle = true
		shape.Radius = 10
	}
	if o.Type == objects.Section {
		shape.Radius = 12
		shape.FontSize = 24
	}
	if o.Type == objects.Ink {
		if json.Unmarshal(o.Properties["points"], &shape.Points) != nil {
			shape.Points = nil
		}
		shape.Width = o.Properties.Number("strokeWidth", 5)
	}
	if level >= r.Title {
		shape.Text = o.Properties.String("text")
		shape.Image = o.Properties.String("asset")
		for _, key := range []string{"formula", "reference", "url"} {
			if value := o.Properties.String(key); value != "" {
				shape.Text = value
			}
		}
		if level == r.Title {
			shape.Text, _, _ = strings.Cut(shape.Text, "\n")
		}
	}
	return shape
}
func edge(o r.Object, level r.Detail) r.Shape {
	shape := r.Shape{Stroke: o.Properties.String("color"), Width: o.Properties.Number("strokeWidth", 3), Arrow: o.Properties.String("arrow") != "none" && level >= r.Title, FontSize: 18}
	if level >= r.Title {
		shape.Text = o.Properties.String("text")
	}
	return shape
}
func route(o r.Object, a, b r.Point, level r.Detail, out []r.Point) []r.Point {
	kind := o.Properties.String("route")
	out = append(out, a)
	if level <= r.Silhouette || kind == "line" {
		return append(out, b)
	}
	delta := b.Sub(a)
	if kind == "orthogonal" {
		x := (a.X + b.X) / 2
		return append(out, r.Point{X: x, Y: a.Y}, r.Point{X: x, Y: b.Y}, b)
	}
	count := min(24, max(8, int(.55*math.Sqrt(delta.Length()))))
	if level == r.Title {
		count = 6
	}
	normal := r.Point{X: -delta.Y, Y: delta.X}
	for i := 1; i < count; i++ {
		t := float64(i) / float64(count)
		u := 1 - t
		pt := a.Add(delta.Mul(t))
		switch kind {
		case "arc":
			pt = pt.Add(normal.Mul(.72 * u * t))
		case "spline":
			pt = pt.Add(normal.Mul(1.5 * t * u * (1 - 2*t)))
		default:
			pt.X = a.X + delta.X*(1.5*t*u*u+1.5*t*t*u+t*t*t)
			pt.Y = a.Y + delta.Y*t*t*(3-2*t)
		}
		out = append(out, pt)
	}
	return append(out, b)
}
func Register(c *e.Catalog) (p.Release, error) {
	reg := &c.Render
	var group p.Group
	stop, err := RegisterLevels(reg)
	if err != nil {
		return nil, err
	}
	group.Add(stop)
	for _, item := range []struct {
		id r.ID
		fn r.Renderer
	}{{"prg:render.node", node}, {"prg:render.edge", edge}} {
		release, err := reg.Renderers.Register("prg", item.id, item.fn)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(release)
	}
	release, err := reg.Routers.Register("prg", "prg:route.default", route)
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(release)
	for _, entry := range []struct {
		id   r.ID
		pass r.Pass
	}{
		{"prg:pass.section", r.Pass{Draw: func(f *r.Frame) { f.Objects(false, func(o r.Object) bool { return o.Type == objects.Section }) }}},
		{"prg:pass.edge", r.Pass{After: []r.ID{"prg:pass.section"}, Draw: func(f *r.Frame) { f.Objects(true, nil) }}},
		{"prg:pass.node", r.Pass{After: []r.ID{"prg:pass.edge"}, Draw: func(f *r.Frame) { f.Objects(false, func(o r.Object) bool { return o.Type != objects.Section }) }}},
	} {
		stop, err := reg.RegisterPass("prg", entry.id, entry.pass)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	c.Defaults = r.Config{Policy: Screen, Router: "prg:route.default", PreserveSelection: true, Hysteresis: .15}
	return group.Close, nil
}
