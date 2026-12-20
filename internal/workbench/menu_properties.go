package workbench

import (
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (ed *menuEditor) properties() {
	type focus struct {
		key     string
		version int
		pie     bool
	}
	ui.DynamicOn(func() focus { return focus{ed.selected.Get(), ed.inspector.Get(), ed.pieSettings.Get()} }, func(state focus) {
		ui.ScrollView().Style(s.Height(s.Fill), s.MinHeight(0), s.Gap(12), s.Padding(14, 14, 18, 14)).Children(func() {
			if state.pie {
				ed.pieFields()
				return
			}
			n := ed.chosen()
			if n == nil || n.item.ID == "" {
				ed.blank()
				return
			}
			item := n.item
			set := func() {
				ed.layout.Set(n.pos.Menu, item)
				ed.refresh()
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				paneTitle("settings-2", "属性")
				ui.Spacer()
				ui.Toolbar(func() {
					m.Button("重置入口", "reset", true, func() { ed.layout.ResetEntry(n.pos); ed.reselect(n.key) }).Style(s.Width(28), s.Padding(4))
				})
			})
			if item.Ref != "" {
				muted("共享入口 · 修改会同步到其他引用")
			}
			if item.Command == "" && item.Dynamic == "" && item.Submenu == "" && !item.Separator {
				muted("提供此入口的扩展已停用")
				muted(string(item.ID))
				return
			}
			if !item.Separator {
				name := ui.NewSignal(item.Title)
				labeled("text", "显示标题", func() { ui.TextInput(name).Placeholder(n.title).Label("菜单标题").Style(s.Width(s.Fill)) })
				onChange(name, func(title string) { item.Title = title; set() })
				if ed.surface == m.Pie {
					short := ui.NewSignal(item.ShortTitle)
					labeled("text", "扇区短标题", func() {
						ui.TextInput(short).Placeholder("跟随显示标题").Label("扇区短标题").Style(s.Width(s.Fill))
					})
					onChange(short, func(title string) { item.ShortTitle = title; set() })
				}
				ed.iconField(item, func(icon string) { item.Icon = icon; set() })
				if ed.surface == m.Popup && ed.current() == ed.initial && (item.Submenu != "" || item.Dynamic != "") {
					layout := ui.NewSignal(item.Layout)
					labels := map[string]string{"": "子菜单", "row": "横排图标", "grid": "网格图标"}
					if item.Dynamic != "" {
						labels[""] = "展开为列表"
					}
					labeled("grid", "布局方式", func() {
						ui.SelectNamed(layout, []string{"", "row", "grid"}, func(v string) string { return labels[v] }).Label("布局方式").Style(s.Width(s.Fill))
					})
					onChange(layout, func(v string) { item.Layout = v; set() })
					ui.Show(func() bool { return layout.Get() == "grid" }, func() {
						cols := item.Columns
						if cols == 0 {
							cols = 3
						}
						count := ui.NewSignal(float64(cols))
						labeled("grid", "列数", func() { ui.NumberInput(count, 1, 10, 1).Label("网格列数") })
						onChange(count, func(v float64) { item.Columns = int(v); set() })
					})
				}
				if item.Command != "" {
					selected := ui.NewSignal(ed.commands.label(item.Command))
					labeled("commands", "执行命令", func() { ui.Combobox(selected, ed.commands.labels).Label("菜单命令").Style(s.Width(s.Fill)) })
					onChange(selected, func(name string) {
						if id, ok := ed.commands.ids[name]; ok && id != item.Command {
							cmd, _ := ed.w.Editor.Commands.Get(id)
							item.Action = p.Action{Command: id, Args: initialArgs(cmd)}
							set()
							ed.reselect(n.key)
						}
					})
					if command, ok := ed.w.Editor.Commands.Get(item.Command); ok {
						commandFields(command, item.Args, func(args p.Args) { item.Args = args; set() })
					}
					if ed.surface == m.Popup || ed.surface == m.Pie {
						targets := map[string]string{"selection": "当前选区", "hit": "指针命中的对象", "resource": "当前工程"}
						current := item.Target
						if current == "" {
							current = "selection"
						}
						target := ui.NewSignal(current)
						labeled("target", "操作目标", func() {
							ui.SelectNamed(target, []string{"selection", "hit", "resource"}, func(value string) string { return targets[value] }).Label("操作目标").Style(s.Width(s.Fill))
						})
						onChange(target, func(v string) { item.Target = v; set() })
					}
				} else if item.Submenu != "" && ed.surface == m.Pie {
					m.Button("编辑子盘", "circle", false, func() {
						ed.parents = append(ed.parents, ed.current())
						ed.root.Set(string(item.Submenu))
					})
				} else if item.Dynamic != "" {
					muted("动态列表 · " + string(item.Dynamic))
				}
			}
			visible := ui.NewSignal(!item.Hidden)
			field("visible", "显示入口", func() { ui.Switch(visible, "").Label("显示入口") })
			onChange(visible, func(v bool) { delete(ed.layout.Options.Hidden, item.ID); item.Hidden = !v; set() })
			condition := ui.NewSignal(item.When)
			conditionField("显示条件", "显示", condition)
			onChange(condition, func(expr string) { item.When = expr; set() })
			ui.Divider()
			ed.previewField(n.pos)
		})
	})
}

func (ed *menuEditor) blank() {
	paneTitle("settings-2", "属性")
	if ed.surface == m.Pie {
		muted("选择扇区可编辑命令、图标和显示条件。")
		m.Button("饼盘设置", "settings", false, func() { ed.pieSettings.Set(true) })
		return
	}
	muted("选择中间的菜单项编辑属性，或在这里添加命令。")
	labeled("text", "显示标题", func() {
		ui.TextInput(ed.name).Label("菜单标题").Placeholder("使用命令名称").Style(s.Width(s.Fill))
	})
	pick := ui.NewSignal("")
	labeled("commands", "执行命令", func() {
		ui.Combobox(pick, ed.commands.labels).Label("菜单命令").Placeholder("选择命令").Style(s.Width(s.Fill))
	})
	m.Button("添加入口", "plus", false, func() {
		id := ed.commands.ids[pick.Peek()]
		if id == "" {
			return
		}
		cmd, _ := ed.w.Editor.Commands.Get(id)
		ed.insert(m.Entry{Title: ed.name.Peek(), Action: p.Action{Command: id, Args: initialArgs(cmd)}})
		ed.name.Set("")
	}).Disabled(func() bool { return pick.Get() == "" })
	ui.Divider()
	muted("将命令拖到文件夹中间可加入子菜单。拖到行的上沿或下沿可调整顺序。")
}

func (ed *menuEditor) iconField(item m.Entry, change func(string)) {
	base := item
	base.Icon = ""
	_, fallback := ed.w.Menus.Label(base)
	icons := append([]string{"自动"}, m.IconNames()...)
	selected := item.Icon
	if selected == "" {
		selected = "自动"
	}
	icon := ui.NewSignal(selected)
	labeled("image", "图标", func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			open := ui.NewSignal(false)
			anchor := ui.Button("").Label("选择图标").Tooltip("选择图标").Style(s.Width(36), s.Padding(6)).OnClick(func() { open.Set(!open.Peek()) })
			anchor.Children(func() {
				ui.DynamicOn(icon.Get, func(name string) {
					if name == "自动" {
						name = fallback
					}
					ui.Icon(m.Icon(name))
				})
			})
			ui.Combobox(icon, icons).Label("菜单图标").Style(s.Grow(1), s.MinWidth(0))
			ui.Popover(anchor, open, func(panel ui.Element) {
				panel.Style(s.Width(300), s.Gap(6), s.Padding(9), s.MaxHeight(s.Percent(90)), panelMotion)
				choose := func(name string) { icon.Set(name); open.Set(false) }
				ui.Toolbar(func() { m.Button("跟随命令图标", fallback, false, func() { choose("自动") }) })
				selection := ui.NewSignal(icon.Peek())
				ui.GridView(icons[1:], func(name string) string { return name }, func(name string, r ui.ListRow) {
					r.Element().Tooltip(name).OnClick(func() { choose(name) }).Style(s.Align(s.Center), s.Justify(s.Center))
					ui.Icon(m.Icon(name)).Style(s.Width(18), s.Height(18))
				}).CellSize(32, 34).Select(selection).ItemLabel(func(name string) string { return name }).OnActivate(choose).Label("图标库").Style(s.Height(274), s.Width(s.Fill), s.Gap(3))
			})
		})
	})
	onChange(icon, func(v string) {
		if v == "自动" {
			v = ""
		}
		change(v)
	})
}

func (ed *menuEditor) previewField(pos m.Position) {
	labeled("visible", "预览上下文", func() {
		ui.Select(ed.preview, []string{"当前画布", "空白处", "多选节点", "只读文档", "扩展缺失"}).Label("预览上下文").Style(s.Width(s.Fill))
	})
	ui.Text(func() string {
		ed.revision.Get()
		item := ed.layout.At(pos)
		source := "内置"
		if item.ID.Owner() == "user" {
			source = "用户"
		} else if item.ID.Owner() != "prg" {
			source = "扩展 · " + item.ID.Owner()
		}
		if _, changed := ed.layout.Options.Local[pos.Menu][item.ID]; changed {
			source += " · 已修改"
		}
		message := ed.reason(item, ed.preview.Get())
		lines := []string{source + " · " + message}
		if item.Command != "" {
			lines = append(lines, string(item.Command))
		}
		if len(item.Args) > 0 {
			raw, _ := json.Marshal(item.Args)
			lines = append(lines, string(raw))
		}
		return strings.Join(lines, "\n")
	}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}
func (ed *menuEditor) reason(item m.Entry, preview string) string {
	if item.Hidden {
		return "已隐藏"
	}
	in := p.Invocation{Scope: &p.Scope{}}
	if ed.w.Current != nil {
		in = ed.w.Current.Stage().View.Invocation("preview")
	}
	switch preview {
	case "空白处", "多选节点":
		count := 0
		if preview == "多选节点" {
			count = 2
		}
		in.Scope = &p.Scope{
			Values: map[p.ID]any{
				"prg:editor.focus": true, "prg:selection.count": count, "prg:selection.nodes": count,
				"prg:selection.alignable": count, "prg:selection.connectable": count, "prg:selection.width-mode": count,
				"prg:selection.edges": 0, "prg:selection.adjustable-edges": 0, "prg:document.read-only": false,
			},
			Capabilities: map[p.ID]bool{"prg:styleable": count > 0, "prg:editable": count > 0, "prg:document.save": true},
		}
	case "只读文档":
		in.Scope = &p.Scope{Parent: in.Scope, Values: map[p.ID]any{"prg:document.read-only": true}, Capabilities: map[p.ID]bool{"prg:document.save": false}}
	case "扩展缺失":
		for _, id := range []p.ID{item.Dynamic, item.Command, item.Submenu} {
			if id != "" && id.Owner() != "prg" && id.Owner() != "user" {
				return "提供此项的扩展已停用"
			}
		}
	}
	cond, err := p.Compile(item.When)
	if err != nil {
		return fmt.Sprintf("显示条件错误 · %v", err)
	}
	if !cond.Allows(in.Scope) {
		return "显示条件不满足"
	}
	if item.Command == "" {
		return "可见"
	}
	cmd, ok := ed.w.Editor.Commands.Get(item.Command)
	if !ok {
		return "命令已卸载"
	}
	if cmd.Validate != nil {
		if err := cmd.Validate(item.Args); err != nil {
			return err.Error()
		}
	}
	if item.Target == "hit" && preview == "空白处" {
		return "指针未命中对象"
	}
	if !cmd.Enabled.Allows(in.Scope) {
		if cmd.Transactional && in.Scope.Lookup("prg:document.read-only") == true {
			return "只读文档不能修改"
		}
		return "当前选区或文档不满足命令条件"
	}
	return "可用"
}
