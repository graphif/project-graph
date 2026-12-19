package presentation

import (
	"math"

	"github.com/graphif/project-graph/builtin/objects"
	r "github.com/graphif/project-graph/internal/render"
)

func circularArc(out []r.Point, a, b r.Point, offset float64, n int) []r.Point {
	chord := b.Sub(a)
	length := chord.Length()
	if length < 1e-6 || math.Abs(offset) < 1e-6 {
		return append(out, b)
	}
	normal := r.Point{X: -chord.Y / length, Y: chord.X / length}
	// The sagitta fixes both the center on the perpendicular bisector and the signed sweep.
	center := a.Add(chord.Mul(.5)).Add(normal.Mul(offset/2 - length*length/(8*offset)))
	radial := a.Sub(center)
	sweep := -4 * math.Atan(2*offset/length)
	n += n % 2
	for i := 1; i < n; i++ {
		sin, cos := math.Sincos(sweep * float64(i) / float64(n))
		out = append(out, center.Add(r.Point{X: radial.X*cos - radial.Y*sin, Y: radial.X*sin + radial.Y*cos}))
	}
	return append(out, b)
}

func spline(out []r.Point, a, b r.Point, o r.Object, n int) []r.Point {
	points := objects.Controls(o)
	if len(points) == 0 {
		chord := b.Sub(a)
		bend := r.Point{X: -chord.Y * .12, Y: chord.X * .12}
		points = []r.Point{a.Add(chord.Mul(.33)).Add(bend), a.Add(chord.Mul(.67)).Sub(bend)}
	}
	alpha := min(1, max(0, o.Properties.Number("alpha", .5)))
	tension := min(1, max(0, o.Properties.Number("tension", 0)))
	nodes := make([]r.Point, len(points)+4)
	copy(nodes[2:], points)
	nodes[0], nodes[1] = a.Mul(2).Sub(points[0]), a
	nodes[len(nodes)-2], nodes[len(nodes)-1] = b, b.Mul(2).Sub(points[len(points)-1])
	tangent := func(p, q, rp r.Point) r.Point {
		left := math.Pow(max(1e-6, q.Sub(p).Length()), alpha)
		right := math.Pow(max(1e-6, rp.Sub(q).Length()), alpha)
		return q.Sub(p).Mul(right / left).Add(rp.Sub(q).Mul(left / right)).Mul((1 - tension) / (left + right))
	}
	samples := max(4, n/2)
	for i := 1; i < len(nodes)-2; i++ {
		start, end := nodes[i], nodes[i+1]
		length := math.Pow(max(1e-6, end.Sub(start).Length()), alpha)
		first := tangent(nodes[i-1], start, end).Mul(length)
		last := tangent(start, end, nodes[i+2]).Mul(length)
		for j := 1; j < samples; j++ {
			t := float64(j) / float64(samples)
			u := 1 - t
			point := start.Add(end.Sub(start).Mul(t * t * (3 - 2*t))).Add(first.Mul(t * u * u)).Sub(last.Mul(t * t * u))
			out = append(out, point)
		}
		out = append(out, end)
	}
	return out
}
