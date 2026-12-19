package objects

import (
	"context"
	"fmt"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func groupSelection(ctx context.Context, in p.Invocation, _ p.Args) error {
	t := e.From(in)
	var box g.Rect
	var members []g.Object
	for _, id := range in.Selection {
		o, ok := t.Tx.Get(id)
		if !ok || !t.View.Catalog.Types.Can(o, e.Containable) {
			return fmt.Errorf("选区含无法分组的对象")
		}
		if len(members) == 0 {
			box = o.Bounds
		} else {
			if o.Parent != members[0].Parent {
				return fmt.Errorf("请在同一层级内分组")
			}
			box = box.Union(o.Bounds)
		}
		members = append(members, o)
	}
	if len(members) == 0 {
		return fmt.Errorf("请先选择分组成员")
	}
	section, err := t.View.Catalog.Types.Create(Section, g.Point{})
	if err != nil {
		return err
	}
	section.Parent = members[0].Parent
	section.Bounds = box.Expand(28)
	section.Bounds[1] -= 48
	section.Bounds[3] += 48
	section.Bounds[2] = max(180, section.Bounds[2])
	if err := t.Tx.Insert(section); err != nil {
		return err
	}
	for _, child := range members {
		child.Parent = section.ID
		t.Tx.Put(child)
	}
	created(t, section.ID, false)
	return ctx.Err()
}

func ungroup(ctx context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	var members []string
	for _, id := range in.Selection {
		o, ok := t.Tx.Get(id)
		if !ok || !t.View.Catalog.Types.Can(o, e.Container) || !t.View.Catalog.Types.Can(o, e.Movable) {
			return fmt.Errorf("请选择可拆分的分组")
		}
		for _, key := range t.Tx.Related(id) {
			if child, ok := t.Tx.Get(key); ok && child.Parent == id {
				members = append(members, key)
			}
		}
	}
	if err := remove(ctx, in, args); err != nil {
		return err
	}
	t.After = append(t.After, func() { t.View.Select(members...) })
	return nil
}

func collapse(o *g.Object, _ p.Args) error {
	collapsed := o.Properties.Flag("collapsed")
	if collapsed {
		o.Bounds[2] = o.Properties.Number("expandedWidth", 520)
		o.Bounds[3] = o.Properties.Number("expandedHeight", 360)
		delete(o.Properties, "expandedWidth")
		delete(o.Properties, "expandedHeight")
	} else {
		if err := o.Properties.Put("expandedWidth", o.Bounds[2]); err != nil {
			return err
		}
		if err := o.Properties.Put("expandedHeight", o.Bounds[3]); err != nil {
			return err
		}
		o.Bounds[2] = max(120, min(o.Bounds[2], float64(len([]rune(o.Properties.String("text"))))*24+60))
		o.Bounds[3] = 48
	}
	return o.Properties.Put("collapsed", !collapsed)
}
