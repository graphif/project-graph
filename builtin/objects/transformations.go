package objects

import (
	"context"
	"fmt"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func (s *shortcuts) transformations() {
	const many = "prg:selection.connectable >= 2"
	s.edit("prg:connect.all", "全连接选中节点", "link", "- - a l l", many, connectBatch(-1))
	s.edit("prg:connect.right", "从左到右串联", "link", "- - r i g h t", many, connectBatch(0))
	s.edit("prg:connect.down", "从上到下串联", "link", "- - d o w n", many, connectBatch(1))
	s.edit("prg:connect.undirected", "创建多目标无向边", "link", "shift+g", many, func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		var ids []string
		for _, o := range selectedObjects(t, in.Selection, e.Connectable) {
			ids = append(ids, o.ID)
		}
		if len(ids) < 2 {
			return fmt.Errorf("请选择至少两个可连接的节点")
		}
		t.Plan = &e.Plan{From: ids[:len(ids)-1], To: ids[len(ids)-1]}
		return connect(ctx, in, p.Args{"preset": "prg:create.multi-target"})
	})
	s.edit("prg:edge.to-arc", "普通连线转圆弧", "route", "e t a", "prg:selection.adjustable-edges > 0", convertEdge(Arc))
	s.edit("prg:edge.to-undirected", "普通连线转无向边", "route", "e t u", "prg:selection.adjustable-edges > 0", convertEdge(Multiple))
	s.edit("prg:edge.to-line", "无向边转普通连线", "route", "u t e", "prg:selection.type == 'prg:edge.multi-target'", convertEdge(Line))
	s.bind("prg:graph.edge.reverse", "mod+t", canvasFocus, "toggle", false)
}

func selectedObjects(t *e.Target, ids []string, cap g.ID) []g.Object {
	var nodes []g.Object
	for _, id := range ids {
		if o, ok := t.Tx.Get(id); ok && t.View.Catalog.Types.Can(o, cap) && !protected(t.View, o) {
			nodes = append(nodes, o)
		}
	}
	return nodes
}

func connectBatch(axis int) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		nodes := selectedObjects(t, in.Selection, e.Connectable)
		if axis >= 0 {
			orderByPosition(nodes, axis)
		}
		// Index existing destinations before inserting any links. Related also scans pending writes.
		existing := map[[2]string]bool{}
		for _, o := range nodes {
			for _, id := range t.Tx.Related(o.ID) {
				edge, _ := t.Tx.Get(id)
				if len(edge.Ends) > 1 && edge.Ends[0] == o.ID {
					for _, dest := range edge.Ends[1:] {
						existing[[2]string{o.ID, dest}] = true
					}
				}
			}
		}
		for i, src := range nodes {
			targets := nodes
			if axis >= 0 {
				targets = nodes[i+1 : min(i+2, len(nodes))]
			}
			for _, dst := range targets {
				if err := ctx.Err(); err != nil {
					return err
				}
				if src.ID == dst.ID || existing[[2]string{src.ID, dst.ID}] {
					continue
				}
				edge, err := t.View.Relation("prg:create.line", &e.Plan{}, src, dst)
				if err != nil {
					return err
				}
				if err := checkPorts(t.View.Catalog.Types, src, dst, edge); err != nil {
					return err
				}
				if err := t.Tx.Insert(edge); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

func convertEdge(kind g.ID) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		for _, o := range selectedObjects(t, in.Selection, lineStyle) {
			if kind == Line && o.Type != Multiple || kind != Line && o.Type != Line {
				continue
			}
			o.Type = kind
			switch kind {
			case Arc:
				o.Properties.Set("route", "arc")
			case Multiple:
				o.Properties.Set("arrow", "none")
				o.Properties.Set("route", "line")
			case Line:
				o.Properties.Set("arrow", "end")
				o.Properties.Set("route", "curve")
				for _, target := range o.Ends[2:] {
					link := o.Clone()
					link.ID = g.NewID()
					link.Ends = []string{o.Ends[0], target}
					if err := t.Tx.Insert(link); err != nil {
						return err
					}
				}
				o.Ends = o.Ends[:2]
			}
			t.Tx.Put(o)
		}
		return ctx.Err()
	}
}
