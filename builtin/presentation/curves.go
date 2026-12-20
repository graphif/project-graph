package presentation

import (
	"math"

	"github.com/graphif/project-graph/builtin/objects"
	r "github.com/graphif/project-graph/internal/render"
)

func normal(side string, fallback r.Point) r.Point {
	switch side {
	case "left":
		return r.Point{X: -1}
	case "right":
		return r.Point{X: 1}
	case "up":
		return r.Point{Y: -1}
	case "down":
		return r.Point{Y: 1}
	}
	return fallback.Mul(1 / max(fallback.Length(), 1e-9))
}

func symmetricCurve(out []r.Point, a, b r.Point, o r.Object, count int) []r.Point {
	chord := b.Sub(a)
	start := normal(o.Properties.String("sourcePort"), chord)
	end := normal(o.Properties.String("targetPort"), a.Sub(b))
	tip:=b
	// The straight portion hidden by the decoration still belongs to the
	// hit path. Begin bending only once the curve clears its outline.
	arrow:=o.Properties.String("arrow")
	if arrow!="none" {
		size:=8*o.Properties.Number("strokeWidth",2)
		clearance:=min(size*.5,chord.Length()/3)
		switch o.Properties.String("arrowType") {
		case "hollow-diamond","filled-diamond":
			a=a.Add(start.Mul(min(size*2.4,chord.Length()/3)))
			out=append(out,a)
			clearance=0
		case "hollow-triangle","filled-triangle":
			clearance=min(size*1.8,chord.Length()/3)
		}
		if clearance>0 {
			if arrow=="start" || arrow=="both" {a=a.Add(start.Mul(clearance));out=append(out,a)}
			if arrow!="start" {b=b.Add(end.Mul(clearance))}
		}
	}
	chord=b.Sub(a)
	// When an endpoint faces the other node, its handle must fit in half
	// the projected clearance. Outward-facing handles use half the chord.
	reach := chord.Length() / 2
	for _, direction := range [2]r.Point{start, end.Mul(-1)} {
		if distance := chord.X*direction.X + chord.Y*direction.Y; distance > 0 {
			reach = min(reach, distance/2)
		}
	}
	if reach < 1e-8 || start == end.Mul(-1) && start.X*chord.Y == start.Y*chord.X && start.X*chord.X+start.Y*chord.Y > 0 {
		return append(out, tip)
	}
	count += count % 2
	// Keep the endpoint tangents exact for arrowheads and handle hits.
	lead := min(.5, reach/float64(count))
	out = append(out, a.Add(start.Mul(lead)))
	for i := 1; i < count; i++ {
		t := float64(i) / float64(count)
		u := 1 - t
		offset := start.Mul(u).Add(end.Mul(t)).Mul(3 * t * u * reach)
		out = append(out, a.Add(chord.Mul(t*t*(3-2*t))).Add(offset))
	}
	out=append(out,b.Add(end.Mul(lead)))
	return append(out,tip)
}

func orthogonal(out []r.Point, a, b r.Point, o r.Object) []r.Point {
	delta := b.Sub(a)
	axis := r.Point{X: math.Copysign(1, delta.X)}
	if math.Abs(delta.Y) > math.Abs(delta.X) {
		axis = r.Point{Y: math.Copysign(1, delta.Y)}
	}
	start := normal(o.Properties.String("sourcePort"), axis)
	end := normal(o.Properties.String("targetPort"), axis.Mul(-1))
	step := min(40., delta.Length()/4)
	from, to := a.Add(start.Mul(step)), b.Add(end.Mul(step))
	add := func(p r.Point) {
		if out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	add(from)
	switch {
	case start.X == 0 && end.X == 0:
		y := (from.Y + to.Y) / 2
		if start == end {
			y = from.Y + start.Y*max(0, start.Y*(to.Y-from.Y))
		}
		add(r.Point{X: from.X, Y: y})
		add(r.Point{X: to.X, Y: y})
	case start.Y == 0 && end.Y == 0:
		x := (from.X + to.X) / 2
		if start == end {
			x = from.X + start.X*max(0, start.X*(to.X-from.X))
		}
		add(r.Point{X: x, Y: from.Y})
		add(r.Point{X: x, Y: to.Y})
	case start.X != 0:
		add(r.Point{X: to.X, Y: from.Y})
	default:
		add(r.Point{X: from.X, Y: to.Y})
	}
	add(to)
	add(b)
	return out
}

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
