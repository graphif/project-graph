package editor

import (
	"math"
	"time"

	"github.com/graphif/project-graph/internal/graph"
)

type Point = graph.Point
type Rect = graph.Rect
type ID = graph.ID

type Camera struct {
	Center, Size               Point
	Response, Step             float64
	logScale, target, velocity float64
	anchor, world              Point
	last                       time.Time
	focus                      *flight
}
type flight struct {
	from, to       Point
	start          time.Time
	initial, final float64
	duration       time.Duration
}

func (c *Camera) Zoom() float64        { return math.Exp(c.logScale) }
func (c *Camera) Moving() bool         { return c.focus != nil || c.target != c.logScale || c.velocity != 0 }
func (c *Camera) Screen(p Point) Point { return p.Sub(c.Center).Mul(c.Zoom()).Add(c.Size.Mul(.5)) }
func (c *Camera) World(p Point) Point  { return p.Sub(c.Size.Mul(.5)).Mul(1 / c.Zoom()).Add(c.Center) }
func (c *Camera) Visible() Rect        { return graph.Between(c.World(Point{}), c.World(c.Size)) }
func (c *Camera) Stop() {
	c.target = c.logScale
	c.velocity = 0
	c.last = time.Time{}
	c.focus = nil
}
func (c *Camera) Set(pos Point, zoom float64) {
	c.Center = pos
	c.logScale = math.Log(max(.00001, min(zoom, 128)))
	c.Stop()
}
func (c *Camera) Pan(delta Point) { c.Stop(); c.Center = c.Center.Sub(delta.Mul(1 / c.Zoom())) }
func (c *Camera) Wheel(p Point, ticks float64, now time.Time) {
	c.Advance(now, false)
	c.focus = nil
	c.last = now
	c.anchor = p
	c.world = c.World(p)
	step := c.Step
	if step <= 1 {
		step = 1.15
	}
	c.target = max(math.Log(.00001), min(math.Log(128), c.target+math.Log(step)*ticks))
}
func (c *Camera) Fit(r Rect, duration time.Duration, now time.Time) {
	zoom := min(max(1, c.Size.X-96)/max(1, r[2]), max(1, c.Size.Y-96)/max(1, r[3]), 2)
	c.Stop()
	c.focus = &flight{from: c.Center, to: r.Center(), start: now, initial: c.logScale, final: math.Log(max(.00001, zoom)), duration: duration}
}
func (c *Camera) Advance(now time.Time, reduce bool) bool {
	if f := c.focus; f != nil {
		if reduce || f.duration <= 0 || now.Sub(f.start) >= f.duration {
			c.Center = f.to
			c.logScale = f.final
			c.Stop()
			return false
		}
		progress := 1 - math.Pow(1-max(0, float64(now.Sub(f.start))/float64(f.duration)), 3)
		c.Center = f.from.Add(f.to.Sub(f.from).Mul(progress))
		c.logScale = f.initial + (f.final-f.initial)*progress
		return true
	}
	if c.logScale == c.target && c.velocity == 0 {
		return false
	}
	dt := max(0, now.Sub(c.last).Seconds())
	if c.last.IsZero() {
		dt = 0
	}
	c.last = now
	response := c.Response
	if response <= 0 {
		response = .12
	}
	omega := 4.744 / response
	offset := c.logScale - c.target
	step := (c.velocity + omega*offset) * dt
	decay := math.Exp(-omega * dt)
	c.logScale = c.target + (offset+step)*decay
	c.velocity = (c.velocity - omega*step) * decay
	if reduce || math.Abs(c.logScale-c.target) < 1e-5 && math.Abs(c.velocity) < 1e-4 {
		c.logScale = c.target
		c.Stop()
	}
	c.Center = c.world.Sub(c.anchor.Sub(c.Size.Mul(.5)).Mul(1 / c.Zoom()))
	return !c.last.IsZero()
}
