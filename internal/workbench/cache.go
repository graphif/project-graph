package workbench

import (
	"maps"
	"math"

	"github.com/egoist/mygo/ui"
	g "github.com/graphif/project-graph/internal/graph"
)

// A translation can reuse a native texture until the viewport reaches its padded boundary.
type sceneCache struct {
	texture          *ui.Canvas
	width, height    int
	center           g.Point
	margin           float64
	dpi              float32
	recording, valid bool
	key              cacheKey
	selection        map[string]bool
}
type cacheKey struct {
	revision, types, generation uint64
	registry                    [4]uint64
	zoom                        float64
	dpi, width, height          float32
	grid                        bool
	readOnly                    bool
	theme                       *ui.Theme
}

func (a *Stage) Invalidate() { a.cache.valid = false; a.Canvas.Repaint() }
func (a *Stage) render(p *ui.Painter, b ui.Rect) {
	v := a.View
	c := &a.cache
	c.dpi = p.Scale()
	c.margin = 80
	z := v.Camera.Zoom()
	key := cacheKey{revision: v.Doc.Revision(), types: v.Catalog.Types.Version(), generation: v.Pipeline.Generation, registry: v.Catalog.Render.Versions(), zoom: z, dpi: c.dpi, width: b.W, height: b.H, grid: a.Grid}
	if a.theme != nil {
		key.theme = a.theme.Theme()
	}
	key.readOnly = v.ReadOnly
	width := int(math.Ceil((float64(b.W) + 2*c.margin) * float64(c.dpi)))
	height := int(math.Ceil((float64(b.H) + 2*c.margin) * float64(c.dpi)))
	if a.Direct || width <= 0 || height <= 0 || width*height > 8<<20 || v.Editing != "" || len(v.Stroke) > 0 || v.Animation != nil || len(v.Scene.Preview) > 0 || v.Gesture != nil && !v.Gesture.Pan && v.Gesture.Dragging || v.Camera.Moving() {
		a.Generated++
		a.drawing.paint(p, b)
		return
	}
	offset := c.center.Sub(v.Camera.Center).Mul(z)
	if !c.valid || c.key != key || !maps.Equal(c.selection, v.Selection) || math.Abs(offset.X) > c.margin-2 || math.Abs(offset.Y) > c.margin-2 {
		if c.texture == nil || c.width != width || c.height != height {
			c.texture = ui.NewCanvas(width, height)
			c.width = width
			c.height = height
		}
		c.center = v.Camera.Center
		c.key = key
		c.selection = maps.Clone(v.Selection)
		c.recording = true
		a.Generated++
		c.texture.Draw(p, func(cp *ui.Painter) {
			cp.Transform(ui.Matrix{A: c.dpi, D: c.dpi}, func() { a.drawing.paint(cp, ui.Rect{X: float32(c.margin), Y: float32(c.margin), W: b.W, H: b.H}) })
		})
		c.recording = false
		c.valid = true
		offset = g.Point{}
	}
	// Keep the destination pixel-aligned. Fractional motion belongs in the source UVs.
	source := ui.Rect{X: float32(c.margin-offset.X) * c.dpi, Y: float32(c.margin-offset.Y) * c.dpi, W: b.W * c.dpi, H: b.H * c.dpi}
	p.ImageRegion(c.texture.Bitmap(), source, b)
}
