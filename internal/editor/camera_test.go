package editor_test

import (
	"math"
	"testing"
	"time"

	e "github.com/graphif/project-graph/internal/editor"
)

func TestCamera(t *testing.T) {
	var reference float64
	for _, hz := range []int{60, 120, 240} {
		c := e.Camera{Size: e.Point{X: 1400, Y: 800}}
		c.Set(e.Point{X: 1e9, Y: -1e9}, .7)
		start := time.Unix(1, 0)
		p := e.Point{X: 222, Y: 550}
		w := c.World(p)
		c.Wheel(p, 4, start)
		for i := 0; i <= hz/4; i++ {
			if i == hz/10 {
				c.Advance(start.Add(time.Second/10), false)
				p = e.Point{X: 1050, Y: 110}
				w = c.World(p)
				c.Wheel(p, -6, start.Add(time.Second/10))
			}
			c.Advance(start.Add(time.Second*time.Duration(i)/time.Duration(hz)), false)
			if c.Screen(w).Sub(p).Length() > 1e-5 {
				t.Fatal("anchor", c.Screen(w), p)
			}
		}
		if reference != 0 && math.Abs(c.Zoom()-reference) > 1e-8 {
			t.Fatal(hz, c.Zoom(), reference)
		}
		reference = c.Zoom()
		c.Fit(e.Rect{0, 0, 200, 100}, time.Second, start)
		c.Advance(start.Add(time.Second/2), false)
		c.Stop()
		if c.Advance(start.Add(time.Second), false) {
			t.Fatal("interrupted")
		}
	}
}
