package workbench

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (ed *menuEditor) menuTree() {
	roots := ui.NewMemoFunc(func() []*menuNode {
		ed.revision.Get()
		return ed.nodes(ed.current(), nil)
	}, nil)
	hot := ui.NewSignal(false)
	ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip), s.Radius(6), s.Dynamic(func() s.Attr {
		if hot.Get() {
			return s.Background(s.Palette.Selection)
		}
		return s.Attr{}
	})).OnDragOver(func(_ menuDrag, in bool) { hot.Set(in) }).OnDrop(func(d menuDrag, _ ui.Point) {
		ed.drop(d, m.Position{Menu: ed.current(), Index: len(ed.layout.Items(ed.current()))}, nil)
	}).Children(func() {
		tree := ui.Tree(roots, func(n *menuNode) string { return n.key }, func(n *menuNode) []*menuNode { return n.kids }, ed.treeRow).
			Select(ed.selected).Expanded(ed.expanded).Indent(17).RowHeight(35).RowLabel(func(n *menuNode) string { return n.title }).
			OnActivate(func(n *menuNode) {
				if n.kids != nil {
					ed.expanded.Toggle(n.key)
				}
			}).Label("菜单树").Style(s.Width(s.Fill), s.Height(s.Fill))
		tree.DragRows(func(indices []int) any {
			visible := ed.visible()
			if len(indices) != 1 || indices[0] >= len(visible) {
				return nil
			}
			return menuDrag{from: visible[indices[0]]}
		}).DragLabel(func(indices []int) string { return ed.visible()[indices[0]].title })
		ed.tree = tree
		ui.OnCleanup(func() {
			if ed.tree == tree {
				ed.tree = nil
			}
		})
		ui.Show(func() bool { return len(roots.Get()) == 0 }, func() {
			ui.Column().Style(s.Position(s.Absolute), s.Top(20), s.Left(12), s.Gap(5)).Children(func() {
				muted("从左侧拖入命令或新建菜单")
			})
		})
	})
}

type dropZone uint8

const (
	outside dropZone = iota
	before
	inside
	after
)

func (ed *menuEditor) treeRow(node *menuNode, row ui.TreeRow) {
	zone := ui.NewSignal(outside)
	el := row.Element()
	locate := func(drag menuDrag, at ui.Point) dropZone {
		_, y, ok := el.WindowToLocal(at.X, at.Y)
		if !ok {
			return outside
		}
		h := el.Bounds().H
		if ed.surface == m.Bar && node.parent == nil && node.kids != nil && (drag.from == nil || drag.from.parent != nil) {
			return inside
		}
		if ed.surface == m.Bar && drag.from != nil && drag.from.parent == nil {
			if node.parent != nil {
				return outside
			}
			if y < h*.5 {
				return before
			}
			return after
		}
		if node.kids != nil && y >= h*.22 && y <= h*.78 {
			return inside
		}
		if y < h*.5 {
			return before
		}
		return after
	}
	el.OnDragOver(func(_ menuDrag, inside bool) {
		if !inside {
			zone.Set(outside)
		}
	}).
		OnDragMove(func(d menuDrag, at ui.Point) { zone.Set(locate(d, at)) }).
		OnDrop(func(d menuDrag, at ui.Point) {
			pos, parent := node.pos, node.parent
			switch locate(d, at) {
			case inside:
				pos, parent = m.Position{Menu: node.item.Submenu, Index: len(node.kids)}, node
			case after:
				pos.Index++
			case outside:
				return
			}
			ed.drop(d, pos, parent)
		}).PopoverMenu(func(menu *ui.Menu) { ed.itemMenu(menu, node) }).
		Style(s.Dynamic(func() s.Attr {
			switch zone.Get() {
			case inside:
				return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent), s.BorderWidth(1))
			case before:
				return s.Of(s.BorderColor(s.Palette.Accent), s.BorderWidth(2, 0, 0, 0))
			case after:
				return s.Of(s.BorderColor(s.Palette.Accent), s.BorderWidth(0, 0, 2, 0))
			}
			return s.Attr{}
		}))
	title, icon := node.title, node.icon
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.MinWidth(0), s.Padding(0, 4, 0, 0)).Children(func() {
		item := node.item
		dim := s.Attr{}
		if item.Hidden {
			dim = s.Opacity(.52)
		}
		ui.Row().Style(s.Align(s.Center), s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip), s.Gap(7), dim).Children(func() {
			ui.Icon(m.Icon(icon))
			if item.Separator {
				ui.Divider().Style(s.Grow(1))
			} else {
				ui.Text(title).Style(s.FontSize(13), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true)).TooltipTruncated()
			}
		})
		if item.Layout == "grid" {
			columns := item.Columns
			if columns == 0 {
				columns = 3
			}
			muted(strconv.Itoa(columns) + " 列")
		} else if item.Layout == "row" {
			muted("横排")
		} else if node.kids != nil {
			muted(strconv.Itoa(len(node.kids)))
		}
		if item.Ref != "" {
			ui.Icon(m.Icon("link")).Tooltip("共享入口")
		}
		action, symbol := "隐藏", "visible"
		if item.Hidden {
			action, symbol = "显示", "hidden"
		}
		m.Button(action+"「"+title+"」", symbol, true, func() { ed.toggle(node) }).Disabled(item.Placeholder()).Style(s.Width(24), s.Height(24), s.Padding(4), s.BorderWidth(0), s.Background(s.Transparent)).TabStop(false)
	})
}

func (ed *menuEditor) itemMenu(menu *ui.Menu, n *menuNode) {
	if n == nil || n.item.ID == "" {
		return
	}
	if n.item.Placeholder() {
		m.MenuAction(menu, "移除入口", "trash", func() { ed.remove(n) }).Danger()
		return
	}
	if ed.surface != m.Pie {
		m.MenuAction(menu, "在此添加子菜单", "child", func() { ed.selected.Set(n.key); ed.newFolder(false) })
		m.MenuAction(menu, "移出当前菜单", "parent", func() { ed.moveOut(n) }).Disabled(!ed.canMoveOut(n))
		menu.Separator()
	}
	m.MenuAction(menu, "独立复制", "copy", func() { ed.duplicate(n, false) })
	m.MenuAction(menu, "共享复制", "link", func() { ed.duplicate(n, true) })
	if n.item.Hidden {
		m.MenuAction(menu, "显示入口", "visible", func() { ed.toggle(n) })
	} else {
		m.MenuAction(menu, "隐藏入口", "hidden", func() { ed.toggle(n) })
	}
	m.MenuAction(menu, "重置入口", "reset", func() { ed.layout.ResetEntry(n.pos); ed.reselect(n.key) })
	menu.Separator()
	m.MenuAction(menu, "移除入口", "trash", func() { ed.remove(n) }).Danger()
}

func (ed *menuEditor) entryTools() {
	ui.Divider()
	selected := ui.NewMemoFunc(func() *menuNode {
		ed.revision.Get()
		ed.root.Get()
		ed.selected.Get()
		return ed.chosen()
	}, nil)
	empty := func() bool { return selected.Get() == nil || selected.Get().item.ID == "" }
	unavailable := func() bool { return empty() || selected.Get().item.Placeholder() }
	tool := func(name, icon string, run func(*menuNode)) ui.Element {
		return m.Button(name, icon, true, func() {
			if n := ed.chosen(); n != nil {
				run(n)
			}
		}).Style(s.Width(30), s.Height(28), s.Padding(5))
	}
	ui.Toolbar(func() {
		if ed.surface != m.Pie {
			tool("上移", "up", func(n *menuNode) { ed.move(n, -1) }).Disabled(func() bool { return unavailable() || selected.Get().pos.Index == 0 })
			tool("下移", "down", func(n *menuNode) { ed.move(n, 1) }).Disabled(func() bool {
				if unavailable() {
					return true
				}
				pos := selected.Get().pos
				return pos.Index+1 >= len(ed.layout.Items(pos.Menu))
			})
			tool("移出当前菜单", "parent", ed.moveOut).Disabled(func() bool { return unavailable() || !ed.canMoveOut(selected.Get()) })
		}
		ui.Spacer()
		tool("独立复制", "copy", func(n *menuNode) { ed.duplicate(n, false) }).Disabled(unavailable)
		tool("共享复制", "link", func(n *menuNode) { ed.duplicate(n, true) }).Disabled(unavailable)
		tool("移除入口", "trash", ed.remove).Disabled(empty)
	}).Style(s.Gap(2), s.Padding(0)).Label("安排菜单项")
}
