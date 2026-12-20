package workbench

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type menuEditor struct {
	w                              *Window
	layout                         *m.Layout
	surface                        m.Surface
	initial                        p.ID
	root, selected, query, preview *ui.Signal[string]
	expanded                       *ui.Set[string]
	revision, inspector            *ui.Signal[int]
	commands                       choices
	name                           *ui.Signal[string]
	left, right                    *ui.Signal[float32]
	pieSettings                    *ui.Signal[bool]
	parents                        []p.ID
	tree                           *ui.TreeElement[*menuNode, string]
}

type menuNode struct {
	parent      *menuNode
	key         string
	pos         m.Position
	item        m.Entry
	title, icon string
	kids        []*menuNode
}

type menuDrag struct {
	template m.Entry
	from     *menuNode
}

type commandRow struct {
	id                  string
	title, icon, detail string
	item                m.Entry
}

func (w *Window) newMenuEditor(layout *m.Layout, surface m.Surface, id p.ID) *menuEditor {
	var ids []p.ID
	for _, key := range w.Editor.Commands.IDs() {
		cmd, _ := w.Editor.Commands.Get(key)
		if cmd.Run != nil || len(cmd.Macro) > 0 {
			ids = append(ids, key)
		}
	}
	commands := titles(ids, func(id p.ID) string { cmd, _ := w.Editor.Commands.Get(id); return cmd.Title })
	open := []string{}
	if first := layout.At(m.Position{Menu: id}); surface == m.Bar && first.Submenu != "" {
		open = append(open, "/"+string(first.ID))
	}
	return &menuEditor{w: w, layout: layout, surface: surface, initial: id, commands: commands,
		root: ui.NewSignal(string(id)), selected: ui.NewSignal(""), query: ui.NewSignal(""), preview: ui.NewSignal("当前画布"), expanded: ui.NewSet(open...),
		revision: ui.NewSignal(0), inspector: ui.NewSignal(0), name: ui.NewSignal(""), left: ui.NewSignal(float32(26)), right: ui.NewSignal(float32(37)), pieSettings: ui.NewSignal(false)}
}

func (ed *menuEditor) refresh() { ed.revision.Update(func(i int) int { return i + 1 }) }
func (ed *menuEditor) reselect(key string) {
	ed.refresh()
	ed.selected.Set(key)
	ed.inspector.Update(func(i int) int { return i + 1 })
}
func (ed *menuEditor) resetView() {
	ed.parents = nil
	ed.root.Set(string(ed.initial))
	ed.expanded.Clear()
	ed.pieSettings.Set(false)
	ed.reselect("")
}
func (ed *menuEditor) current() p.ID { return p.ID(ed.root.Peek()) }

func (ed *menuEditor) nodes(id p.ID, parent *menuNode) []*menuNode {
	for ancestor := parent; ancestor != nil; ancestor = ancestor.parent {
		if ancestor.pos.Menu == id {
			return nil
		}
	}
	ids := ed.layout.Items(id)
	list := make([]*menuNode, 0, len(ids))
	prefix := ""
	if parent != nil {
		prefix = parent.key
	}
	for i, key := range ids {
		item, ok := ed.w.Menus.Entry(id, key, *ed.layout.Options)
		item.Hidden = item.Hidden || ed.layout.Options.Hidden[key]
		title, icon := ed.w.Menus.Label(item)
		path := prefix + "/" + string(key)
		if key == "" {
			title, icon = "空槽", "plus"
			path = fmt.Sprintf("%s/slot-%d", prefix, i)
		} else if !ok || title == "" {
			item.ID = key
			title, icon = string(key), "warning"
		}
		node := &menuNode{parent: parent, key: path, pos: m.Position{Menu: id, Index: i}, item: item, title: title, icon: icon}
		if item.Submenu != "" && ed.surface != m.Pie {
			node.kids = ed.nodes(item.Submenu, node)
		}
		list = append(list, node)
	}
	return list
}

func findNode(nodes []*menuNode, key string) *menuNode {
	for _, node := range nodes {
		if node.key == key {
			return node
		}
		if strings.HasPrefix(key, node.key+"/") {
			return findNode(node.kids, key)
		}
	}
	return nil
}
func (ed *menuEditor) chosen() *menuNode {
	key := ed.selected.Peek()
	if key == "" {
		return nil
	}
	return findNode(ed.nodes(ed.current(), nil), key)
}
func (ed *menuEditor) reveal(pos m.Position, parent *menuNode) {
	for n := parent; n != nil; n = n.parent {
		ed.expanded.Add(n.key)
	}
	nodes := ed.nodes(pos.Menu, parent)
	if pos.Index < 0 || pos.Index >= len(nodes) {
		ed.reselect("")
		return
	}
	key := nodes[pos.Index].key
	ed.reselect(key)
	if ed.tree == nil || ed.surface == m.Pie {
		return
	}
	tree := ed.tree
	ed.w.Context.Post(func() {
		if tree != ed.tree || !ed.w.settings.Peek() || key != ed.selected.Peek() {
			return
		}
		rows := ed.visible()
		idx := slices.IndexFunc(rows, func(n *menuNode) bool { return n.key == key })
		if idx >= 0 {
			tree.ScrollTo(idx, 0)
		}
	})
}

func (ed *menuEditor) visible() []*menuNode {
	var visible []*menuNode
	var visit func([]*menuNode)
	visit = func(nodes []*menuNode) {
		for _, node := range nodes {
			visible = append(visible, node)
			if ed.expanded.PeekHas(node.key) {
				visit(node.kids)
			}
		}
	}
	visit(ed.nodes(ed.current(), nil))
	return visible
}

func (ed *menuEditor) barContainer() *menuNode {
	if n := ed.chosen(); n != nil {
		if n.item.Submenu != "" {
			return n
		}
		if n.parent != nil {
			return n.parent
		}
	}
	for _, n := range ed.nodes(ed.current(), nil) {
		if n.item.Submenu != "" {
			return n
		}
	}
	return nil
}

func (ed *menuEditor) insertAt() (m.Position, *menuNode) {
	if ed.surface == m.Bar {
		parent := ed.barContainer()
		if parent == nil {
			return m.Position{Index: -1}, nil
		}
		return m.Position{Menu: parent.item.Submenu, Index: len(parent.kids)}, parent
	}
	selected := ed.chosen()
	if ed.surface == m.Pie {
		if selected != nil {
			return selected.pos, nil
		}
		return m.Position{Menu: ed.current(), Index: slices.Index(ed.layout.Items(ed.current()), "")}, nil
	}
	if selected == nil {
		return m.Position{Menu: ed.current(), Index: len(ed.layout.Items(ed.current()))}, nil
	}
	if id := selected.item.Submenu; id != "" {
		return m.Position{Menu: id, Index: len(selected.kids)}, selected
	}
	pos := selected.pos
	pos.Index++
	return pos, selected.parent
}

func (ed *menuEditor) drop(drag menuDrag, pos m.Position, parent *menuNode) {
	if ed.surface == m.Bar {
		if pos.Menu == "" {
			ed.w.report(fmt.Errorf("请先创建顶层菜单"))
			return
		}
		fromTop := drag.from != nil && drag.from.parent == nil
		newTop := drag.from == nil && drag.template.Submenu != "" && parent == nil
		if (fromTop || newTop) != (pos.Menu == ed.initial) {
			ed.w.report(fmt.Errorf("顶层菜单只能在根层排序，请将命令拖到菜单内"))
			return
		}
	}
	if pos.Index < 0 {
		ed.w.report(fmt.Errorf("请选择要替换的槽位，或增加扇区数"))
		return
	}
	var err error
	if drag.from != nil {
		pos, err = ed.layout.Move(drag.from.pos, pos)
	} else {
		err = ed.layout.Insert(pos, drag.template)
	}
	if err != nil {
		ed.w.report(err)
		return
	}
	ed.pieSettings.Set(false)
	ed.reveal(pos, parent)
}
func (ed *menuEditor) insert(item m.Entry) {
	pos, parent := ed.insertAt()
	ed.drop(menuDrag{template: item}, pos, parent)
}
func (ed *menuEditor) newFolder(top bool) {
	pos, parent := ed.insertAt()
	title, icon := "子菜单", "folder"
	if top {
		pos, parent = m.Position{Menu: ed.current(), Index: len(ed.layout.Items(ed.current()))}, nil
		title = "新菜单"
	}
	def := m.Definition{Surface: ed.surface, Title: title, Icon: icon, Nested: true}
	if ed.surface == m.Pie {
		if pos.Index < 0 {
			ed.w.report(fmt.Errorf("请先选择子盘的槽位"))
			return
		}
		def.Title, def.Icon = "子盘", "circle"
		def.Items = make([]p.ID, 8)
	}
	id := ed.layout.NewMenu(def)
	ed.drop(menuDrag{template: m.Entry{Submenu: id, Title: def.Title, Icon: def.Icon}}, pos, parent)
}

func (ed *menuEditor) newGroup() {
	def := m.Definition{Surface: m.Popup, Title: "命令组", Icon: "grid", Nested: true}
	ed.insert(m.Entry{Submenu: ed.layout.NewMenu(def), Title: def.Title, Icon: def.Icon, Layout: "row", Columns: 3})
}
func (ed *menuEditor) remove(node *menuNode) {
	ed.layout.Remove(node.pos)
	if ed.surface == m.Pie {
		ed.reveal(node.pos, nil)
		return
	}
	next := node.pos
	next.Index = min(next.Index, len(ed.layout.Items(next.Menu))-1)
	if next.Index < 0 && node.parent != nil {
		ed.reselect(node.parent.key)
		return
	}
	ed.reveal(next, node.parent)
}
func (ed *menuEditor) duplicate(node *menuNode, shared bool) {
	to := node.pos
	to.Index++
	if ed.surface == m.Pie {
		to.Index = slices.Index(ed.layout.Items(to.Menu), "")
		if to.Index < 0 {
			ed.w.report(fmt.Errorf("请先增加一个空槽"))
			return
		}
	}
	if err := ed.layout.Duplicate(node.pos, to, shared); err != nil {
		ed.w.report(err)
		return
	}
	ed.reveal(to, node.parent)
}
func (ed *menuEditor) move(node *menuNode, delta int) {
	dest := node.pos
	dest.Index += delta
	if ed.surface != m.Pie && delta > 0 {
		dest.Index++
	}
	ed.drop(menuDrag{from: node}, dest, node.parent)
}
func (ed *menuEditor) canMoveOut(node *menuNode) bool {
	return node.parent != nil && (ed.surface != m.Bar || node.parent.parent != nil)
}
func (ed *menuEditor) moveOut(node *menuNode) {
	if !ed.canMoveOut(node) {
		return
	}
	dest := node.parent.pos
	dest.Index++
	ed.drop(menuDrag{from: node}, dest, node.parent.parent)
}
func (ed *menuEditor) toggle(node *menuNode) {
	item := ed.layout.At(node.pos)
	item.Hidden = !item.Hidden
	delete(ed.layout.Options.Hidden, item.ID)
	ed.layout.Set(node.pos.Menu, item)
	ed.reselect(node.key)
}

func (ed *menuEditor) show() {
	ui.SplitPercent(ed.left, ed.pool, func() {
		ui.SplitPercent(ed.right, ed.center, ed.properties).Second().Reset(37).Limits(ui.SplitLimits{FirstMin: 220, SecondMin: 198}).Style(s.Width(s.Fill), s.Height(s.Fill))
	}).Reset(26).Limits(ui.SplitLimits{FirstMin: 164, SecondMin: 425}).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), ui.Animate(feedback), s.Enter(s.Opacity(0)))
}

func (ed *menuEditor) pool() {
	w := ed.w
	var rows []commandRow
	if ed.surface != m.Pie {
		for _, id := range w.Menus.Providers.IDs() {
			entry := m.Entry{Dynamic: id}
			if registered, ok := w.Menus.Entries.Get(id); ok && registered.Dynamic == id {
				entry = registered
			}
			title, icon := w.Menus.Label(entry)
			rows = append(rows, commandRow{id: "provider-" + string(id), title: title, icon: icon, detail: "动态列表", item: entry})
		}
	}
	var in p.Invocation
	if w.Current != nil {
		in = w.Current.Stage().View.Invocation("settings")
	}
	var unbound []commandRow
	for _, name := range ed.commands.labels {
		id := ed.commands.ids[name]
		cmd, _ := w.Editor.Commands.Get(id)
		item := m.Entry{Action: p.Action{Command: id, Args: initialArgs(cmd)}}
		detail := in.Keys.Shortcut(&w.Editor.Commands, in, item.Action)
		if len(cmd.Macro) > 0 {
			detail = "宏"
		}
		row := commandRow{id: string(id), title: name, icon: cmd.Icon, detail: detail, item: item}
		if detail == "" {
			row.detail = string(id)
			unbound = append(unbound, row)
		} else {
			rows = append(rows, row)
		}
	}
	rows = append(rows, unbound...)
	filtered := ui.NewMemoFunc(func() []commandRow {
		query := strings.ToLower(strings.TrimSpace(ed.query.Get()))
		if query == "" {
			return rows
		}
		var out []commandRow
		for _, r := range rows {
			if strings.Contains(strings.ToLower(r.title+" "+r.id+" "+r.detail), query) {
				out = append(out, r)
			}
		}
		return out
	}, nil)
	selectID := ui.NewSignal("")
	col := ui.Column().Style(s.Gap(9), s.Padding(14, 12, 10, 12), s.Height(s.Fill), s.MinHeight(0))
	size := col.Size()
	col.Children(func() {
		paneTitle("commands", "命令列表")
		if ed.surface == m.Bar {
			ui.Text(func() string {
				ed.revision.Get()
				ed.selected.Get()
				if n := ed.barContainer(); n != nil {
					return "添加到「" + n.title + "」"
				}
				return "请先新建顶层菜单"
			}).Style(s.MaxLines(1), s.NoWrap(true), s.TextColor(s.Palette.TextMuted), s.FontSize(12)).TooltipTruncated()
		}
		ui.SearchField(ed.query).Placeholder("命令或快捷键").Label("搜索菜单命令").Style(s.Width(s.Fill), s.MinWidth(0))
		add := func(row commandRow) { ed.insert(row.item) }
		list := ui.List(filtered, func(r commandRow) string { return r.id }, func(r commandRow, row ui.ListRow) {
			row.Element().Tooltip(r.title + " · " + r.id)
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(s.Fill), s.Padding(2, 7), s.Overflow(s.Clip)).Children(func() {
				ui.Show(func() bool { return size.Get().Width >= 226 }, func() { ui.Icon(m.Icon("drag")).Style(s.Opacity(.55)) })
				ui.Icon(m.Icon(r.icon))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Overflow(s.Clip)).Children(func() {
					ui.Text(r.title).Style(s.NoWrap(true), s.MaxLines(1), s.MinWidth(0), s.Width(s.Fill), s.FontSize(13)).TooltipTruncated()
					ui.Text(r.detail).Style(s.NoWrap(true), s.MaxLines(1), s.MinWidth(0), s.FontSize(11), s.Opacity(.76))
				})
				m.Button("添加「"+r.title+"」", "plus", true, func() { add(r) }).Style(s.Width(24), s.Height(24), s.Padding(3), s.Background(s.Transparent), s.BorderWidth(0)).TabStop(false)
			})
		}).Select(selectID).OnActivate(add).RowHeight(48).RowLabel(func(r commandRow) string { return r.title }).DragRows(func(indices []int) any {
			return menuDrag{template: filtered.Peek()[indices[0]].item}
		}).DragLabel(func(indices []int) string { return filtered.Peek()[indices[0]].title })
		list.Label("可拖动命令").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
		onChange(ed.query, func(string) { list.ScrollTo(0, s.Start) })
		ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() { muted("没有匹配的命令") })
		if ed.surface == m.Pie {
			muted("拖到槽位可替换命令")
		} else {
			muted("拖入菜单树，或双击添加")
		}
	})
}

func paneTitle(icon, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Height(26), s.FontSize(14), s.FontWeight(s.Bold)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title).Style(s.NoWrap(true)) })
}

func (ed *menuEditor) targets() ([]string, map[string]string) {
	opts := ed.layout.Options
	labels := map[string]string{string(ed.initial): "画布右键菜单", string(ed.w.Setup.TabMenu): "标签页右键菜单"}
	ids := []string{string(ed.initial)}
	if ed.surface == m.Popup {
		ids = append(ids, string(ed.w.Setup.TabMenu))
		for _, key := range slices.Sorted(maps.Keys(ed.w.Setup.ToolbarMenus)) {
			id := ed.w.Setup.ToolbarMenus[key]
			labels[string(id)] = ed.layout.Definition(id).Title
			ids = append(ids, string(id))
		}
	}
	if ed.surface == m.Pie {
		labels[ids[0]] = ed.layout.Definition(ed.initial).Title
		for _, id := range slices.Sorted(maps.Keys(opts.Definitions)) {
			def := opts.Definitions[id]
			if def.Surface != m.Pie || id == ed.initial || def.Nested {
				continue
			}
			labels[string(id)] = def.Title
			ids = append(ids, string(id))
		}
	}
	return ids, labels
}

func (ed *menuEditor) center() {
	reset := ui.NewSignal(false)
	label := "当前菜单"
	if ed.surface == m.Pie {
		label = "当前饼盘"
	}
	ui.AlertDialog(reset, "重置"+label+"？", "标题、顺序和子菜单将恢复为默认值。应用设置后生效。", ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认重置", Destructive: true, OnClick: func() {
		ed.layout.Reset(ed.current())
		ed.reselect("")
	}})
	onChange(ed.root, func(key string) {
		if !ed.layout.Definition(p.ID(key)).Nested {
			ed.parents = nil
		}
		ed.reselect("")
	})
	col := ui.Column().Style(s.Gap(9), s.Padding(14, 10, 10, 10), s.Height(s.Fill), s.MinHeight(0))
	size := col.Size()
	col.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if ed.surface == m.Bar {
				paneTitle("tree", "菜单树")
				ui.Spacer()
			} else {
				ed.menuPicker()
			}
			ui.Toolbar(func() {
				m.Button("重置"+label, "reset", true, func() { reset.Set(true) }).Style(s.Width(30), s.Padding(5))
			})
		})
		if ed.surface == m.Pie {
			ed.pie()
			return
		}
		add := func(title, short, icon string, run func()) ui.Element {
			b := ui.Button("").Label(title).Tooltip(title).OnClick(run).Style(s.Gap(5), s.Padding(5, 8))
			b.Children(func() {
				ui.Icon(m.Icon(icon))
				ui.Show(func() bool { return size.Get().Width >= 376 }, func() { ui.Text(short).Style(s.FontSize(13), s.NoWrap(true)) })
			})
			return b
		}
		ui.Toolbar(func() {
			if ed.surface == m.Popup {
				ui.Show(func() bool { return ed.root.Get() == string(ed.initial) }, func() { add("添加命令组", "命令组", "grid", ed.newGroup) })
			} else {
				add("新建顶层菜单", "顶层菜单", "add-file", func() { ed.newFolder(true) })
			}
			noParent := func() bool { ed.revision.Get(); return ed.surface == m.Bar && ed.barContainer() == nil }
			add("添加子菜单", "子菜单", "child", func() { ed.newFolder(false) }).Disabled(noParent)
			add("添加分隔线", "分隔线", "separator", func() { ed.insert(m.Entry{Separator: true}) }).Disabled(noParent)
			ui.Spacer()
			m.Button("全部展开", "layers", true, func() {
				var expand func([]*menuNode)
				expand = func(nodes []*menuNode) {
					for _, n := range nodes {
						if n.item.Submenu != "" {
							ed.expanded.Add(n.key)
							expand(n.kids)
						}
					}
				}
				expand(ed.nodes(ed.current(), nil))
			})
			m.Button("全部折叠", "menu", true, func() { ed.expanded.Clear() })
		}).Label("编辑菜单结构").Style(s.Gap(2), s.Padding(0), s.Height(32))
		ed.menuTree()
		ed.entryTools()
	})
}

func (ed *menuEditor) menuPicker() {
	name := "右键菜单位置"
	if ed.surface == m.Pie {
		name = "选择饼盘"
	}
	ui.SelectNamed(ed.root, func() []string { ed.revision.Get(); ids, _ := ed.targets(); return ids }, func(value string) string {
		ed.revision.Get()
		_, labels := ed.targets()
		if title := labels[value]; title != "" {
			return title
		}
		return ed.layout.Definition(p.ID(value)).Title
	}).Label(name).Style(s.Grow(1), s.MinWidth(0))
}
