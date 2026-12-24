package objects

import (
	"context"
	"fmt"
	"slices"
	"time"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

type handler func(context.Context, p.Invocation, p.Args) error

func commands(c *e.Catalog, group *p.Group) error {
	var failure error
	register := func(id g.ID, title, icon, when string, write bool, run handler) {
		if failure != nil {
			return
		}
		if write {
			if when != "" {
				when = "(" + when + ") && "
			}
			when += "!prg:document.read-only"
		}
		enabled, err := p.Compile(when)
		if err != nil {
			failure = err
			return
		}
		cmd := p.Command{Title: title, Icon: icon, Condition: when, Enabled: enabled, Transactional: write, Run: run}
		switch id {
		case "prg:text.merge", "prg:text.split":
			cmd.Prompt = true
			label := "分隔符（n 换行，t 制表符）"
			if id == "prg:text.merge" {
				label = "连接符（n 换行，t 制表符，留空直接拼接）"
			}
			cmd.Arguments = []p.Argument{{Key: "separator", Label: label, Default: "n"}}
		case "prg:text.font-family":
			cmd.Prompt = true
			cmd.Arguments = []p.Argument{{Key: "fontFamily", Label: "字体名称", Default: "Microsoft YaHei"}}
		case "prg:text.font-weight":
			cmd.Prompt = true
			cmd.Arguments = []p.Argument{{Key: "fontWeight", Label: "字重", Default: "400", Options: []string{"100", "200", "300", "400", "500", "600", "700", "800", "900"}}}
		case "prg:graph.details":
			cmd.Prompt = true
			cmd.Arguments = []p.Argument{{Key: "details", Label: "详细信息", Multiline: true}}
		case "prg:object.create":
			cmd.Arguments = []p.Argument{{Key: "text", Label: "初始文字"}}
		case "prg:graph.node.set-color":
			cmd.Prompt = true
			cmd.Arguments = []p.Argument{{Key: "color", Label: "填充颜色", Color: true, Default: "#89b4fa"}}
			cmd.Validate = func(args p.Args) error {
				val, ok := args["color"]
				if !ok {
					return fmt.Errorf("请选择颜色")
				}
				return validateColor(val)
			}
		case "prg:graph.edge.set-route":
			cmd.Prompt = true
			cmd.Arguments = []p.Argument{{Key: "route", Label: "路径样式", Options: []string{"line", "curve", "orthogonal", "arc", "spline"}, Default: "curve"}}
			cmd.Validate = func(args p.Args) error {
				if !slices.Contains([]string{"line", "curve", "orthogonal", "arc", "spline"}, args["route"]) {
					return fmt.Errorf("无效路径")
				}
				return nil
			}
		case "prg:graph.property":
			cmd.Arguments = []p.Argument{{Key: "key", Label: "属性名", Default: "text"}, {Key: "value", Label: "属性值"}}
			cmd.Validate = func(args p.Args) error {
				if args["key"] == "" {
					return fmt.Errorf("缺少属性名")
				}
				return nil
			}
		}
		release, err := c.Commands.Register("prg", id, cmd)
		if err != nil {
			failure = err
			return
		}
		group.Add(release)
	}
	register("prg:object.create", "创建节点", "plus", "", true, create)
	register("prg:test.create-100-nodes", "测试：创建 100 个节点", "grid", "prg:editor.focus", true, createTestGraph(10, 10, false))
	register("prg:test.create-1000-nodes", "测试：创建 1000 个节点", "grid", "prg:editor.focus", true, createTestGraph(40, 25, false))
	register("prg:test.create-10000-nodes", "测试：创建 10000 个节点", "grid", "prg:editor.focus", true, createTestGraph(100, 100, false))
	register("prg:test.create-dense-graph", "测试：创建 1000 个节点和 2000 条连线", "link", "prg:editor.focus", true, createTestGraph(40, 25, true))
	register("prg:relation.create", "建立连接", "link", "", true, connect)
	register("prg:tree.branch", "创建子节点", "tree", "prg:input.focus && prg:selection.count == 1 && hasCapability('prg:width-mode')", true, branch)
	register("prg:graph.node.edit", "编辑文字", "pencil", "prg:selection.count == 1 && hasCapability('prg:editable') && !prg:document.read-only", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		if err := v.BeginEdit(in.Selection[0]); err != nil {
			return err
		}
		if in.Source == "keyboard" {
			v.EditAtEnd = !v.Behavior.KeyboardSelectAll && v.Catalog.Types.Can(v.Scene.Get(v.Editing).Object, e.WidthMode)
		}
		return nil
	})
	register("prg:editor.delete-selection", "删除选中对象", "trash", "prg:selection.count > 0", true, remove)
	register("prg:editor.cut-path", "切割经过的对象", "cut", "prg:interaction.active", true, cutPath)
	register("prg:graph.toggle-lock", "锁定或解锁", "lock", "hasCapability('prg:lockable')", true, each("prg:lockable", func(o *g.Object, _ p.Args) error { return o.Properties.Put("locked", !o.Properties.Flag("locked")) }))
	register("prg:editor.select-all", "全选", "select", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		var ids []string
		for _, o := range v.Doc.Snapshot().Objects {
			if v.Scene.IsVisible(o) {
				ids = append(ids, o.ID)
			}
		}
		v.Select(ids...)
		return nil
	})
	for _, entry := range []struct {
		id                g.ID
		title, icon, cond string
		redo              bool
	}{{"prg:editor.undo", "撤销", "undo", "prg:undo", false}, {"prg:editor.redo", "重做", "redo", "prg:redo", true}} {
		register(entry.id, entry.title, entry.icon, entry.cond+" && !prg:document.read-only", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
			v := e.From(in).View
			v.Cancel()
			v.Doc.History(entry.redo)
			return nil
		})
	}
	register("prg:camera.fit-selection", "适应画布", "fit", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		v := e.From(in).View
		bounds := v.Scene.Nodes.Bounds()
		for i, id := range in.Selection {
			b := v.Scene.Bounds(id)
			if i == 0 {
				bounds = b
			} else {
				bounds = bounds.Union(b)
			}
		}
		v.PreviousCamera = &e.Camera{}
		v.PreviousCamera.Set(v.Camera.Center, v.Camera.Zoom())
		v.Camera.Fit(bounds, 280*time.Millisecond, time.Now())
		return nil
	})
	register("prg:camera.reset", "重置视角", "center", "", false, func(_ context.Context, in p.Invocation, _ p.Args) error {
		e.From(in).View.Camera.Set(g.Point{}, 1)
		return nil
	})
	extra := &shortcuts{catalog: c, group: group, register: register}
	extra.navigation()
	extra.arrangements()
	extra.transformations()
	if extra.err != nil {
		return extra.err
	}
	register("prg:layout.align-bottom", "底对齐", "align", "prg:selection.alignable >= 2", true, align(1, 1))
	register("prg:layout.align-top", "顶对齐", "align-top", "prg:selection.alignable >= 2", true, align(1, 0))
	register("prg:layout.align-left", "左对齐", "align-left", "prg:selection.alignable >= 2", true, align(0, 0))
	register("prg:layout.align-right", "右对齐", "align-right", "prg:selection.alignable >= 2", true, align(0, 1))
	register("prg:layout.align-horizontal", "水平居中对齐", "align-horizontal", "prg:selection.alignable >= 2", true, align(1, .5))
	register("prg:layout.align-vertical", "垂直居中对齐", "align-vertical", "prg:selection.alignable >= 2", true, align(0, .5))
	register("prg:text.font-larger", "放大字体", "expand", "prg:selection.width-mode > 0", true, resizeFont(1))
	register("prg:text.font-smaller", "缩小字体", "shrink", "prg:selection.width-mode > 0", true, resizeFont(-1))
	for _, style := range StyleGroups {
		for _, choice := range style.Choices {
			id := style.Command(choice.Value)
			register(id, style.Title+" · "+choice.Title, choice.Icon, style.When(), true, each(style.Capability, func(o *g.Object, _ p.Args) error {
				o.Properties.Set(style.Field, choice.Value)
				return nil
			}))
		}
	}
	for _, option := range PortOptions {
		for i, label := range []string{"起点", "终点", "连线"} {
			register(PortCommand(i, option.Side), label+option.Label, option.Icons[i], "prg:selection.adjustable-edges > 0", true, each(e.Adjustable, func(o *g.Object, _ p.Args) error {
				if i < 2 {
					setPort(o.Properties, i, option.Side)
				} else {
					setPort(o.Properties, 0, option.Side)
					setPort(o.Properties, 1, opposite(option.Side))
				}
				return nil
			}))
		}
	}
	register("prg:text.toggle-width", "切换自动宽度", "width", "prg:selection.width-mode > 0", true, func(ctx context.Context, in p.Invocation, args p.Args) error {
		chars := e.From(in).View.Behavior.ManualCharacters
		if chars < 3 {
			chars = 10
		}
		return each(e.WidthMode, func(o *g.Object, args p.Args) error {
			if o.Properties.Number("width", 0) > 0 {
				delete(o.Properties, "width")
			} else {
				if err := o.Properties.Put("width", o.Properties.Number("fontSize", 32)*(float64(chars)+28./32)); err != nil {
					return err
				}
			}
			if def, ok := c.Types.Resolve(o.Type); ok && def.Measure != nil {
				o.Bounds = def.Measure(*o)
			}
			return nil
		})(ctx, in, args)
	})
	register("prg:graph.node.set-color", "设置颜色", "palette", "hasCapability('prg:styleable')", true, each(e.Styleable, func(o *g.Object, args p.Args) error { o.Properties.Set("color", args["color"]); return nil }))
	register("prg:graph.edge.reverse", "反转方向", "reverse", "prg:selection.edges > 0", true, each(e.Styleable, func(o *g.Object, args p.Args) error {
		if len(o.Ends) == 2 {
			slices.Reverse(o.Ends)
			for _, keys := range [][2]string{portKeys, anchorKeys} {
				source, target := o.Properties[keys[0]], o.Properties[keys[1]]
				delete(o.Properties, keys[0])
				delete(o.Properties, keys[1])
				if source != nil {
					o.Properties[keys[1]] = source
				}
				if target != nil {
					o.Properties[keys[0]] = target
				}
			}
			if controls := Controls(*o); len(controls) > 1 {
				slices.Reverse(controls)
				if err := o.Properties.Put("controls", controls); err != nil {
					return err
				}
			}
			if o.Properties["offset"] != nil {
				if err := o.Properties.Put("offset", -o.Properties.Number("offset", 0)); err != nil {
					return err
				}
			}
			if o.Properties["textPosition"] != nil {
				return o.Properties.Put("textPosition", 1-o.Properties.Number("textPosition", .5))
			}
		}
		return nil
	}))
	register("prg:graph.edge.set-route", "更改连线路径", "route", "prg:selection.edges > 0", true, each(e.Styleable, func(o *g.Object, args p.Args) error {
		if len(o.Ends) > 0 {
			o.Properties.Set("route", args["route"])
		}
		return nil
	}))
	register("prg:section.collapse", "展开或折叠分组", "group", "hasCapability('prg:collapsible')", true, each("prg:collapsible", collapse))
	register("prg:section.group", "选区分组", "group", "hasCapability('prg:containable') && prg:selection.edges == 0", true, groupSelection)
	register("prg:section.ungroup", "取消分组", "group", "hasCapability('prg:container')", true, ungroup)
	register("prg:graph.property", "修改属性", "pencil", "prg:selection.count > 0", true, each(e.Styleable, func(o *g.Object, args p.Args) error {
		key := args["key"]
		if key == "" {
			return fmt.Errorf("缺少属性名")
		}
		if len(o.Ends) == 2 {
			if i := slices.Index(portKeys[:], key); i >= 0 {
				setPort(o.Properties, i, "auto")
			}
			if key == "endpoint" {
				for i := range portKeys {
					delete(o.Properties, portKeys[i])
					delete(o.Properties, anchorKeys[i])
				}
			}
		}
		if args["remove"] == "true" {
			delete(o.Properties, key)
		} else if args["json"] != "" {
			o.Properties[key] = []byte(args["json"])
		} else {
			o.Properties.Set(key, args["value"])
		}
		if def, ok := c.Types.Resolve(o.Type); ok && def.Measure != nil {
			o.Bounds = def.Measure(*o)
		}
		return nil
	}))
	if failure != nil {
		return failure
	}

	for i, b := range []struct {
		key     string
		command g.ID
		group   string
		hold    bool
	}{
		{"t t t", "prg:text.toggle-width", "", false}, {"w", "prg:camera.move-up", "", true}, {"w w", "prg:tree.direction-up", "", false},
		{"mod+g", "prg:section.group", "", false}, {"mod+shift+g", "prg:section.ungroup", "", false},
		{"2 2", "prg:layout.align-bottom", "down", false}, {"2 2", "prg:edge.endpoint-down", "down", false}, {"t 2 2", "prg:tree.layout-down", "", false},
		{"8 8", "prg:edge.endpoint-up", "up", false}, {"4 4", "prg:edge.endpoint-left", "left", false}, {"6 6", "prg:edge.endpoint-right", "right", false}, {"5 5", "prg:edge.endpoint-auto", "center", false},
		{"mod+z", "prg:editor.undo", "", false}, {"mod+shift+z", "prg:editor.redo", "", false}, {"mod+y", "prg:editor.redo", "", false}, {"mod+a", "prg:editor.select-all", "", false},
		{"enter", "prg:graph.node.edit", "", false}, {"delete", "prg:editor.delete-selection", "", false}, {"f", "prg:camera.fit-selection", "", false},
		{"8 8", "prg:layout.align-top", "up", false}, {"4 4", "prg:layout.align-left", "left", false}, {"6 6", "prg:layout.align-right", "right", false},
		{"5 4 6", "prg:layout.align-horizontal", "", false}, {"5 8 2", "prg:layout.align-vertical", "", false},
	} {
		condition := canvasFocus
		if b.command == "prg:tree.direction-up" {
			condition = keyboardFocus
		}
		stop, err := c.Bindings.Register("prg", g.ID(fmt.Sprintf("prg:key.%d", i)), p.Binding{Key: b.key, Action: p.Action{Command: b.command}, Continuous: b.hold, Group: b.group, Condition: condition})
		if err != nil {
			return err
		}
		group.Add(stop)
	}
	bind := func(id p.ID, key, condition string) error {
		stop, err := c.Bindings.Register("prg", id, p.Binding{Key: key, Action: p.Action{Command: id}, Condition: condition})
		if err == nil {
			group.Add(stop)
		}
		return err
	}
	for _, option := range PortOptions {
		for index, prefix := range []string{"e s ", "e t "} {
			if err := bind(PortCommand(index, option.Side), prefix+option.Key, "prg:editor.focus"); err != nil {
				return err
			}
		}
	}
	for _, style := range StyleGroups {
		for _, choice := range style.Choices {
			if choice.Key != "" {
				if err := bind(style.Command(choice.Value), choice.Key, "prg:editor.focus"); err != nil {
					return err
				}
			}
		}
	}
	if err := bind("prg:text.font-larger", "mod+=", "prg:editor.focus && prg:keyboard-only"); err != nil {
		return err
	}
	return bind("prg:text.font-smaller", "mod+-", "prg:editor.focus && prg:keyboard-only")
}
func each(cap g.ID, change func(*g.Object, p.Args) error) handler {
	return func(ctx context.Context, in p.Invocation, args p.Args) error {
		target := e.From(in)
		for _, id := range in.Selection {
			o, ok := target.Tx.Get(id)
			if !ok || !target.View.Catalog.Types.Can(o, cap) {
				continue
			}
			if err := change(&o, args); err != nil {
				return err
			}
			target.Tx.Put(o)
		}
		return ctx.Err()
	}
}
func created(t *e.Target, id string, edit bool) {
	t.After = append(t.After, func() {
		t.View.Select(id)
		if edit {
			t.View.BeginEdit(id)
		}
	})
}
func create(_ context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	v := t.View
	at := v.Camera.World(v.Cursor)
	parent := ""
	if t.Plan != nil {
		at = t.Plan.At
		parent = t.Plan.Parent
	}
	preset := g.ID(args["preset"])
	if preset == "" {
		preset = "prg:create.text"
	}
	def, ok := v.Catalog.Presets.Get(preset)
	if !ok || def.Relation {
		return fmt.Errorf("请选择节点预设")
	}
	o, edit, err := v.Instantiate(preset, at, parent)
	if err != nil {
		return err
	}
	if def.AssetKey != "" {
		if t.Plan == nil || t.Plan.Attachment == nil {
			return fmt.Errorf("请先选择%s文件", def.Title)
		}
		file := t.Plan.Attachment
		key := "assets/" + o.ID + "/" + file.Name
		if err := t.Tx.SetFile(key, file.Data); err != nil {
			return err
		}
		o.Properties.Set(def.AssetKey, key)
		o.Properties.Set("text", file.Name)
		if file.Size.X > 0 && file.Size.Y > 0 {
			size := file.Size.Mul(min(1, 640/file.Size.X, 480/file.Size.Y))
			o.Bounds = g.Rect{at.X - size.X/2, at.Y - size.Y/2, size.X, size.Y}
		}
		edit = false
	} else if value, ok := args["text"]; ok {
		def, _ := v.Catalog.Types.Resolve(o.Type)
		o.Properties.Set(def.TextKey, value)
		if def.Measure != nil {
			o.Bounds = def.Measure(o)
		}
		edit = false
	}
	if err := t.Tx.Insert(o); err != nil {
		return err
	}
	created(t, o.ID, edit)
	return nil
}
func branch(ctx context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	v := t.View
	if len(in.Selection) != 1 || in.Selection[0] != v.Editing {
		return fmt.Errorf("编辑的节点已改变")
	}
	if err := v.ApplyText(t.Tx, args["before"]); err != nil {
		return err
	}
	parent, _ := t.Tx.Get(v.Editing)
	return addChild(ctx, in, args, parent, v.Direction)
}

func addChild(ctx context.Context, in p.Invocation, args p.Args, parent g.Object, direction string) error {
	t := e.From(in)
	v := t.View
	preset := g.ID(args["targetPreset"])
	if preset == "" {
		preset = "prg:create.text"
	}
	child, _, err := v.Instantiate(preset, g.Point{}, parent.Parent)
	if err != nil {
		return err
	}
	def, ok := v.Catalog.Types.Resolve(child.Type)
	if !ok || def.TextKey == "" || !v.Catalog.Types.Can(child, e.Editable) || !v.Catalog.Types.Can(child, e.Connectable) {
		return fmt.Errorf("请选择可编辑的子节点预设")
	}
	child.Properties.Set(def.TextKey, args["after"])
	if def.Measure != nil {
		child.Bounds = def.Measure(child)
	}
	center := parent.Bounds.Center()
	dx := (parent.Bounds[2]+child.Bounds[2])/2 + 96
	dy := (parent.Bounds[3]+child.Bounds[3])/2 + 72
	switch direction {
	case "up":
		center.Y -= dy
	case "down":
		center.Y += dy
	case "left":
		center.X -= dx
	default:
		center.X += dx
	}
	child.Bounds = child.Bounds.Move(center.Sub(child.Bounds.Center()))
	for _, id := range t.Tx.Related(parent.ID) {
		edge, _ := t.Tx.Get(id)
		if len(edge.Ends) < 2 || edge.Ends[0] != parent.ID {
			continue
		}
		for _, target := range edge.Ends[1:] {
			sibling, ok := t.Tx.Get(target)
			if !ok {
				continue
			}
			if direction == "down" || direction == "up" {
				child.Bounds[0] = max(child.Bounds[0], sibling.Bounds[0]+sibling.Bounds[2]+36)
			} else {
				child.Bounds[1] = max(child.Bounds[1], sibling.Bounds[1]+sibling.Bounds[3]+36)
			}
		}
	}
	if err := t.Tx.Insert(child); err != nil {
		return err
	}
	t.Plan = &e.Plan{From: []string{parent.ID}, To: child.ID}
	if err := connect(ctx, in, args); err != nil {
		return err
	}
	t.After = append(t.After, func() {
		v.BeginEdit(child.ID)
		v.EditAtEnd = args["after"] != ""
	})
	return nil
}

func connect(_ context.Context, in p.Invocation, args p.Args) error {
	t := e.From(in)
	v := t.View
	plan := t.Plan
	if plan == nil || len(plan.From) == 0 && plan.Name == "" {
		if len(in.Selection) < 2 {
			return fmt.Errorf("请选择两个或更多可连接对象")
		}
		plan = &e.Plan{From: in.Selection[:len(in.Selection)-1], To: in.Selection[len(in.Selection)-1]}
	}
	if len(plan.From) == 0 {
		return fmt.Errorf("缺少连接源")
	}
	var target g.Object
	if plan.To == "" {
		if def, ok := v.Catalog.Presets.Get(g.ID(args["targetPreset"])); !ok || def.Relation || def.AssetKey != "" {
			return fmt.Errorf("目标节点预设无效")
		}
		o, edit, err := v.Instantiate(g.ID(args["targetPreset"]), plan.At, plan.Parent)
		if err != nil {
			return err
		}
		if err := t.Tx.Insert(o); err != nil {
			return err
		}
		created(t, o.ID, edit)
		target = o
	} else {
		target, _ = t.Tx.Get(plan.To)
	}
	if !v.Catalog.Types.Can(target, e.Connectable) {
		return fmt.Errorf("目标不可连接")
	}
	preset := g.ID(args["preset"])
	if preset == "" {
		preset = "prg:create.line"
	}
	var sources []g.Object
	for _, id := range plan.From {
		o, ok := t.Tx.Get(id)
		if !ok || !v.Catalog.Types.Can(o, e.Connectable) || o.ID == target.ID {
			return fmt.Errorf("连接源不可用")
		}
		sources = append(sources, o)
	}
	def, ok := v.Catalog.Presets.Get(preset)
	if !ok || !def.Relation {
		return fmt.Errorf("连线预设不可用")
	}
	kind, ok := v.Catalog.Types.Resolve(def.Type)
	if !ok {
		return fmt.Errorf("关系类型不可用")
	}
	if kind.Connect != nil {
		if err := kind.Connect(sources, target); err != nil {
			return err
		}
	}
	for _, src := range sources {
		link, err := v.Relation(preset, plan, src, target)
		if err != nil {
			return err
		}
		if link.Type == Multiple {
			for _, member := range sources {
				if err := validateConnection(v.Catalog.Types, t.Tx, member, target, link); err != nil {
					return err
				}
			}
			link.Ends = append(slices.Clone(plan.From), target.ID)
		} else if err := validateConnection(v.Catalog.Types, t.Tx, src, target, link); err != nil {
			return err
		}
		if err := t.Tx.Insert(link); err != nil {
			return err
		}
		if link.Type == Multiple {
			break
		}
	}
	return nil
}
func remove(_ context.Context, in p.Invocation, _ p.Args) error {
	t := e.From(in)
	if err := removeObjects(t.Tx, in.Selection); err != nil {
		return err
	}
	t.After = append(t.After, func() { t.View.Select() })
	return nil
}
func removeObjects(tx *g.Tx, ids []string) error {
	for _, id := range ids {
		o, ok := tx.Get(id)
		if !ok {
			continue
		}
		if o.Properties.Flag("locked") {
			return fmt.Errorf("对象已锁定")
		}
		for _, other := range tx.Related(id) {
			item, _ := tx.Get(other)
			if item.Properties.Flag("locked") {
				return fmt.Errorf("有关联对象已锁定")
			}
			if item.Parent == id {
				item.Parent = o.Parent
				tx.Put(item)
			} else {
				tx.Delete(other)
			}
		}
		tx.Delete(id)
	}
	return nil
}
func tree(direction string) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		axis := 1
		if direction == "left" || direction == "right" {
			axis = 0
		}
		t := e.From(in)
		v := t.View
		// Discover the forest before moving anything. A node belongs to the first
		// root that reaches it, including cycles and shared descendants.
		queue := selectedObjects(t, in.Selection, e.Connectable)
		children := map[string][]string{}
		nodes := map[string]g.Object{}
		for _, o := range queue {
			nodes[o.ID] = o
		}
		for i := 0; i < len(queue); i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			id := queue[i].ID
			for _, key := range t.Tx.Related(id) {
				edge, _ := t.Tx.Get(key)
				if len(edge.Ends) < 2 || edge.Ends[0] != id || edge.Type == Multiple || edge.Type == "prg:edge.sync" {
					continue
				}
				for _, child := range edge.Ends[1:] {
					if _, visited := nodes[child]; visited {
						continue
					}
					node, ok := t.Tx.Get(child)
					if !ok || protected(v, node) || !v.Catalog.Types.Can(node, e.Movable) {
						continue
					}
					nodes[child] = node
					children[id] = append(children[id], child)
					queue = append(queue, node)
				}
			}
		}
		// Compute subtree spans bottom-up so adjacent branches cannot overlap.
		span := map[string]float64{}
		for _, node := range slices.Backward(queue) {
			var size float64
			for _, child := range children[node.ID] {
				size += span[child] + 72
			}
			span[node.ID] = max(node.Bounds[3-axis], size-72)
		}
		from, to := map[string]g.Rect{}, map[string]g.Rect{}
		for _, node := range queue {
			box := nodes[node.ID].Bounds
			cross := box[1-axis]
			for _, child := range children[node.ID] {
				target := nodes[child]
				original := target.Bounds
				target.Bounds[1-axis] = cross
				target.Bounds[axis] = box[axis] + box[axis+2] + 100
				if direction == "left" || direction == "up" {
					target.Bounds[axis] = box[axis] - target.Bounds[axis+2] - 100
				}
				nodes[child] = target
				from[child], to[child] = original, target.Bounds
				current, _ := t.Tx.Get(child)
				moveFamily(t, current, target.Bounds.Center().Sub(current.Bounds.Center()))
				cross += span[child] + 72
			}
		}
		t.After = append(t.After, func() {
			v.Direction = direction
			if len(from) > 0 && !v.ReduceMotion {
				v.Animation = &e.Transition{From: from, To: to, Start: time.Now(), Duration: 320 * time.Millisecond, Revision: v.Doc.Revision()}
			}
		})
		return nil
	}
}
