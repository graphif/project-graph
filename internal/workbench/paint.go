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
func (d *painter) paint(p *ui.Painter, b ui.Rect) {
	v := d.stage.View
	d.brush = p
	d.area = b
	d.zoom = float32(v.Camera.Zoom())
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
	area := v.Camera.Visible()
	if d.stage.cache.recording {
		area = area.Expand(d.stage.cache.margin / v.Camera.Zoom())
	}
	f := r.Frame{Scene: &v.Scene, Canvas: d, Area: area, Scale: v.Camera.Zoom() * float64(d.stage.cache.dpi), Selection: v.Selection, Editing: v.Editing}
	v.Pipeline.Draw(&f)
	d.flush()
	d.stage.Stats = f.Stats
	if gest := v.Gesture; gest != nil && gest.Dragging && !gest.Pan {
		if gest.Button == 0 && gest.Hit == "" {
			area := d.rect(g.Between(gest.World, v.Camera.World(gest.At)))
			p.Fill(area, s.Palette.Accent.Alpha(.09), 2)
			p.Border(area, s.Palette.Accent, 1, 2)
		}
		if gest.Button == 1 {
			if plan, err := v.Preview(); err == nil && plan != nil {
				edge, _, err := v.Instantiate(g.ID(plan.Action.Args["preset"]), plan.At, "")
				router, ok := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
				if err == nil && ok {
					for _, id := range plan.From {
						path := router(edge, v.Scene.Bounds(id).Center(), plan.At, r.Full, nil)
						d.line(path, 2, s.Palette.Accent, false)
					}
					d.flush()
				}
			}
		}
	}
	if len(v.Stroke) > 1 {
		d.line(v.Stroke, 5*d.zoom, s.Palette.Text, false)
		d.flush()
	}
	d.brush = nil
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
		end := points[len(points)-1]
		u := points[len(points)-2].Sub(end)
		u = u.Mul(14 / max(.0001, u.Length()))
		normal := g.Point{X: -u.Y * .5, Y: u.X * .5}
		base := end.Add(u)
		for _, pt := range []g.Point{base.Add(normal), end, base.Sub(normal)} {
			x, y := d.pos(pt)
			d.points = append(d.points, [2]float32{x, y})
		}
		d.points = append(d.points, br)
	}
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
		fill = fill.Mix(s.Palette.Accent, .16)
	}
	width := max(.8, float32(shape.Width)*z)
	if len(it.Path) > 0 {
		d.line(it.Path, width, stroke, shape.Arrow)
		if shape.Text == "" {
			return
		}
		d.flush()
		x, y := d.pos(it.Path[len(it.Path)/2])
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
		if d.stage.View.Catalog.Types.Can(o, e.Container) {
			fill = fill.Mix(s.Palette.Accent, .08)
			p.Fill(box, fill, .5*radius)
			p.Border(box, stroke, width, .5*radius)
			box.H = min(box.H, 48*z)
		} else {
			p.Fill(box, fill, radius)
			if shape.Width > 0 {
				p.Border(box, stroke, width, radius)
			}
		}
		if it.Selected && !d.stage.View.ReadOnly && d.stage.View.Catalog.Types.Can(o, e.Resizable) {
			p.Fill(ui.Rect{X: box.X + box.W - 4, Y: box.Y + box.H - 4, W: 8, H: 8}, s.Palette.Accent, 2)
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
