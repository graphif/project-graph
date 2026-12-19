package main

import (
	"math"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// M0 uses a fixed fixture, independent of the future document model.
type label struct {
	text        string
	layout      *ui.TextLayout
	box         ui.Rect
	zoom, scale float32
}

func (l *label) place(p *ui.Painter, text string, x, y, zoom float32) {
	if l.layout == nil || l.text != text || l.zoom != zoom || l.scale != p.Scale() {
		l.text, l.zoom, l.scale = text, zoom, p.Scale()
		l.layout = p.ShapeText(text, s.FontSize(32*zoom), 0)
	}
	w, h := l.layout.Width+28*zoom, l.layout.Height+28*zoom
	l.box = ui.Rect{X: x - w/2, Y: y - h/2, W: w, H: h}
}

func (l *label) paint(p *ui.Painter, zoom float32, fill, border, ink s.Color) {
	p.Fill(l.box, fill, 16*zoom)
	p.Border(l.box, border, 2*zoom, 16*zoom)
	p.Text(l.layout, l.box.X+14*zoom, l.box.Y+14*zoom, ink)
}

type curve struct{ x0, y0, x1, y1 float32 }

func (c curve) path(path *ui.Path) {
	mid := (c.x0 + c.x1) / 2
	path.MoveTo(c.x0, c.y0).CubeTo(mid, c.y0, mid, c.y1, c.x1, c.y1)
}

// A NaN break keeps successive opaque strokes independent in one GPU batch.
func (c curve) appendTo(points [][2]float32) [][2]float32 {
	for i := 0; i <= 12; i++ {
		t := float32(i) / 12
		x := c.x0 + (c.x1-c.x0)*t*(1.5-t*(1.5-t))
		y := c.y0 + (c.y1-c.y0)*t*t*(3-2*t)
		points = append(points, [2]float32{x, y})
	}
	nan := float32(math.NaN())
	return append(points, [2]float32{nan, nan})
}

const (
	empty = iota
	pixel
	rectangles
	mixedText
	paths
	polylines
	viewport
)

var sceneNames = []string{"empty", "pixel", "rect", "text", "path", "polyline", "viewport"}

var samples = [...]string{"项目 Graph", "节点 Node", "绘制 240Hz", "视图 View", "任务 M0", "测试 App", "中文 Go", "曲线 GPU"}

const (
	columns = 10
	rows    = 10
	nodes   = columns * rows
	edges   = nodes * 2
	zoom    = 0.5
)

type fixture struct {
	labels [nodes]label
	wires  [edges]curve
	points [][2]float32
	path   ui.Path
	chars  int
}

func (f *fixture) prepare(p *ui.Painter, r ui.Rect) {
	f.points = make([][2]float32, 0, edges*14)
	f.chars = 0
	for i := range f.labels {
		x := r.X + (float32(i%columns)+0.5)*r.W/columns
		y := r.Y + (float32(i/columns)+0.5)*r.H/rows
		text := samples[i%len(samples)]
		f.labels[i].place(p, text, x, y, zoom)
		f.chars += utf8.RuneCountInString(text)
	}
	for i, l := range f.labels {
		dx := 1
		if i%columns == columns-1 {
			dx = -2
		}
		for j, dy := range [...]int{-1, 1} {
			row := i / columns
			if row+dy < 0 || row+dy >= rows {
				dy *= -2
			}
			dest := i + dx + dy*columns
			a, b := l.box, f.labels[dest].box
			x0, x1 := a.X+a.W, b.X
			if dx < 0 {
				x0, x1 = a.X, b.X+b.W
			}
			f.wires[2*i+j] = curve{x0, a.Y + a.H/2, x1, b.Y + b.H/2}
		}
	}
}

func (f *fixture) draw(p *ui.Painter, scene int, shift float32) {
	if scene == paths {
		for _, c := range f.wires {
			c.x0 += shift
			c.x1 += shift
			f.path.Reset()
			c.path(&f.path)
			p.StrokePath(&f.path, 1.5, s.Palette.TextMuted)
		}
	}
	if scene == polylines || scene == viewport {
		f.points = f.points[:0]
		for _, c := range f.wires {
			c.x0 += shift
			c.x1 += shift
			f.points = c.appendTo(f.points)
		}
		p.StrokePolyline(f.points, 1.5, s.Palette.TextMuted)
	}
	if scene == rectangles || scene == mixedText || scene == viewport {
		for _, l := range f.labels {
			l.box.X += shift
			switch scene {
			case rectangles:
				p.Fill(l.box, s.Palette.Accent, 16*zoom)
			case mixedText:
				p.Text(l.layout, l.box.X+14*zoom, l.box.Y+14*zoom, s.Palette.Text)
			case viewport:
				l.paint(p, zoom, s.Palette.Surface, s.Palette.TextMuted, s.Palette.Text)
			}
		}
	}
}
