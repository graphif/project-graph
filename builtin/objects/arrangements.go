package objects

import (
	"cmp"
	"context"
	"math"
	"slices"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func (s *shortcuts) arrangements() {
	s.edit("prg:tree.layout", "从树根自动排列", "tree", "alt+shift+f", selectedNodes, treeRootLayout)
	s.edit("prg:tree.graft", "将节点接入经过它的连线", "link", "q e", "prg:selection.connectable == 1", graftNode)
	s.edit("prg:tree.detach", "摘除节点并重连前后节点", "cut", "q r", "prg:selection.connectable == 1", detachNode)
	const many = "prg:selection.alignable >= 2"
	s.edit("prg:layout.space-horizontal", "水平等间距分布", "align", "4 6 4 6", many, distribute(0, false))
	s.edit("prg:layout.space-vertical", "垂直等间距分布", "align", "8 2 8 2", many, distribute(1, false))
	s.edit("prg:layout.pack-horizontal", "从左到右紧密排列", "align", "4 5 6", many, distribute(0, true))
	s.edit("prg:layout.pack-vertical", "从上到下紧密排列", "align", "8 5 2", many, distribute(1, true))
	s.register("prg:layout.square", "方阵排列", "grid", many, true, square(false, false))
	s.bind("prg:layout.square", "5 5", canvasFocus, "center", false)
	s.edit("prg:layout.square-tight", "紧密方阵排列", "grid", "5 5 5", many, square(true, false))
	s.edit("prg:layout.square-deep", "递归紧密排列分组", "grid", "5 5 5 5", "prg:selection.alignable > 0", square(true, true))
	s.edit("prg:layout.swap", "交换两个节点的位置", "reverse", "shift+r", "prg:selection.alignable == 2", func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		nodes, _ := movableRoots(t, in.Selection)
		if len(nodes) == 2 {
			delta := nodes[1].Bounds.Center().Sub(nodes[0].Bounds.Center())
			moveFamily(t, nodes[0], delta)
			moveFamily(t, nodes[1], delta.Mul(-1))
		}
		return ctx.Err()
	})
	for _, option := range []struct{ name, title, key string }{{"min", "最小", "1 3 2"}, {"average", "平均", "4 6 5"}, {"max", "最大", "7 9 8"}} {
		s.edit(g.ID("prg:text.width-"+option.name), "统一为"+option.title+"宽度", "width", option.key, "prg:selection.width-mode >= 2", unifyWidth(option.name))
	}
	s.edit("prg:layout.round", "所有节点坐标取整", "align", "i n t j", "", func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		nodes := &t.View.Scene.Nodes
		for _, entry := range nodes.Query(nodes.Bounds(), nil) {
			o, _ := t.Tx.Get(entry.Object.ID)
			if !protected(t.View, o) && t.View.Catalog.Types.Can(o, e.Connectable) {
				o.Bounds[0] = math.Round(o.Bounds[0])
				o.Bounds[1] = math.Round(o.Bounds[1])
				t.Tx.Put(o)
			}
		}
		return ctx.Err()
	})
	s.edit("prg:tree.flip-x", "水平翻转子树", "reverse", "t r x", selectedNodes, flipTree(0))
	s.edit("prg:tree.flip-y", "垂直翻转子树", "reverse", "t r y", selectedNodes, flipTree(1))
	s.edit("prg:tree.layout-root", "以选中节点为根排列子树", "tree", "mod+alt+shift+f", selectedNodes, func(ctx context.Context, in p.Invocation, args p.Args) error {
		return tree(e.From(in).View.Direction)(ctx, in, args)
	})
}

func movableRoots(t *e.Target, ids []string) ([]g.Object, g.Rect) {
	selected := make(map[string]g.Object, len(ids))
	for _, id := range ids {
		if o, ok := t.Tx.Get(id); ok && !protected(t.View, o) && t.View.Catalog.Types.Can(o, e.Movable) {
			selected[id] = o
		}
	}
	var roots []g.Object
	var bounds g.Rect
	for _, id := range ids {
		o, ok := selected[id]
		if !ok {
			continue
		}
		parent := o.Parent
		for parent != "" {
			if _, chosen := selected[parent]; chosen {
				break
			}
			ancestor, _ := t.Tx.Get(parent)
			parent = ancestor.Parent
		}
		if parent != "" {
			continue
		}
		if len(roots) == 0 {
			bounds = o.Bounds
		} else {
			bounds = bounds.Union(o.Bounds)
		}
		roots = append(roots, o)
	}

	return roots, bounds
}

func moveFamily(t *e.Target, o g.Object, delta g.Point) {
	if delta == (g.Point{}) {
		return
	}
	o.Bounds = o.Bounds.Move(delta)
	t.Tx.Put(o)
	if !t.View.Catalog.Types.Can(o, e.Container) {
		return
	}
	for _, member := range t.Tx.Related(o.ID) {
		child, ok := t.Tx.Get(member)
		if ok && child.Parent == o.ID && t.View.Catalog.Types.Can(child, e.Movable) {
			moveFamily(t, child, delta)
		}
	}
}

func translate(delta g.Point) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		nodes, _ := movableRoots(t, in.Selection)
		for _, o := range nodes {
			moveFamily(t, o, delta)
		}
		return ctx.Err()
	}
}

func orderByPosition(nodes []g.Object, axis int) {
	slices.SortStableFunc(nodes, func(a, b g.Object) int {
		if n := cmp.Compare(a.Bounds[axis], b.Bounds[axis]); n != 0 {
			return n
		}
		return cmp.Compare(a.Bounds[1-axis], b.Bounds[1-axis])
	})
}

func distribute(axis int, tight bool) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		nodes, box := movableRoots(t, in.Selection)
		if len(nodes) < 2 {
			return nil
		}
		orderByPosition(nodes, axis)
		var gap float64
		if !tight {
			gap = box[axis+2]
			for _, o := range nodes {
				gap -= o.Bounds[axis+2]
			}
			gap /= float64(len(nodes) - 1)
		}
		pos := box[axis]
		for _, o := range nodes {
			target := o.Bounds
			target[axis] = pos
			moveFamily(t, o, target.Center().Sub(o.Bounds.Center()))
			pos += o.Bounds[axis+2] + gap
		}
		return ctx.Err()
	}
}

func square(tight, deep bool) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		var arrange func([]string)
		arrange = func(ids []string) {
			nodes, box := movableRoots(t, ids)
			if deep {
				for _, o := range nodes {
					if !t.View.Catalog.Types.Can(o, e.Container) {
						continue
					}
					var children []string
					for _, id := range t.Tx.Related(o.ID) {
						if child, ok := t.Tx.Get(id); ok && child.Parent == o.ID {
							children = append(children, id)
						}
					}
					arrange(children)
				}
			}
			if len(nodes) < 2 {
				return
			}
			orderByPosition(nodes, 1)
			cols := int(math.Ceil(math.Sqrt(float64(len(nodes)))))
			var width, height float64
			for _, o := range nodes {
				width = max(width, o.Bounds[2])
				height = max(height, o.Bounds[3])
			}
			pos := g.Point{X: box[0], Y: box[1]}
			var row float64
			for i, o := range nodes {
				if i > 0 && i%cols == 0 {
					pos.X = box[0]
					pos.Y += row
					row = 0
				}
				moveFamily(t, o, pos.Sub(g.Point{X: o.Bounds[0], Y: o.Bounds[1]}))
				if tight {
					pos.X += o.Bounds[2]
					row = max(row, o.Bounds[3])
				} else {
					pos.X += width + 36
					row = height + 36
				}
			}
		}
		arrange(in.Selection)
		return ctx.Err()
	}
}

func unifyWidth(mode string) handler {
	return func(ctx context.Context, in p.Invocation, args p.Args) error {
		t := e.From(in)
		var widths []float64
		var sum float64
		for _, id := range in.Selection {
			o, _ := t.Tx.Get(id)
			if t.View.Catalog.Types.Can(o, e.WidthMode) {
				widths = append(widths, o.Bounds[2])
				sum += o.Bounds[2]
			}
		}
		if len(widths) == 0 {
			return nil
		}
		width := sum / float64(len(widths))
		if mode == "min" {
			width = slices.Min(widths)
		} else if mode == "max" {
			width = slices.Max(widths)
		}
		return each(e.WidthMode, func(o *g.Object, _ p.Args) error {
			if err := o.Properties.Put("width", width); err != nil {
				return err
			}
			measureNode(t, o)
			return nil
		})(ctx, in, args)
	}
}

func measureNode(t *e.Target, o *g.Object) {
	if def, ok := t.View.Catalog.Types.Resolve(o.Type); ok && def.Measure != nil {
		o.Bounds = def.Measure(*o)
	}
}

func flipTree(axis int) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		seen := map[string]bool{}
		for _, id := range in.Selection {
			root, _ := t.Tx.Get(id)
			if !t.View.Catalog.Types.Can(root, e.Connectable) {
				continue
			}
			queue := []string{id}
			origin := root.Bounds[axis] + root.Bounds[axis+2]/2
			for len(queue) > 0 {
				key := queue[0]
				queue = queue[1:]
				if seen[key] {
					continue
				}
				seen[key] = true
				node, _ := t.Tx.Get(key)
				if protected(t.View, node) {
					continue
				}
				target := node.Bounds
				target[axis] = 2*origin - node.Bounds[axis] - node.Bounds[axis+2]
				moveFamily(t, node, target.Center().Sub(node.Bounds.Center()))
				for _, link := range t.Tx.Related(key) {
					edge, _ := t.Tx.Get(link)
					if len(edge.Ends) > 1 && edge.Ends[0] == key {
						queue = append(queue, edge.Ends[1:]...)
					}
				}
			}
		}
		return ctx.Err()
	}
}
