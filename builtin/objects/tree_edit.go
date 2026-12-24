package objects

import (
	"context"
	"fmt"
	"slices"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

func treeRootLayout(ctx context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	var roots []string
	visited := map[string]bool{}
	for _, node := range selectedObjects(t, in.Selection, e.Connectable) {
		id := node.ID
		for !visited[id] {
			visited[id] = true
			parent := ""
			for _, key := range t.Tx.Related(id) {
				edge, _ := t.Tx.Get(key)
				if len(edge.Ends) == 2 && edge.Ends[1] == id && edge.Type != Multiple {
					parent = edge.Ends[0]
					break
				}
			}
			if parent == "" {
				roots = append(roots, id)
				break
			}
			id = parent
		}
	}
	if len(roots) == 0 {
		return fmt.Errorf("没有找到树根，请指定选中节点为根")
	}
	in.Selection = roots
	return tree(t.View.Direction)(ctx, in, args)
}

func graftNode(ctx context.Context, in p.Invocation, _ p.Args) error {
	t := e.From(in)
	v := t.View
	nodes := selectedObjects(t, in.Selection, e.Connectable)
	if len(nodes) != 1 {
		return fmt.Errorf("请选择一个可连接节点")
	}
	node := nodes[0]
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	var links []g.Object
	var path []g.Point
	for _, entry := range v.Scene.Edges.Query(node.Bounds, nil) {
		edge, ok := t.Tx.Get(entry.Object.ID)
		if !ok || edge.Type != Line || slices.Contains(edge.Ends, node.ID) || protected(v, edge) {
			continue
		}
		path = v.Scene.Route(edge, 1, router, r.Full, path[:0])
		for i := 1; i < len(path); i++ {
			segment := cutter{start: path[i-1]}
			if segment.crosses(node, path[i]) {
				links = append(links, edge)
				break
			}
		}
	}
	if len(links) == 0 {
		return fmt.Errorf("请把节点放在要接入的普通连线上")
	}
	parent, _ := t.Tx.Get(links[0].Ends[0])
	incoming := links[0].Clone()
	incoming.ID = g.NewID()
	incoming.Ends[1] = node.ID
	setPort(incoming.Properties, 1, "auto")
	delete(incoming.Properties, "text")
	if err := validateConnection(v.Catalog.Types, t.Tx, parent, node, incoming); err != nil {
		return err
	}
	if err := t.Tx.Insert(incoming); err != nil {
		return err
	}
	for _, edge := range links {
		if edge.Ends[0] != parent.ID {
			return fmt.Errorf("经过节点的连线需要来自同一节点")
		}
		target, _ := t.Tx.Get(edge.Ends[1])
		edge.Ends[0] = node.ID
		setPort(edge.Properties, 0, "auto")
		if err := validateConnection(v.Catalog.Types, t.Tx, node, target, edge); err != nil {
			return err
		}
		t.Tx.Put(edge)
	}
	return ctx.Err()
}

func detachNode(ctx context.Context, in p.Invocation, _ p.Args) error {
	t := e.From(in)
	nodes := selectedObjects(t, in.Selection, e.Connectable)
	if len(nodes) != 1 {
		return fmt.Errorf("请选择一个可连接节点")
	}
	node := nodes[0]
	var incoming, outgoing []g.Object
	for _, id := range t.Tx.Related(node.ID) {
		edge, _ := t.Tx.Get(id)
		if edge.Type != Line {
			continue
		}
		if protected(t.View, edge) {
			return fmt.Errorf("关联连线已锁定")
		}
		if edge.Ends[0] == node.ID {
			outgoing = append(outgoing, edge)
		} else {
			incoming = append(incoming, edge)
		}
		t.Tx.Delete(id)
	}
	if len(incoming)+len(outgoing) == 0 {
		return nil
	}
	for _, inEdge := range incoming {
		parent, _ := t.Tx.Get(inEdge.Ends[0])
		existing := map[string]bool{}
		for _, id := range t.Tx.Related(parent.ID) {
			edge, _ := t.Tx.Get(id)
			if len(edge.Ends) > 1 && edge.Ends[0] == parent.ID {
				for _, dst := range edge.Ends[1:] {
					existing[dst] = true
				}
			}
		}
		for _, outEdge := range outgoing {
			target, _ := t.Tx.Get(outEdge.Ends[1])
			if target.ID == parent.ID || existing[target.ID] {
				continue
			}
			edge := outEdge.Clone()
			edge.ID = g.NewID()
			edge.Ends[0] = parent.ID
			for _, field := range []string{portKeys[0], anchorKeys[0]} {
				delete(edge.Properties, field)
				if val := inEdge.Properties[field]; val != nil {
					edge.Properties[field] = val
				}
			}
			if err := checkPorts(t.View.Catalog.Types, parent, target, edge); err != nil {
				return err
			}
			if err := t.Tx.Insert(edge); err != nil {
				return err
			}
			existing[target.ID] = true
		}
	}
	moveFamily(t, node, g.Point{Y: -node.Bounds[3]})
	return ctx.Err()
}
