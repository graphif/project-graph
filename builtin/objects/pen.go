package objects

import (
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
)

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
