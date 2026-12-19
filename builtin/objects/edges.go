package objects

import (
	"encoding/json"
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
	start, end := a.Center(), b.Center()
	if o.Properties.String("sourcePort") != "" || o.Properties.String("targetPort") != "" {
		return portDirection(o.Properties.String("sourcePort"), start, end), portDirection(o.Properties.String("targetPort"), end, start)
	}
	if o.Properties.String("endpoint") == "down" {
		return start.Add(g.Point{Y: 1}), end.Add(g.Point{Y: 1})
	}
	if o.Properties.String("route") == "spline" {
		if points := Controls(o); len(points) > 0 {
			return points[0], points[len(points)-1]
		}
	}
	return end, start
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
	if o.Properties.String("endpoint") == "down" {
		box[3] += max(40, box[3]/2)
	}
	return box
}
