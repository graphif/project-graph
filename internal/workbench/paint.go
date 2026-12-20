package workbench

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

type textKey struct {
	text               string
	size, scale, width float32
}
type painter struct {
	stage  *Stage
	brush  *ui.Painter
	area   ui.Rect
	zoom   float32
	points [][2]float32
	width  float32
	stroke s.Color
	labels map[textKey]*ui.TextLayout
	images map[string]*picture
	files  uint64
}

func (d *painter) pos(p g.Point) (float32, float32) {
	cam := &d.stage.View.Camera
	q := p.Sub(cam.Center).Mul(float64(d.zoom)).Add(cam.Size.Mul(.5))
	return d.area.X + float32(q.X), d.area.Y + float32(q.Y)
}
func (d *painter) rect(r g.Rect) ui.Rect {
	x, y := d.pos(g.Point{X: r[0], Y: r[1]})
	return ui.Rect{X: x, Y: y, W: float32(r[2]) * d.zoom, H: float32(r[3]) * d.zoom}
}
func color(raw string, fallback s.Color) s.Color {
	if raw != "" {
		if c, err := s.ParseHex(raw); err == nil {
			return c
		}
	}
	return fallback
}
func (d *painter) background(p *ui.Painter, b ui.Rect) {
	v := d.stage.View
	d.brush = p
	d.area = b
	d.zoom = float32(v.Camera.Zoom())
	if version := v.Doc.FileRevision(); version != d.files {
		d.files = version
		d.images = nil
	}
	if d.labels == nil || len(d.labels) > 4096 {
		d.labels = map[textKey]*ui.TextLayout{}
	}
	background := b
	if d.stage.cache.recording {
		m := float32(d.stage.cache.margin)
		background = ui.Rect{X: b.X - m, Y: b.Y - m, W: b.W + 2*m, H: b.H + 2*m}
	}
	p.Fill(background, s.Palette.Background, 0)
	if d.stage.Grid {
		step := float64(d.zoom) * 64
		for step < 32 {
			step *= 2
		}
		for step > 96 {
			step /= 2
		}
		x, y := d.pos(g.Point{})
		for i := float64(background.X) + math.Mod(float64(x-background.X), step); i < float64(background.X+background.W); i += step {
			for j := float64(background.Y) + math.Mod(float64(y-background.Y), step); j < float64(background.Y+background.H); j += step {
				p.Fill(ui.Rect{X: float32(i), Y: float32(j), W: 2, H: 2}, s.Palette.Border, 1)
			}
		}
	}
}
func (d *painter) paint(p *ui.Painter, b ui.Rect) {
	d.background(p, b)
	v := d.stage.View
	area := v.Camera.Visible()
	if d.stage.cache.recording {
		area = area.Expand(d.stage.cache.margin / v.Camera.Zoom())
	}
	f := r.Frame{Scene: &v.Scene, Canvas: d, Area: area, Scale: v.Camera.Zoom() * float64(d.stage.cache.dpi), Selection: v.Selection, Editing: v.Editing}
	if v.Guide != nil {
		f.Overrides = v.Guide.Objects
	}
	v.Pipeline.Draw(&f)
	d.flush()
	d.stage.Stats = f.Stats
	if guide := v.Guide; guide != nil {
		ink := s.Palette.Accent
		if guide.Danger {
			ink = s.Palette.Danger
		}
		d.line(guide.Points, 2, ink, false)
		d.flush()
		for _, pt := range guide.Points {
			x, y := d.pos(pt)
			p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
		}
	} else if gest := v.Gesture; gest != nil && gest.Dragging && !gest.Pan {
		if gest.Button == 0 && gest.Hit == "" {
			area := d.rect(g.Between(gest.World, v.Camera.World(gest.At)))
			p.Fill(area, s.Palette.Accent.Alpha(.09), 2)
			p.Border(area, s.Palette.Accent, 1, 2)
		}
		if gest.Button == 1 {
			if plan, err := v.Preview(); err == nil && plan != nil {
				d.previewRelation(plan)
			}
		}
	}
	if len(v.Stroke) > 1 {
		d.line(v.Stroke, 5*d.zoom, s.Palette.Text, false)
		d.flush()
	}
	d.drawHandles()
	d.brush = nil
}
func (d *painter) previewRelation(plan *e.Plan) {
	v := d.stage.View
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	var target g.Object
	if node := v.Scene.Nodes.Get(plan.To); node != nil {
		target = node.Object
	} else {
		var err error
		target, _, err = v.Instantiate(g.ID(plan.Action.Args["targetPreset"]), plan.At, plan.Parent)
		if err != nil {
			return
		}
	}
	box := d.rect(target.Bounds)
	d.brush.Border(box, s.Palette.Accent.Alpha(.72), 2, min(12*d.zoom, box.H/2))
	for _, id := range plan.From {
		source := v.Scene.Nodes.Get(id)
		if source == nil {
			continue
		}
		edge, err := v.Relation(g.ID(plan.Action.Args["preset"]), plan, source.Object, target)
		if err != nil {
			continue
		}
		path := v.Scene.RouteBetween(edge, source.Object, target, router, r.Full, nil)
		if len(path) > 1 {
			d.line(path, max(1, 2*d.zoom), s.Palette.Accent, true)
		}
	}
	d.flush()
}
func (d *painter) drawHandles() {
	v := d.stage.View
	if len(v.Selection) != 1 || v.ReadOnly || v.Editing != "" || v.Guide != nil {
		return
	}
	for id := range v.Selection {
		ends, ok := v.EndHandles(id)
		if !ok {
			return
		}
		for _, end := range ends {
			x, y := d.pos(end)
			box := ui.Rect{X: x - 5, Y: y - 5, W: 10, H: 10}
			d.brush.Fill(box, s.Palette.Background, 5)
			d.brush.Border(box, s.Palette.Accent, 2, 5)
		}
	}
}
func (d *painter) Cluster(center r.Point, count int) {
	x, y := d.pos(center)
	d.brush.Fill(ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}, s.Palette.Accent.Alpha(min(1, .25+float32(count)*.07)), 2)
}
func (d *painter) flush() {
	if len(d.points) == 0 {
		return
	}
	d.brush.StrokePolyline(d.points, d.width, d.stroke)
	d.points = d.points[:0]
}
func (d *painter) line(points []g.Point, width float32, stroke s.Color, arrow bool) {
	if len(points) < 2 {
		return
	}
	if stroke != d.stroke || width != d.width {
		d.flush()
		d.stroke = stroke
		d.width = width
	}
	nan := float32(math.NaN())
	br := [2]float32{nan, nan}
	for _, pt := range points {
		x, y := d.pos(pt)
		d.points = append(d.points, [2]float32{x, y})
	}
	d.points = append(d.points, br)
	if arrow {
		d.arrow(points[len(points)-2], points[len(points)-1])
	}
}
func (d *painter) arrow(previous, end g.Point) {
	nan := float32(math.NaN())
	br := [2]float32{nan, nan}
	u := previous.Sub(end)
	u = u.Mul(14 / max(.0001, u.Length()))
	normal := g.Point{X: -u.Y * .5, Y: u.X * .5}
	base := end.Add(u)
	for _, pt := range []g.Point{base.Add(normal), end, base.Sub(normal)} {
		x, y := d.pos(pt)
		d.points = append(d.points, [2]float32{x, y})
	}
	d.points = append(d.points, br)
}
func (d *painter) edge(path []g.Point, width float32, stroke s.Color, shape r.Shape) {
	if shape.Dashed {
		d.flush()
		x, y := d.pos(path[0])
		line := (&ui.Path{}).MoveTo(x, y)
		for _, point := range path[1:] {
			x, y = d.pos(point)
			line.LineTo(x, y)
		}
		d.brush.StrokePath(line.Dash(0, 8*d.zoom, 6*d.zoom), width, stroke)
		d.width, d.stroke = width, stroke
		if shape.Arrow {
			d.arrow(path[len(path)-2], path[len(path)-1])
		}
	} else {
		d.line(path, width, stroke, shape.Arrow)
	}
	if shape.StartArrow {
		d.arrow(path[1], path[0])
	}
}
func labelPoint(path []g.Point, position float64) g.Point {
	var length float64
	for i := 1; i < len(path); i++ {
		length += path[i].Sub(path[i-1]).Length()
	}
	left := min(1, max(0, position)) * length
	for i := 1; i < len(path); i++ {
		delta := path[i].Sub(path[i-1])
		dist := delta.Length()
		if dist > 0 && left <= dist {
			return path[i-1].Add(delta.Mul(left / dist))
		}
		left -= dist
	}
	return path[len(path)-1]
}
func (d *painter) Draw(it r.Item) {
	o, shape := it.Object, it.Shape
	p := d.brush
	z := d.zoom
	box := d.rect(o.Bounds)
	fill := color(shape.Color, s.Palette.Surface)
	stroke := color(shape.Stroke, s.Palette.TextMuted)
	if it.Selected {
		stroke = s.Palette.Accent
		fill = p.Theme().Resolve(fill).Mix(p.Theme().Resolve(s.Palette.Accent), .12)
	}
	width := max(.8, float32(shape.Width)*z)
	if guide := d.stage.View.Guide; guide != nil && guide.Highlight[o.ID] {
		stroke = s.Palette.Accent
		if guide.Danger {
			stroke = s.Palette.Danger
		}
		fill = p.Theme().Resolve(fill).Mix(p.Theme().Resolve(stroke), .22)
		width = max(3, width)
	}
	if len(it.Path) > 0 {
		d.edge(it.Path, width, stroke, shape)
		if shape.Text == "" {
			return
		}
		d.flush()
		x, y := d.pos(labelPoint(it.Path, shape.TextPosition))
		box = ui.Rect{X: x - 100*z, Y: y - 20*z, W: 200 * z, H: 40 * z}
	} else {
		d.flush()
		if len(shape.Points) > 1 {
			base := g.Point{X: o.Bounds[0], Y: o.Bounds[1]}
			path := make([]g.Point, len(shape.Points))
			for i, point := range shape.Points {
				path[i] = base.Add(point)
			}
			d.line(path, width, stroke, false)
			d.flush()
			return
		}
		radius := float32(shape.Radius) * z
		if shape.Circle {
			radius = box.W / 2
			fill = stroke
		}
		container := d.stage.View.Catalog.Types.Can(o, e.Container)
		if container {
			fill = p.Theme().Resolve(fill).Mix(p.Theme().Resolve(s.Palette.Accent), .08)
			radius *= .5
		}
		p.Fill(box, fill, radius)
		if shape.Dashed {
			p.StrokeDashed(box, stroke, radius, width)
		} else if shape.Width > 0 || it.Selected {
			p.Border(box, stroke, width, radius)
		}
		if shape.Image != "" && d.picture(shape.Image, box) {
			shape.Text = ""
		}
		if it.Selected && d.stage.View.Editing == "" && !d.stage.View.ReadOnly && d.stage.View.Catalog.Types.Can(o, e.Resizable) {
			p.Fill(ui.Rect{X: box.X + box.W - 4, Y: box.Y + box.H - 4, W: 8, H: 8}, s.Palette.Accent, 2)
		}
		if container {
			box.H = min(box.H, 48*z)
		}
	}
	if shape.Text == "" || o.ID == d.stage.View.Editing {
		return
	}
	key := textKey{shape.Text, max(1, min(512, float32(shape.FontSize)*z)), p.Scale(), max(1, box.W-24*z)}
	layout := d.labels[key]
	if layout == nil {
		layout = p.ShapeText(key.text, s.FontSize(key.size), key.width)
		d.labels[key] = layout
	}
	paint := func() { p.Text(layout, box.X+(box.W-layout.Width)/2, box.Y+(box.H-layout.Height)/2, s.Palette.Text) }
	if layout.Width > box.W || layout.Height > box.H {
		p.Clip(box, 0, paint)
	} else {
		paint()
	}
}
