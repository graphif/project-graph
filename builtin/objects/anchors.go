package objects

import (
	"encoding/json"
	"math"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
)

var portKeys = [2]string{"sourcePort", "targetPort"}
var anchorKeys = [2]string{"sourceAnchor", "targetAnchor"}

var PortOptions = []struct {
	Side, Label, Key string
	Icons            [3]string
}{
	{"up", "向上", "8", [3]string{"from-up", "to-up", "up"}},
	{"left", "向左", "4", [3]string{"from-left", "to-left", "left"}},
	{"auto", "自动定位", "5", [3]string{"square-dot", "square-dot", "center"}},
	{"right", "向右", "6", [3]string{"from-right", "to-right", "right"}},
	{"down", "向下", "2", [3]string{"from-down", "to-down", "down"}},
}

func PortCommand(index int, side string) g.ID {
	return g.ID("prg:edge." + [3]string{"source", "target", "endpoint"}[index] + "-" + side)
}

func preciseAnchor(kind g.ID) bool {
	return kind == Image || kind == "prg:node.reference"
}

func trackBounds(node g.Object) g.Rect {
	if node.Type == Section {
		return node.Bounds.Expand(15)
	}
	return node.Bounds
}

// Both entering and leaving a rectangle can be described by a ray from the
// inside sample to the outside sample. Compare exit times, preferring Y on ties.
func crossingSide(box g.Rect, inside, outside g.Point) string {
	if !box.Contains(inside) || box.Contains(outside) {
		return ""
	}
	dx, dy := outside.X-inside.X, outside.Y-inside.Y
	tx, ty := math.Inf(1), math.Inf(1)
	horizontal, vertical := "left", "up"
	if dx < 0 {
		tx = (box[0] - inside.X) / dx
	} else if dx > 0 {
		tx = (box[0] + box[2] - inside.X) / dx
		horizontal = "right"
	}
	if dy < 0 {
		ty = (box[1] - inside.Y) / dy
	} else if dy > 0 {
		ty = (box[1] + box[3] - inside.Y) / dy
		vertical = "down"
	}
	if ty <= tx {
		return vertical
	}
	return horizontal
}

func lastEntry(node g.Object, track []g.Point) string {
	box := trackBounds(node)
	for i := len(track) - 1; i > 0; i-- {
		if side := crossingSide(box, track[i], track[i-1]); side != "" {
			return side
		}
	}
	return ""
}

func lastExit(v *e.View, sources []string, track []g.Point) string {
	last := 0
	side := ""
	for _, id := range sources {
		node := v.Scene.Nodes.Get(id)
		if node == nil {
			continue
		}
		box := trackBounds(node.Object)
		for i := len(track) - 1; i >= max(1, last); i-- {
			if dir := crossingSide(box, track[i-1], track[i]); dir != "" {
				last, side = i, dir
				break
			}
		}
	}
	return side
}

func traceAnchors(v *e.View, plan *e.Plan, track []g.Point) g.Props {
	blank := plan.To == ""
	if len(track) < 2 || len(plan.From) == 0 || blank && v.Behavior.FreeNewEndpoints {
		return nil
	}
	p := g.Props{}
	src := v.Scene.Nodes.Get(plan.From[0])
	if len(plan.From) == 1 && src != nil && preciseAnchor(src.Object.Type) {
		storeAnchor(p, 0, src.Bounds, track[0])
	} else if !v.Behavior.FreeEndpoints {
		if dir := lastExit(v, plan.From, track); dir != "" {
			p.Set("sourcePort", dir)
			if blank {
				p.Set("targetPort", opposite(dir))
			}
		}
	}
	if target := v.Scene.Nodes.Get(plan.To); target != nil {
		if preciseAnchor(target.Object.Type) {
			storeAnchor(p, 1, target.Bounds, plan.At)
		} else if !v.Behavior.FreeEndpoints {
			if dir := lastEntry(target.Object, track); dir != "" {
				p.Set("targetPort", dir)
			}
		}
	}
	return p
}

func opposite(side string) string {
	switch side {
	case "up":
		return "down"
	case "down":
		return "up"
	case "left":
		return "right"
	case "right":
		return "left"
	}
	return "auto"
}

func storeAnchor(p g.Props, index int, box g.Rect, at g.Point) {
	if box[2] <= 0 || box[3] <= 0 {
		return
	}
	x := min(1, max(0, (at.X-box[0])/box[2]))
	y := min(1, max(0, (at.Y-box[1])/box[3]))
	setPort(p, index, "auto")
	p.Put(anchorKeys[index], [2]float64{x, y})
}

func relativeAnchor(p g.Props, key string) (g.Point, bool) {
	var values []float64
	raw := p[key]
	if raw == nil || json.Unmarshal(raw, &values) != nil || len(values) != 2 {
		return g.Point{}, false
	}
	point := g.Point{X: values[0], Y: values[1]}
	return point, (g.Rect{0, 0, 1, 1}).Contains(point)
}

func anchorAt(p g.Props, index int, box g.Rect) (g.Point, bool) {
	rate, ok := relativeAnchor(p, anchorKeys[index])
	if !ok {
		return g.Point{}, false
	}
	return g.Point{X: box[0] + rate.X*box[2], Y: box[1] + rate.Y*box[3]}, true
}

func setPort(p g.Props, index int, side string) {
	if p.String("endpoint") == "down" && p["sourcePort"] == nil && p["targetPort"] == nil {
		p.Set("sourcePort", "down")
		p.Set("targetPort", "down")
	}
	delete(p, "endpoint")
	delete(p, anchorKeys[index])
	p.Set(portKeys[index], side)
}

func moveAnchor(edge *g.Object, index int, node g.Object, at g.Point, track []g.Point, automatic bool) {
	if preciseAnchor(node.Type) {
		storeAnchor(edge.Properties, index, node.Bounds, at)
		return
	}
	side := "auto"
	if automatic {
		side = lastEntry(node, track)
		if side == "" && node.ID == edge.Ends[index] {
			// Dragging a handle within the node never crosses the outline.
			// The outer band chooses a side, and dropping at center resets it.
			box := node.Bounds
			delta := at.Sub(box.Center())
			x, y := delta.X/max(1, box[2]), delta.Y/max(1, box[3])
			if max(math.Abs(x), math.Abs(y)) > .15 {
				side = crossingSide(box, box.Center(), box.Center().Add(delta.Mul(4)))
			}
		}
	}
	if side == "" {
		side = "auto"
	}
	setPort(edge.Properties, index, side)
}
