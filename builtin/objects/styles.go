package objects

import (
	"context"
	"math"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

const lineStyle g.ID = "prg:line-style"

type styleChoice struct {
	Value, Title, Icon, Key string
}

type styleGroup struct {
	Name, Title, Icon, Field string
	Capability               g.ID
	Choices                  []styleChoice
}

func (group styleGroup) Command(value string) g.ID {
	return g.ID("prg:" + group.Name + "." + value)
}

func (group styleGroup) When() string {
	return "hasCapability('" + string(group.Capability) + "')"
}

var borders = []styleChoice{
	{"solid", "实线", "square", ""},
	{"dashed", "虚线", "square-dashed", ""},
	{"none", "无边框", "slash", ""},
}

// The same choices supply the command palette, shortcut registry and menus.
var StyleGroups = []styleGroup{
	{"text.border", "文本节点边框样式", "square-dashed", "borderStyle", e.WidthMode, borders},
	{"section.border", "分组框边框样式", "square-dashed", "borderStyle", e.Container, borders},
	{"edge.line", "线条类型", "line", "lineType", lineStyle, []styleChoice{
		{"solid", "实线", "separator", "shift+t e s"},
		{"dashed", "虚线", "dots", "shift+t e d"},
		{"double", "双实线", "double", "shift+t e b"},
	}},
	{"edge.arrow", "箭头类型", "right", "arrowType", lineStyle, []styleChoice{
		{"default", "默认箭头", "right", "shift+a e d"},
		{"hollow-triangle", "空心三角", "triangle", "shift+a e h t"},
		{"filled-triangle", "实心三角", "play", "shift+a e f t"},
		{"hollow-diamond", "空心菱形", "diamond", "shift+a e h d"},
		{"filled-diamond", "实心菱形", "gem", "shift+a e f d"},
	}},
}

// Keep the incoming port fixed when there is a single parent. With several
// incoming edges the center is the only unambiguous anchor.
func fontAnchor(tx *g.Tx, id string) g.Point {
	center := g.Point{X: .5, Y: .5}
	anchor := center
	found := false
	for _, key := range tx.Related(id) {
		link, ok := tx.Get(key)
		if !ok || len(link.Ends) != 2 || link.Ends[1] != id {
			continue
		}
		if found {
			return center
		}
		found = true
		dir := portDirection(link.Properties.String("targetPort"), g.Point{}, g.Point{})
		anchor = center.Add(dir.Mul(.5))
	}
	return anchor
}

func resizeFont(step int) handler {
	return func(ctx context.Context, in p.Invocation, args p.Args) error {
		t := e.From(in)
		return each(e.WidthMode, func(o *g.Object, _ p.Args) error {
			font := max(6, min(512, o.Properties.Number("fontSize", 32)))
			// Reconstruct the half-octave before rounding so 32 → 45 → 64
			// and the inverse follow the same steps.
			level := math.Round(2 * math.Log2(font/32))
			base := 32 * math.Exp2(level/2)
			if math.Floor(base) == font {
				font = base
			}
			next := math.Floor(font*math.Exp2(float64(step)/2) + 1e-8)
			if err := o.Properties.Put("fontSize", max(6, min(512, next))); err != nil {
				return err
			}
			def, ok := t.View.Catalog.Types.Resolve(o.Type)
			if ok && def.Measure != nil {
				old := o.Bounds
				o.Bounds = def.Measure(*o)
				if o.Properties.Number("width", 0) <= 0 {
					anchor := fontAnchor(t.Tx, o.ID)
					o.Bounds[0] += (old[2] - o.Bounds[2]) * anchor.X
					o.Bounds[1] += (old[3] - o.Bounds[3]) * anchor.Y
				}
			}
			return nil
		})(ctx, in, args)
	}
}

// Align a side or a midpoint of each selected root to the selection bounds.
// Descendants follow their parent once, including when also selected.
func align(axis int, fraction float64) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		roots, bounds := movableRoots(t, in.Selection)
		if len(roots) < 2 {
			return nil
		}
		anchor := func(box g.Rect) float64 { return box[axis] + fraction*box[axis+2] }
		for _, o := range roots {
			if delta := anchor(bounds) - anchor(o.Bounds); delta != 0 {
				shift := g.Point{X: delta}
				if axis == 1 {
					shift = g.Point{Y: delta}
				}
				moveFamily(t, o, shift)
			}
		}
		return ctx.Err()
	}
}
