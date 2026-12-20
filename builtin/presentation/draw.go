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
	shape.Transparent = true
	if o.Type == "prg:node.reference" {
		shape.Width = 1
	}
	if o.Type == objects.Image || o.Type == objects.SVG {
		shape.Width = 0
	}
	if o.Type == objects.Text {
		shape.Width = shape.FontSize / 16
		shape.Padding = shape.FontSize * 14 / 32
		shape.LineHeight = 1.5
		shape.LeftAligned = true
		shape.Wrap = o.Properties.Number("width", 0) > 0
		shape.Font = o.Properties.String("fontFamily")
		shape.Weight = int(o.Properties.Number("fontWeight", 400))
	}
	switch o.Properties.String("borderStyle") {
	case "none":
		shape.Width = 0
	case "dashed":
		shape.Dashed = true
	}
	if level <= r.Dot {
		shape.Transparent = false
		shape.Width = 0
		shape.Radius = 0
		return shape
	}
	if o.Type == objects.Point {
		shape.Circle = true
		shape.Radius = 2
	}
	if o.Type == objects.Section {
		shape.Header = 60
		shape.Padding = 14
		shape.LeftAligned = true
		shape.LineHeight = 1
		shape.Locked = o.Properties.Flag("locked")
		if o.Properties.Flag("collapsed") {
			shape.ExpandedSize = r.Point{X: o.Properties.Number("expandedWidth", 520), Y: o.Properties.Number("expandedHeight", 360)}
			shape.Width, shape.Dashed = 2, false
		}
	}
	if o.Type == objects.Ink {
		shape.Stroke = shape.Color
		if json.Unmarshal(o.Properties["points"], &shape.Points) != nil {
			shape.Points = nil
		}
		shape.Width = o.Properties.Number("strokeWidth", 5)
	}
	if level >= r.Title {
		shape.Text = o.Properties.String("text")
		if o.Type == objects.Image || o.Type == objects.SVG {
			shape.Image = o.Properties.String("asset")
		}
		for _, key := range []string{"formula", "reference", "url"} {
			if value := o.Properties.String(key); value != "" {
				shape.Text = value
			}
		}
		if level == r.Title {
			shape.Text, _, _ = strings.Cut(shape.Text, "\n")
		}
		if o.Type == objects.Text && len(shape.Text) >= 3 && shape.Text[0] == '#' && logicName.MatchString(shape.Text) {
			shape.CornerBrackets, shape.LeftAligned = true, false
			if label, ok := logicLabels[shape.Text[1:len(shape.Text)-1]]; ok {
				shape.Text = label
			}
		}
	}
	return shape
}
func edge(o r.Object, level r.Detail) r.Shape {
	style := o.Properties.String("lineType")
	shape := r.Shape{Stroke: o.Properties.String("color"), Width: o.Properties.Number("strokeWidth", 2), FontSize: 32, LineHeight: 1.2, TextPosition: o.Properties.Number("textPosition", .5), Dashed: style == "dashed", Double: style == "double"}
	if level >= r.Title {
		arrow := o.Properties.String("arrow")
		shape.Arrow = arrow != "none" && arrow != "start"
		shape.StartArrow = arrow == "start" || arrow == "both"
		shape.Text = o.Properties.String("text")
		shape.Marker = o.Properties.String("arrowType")
	}
	return shape
}

func relationStyle(shape r.Shape, edge, source, target r.Object) r.Shape {
	if edge.Properties["strokeWidth"] == nil {
		if source.Type == objects.Text {
			shape.Width = source.Properties.Number("fontSize", 32) / 16
		}
		if source.Type == objects.Section && target.Type == objects.Section {
			size := func(node r.Object) float64 { return max(node.Bounds[2], node.Bounds[3]) }
			shape.GroupWidth = min(100, min(size(source), size(target))/100)
		}
	}
	shape.FontSize = 16 * shape.Width
	shape.EndAtPoint = target.Type == objects.Point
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
		return orthogonal(out, a, b, o)
	}
	count := min(96, max(16, int(2.6*math.Sqrt(delta.Length()))))
	if level == r.Title {
		count = 14
	}
	if kind == "arc" {
		return circularArc(out, a, b, o.Properties.Number("offset", .18*delta.Length()), count)
	}
	if kind == "spline" {
		return spline(out, a, b, o, count)
	}
	return symmetricCurve(out, a, b, o, count)
}
func underEdges(o r.Object) bool {
	// Images and references can carry an anchor inside their content.
	return o.Type == objects.Section || o.Type == objects.Image || o.Type == "prg:node.reference"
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
		{"prg:pass.section", r.Pass{Draw: func(f *r.Frame) { f.Objects(false, underEdges) }}},
		{"prg:pass.edge", r.Pass{After: []r.ID{"prg:pass.section"}, Draw: func(f *r.Frame) { f.Relations("prg:render.edge", relationStyle) }}},
		{"prg:pass.node", r.Pass{After: []r.ID{"prg:pass.edge"}, Draw: func(f *r.Frame) { f.Objects(false, func(o r.Object) bool { return !underEdges(o) }) }}},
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
