package main

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCurveBatch(t *testing.T) {
	var f fixture
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			f.prepare(p, r)
			f.draw(p, viewport, 8)
		})
	}, 2048, 1152)
	defer tt.Close()
	if len(f.points) != edges*14 || f.chars != 654 {
		t.Fatalf("unexpected workload: %d points, %d characters", len(f.points), f.chars)
	}
	for i, c := range f.wires {
		batch := f.points[i*14:][:14]
		if batch[0] != [2]float32{c.x0 + 8, c.y0} || math.Hypot(float64(batch[12][0]-c.x1-8), float64(batch[12][1]-c.y1)) > 0.001 || !math.IsNaN(float64(batch[13][0])) {
			t.Fatalf("wire %d lost its endpoints or break", i)
		}
	}
	for _, l := range f.labels {
		if l.box.X < 8 || l.box.X+l.box.W+8 > 2048 || l.box.Y < 0 || l.box.Y+l.box.H > 1152 {
			t.Fatalf("clipped label %q: %+v", l.text, l.box)
		}
	}
}

func TestStressEndpoints(t *testing.T) {
	for _, n := range sizes {
		g := makeStressGraph(n)
		for i, node := range g.items {
			if node.to[0] == node.to[1] {
				t.Fatalf("duplicate edge at %d", i)
			}
			for _, id := range node.to {
				if int(id) >= n || int(id) == i {
					t.Fatalf("invalid edge %d -> %d in %d", i, id, n)
				}
			}
		}
	}
}

func BenchmarkDrawing(b *testing.B) {
	for scene, name := range sceneNames {
		if scene == empty || scene == pixel {
			continue
		}
		b.Run(name, func(b *testing.B) {
			var f fixture
			var shift float32
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					if f.points == nil {
						f.prepare(p, r)
					}
					f.draw(p, scene, shift)
					p.AnimationFrame()
				})
			}, 2048, 1152)
			defer tt.Close()
			tt.SetScale(1.25)
			tt.Frame()
			before := tt.Stats()
			b.ReportAllocs()
			for b.Loop() {
				shift = 1 - shift
				tt.Frame()
			}
			after := tt.Stats()
			if int(after.Frames-before.Frames) != b.N || after.Shaped != before.Shaped {
				b.Fatalf("expected %d hot frames without shaping, got %+v after %+v", b.N, after, before)
			}
		})
	}
}
