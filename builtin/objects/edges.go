package objects

import (
	"encoding/json"
	"maps"
	"math"

	g "github.com/graphif/project-graph/internal/graph"
)

func Controls(o g.Object) []g.Point {
	var points []g.Point
	if raw := o.Properties["controls"]; raw != nil && json.Unmarshal(raw, &points) == nil && len(points) <= 256 {
		return points
	}
	return nil
}
func edgeDirections(o g.Object, a, b g.Rect) (g.Point, g.Point) {
	p := o.Properties
	source, target := p.String("sourcePort"), p.String("targetPort")
	if source == "" && target == "" && p.String("endpoint") == "down" {
		source, target = "down", "down"
	}
	start, end := a.Center(), b.Center()
	from, to := anchorReference(p, 1, b, target), anchorReference(p, 0, a, source)
	if p.String("route") == "spline" {
		if points := Controls(o); len(points) > 0 {
			from, to = points[0], points[len(points)-1]
		}
	}
	return portDirection(source, start, from), portDirection(target, end, to)
}

func anchorReference(p g.Props, index int, box g.Rect, side string) g.Point {
	if exact, ok := anchorAt(p, index, box); ok {
		return exact
	}
	center := box.Center()
	dir := portDirection(side, g.Point{}, g.Point{})
	return center.Add(g.Point{X: .49 * dir.X * box[2], Y: .49 * dir.Y * box[3]})
}

// Resolve the normal of automatic rectangle ports on the current frame only.
// Moving either node can change which side the center line intersects.
func prepareRoute(edge, source, target g.Object, start, end g.Point) (g.Object, g.Point, g.Point) {
	p := edge.Properties
	points := [2]g.Point{start, end}
	route := p.String("route")
	copied := false
	if source.Type == Text && p["strokeWidth"] == nil && source.Properties.Number("fontSize", 32) != 32 {
		edge.Properties = maps.Clone(p)
		copied = true
		edge.Properties.Put("strokeWidth", source.Properties.Number("fontSize", 32)/16)
	}
	for i, node := range [2]g.Object{source, target} {
		if preciseAnchor(node.Type) {
			if exact, ok := anchorAt(p, i, node.Bounds); ok {
				points[i] = exact
				continue
			}
		}
		if node.Type == Point || route != "curve" && route != "orthogonal" {
			continue
		}
		dir := p.String(portKeys[i])
		if dir != "" && dir != "auto" {
			continue
		}
		center := node.Bounds.Center()
		normal := crossingSide(node.Bounds, center, center.Add(points[i].Sub(center).Mul(2)))
		if normal != "" {
			if !copied {
				edge.Properties = maps.Clone(p)
				copied = true
			}
			edge.Properties.Set(portKeys[i], normal)
		}
	}
	return edge, points[0], points[1]
}

func portDirection(direction string, center, fallback g.Point) g.Point {
	switch direction {
	case "up":
		center.Y--
	case "down":
		center.Y++
	case "left":
		center.X--
	case "right":
		center.X++
	default:
		return fallback
	}
	return center
}
func edgeEnvelope(o g.Object, box g.Rect) g.Rect {
	switch o.Properties.String("route") {
	case "arc":
		h := math.Abs(o.Properties.Number("offset", 0))
		return box.Expand(h)
	case "spline":
		for _, pt := range Controls(o) {
			box = box.Union(g.Rect{pt.X, pt.Y, 0, 0})
		}
		return box.Expand(max(box[2], box[3]) * .25)
	}
	// Two parallel, outward normals can put the middle of the curve
	// three eighths of a chord beyond the nodes' bounding box.
	if side := o.Properties.String("sourcePort"); side != "" && side == o.Properties.String("targetPort") {
		return box.Expand(.25 * math.Hypot(box[2], box[3]))
	}
	return box
}
