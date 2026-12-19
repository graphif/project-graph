package objects

import (
	"encoding/json"
	"fmt"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

func hitInk(o g.Object, point g.Point) bool {
	var points []g.Point
	if json.Unmarshal(o.Properties["points"], &points) != nil {
		return false
	}
	local := point.Sub(g.Point{X: o.Bounds[0], Y: o.Bounds[1]})
	for i := 1; i < len(points); i++ {
		if r.Distance(local, points[i-1], points[i]) <= o.Properties.Number("strokeWidth", 5)/2+3 {
			return true
		}
	}
	return false
}
func resizeInk(o g.Object, box g.Rect) (g.Rect, error) {
	var points []g.Point
	if err := json.Unmarshal(o.Properties["points"], &points); err != nil {
		return box, err
	}
	if o.Bounds[2] <= 0 || o.Bounds[3] <= 0 {
		return box, fmt.Errorf("笔迹尺寸无效")
	}
	for i := range points {
		points[i].X *= box[2] / o.Bounds[2]
		points[i].Y *= box[3] / o.Bounds[3]
	}
	return box, o.Properties.Put("points", points)
}

type pen struct {
	v   *e.View
	rev uint64
}

func beginPen(v *e.View, pt g.Point) (e.Interaction, error) {
	v.Stroke = []g.Point{pt}
	return &pen{v, v.Doc.Revision()}, nil
}
func (p *pen) Move(pt g.Point) {
	pts := p.v.Stroke
	if pt.Sub(pts[len(pts)-1]).Length()*p.v.Camera.Zoom() > .7 {
		p.v.Stroke = append(pts, pt)
	}
}
func (p *pen) Cancel() { p.v.Stroke = nil }
func (p *pen) Commit(pt g.Point) error {
	defer p.Cancel()
	p.Move(pt)
	pts := p.v.Stroke
	if len(pts) < 2 {
		return nil
	}
	box := g.Between(pts[0], pts[1])
	for _, point := range pts[2:] {
		box = box.Union(g.Between(point, point))
	}
	o, err := p.v.Catalog.Types.Create(Ink, pts[0])
	if err != nil {
		return err
	}
	o.Bounds = box.Expand(3)
	for i := range pts {
		pts[i] = pts[i].Sub(g.Point{X: o.Bounds[0], Y: o.Bounds[1]})
	}
	if err := o.Properties.Put("points", pts); err != nil {
		return err
	}
	return p.v.Doc.Apply(p.rev, true, func(tx *g.Tx) error { return tx.Insert(o) })
}
