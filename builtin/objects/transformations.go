package objects

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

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
	s.bind("prg:graph.node.set-color", "f6", canvasFocus, "", false)
	s.edit("prg:graph.details", "编辑详情", "pencil", "mod+enter", "prg:selection.count == 1 && hasCapability('prg:styleable')", each(e.Styleable, func(o *g.Object, a p.Args) error {
		if _, ok := a["details"]; !ok {
			return fmt.Errorf("请输入详情")
		}
		o.Properties.Set("details", a["details"])
		return nil
	}))
	s.bind("prg:section.collapse", "mod+t", canvasFocus, "toggle", false)
	s.edit("prg:section.toggle-lock", "锁定或解锁分组", "lock", "mod+l", "prg:selection.type == 'prg:section'", each("prg:lockable", func(o *g.Object, _ p.Args) error { return o.Properties.Put("locked", !o.Properties.Flag("locked")) }))
	s.edit("prg:text.to-section", "文本节点转分组", "group", "mod+shift+g", selectedText+" && !hasCapability('prg:container')", each(e.WidthMode, func(o *g.Object, _ p.Args) error {
		o.Type = Section
		o.Bounds[2] = max(240, o.Bounds[2])
		o.Bounds[3] = max(160, o.Bounds[3])
		return nil
	}))
	s.edit("prg:text.swap-details", "交换文字和详情", "reverse", "e e e e e", selectedText, func(ctx context.Context, in p.Invocation, args p.Args) error {
		return each(e.WidthMode, func(o *g.Object, _ p.Args) error {
			label := o.Properties.String("text")
			o.Properties.Set("text", o.Properties.String("details"))
			o.Properties.Set("details", label)
			measureNode(e.From(in), o)
			return nil
		})(ctx, in, args)
	})
	s.edit("prg:text.remove-first", "削头：拆出首字符", "cut", "mod+backspace", selectedText, peel(true))
	s.edit("prg:text.remove-last", "剃尾：拆出尾字符", "cut", "mod+delete", selectedText, peel(false))
	s.edit("prg:text.merge", "合并文本节点", "text", "r u a", "prg:selection.width-mode >= 2", mergeText)
	s.edit("prg:text.split", "拆分文本节点", "text", "k e i", selectedText, splitText)
	s.edit("prg:text.font-family", "设置字体", "text", "alt+f", selectedText, setFont("fontFamily"))
	s.edit("prg:text.font-weight", "设置字重", "text", "alt+w", selectedText, setFont("fontWeight"))
	s.colors()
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

func setFont(field string) handler {
	return func(ctx context.Context, in p.Invocation, args p.Args) error {
		return each(e.WidthMode, func(o *g.Object, _ p.Args) error {
			if field == "fontWeight" {
				weight, err := strconv.Atoi(args[field])
				if err != nil || weight < 100 || weight > 900 {
					return fmt.Errorf("字重范围为 100 到 900")
				}
				if err := o.Properties.Put(field, weight); err != nil {
					return err
				}
			} else {
				o.Properties.Set(field, args[field])
			}
			measureNode(e.From(in), o)
			return nil
		})(ctx, in, args)
	}
}

func peel(first bool) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		t := e.From(in)
		for _, o := range selectedObjects(t, in.Selection, e.WidthMode) {
			chars := []rune(o.Properties.String("text"))
			if len(chars) == 0 {
				continue
			}
			part, rest := chars[len(chars)-1:], chars[:len(chars)-1]
			if first {
				part, rest = chars[:1], chars[1:]
			}
			piece := o.Clone()
			piece.ID = g.NewID()
			delete(piece.Properties, "width")
			delete(piece.Properties, "details")
			piece.Properties.Set("text", string(part))
			measureNode(t, &piece)
			o.Properties.Set("text", string(rest))
			measureNode(t, &o)
			if first {
				piece.Bounds[0] = o.Bounds[0] - piece.Bounds[2]
			} else {
				piece.Bounds[0] = o.Bounds[0] + o.Bounds[2]
			}
			t.Tx.Put(o)
			if err := t.Tx.Insert(piece); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
}

func separator(args p.Args) string {
	value, ok := args["separator"]
	if !ok {
		return "\n"
	}
	return strings.NewReplacer("n", "\n", "t", "\t").Replace(value)
}

func mergeText(ctx context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	nodes := selectedObjects(t, in.Selection, e.WidthMode)
	if len(nodes) < 2 {
		return nil
	}
	orderByPosition(nodes, 1)
	merged := nodes[0]
	var labels, details []string
	ids := map[string]bool{}
	edges := map[string]bool{}
	for _, o := range nodes {
		ids[o.ID] = true
		labels = append(labels, o.Properties.String("text"))
		if value := o.Properties.String("details"); value != "" {
			details = append(details, value)
		}
		for _, id := range t.Tx.Related(o.ID) {
			edges[id] = true
		}
	}
	for id := range edges {
		edge, _ := t.Tx.Get(id)
		if len(edge.Ends) == 0 {
			continue
		}
		if protected(t.View, edge) {
			return fmt.Errorf("关联连线已锁定")
		}
		ends := make([]string, 0, len(edge.Ends))
		for _, end := range edge.Ends {
			if ids[end] {
				end = merged.ID
			}
			if !slices.Contains(ends, end) {
				ends = append(ends, end)
			}
		}
		if len(ends) < 2 {
			t.Tx.Delete(id)
		} else {
			edge.Ends = ends
			t.Tx.Put(edge)
		}
	}
	for _, o := range nodes[1:] {
		t.Tx.Delete(o.ID)
	}
	merged.Properties.Set("text", strings.Join(labels, separator(args)))
	merged.Properties.Set("details", strings.Join(details, "\n"))
	measureNode(t, &merged)
	t.Tx.Put(merged)
	created(t, merged.ID, false)
	return ctx.Err()
}

func splitText(ctx context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	sep := separator(args)
	if sep == "" {
		return fmt.Errorf("请输入分隔符")
	}
	var ids []string
	for _, o := range selectedObjects(t, in.Selection, e.WidthMode) {
		ids = append(ids, o.ID)
		parts := slices.DeleteFunc(strings.Split(o.Properties.String("text"), sep), func(s string) bool { return s == "" })
		if len(parts) < 2 {
			continue
		}
		links := t.Tx.Related(o.ID)
		y := o.Bounds[1]
		for i, label := range parts {
			node := o.Clone()
			node.Properties.Set("text", label)
			node.Bounds[1] = y
			measureNode(t, &node)
			y += node.Bounds[3] + 24
			if i == 0 {
				t.Tx.Put(node)
				continue
			}
			node.ID = g.NewID()
			if err := t.Tx.Insert(node); err != nil {
				return err
			}
			ids = append(ids, node.ID)
			for _, id := range links {
				edge, ok := t.Tx.Get(id)
				if !ok || len(edge.Ends) < 2 {
					continue
				}
				if protected(t.View, edge) {
					return fmt.Errorf("关联连线已锁定")
				}
				edge.ID = g.NewID()
				for j, end := range edge.Ends {
					if end == o.ID {
						edge.Ends[j] = node.ID
					}
				}
				if err := t.Tx.Insert(edge); err != nil {
					return err
				}
			}
		}
	}
	t.After = append(t.After, func() { t.View.Select(ids...) })
	return ctx.Err()
}
