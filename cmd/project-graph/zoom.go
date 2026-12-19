package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type camera struct {
	value, target, velocity float64
	x, y, anchorX, anchorY  float64
	last                    time.Time
}

func (v *preview) scroll(ev ui.ScrollEvent) bool {
	if v.dragging || v.graph != nil {
		return true
	}
	r := v.canvas.Bounds()
	dx, dy := ev.Distance()
	if ev.Precise {
		v.zoom.stop()
		v.zoom.x -= float64(dx)
		v.zoom.y -= float64(dy)
	} else {
		v.zoom.aim(float64(ev.X-r.W/2), float64(ev.Y-r.H/2), -float64(dy)/40)
	}
	v.canvas.Repaint()
	return true
}

func (c *camera) stop() {
	c.target, c.velocity, c.last = c.value, 0, time.Time{}
}

func (c *camera) aim(x, y, steps float64) {
	c.anchorX, c.anchorY = x, y
	c.target = max(math.Log(0.25), min(math.Log(4), c.target+steps*math.Log(1.15)))
}

func (c *camera) advance(now time.Time, reduce bool) bool {
	if c.value == c.target && c.velocity == 0 {
		return false
	}
	previous := c.value
	dt := now.Sub(c.last).Seconds()
	if c.last.IsZero() {
		dt = 0
	}
	c.last = now
	const omega = 4.744 / 0.12
	offset := c.value - c.target
	decay := math.Exp(-omega * dt)
	step := (c.velocity + omega*offset) * dt
	c.value = c.target + (offset+step)*decay
	c.velocity = (c.velocity - omega*step) * decay
	if reduce || (math.Abs(c.value-c.target) < 1e-5 && math.Abs(c.velocity) < 1e-4) {
		c.value = c.target
		c.stop()
	}
	ratio := math.Exp(c.value - previous)
	c.x = c.anchorX - (c.anchorX-c.x)*ratio
	c.y = c.anchorY - (c.anchorY-c.y)*ratio
	return !c.last.IsZero()
}
