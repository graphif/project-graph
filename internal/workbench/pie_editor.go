package workbench

import (
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (ed *menuEditor) pie() {
	remove := ui.NewSignal(false)
	ui.AlertDialog(remove, "删除当前饼盘？", "应用设置后将移除这个饼盘及其触发键。", ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "删除饼盘", Destructive: true, OnClick: func() {
		id := ed.current()
		ed.layout.Reset(id)
		delete(ed.layout.Options.Definitions, id)
		ed.resetView()
	}})
	ui.Toolbar(func() {
		m.Button("新建饼盘", "plus", true, func() {
			ids, _ := ed.targets()
			id := ed.layout.NewMenu(m.Definition{Surface: m.Pie, Title: fmt.Sprintf("饼盘 %d", len(ids)+1), Icon: "circle", Items: make([]p.ID, 8), Radius: 146})
			ed.root.Set(string(id))
			ed.pieSettings.Set(true)
		})
		m.Button("编辑饼盘", "settings", true, func() { ed.pieSettings.Set(true); ed.selected.Set("") })
		m.Button("添加子盘", "child", true, func() { ed.newFolder(false) })
		m.Button("返回上一级", "parent", true, func() {
			if n := len(ed.parents); n > 0 {
				id := ed.parents[n-1]
				ed.parents = ed.parents[:n-1]
				ed.pieSettings.Set(false)
				ed.root.Set(string(id))
			}
		}).Disabled(func() bool { return !ed.layout.Definition(p.ID(ed.root.Get())).Nested })
		ui.Spacer()
		m.Button("移除饼盘", "trash", true, func() { remove.Set(true) }).Disabled(func() bool {
			id := p.ID(ed.root.Get())
			return id == ed.initial || ed.layout.Definition(id).Nested
		})
	}).Label("管理饼盘").Style(s.Gap(2), s.Padding(0))
	box := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Overflow(s.Clip))
	size := box.Size()
	box.Children(func() {
		type geometry struct {
			size     ui.Size
			revision int
		}
		ui.DynamicOn(func() geometry { return geometry{size.Get(), ed.revision.Get()} }, func(state geometry) {
			w, h := state.size.Width, state.size.Height
			if w == 0 || h == 0 {
				return
			}
			def := ed.layout.Definition(ed.current())
			nodes := ed.nodes(ed.current(), nil)
			radius := min((w-92)/2, (h-68)/2, float32(def.PieRadius()))
			if radius < 78 || len(nodes) > 12 || float64(radius)*math.Pi*2/float64(len(nodes)) < 56 {
				ed.slotList(nodes)
				return
			}
			for i, n := range nodes {
				x, y := def.SlotOffset(i, len(nodes), float64(radius))
				title := n.item.ShortTitle
				if title == "" {
					title = n.title
				}
				label := m.SlotName(i, title)
				b := ui.Button("").Label(label).Tooltip(label).OnClick(func() { ed.selectSlot(n) }).Style(
					s.Position(s.Absolute), s.Top(h/2+y-25), s.Left(w/2+x-42), s.Height(50), s.Width(84),
					s.Padding(4), s.Overflow(s.Clip), s.Direction(s.Vertical), s.Gap(3), s.Radius(10))
				ed.slotTarget(n, b)
				b.Children(func() { ui.Icon(m.Icon(n.icon)); ui.Text(title).Style(s.NoWrap(true), s.FontSize(12), s.MinWidth(0)) })
			}
			title := strings.ToUpper(def.Trigger)
			if title == "" {
				title = "设置"
			}
			ui.Button(title).Label("饼盘参数").Tooltip("编辑饼盘名称、触发键和布局").OnClick(func() {
				ed.selected.Set("")
				ed.pieSettings.Set(true)
			}).Style(s.Position(s.Absolute), s.Left(w/2-32), s.Top(h/2-23), s.Width(64), s.Height(46), s.Radius(23), s.Padding(3), s.MaxLines(1))
		})
	})
	ui.Text(func() string {
		ed.revision.Get()
		def := ed.layout.Definition(ed.current())
		if def.Disabled {
			return "已停用"
		}
		if def.Nested {
			return "从上一级饼盘打开"
		}
		if def.Trigger == "" {
			return "尚未设置触发键"
		}
		return "按住 " + strings.ToUpper(def.Trigger) + " 选择，松开确认"
	}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ed.entryTools()
}

func (ed *menuEditor) selectSlot(n *menuNode) { ed.pieSettings.Set(false); ed.selected.Set(n.key) }
func (ed *menuEditor) slotTarget(n *menuNode, el ui.Element) {
	hot := ui.NewSignal(false)
	if n.item.ID != "" {
		el.Drag(menuDrag{from: n}).PopoverMenu(func(menu *ui.Menu) { ed.itemMenu(menu, n) })
	}
	el.Style(ui.Animate(feedback), s.Dynamic(func() s.Attr {
		if hot.Get() {
			return s.Of(s.Scale(1.05), s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent))
		}
		if ed.selected.Get() == n.key {
			return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent))
		}
		if n.item.Hidden {
			return s.Opacity(.48)
		}
		return s.Attr{}
	})).OnDragOver(func(_ menuDrag, over bool) { hot.Set(over) }).OnDrop(func(d menuDrag, _ ui.Point) {
		ed.pieSettings.Set(false)
		ed.drop(d, n.pos, nil)
	})
}
func (ed *menuEditor) slotList(nodes []*menuNode) {
	label := func(n *menuNode) string { return m.SlotName(n.pos.Index, n.title) }
	ui.List(nodes, func(n *menuNode) string { return n.key }, func(n *menuNode, row ui.ListRow) {
		ed.slotTarget(n, row.Element())
		ui.Row().Style(s.Align(s.Center), s.Padding(5, 8), s.Gap(8)).Children(func() { ui.Icon(m.Icon(n.icon)); ui.Text(label(n)).Style(s.NoWrap(true)) })
	}).Select(ed.selected).OnActivate(ed.selectSlot).RowHeight(35).RowLabel(label).Label("饼盘槽位").Style(s.Height(s.Fill))
	onChange(ed.selected, func(key string) {
		if key != "" {
			ed.pieSettings.Set(false)
		}
	})
}

func (ed *menuEditor) pieFields() {
	id := ed.current()
	def := ed.layout.Definition(id)
	set := func() { ed.layout.Options.Definitions[id] = def; ed.refresh() }
	paneTitle("settings", "饼盘设置")
	enabled := ui.NewSignal(!def.Disabled)
	field("visible", "启用饼盘", func() { ui.Switch(enabled, "").Label("启用饼盘") })
	onChange(enabled, func(v bool) { def.Disabled = !v; set() })
	name := ui.NewSignal(def.Title)
	labeled("text", "名称", func() { ui.TextInput(name).Label("饼盘名称").Style(s.Width(s.Fill)) })
	onChange(name, func(v string) { def.Title = v; set() })
	if !def.Nested {
		trigger := ui.NewSignal(def.Trigger)
		labeled("keyboard", "按住触发", func() {
			ui.TextInput(trigger).Label("饼盘触发键").Placeholder("例如 q 或 alt+j").Style(s.Width(s.Fill))
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				shortcutRecorder(trigger, "录制饼盘组合键")
				sequenceRecorder(trigger, true)
			})
			ui.Text(func() string {
				ed.revision.Get()
				key := strings.TrimSpace(trigger.Get())
				if key == "" {
					return ""
				}
				if _, err := p.NewKeys([]p.Binding{{Key: key, Continuous: true}}, 0); err != nil {
					return err.Error()
				}
				ids, _ := ed.targets()
				for _, other := range ids {
					entry := ed.layout.Definition(p.ID(other))
					if !entry.Disabled && p.ID(other) != id && keySequence(entry.Trigger) == keySequence(key) {
						return "触发键已用于饼盘「" + entry.Title + "」"
					}
				}
				return ""
			}).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})
		onChange(trigger, func(v string) { def.Trigger = strings.TrimSpace(v); set() })
	}
	count := ui.NewSignal(float64(len(ed.layout.Items(id))))
	labeled("circle", "扇区数", func() { ui.NumberInput(count, 1, 32, 1).Label("扇区数") })
	onChange(count, func(v float64) {
		items := ed.layout.Items(id)
		size := int(v)
		if size < len(items) && slices.ContainsFunc(items[size:], func(id p.ID) bool { return id != "" }) {
			count.Set(float64(len(items)))
			ed.w.report(fmt.Errorf("请先移走或删除第 %d 至 %d 槽的命令", size+1, len(items)))
			return
		}
		next := make([]p.ID, size)
		copy(next, items)
		ed.layout.SetItems(id, next)
		ed.refresh()
	})
	radius := ui.NewSignal(def.PieRadius())
	labeled("ruler", "半径（DIP）", func() { ui.NumberInput(radius, 80, 500, 2).Label("饼盘半径") })
	onChange(radius, func(v float64) { def.Radius = v; set() })
	dead := def.DeadZone
	if dead == 0 {
		dead = 24
	}
	deadZone := ui.NewSignal(dead)
	labeled("target", "中心取消区半径（DIP）", func() { ui.NumberInput(deadZone, 1, 200, 1).Label("中心死区") })
	onChange(deadZone, func(v float64) { def.DeadZone = v; set() })
	angle := ui.NewSignal(def.Angle)
	labeled("rotate", "首项相对正上方的角度", func() { ui.NumberInput(angle, -360, 360, 5).Label("起始角度") })
	onChange(angle, func(v float64) { def.Angle = v; set() })
	reverse := ui.NewSignal(def.CounterClockwise)
	field("rotate", "逆时针排列", func() { ui.Switch(reverse, "").Label("逆时针排列") })
	onChange(reverse, func(v bool) { def.CounterClockwise = v; set() })
	when := ui.NewSignal(def.When)
	conditionField("启用条件", "启用", when)
	onChange(when, func(expr string) { def.When = expr; set() })
}
