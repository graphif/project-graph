package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var sizes = [...]int{100, 1_000, 10_000, 100_000, 1_000_000}

type stressNode struct {
	x, y float32
	to   [2]uint32
}

type stressGraph struct {
	items                      []stressNode
	cols, rows                 int
	points                     [][2]float32
	visibleNodes, visibleEdges int
}

func makeStressGraph(n int) *stressGraph {
	cols := int(math.Sqrt(float64(n) * 1.6))
	for n%cols != 0 {
		cols--
	}
	g := &stressGraph{
		items: make([]stressNode, n),
		cols:  cols, rows: n / cols,
		points: make([][2]float32, 0, 16384+14),
	}
	for i := range g.items {
		col, row := i%cols, i/cols
		dx, dy := 1, 1
		if col == cols-1 {
			dx = -2
		}
		if row == g.rows-1 {
			dy = -2
		}
		g.items[i] = stressNode{
			x: float32(col) + 0.5, y: float32(row) + 0.5,
			to: [2]uint32{uint32(i + dx + dy*cols), uint32(i + dx)},
		}
	}
	return g
}

// The regular grid gives the exact range of cells without scanning the rest
// of the graph. A two-cell margin includes incoming links across the clip.
func (g *stressGraph) draw(p *ui.Painter, r ui.Rect, detail bool, seconds float64) {
	g.visibleNodes, g.visibleEdges = 0, 0
	if r.W <= 0 || r.H <= 0 {
		return
	}
	pitch := min(r.W/float32(g.cols), r.H/float32(g.rows))
	if detail {
		pitch = 40
	}
	x := r.X + (r.W-pitch*float32(g.cols))/2 + pitch*0.14*float32(math.Sin(4*seconds))
	y := r.Y + (r.H-pitch*float32(g.rows))/2 + pitch*0.1*float32(math.Cos(3*seconds))
	left, top := max(0, int((r.X-x)/pitch)-2), max(0, int((r.Y-y)/pitch)-2)
	right := min(g.cols, int((r.X+r.W-x)/pitch)+3)
	bottom := min(g.rows, int((r.Y+r.H-y)/pitch)+3)
	radius := pitch * 0.18
	width := max(0.4/p.Scale(), min(1.5, pitch*0.055))
	ink := s.LightDark(s.Hex("#96a5bf"), s.Hex("#546785"))
	highlight := s.Hex("#169c84")
	nan := float32(math.NaN())
	g.points = g.points[:0]
	for row := top; row < bottom; row++ {
		for _, n := range g.items[row*g.cols+left : row*g.cols+right] {
			ax, ay := x+n.x*pitch, y+n.y*pitch
			for _, id := range n.to {
				target := g.items[id]
				bx, by := x+target.x*pitch, y+target.y*pitch
				if detail && (max(ax, bx) < r.X || min(ax, bx) > r.X+r.W || max(ay, by) < r.Y || min(ay, by) > r.Y+r.H) {
					continue
				}
				g.visibleEdges++
				if pitch >= 24 {
					g.points = (curve{ax, ay, bx, by}).appendTo(g.points)
				} else {
					g.points = append(g.points, [2]float32{ax, ay}, [2]float32{bx, by}, [2]float32{nan, nan})
				}
				if len(g.points) >= 16384 {
					p.StrokePolyline(g.points, width, ink)
					g.points = g.points[:0]
				}
			}
		}
	}
	if len(g.points) > 0 {
		p.StrokePolyline(g.points, width, ink)
	}
	for row := top; row < bottom; row++ {
		for col, n := range g.items[row*g.cols+left : row*g.cols+right] {
			cx, cy := x+n.x*pitch, y+n.y*pitch
			if detail && (cx+radius < r.X || cx-radius > r.X+r.W || cy+radius < r.Y || cy-radius > r.Y+r.H) {
				continue
			}
			g.visibleNodes++
			color := s.Palette.Accent
			if (row+col+left)%5 == 0 {
				color = highlight
			}
			p.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}, color, radius*0.5)
		}
	}
}
