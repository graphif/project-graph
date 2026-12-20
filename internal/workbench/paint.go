package workbench

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

type textKey struct {
	text, font                     string
	weight                         int
	size, scale, width, lineHeight float32
}

type CanvasStyle struct {
	Wheels            [4]WheelRule `json:"wheels,omitempty"`
	CenterZoom        bool         `json:"centerZoom,omitempty"`
	Snap              bool         `json:"snap,omitempty"`
	ZoomPercent       int          `json:"zoomPercent,omitempty"`
	ZoomResponse      int          `json:"zoomResponseMs,omitempty"`
	Horizontal        bool         `json:"horizontalLines,omitempty"`
	Vertical          bool         `json:"verticalLines,omitempty"`
	Cartesian         bool         `json:"cartesian,omitempty"`
	Spacing           int          `json:"gridSpacing,omitempty"`
	FillGroups        bool         `json:"fillGroups,omitempty"`
	GroupTitles       string       `json:"groupTitles,omitempty"`
	GroupRatio        *float64     `json:"groupRatio,omitempty"`
	GroupZoom         *float64     `json:"groupZoom,omitempty"`
	GroupOpacity      *float64     `json:"groupOpacity,omitempty"`
	HideGroupContents bool         `json:"hideGroupContents,omitempty"`
	HideEditHints     bool         `json:"hideEditHints,omitempty"`
	EditOpacity       *float64     `json:"editOpacity,omitempty"`
	HideTextBorder    bool         `json:"hideTextBorder,omitempty"`
	FixedGroupEdges   bool         `json:"fixedGroupEdges,omitempty"`
	PointArrows       bool         `json:"pointArrows,omitempty"`
}

func (style CanvasStyle) spacing() int {
	if style.Spacing <= 0 {
		return 50
	}
	return max(10, style.Spacing)
}

func textStyle(font string, weight int, size, lineHeight float32) s.Attr {
	if weight <= 0 {
		weight = 400
	}
	if lineHeight <= 0 {
		lineHeight = 1.2
	}
	return s.Of(s.Font(font), s.FontSize(size), s.FontWeight(s.Weight(min(1000, weight))), s.LineHeight(lineHeight))
}

func MeasureText(text, family string, weight int, size, wrap float64) (float64, int) {
	layout := ui.ShapeText(text, textStyle(family, weight, float32(size), 1.5), float32(wrap))
	return float64(layout.Width), len(layout.Lines)
}

func contrast(c s.Color) s.Color {
	if 2126*int(c.R)+7152*int(c.G)+722*int(c.B) > 1280000 {
		return s.RGB(0, 0, 0)
	}
	return s.RGB(255, 255, 255)
}

type painter struct {
	stage    *Stage
	brush    *ui.Painter
	area     ui.Rect
	zoom     float32
	points   [][2]float32
	width    float32
	stroke   s.Color
	parallel []g.Point
	titles   []groupTitle
	labels   map[textKey]*ui.TextLayout
	images   map[string]*picture
	files    uint64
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
	d.grid(background)
}

func (d *painter) grid(box ui.Rect) {
	style := d.stage.Style
	if !d.stage.Grid && !style.Horizontal && !style.Vertical && !style.Cartesian {
		return
	}
	p := d.brush
	ink := p.Theme().Resolve(s.Palette.TextMuted)
	grid, axis := ink.Alpha(.2), ink.Alpha(.4)
	if !p.Theme().Dark {
		grid = ink.Alpha(.25)
		axis = ink.Alpha(.45)
	}
	spacing := style.spacing()
	step := float64(spacing) * float64(d.zoom)
	for step < float64(spacing)-1 {
		step *= 2
	}
	cx, cy := d.pos(g.Point{})
	left, top := float64(box.X-cx), float64(box.Y-cy)
	firstX, lastX := int(math.Ceil(left/step)), int(math.Floor((left+float64(box.W))/step))
	firstY, lastY := int(math.Ceil(top/step)), int(math.Floor((top+float64(box.H))/step))
	line := func(index int) s.Color {
		if index == 0 {
			return axis
		}
		return grid
	}
	if style.Horizontal {
		for j := firstY; j <= lastY; j++ {
			y := cy + float32(float64(j)*step)
			p.Line(box.X, y, box.X+box.W, y, .2, line(j))
		}
	}
	for i := firstX; i <= lastX; i++ {
		x := cx + float32(float64(i)*step)
		if style.Vertical {
			p.Line(x, box.Y, x, box.Y+box.H, .2, line(i))
		}
		if !d.stage.Grid {
			continue
		}
		for j := firstY; j <= lastY; j++ {
			y := cy + float32(float64(j)*step)
			r, color := float32(1), grid
			if i == 0 || j == 0 {
				r = 1.5
				color = axis
			}
			p.Fill(ui.Rect{X: x - r, Y: y - r, W: r * 2, H: r * 2}, color, r)
		}
	}
	if style.Cartesian {
		p.Line(box.X, cy, box.X+box.W, cy, 1, axis)
		p.Line(cx, box.Y, cx, box.Y+box.H, 1, axis)
		scale := step / float64(d.zoom)
		tick := func(index int) *ui.TextLayout {
			return p.ShapeText(strconv.FormatInt(int64(math.Round(float64(index)*scale)), 10), s.FontSize(10), 0)
		}
		for i := firstX; i <= lastX; i++ {
			p.Text(tick(i), cx+float32(float64(i)*step), cy+2, ink)
		}
		for j := firstY; j <= lastY; j++ {
			if j != 0 {
				p.Text(tick(j), cx+2, cy+float32(float64(j)*step), ink)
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
	d.finishObjects()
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
			p.Fill(area, s.Palette.Accent.Alpha(.12), 2)
			p.Border(area, s.Palette.Accent.Alpha(.5), 1, 2)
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
		d.marker(points, false, "", width, stroke)
	}
}

func (d *painter) marker(path []g.Point, start bool, kind string, width float32, ink s.Color) {
	i, j := len(path)-1, len(path)-2
	if start {
		i, j = 0, 1
	}
	tip := path[i]
	direction := path[j].Sub(tip)
	if direction.Length() < 1e-9 {
		return
	}
	size := width * 8
	dx, dy := float32(direction.X/direction.Length())*size, float32(direction.Y/direction.Length())*size
	x, y := d.pos(tip)
	point := func(f, g float32) (float32, float32) { return x + f*dx - g*dy, y + f*dy + g*dx }
	marker := (&ui.Path{}).MoveTo(x, y)
	fill := ink
	const c, sn = 0.965925826, 0.258819045
	switch kind {
	case "hollow-triangle", "filled-triangle":
		marker.LineTo(point(1.8*c, 1.8*sn)).LineTo(point(1.8*c, -1.8*sn))
	case "hollow-diamond", "filled-diamond":
		marker.LineTo(point(1.2, .6)).LineTo(point(2.4, 0)).LineTo(point(1.2, -.6))
	default:
		marker.LineTo(point(c, sn)).LineTo(point(.5, 0)).LineTo(point(c, -sn))
	}
	if kind == "hollow-triangle" || kind == "hollow-diamond" {
		fill = s.Palette.Background
	}
	marker.Close()
	d.brush.FillPath(marker, fill)
	if kind != "filled-triangle" {
		d.brush.StrokePath(marker, width, ink)
	}
}

func (d *painter) edge(path []g.Point, width float32, ink s.Color, shape r.Shape) {
	if shape.Double {
		for _, offset := range []float64{-2.5, 2.5} {
			d.parallel = d.parallel[:0]
			for i, point := range path {
				dir := path[min(i+1, len(path)-1)].Sub(path[max(0, i-1)])
				normal := g.Point{X: -dir.Y, Y: dir.X}.Mul(offset / max(dir.Length(), 1e-8))
				d.parallel = append(d.parallel, point.Add(normal))
			}
			d.line(d.parallel, width, ink, false)
		}
	} else if shape.Dashed {
		d.flush()
		x, y := d.pos(path[0])
		line := (&ui.Path{}).MoveTo(x, y)
		for _, point := range path[1:] {
			x, y = d.pos(point)
			line.LineTo(x, y)
		}
		d.brush.StrokePath(line.Dash(0, 10*d.zoom, 10*d.zoom), width, ink)
	} else {
		d.line(path, width, ink, false)
	}
	if shape.EndAtPoint && !d.stage.Style.PointArrows {
		shape.Arrow = false
	}
	diamond := shape.Marker == "hollow-diamond" || shape.Marker == "filled-diamond"
	if shape.Arrow && !diamond {
		if shape.Marker == "hollow-triangle" {
			d.flush()
		}
		d.marker(path, false, shape.Marker, width, ink)
	}
	if shape.StartArrow || shape.Arrow && diamond {
		if shape.Marker == "hollow-triangle" || shape.Marker == "hollow-diamond" {
			d.flush()
		}
		d.marker(path, true, shape.Marker, width, ink)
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
	p, z := d.brush, d.zoom
	view := d.stage.View
	fill := color(shape.Color, s.Palette.Surface)
	if shape.Transparent && shape.Color == "" {
		fill = s.Transparent
	}
	stroke := color(shape.Stroke, s.Palette.TextMuted)
	if stroke.A == 0 {
		stroke = s.Palette.TextMuted
	}
	if shape.GroupWidth > 0 && !d.stage.Style.FixedGroupEdges {
		shape.Width = shape.GroupWidth
		shape.FontSize = shape.Width * 16
	}
	width := max(.55, float32(shape.Width)*z)
	selected := s.Palette.Accent.Alpha(.55)
	if !p.Theme().Dark {
		selected = s.Palette.Accent.Alpha(.6)
	}
	if guide := view.Guide; guide != nil && guide.Highlight[o.ID] {
		stroke = s.Palette.Accent
		if guide.Danger {
			stroke = s.Palette.Danger
		}
		fill = p.Theme().Resolve(fill).Mix(p.Theme().Resolve(stroke), .22)
		width = max(3, width)
	}
	if len(it.Path) > 1 {
		if it.Selected {
			d.line(it.Path, width+6, selected, false)
		}
		d.edge(it.Path, width, stroke, shape)
		if shape.Text != "" && o.ID != view.Editing {
			d.flush()
			x, y := d.pos(labelPoint(it.Path, shape.TextPosition))
			layout := d.layout(shape, 0)
			x -= layout.Width / 2
			y -= layout.Height / 2
			// A halo separates labels from their own wire and crossing wires.
			offset := max(1, 2*z)
			for _, dir := range [4][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				p.Text(layout, x+dir[0]*offset, y+dir[1]*offset, s.Palette.Background)
			}
			p.Text(layout, x, y, stroke)
		}
		return
	}
	d.flush()
	if len(shape.Points) > 1 {
		base := g.Point{X: o.Bounds[0], Y: o.Bounds[1]}
		d.parallel = d.parallel[:0]
		for _, point := range shape.Points {
			d.parallel = append(d.parallel, base.Add(point))
		}
		if it.Selected {
			d.line(d.parallel, width+6, selected, false)
		}
		d.line(d.parallel, width, stroke, false)
		d.flush()
		return
	}
	box := d.rect(o.Bounds)
	radius := float32(shape.Radius)
	if shape.Circle {
		radius = max(.8, radius*z)
		x, y := box.X+box.W/2, box.Y+box.H/2
		p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, stroke, radius)
		if it.Selected {
			r := box.W/2 + 7.5*z + 5
			p.Border(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, selected, 10, r)
		}
		return
	}
	header := float32(shape.Header) * z
	if header > 0 {
		if o.Parent == "" {
			width = max(1, width)
		}
		d.groupFrame(it, box, fill, stroke, selected, width)
	} else if fill.A != 0 {
		p.Fill(box, fill, radius)
	} else if it.Level <= r.Silhouette {
		p.Fill(box, stroke.Alpha(.2), radius)
	}
	if shape.Width > 0 && !(d.stage.Style.HideTextBorder && view.Catalog.Types.Can(o, e.WidthMode)) {
		outline := expandRect(box, width/2)
		if shape.Dashed {
			p.StrokeDashed(outline, stroke, radius, width)
		} else {
			p.Border(outline, stroke, width, radius)
		}
	}
	if shape.Image != "" {
		p.Clip(box, radius, func() {
			if d.picture(shape.Image, box) {
				shape.Text = ""
			}
		})
	}
	if shape.CornerBrackets && o.ID != view.Editing {
		d.brackets(box)
	}
	if it.Selected {
		outline := expandRect(box, 6)
		if view.Editing == o.ID {
			p.StrokeDashed(outline, selected, radius+5, 2)
			if view.Catalog.Types.Can(o, e.WidthMode) {
				opacity := float32(fallback(d.stage.Style.EditOpacity, .5))
				p.Border(box, s.Palette.Success.Alpha(opacity), 1, radius)
			}
		} else {
			p.Border(outline, selected, 2, radius+5)
		}
		if view.Editing == "" && !view.ReadOnly && view.Catalog.Types.Can(o, e.Resizable) {
			if view.Catalog.Types.Can(o, e.WidthMode) {
				if shape.Wrap {
					d.textHandle(box, stroke, selected)
				}
			} else {
				p.Fill(ui.Rect{X: box.X + box.W - 4, Y: box.Y + box.H - 4, W: 8, H: 8}, s.Palette.Accent, 2)
			}
		}
	}
	if shape.Text == "" || o.ID == view.Editing || header > 0 && it.Summary {
		return
	}
	if header > 0 {
		box.H = min(box.H, header)
	}
	padding := float32(shape.Padding) * z
	wrap := float32(0)
	if shape.Wrap {
		wrap = max(1, box.W-2*padding)
	}
	layout := d.layout(shape, wrap)
	x, y := box.X+(box.W-layout.Width)/2, box.Y+(box.H-layout.Height)/2
	if shape.LeftAligned {
		x = box.X + padding
		y = box.Y + padding
	}
	backdrop := p.Theme().Resolve(fill)
	if backdrop.A != 255 {
		backdrop = p.Theme().Resolve(s.Palette.Background)
	}
	ink := contrast(backdrop)
	paint := func() { p.Text(layout, x, y, ink) }
	if x < box.X || y < box.Y || x+layout.Width > box.X+box.W || y+layout.Height > box.Y+box.H {
		p.Clip(box, 0, paint)
	} else {
		paint()
	}
}

func expandRect(b ui.Rect, d float32) ui.Rect {
	return ui.Rect{X: b.X - d, Y: b.Y - d, W: b.W + 2*d, H: b.H + 2*d}
}

func (d *painter) layout(shape r.Shape, wrap float32) *ui.TextLayout {
	p := d.brush
	key := textKey{text: shape.Text, font: shape.Font, weight: shape.Weight, size: max(1, min(512, float32(shape.FontSize)*d.zoom)), scale: p.Scale(), width: wrap, lineHeight: float32(shape.LineHeight)}
	if layout := d.labels[key]; layout != nil {
		return layout
	}
	layout := p.ShapeText(key.text, textStyle(key.font, key.weight, key.size, key.lineHeight), key.width)
	d.labels[key] = layout
	return layout
}

func (d *painter) textHandle(box ui.Rect, stroke, fill s.Color) {
	p, z := d.brush, d.zoom
	handle := ui.Rect{X: box.X + box.W, Y: box.Y, W: 25 * z, H: box.H}
	p.Fill(handle, fill, 8*z)
	p.Border(handle, stroke, 2*z, 8*z)
	mid := handle.Y + handle.H/2
	p.Line(handle.X+4*z, mid, handle.X+21*z, mid, 2*z, stroke)
	for _, side := range []float32{-1, 1} {
		tip := handle.X + (12.5+8.5*side)*z
		p.Line(tip-4*z*side, mid-4*z, tip, mid, 2*z, stroke)
		p.Line(tip-4*z*side, mid+4*z, tip, mid, 2*z, stroke)
	}
}
