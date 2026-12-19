package workbench

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type choices struct {
	labels []string
	ids    map[string]p.ID
	names  map[p.ID]string
}

func titles(ids []p.ID, title func(p.ID) string, extra ...string) choices {
	c := choices{labels: extra, ids: map[string]p.ID{}, names: map[p.ID]string{}}
	for _, label := range extra {
		c.ids[label] = ""
	}
	for _, id := range ids {
		name := title(id)
		if name == "" {
			name = string(id)
		}
		if _, used := c.ids[name]; used {
			name += " · " + string(id)
		}
		c.labels = append(c.labels, name)
		c.ids[name] = id
		c.names[id] = name
	}
	return c
}
func (c choices) label(id p.ID) string {
	if title, ok := c.names[id]; ok {
		return title
	}
	return string(id)
}

type actionDraft struct {
	command, name, params *ui.Signal[string]
}

func newActionDraft() actionDraft {
	return actionDraft{ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("{}")}
}

func field(icon, title string, content func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title); ui.Spacer(); content() })
}
func (w *Window) preferences(panel ui.Element) {
	panel.Label("工作台设置").Style(s.Width(s.Percent(94)), s.MaxWidth(740), s.Height(s.Percent(92)), s.MaxHeight(560), panelMotion)
	heading("settings", "工作台设置")
	raw, err := json.Marshal(w.Options)
	if err != nil {
		ui.Text(err.Error())
		return
	}
	var opt Options
	if err := json.Unmarshal(raw, &opt); err != nil {
		ui.Text(err.Error())
		return
	}
	themes := titles(w.Themes.IDs(), func(id p.ID) string { item, _ := w.Themes.Get(id); return item.Title })
	theme := ui.NewSignal(themes.label(p.ID(opt.Theme)))
	profiles := titles(w.Profiles.IDs(), func(id p.ID) string { item, _ := w.Profiles.Get(id); return item.Title }, "自定义")
	profiles.names[""] = "自定义"
	profile := ui.NewSignal(profiles.label(opt.Profile))
	policies := titles(w.Editor.Render.Policies.IDs(), func(id p.ID) string { item, _ := w.Editor.Render.Policies.Get(id); return item.Title })
	policy := ui.NewSignal(policies.label(opt.Policy))
	commands := titles(w.Editor.Commands.IDs(), func(id p.ID) string { item, _ := w.Editor.Commands.Get(id); return item.Title })
	presetName := func(id p.ID) string { item, _ := w.Editor.Presets.Get(id); return item.Title }
	targets := titles(w.targetPresets(), presetName)
	keyDraft := newActionDraft()
	condition := ui.NewSignal("")
	disabled := ui.NewSignal(false)
	continuous := ui.NewSignal(false)
	menuDrafts := []actionDraft{newActionDraft(), newActionDraft(), newActionDraft()}
	grid := ui.NewSignal(opt.Grid)
	reduced := ui.NewSignal(opt.Reduced)
	keyboard := ui.NewSignal(opt.Keyboard)
	timeout := ui.NewSignal(float64(opt.Timeout))
	section := ui.NewSignal(0)
	version := ui.NewSignal(0)
	refresh := func() { version.Set(version.Peek() + 1) }
	labels := []string{"画布", "创建", "快捷键", "菜单栏", "右键菜单", "饼盘"}
	tabs := ui.Tabs(section, make([]string, len(labels))...)
	tabs.Label("设置分类").Style(s.Width(s.Fill))
	icons := []string{"layers", "plus", "keyboard", "menu", "select", "palette"}
	panels := make([]func(), len(labels))
	for n, name := range labels {
		tabs.Choice(n).Style(ui.Animate(feedback), s.Gap(6)).Label(name).Children(func() { ui.Icon(m.Icon(icons[n])); ui.Text(name) })
		panels[n] = func() {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(13), s.Padding(8, 12), ui.Animate(feedback), s.Enter(s.Opacity(0), s.Y(4))).Children(func() {
				switch n {
				case 0:
					ui.Form(func() {
						ui.Field("配置档", func() { ui.Select(profile, profiles.labels).Label("当前配置档").Style(s.Width(240)) })
						if len(themes.labels) > 0 {
							ui.Field("主题", func() { ui.Select(theme, themes.labels).Label("主题选择").Style(s.Width(240)) })
						}
						ui.Field("细节策略", func() { ui.Select(policy, policies.labels).Label("LOD 策略").Style(s.Width(240)) })
						ui.Field("点阵背景", func() { ui.Switch(grid, "").Label("点阵背景") })
						ui.Field("纯键盘模式", func() { ui.Switch(keyboard, "").Label("纯键盘模式") })
						ui.Field("减少动画", func() { ui.Switch(reduced, "").Label("减少动画") })
						ui.Field("序列等待（毫秒）", func() { ui.NumberInput(timeout, 0, 60000, 50).Label("序列等待") })
					})
					if w.Current != nil {
						if resolved, err := w.Effective(w.Current.Stage()); err == nil {
							ui.Text(fmt.Sprintf("当前来源    LOD · %s    点阵 · %s    动画 · %s", resolved.PolicySource, resolved.GridSource, resolved.ReducedSource)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						}
					}
				case 1:
					ui.Form(func() {
						for _, id := range w.Editor.Gestures.IDs() {
							b, _ := w.Editor.Gestures.Get(id)
							name := gestureTitle(b)
							idx := slices.IndexFunc(opt.Rules, func(rule e.Binding) bool { return rule.Gesture == b.Gesture && slices.Equal(rule.Held, b.Held) })
							source := string(id.Owner())
							if idx >= 0 {
								b = opt.Rules[idx]
								source = "用户"
							}
							args := p.Args{}
							maps.Copy(args, b.Action.Args)
							b.Action.Args = args
							applyRule := func() {
								if idx < 0 {
									idx = len(opt.Rules)
									opt.Rules = append(opt.Rules, b)
								} else {
									opt.Rules[idx] = b
								}
							}
							presets := titles(w.presets(strings.HasPrefix(b.Gesture, "secondary.")), presetName, "禁用", "每次询问")
							selected := presets.label(p.ID(b.Action.Args["preset"]))
							if b.Disabled {
								selected = "禁用"
							}
							if b.Ask {
								selected = "每次询问"
							}
							pick := ui.NewSignal(selected)
							if source == "prg" {
								source = "默认"
							}
							ui.Field(name+" · "+source, func() { ui.Combobox(pick, presets.labels).Label(name).Style(s.Width(268)) })
							ui.Watch(pick.Get, func(value, _ string) {
								if value == selected && idx < 0 {
									return
								}
								b.Disabled = value == "禁用"
								b.Ask = value == "每次询问"
								if !b.Disabled && !b.Ask {
									args["preset"] = string(presets.ids[value])
								}
								applyRule()
							})
							if b.Gesture == "secondary.drag.empty" {
								target := ui.NewSignal(targets.label(p.ID(args["targetPreset"])))
								ui.Field("空白处新建节点", func() { ui.Combobox(target, targets.labels).Label("目标节点预设").Style(s.Width(268)) })
								ui.Watch(target.Get, func(value, _ string) {
									if value == targets.label(p.ID(args["targetPreset"])) {
										return
									}
									args["targetPreset"] = string(targets.ids[value])
									applyRule()
								})
							}
						}
					})
				case 2:
					command, keys, params := keyDraft.command, keyDraft.name, keyDraft.params
					ui.Form(func() {
						ui.Field("命令", func() {
							ui.Combobox(command, commands.labels).Placeholder("查找命令").Label("绑定命令").Style(s.Width(310))
						})
						ui.Field("序列", func() { ui.TextInput(keys).Placeholder("ctrl+k ctrl+c").Label("绑定按键").Style(s.Width(310)) })
						ui.Field("参数 JSON", func() { ui.TextInput(params).Label("快捷键参数").Style(s.Width(310)) })
						ui.Field("生效条件", func() { ui.TextInput(condition).Label("快捷键条件").Style(s.Width(310)) })
						ui.Field("按住时持续执行", func() { ui.Switch(continuous, "").Label("持续绑定") })
						ui.Field("禁用此按键", func() { ui.Switch(disabled, "").Label("禁用按键") })
					})
					m.Button("添加快捷键", "plus", false, func() {
						b := p.Binding{Key: keys.Peek(), Condition: condition.Peek(), Disabled: disabled.Peek(), Continuous: continuous.Peek(), Action: p.Action{Command: commands.ids[command.Peek()]}}
						if err := json.Unmarshal([]byte(params.Peek()), &b.Args); err != nil {
							w.report(err)
							return
						}
						if _, err := p.NewKeys([]p.Binding{b}, 0); err != nil {
							w.report(err)
							return
						}
						if !b.Disabled {
							cmd, ok := w.Editor.Commands.Get(b.Command)
							if !ok || b.Continuous && cmd.Hold == nil || !b.Continuous && cmd.Run == nil && len(cmd.Macro) == 0 {
								w.report(fmt.Errorf("请选择支持该触发方式的命令"))
								return
							}
							if cmd.Validate != nil {
								if err := cmd.Validate(b.Args); err != nil {
									w.report(err)
									return
								}
							}
						}
						opt.Keys = append(opt.Keys, b)
						refresh()
					})
					ui.DynamicOn(version.Get, func(_ int) {
						for i, b := range opt.Keys {
							desc := commands.label(b.Command)
							if b.Disabled {
								desc = "已禁用"
							}
							field("keyboard", b.Key+"   "+desc, func() {
								m.Button("移除绑定", "trash", true, func() { opt.Keys = slices.Delete(opt.Keys, i, i+1); refresh() })
							})
						}
					})
					if w.Current != nil {
						keys := w.Current.Stage().View.Keys
						ui.Text(strings.Join(keys.Trace, " · "))
						for _, conflict := range keys.Conflicts {
							ui.Text(conflict)
						}
					}
				default:
					id := []p.ID{w.Setup.Bar, w.Setup.Popup, w.Setup.Pie}[n-3]
					def, _ := w.Menus.Menus.Get(id)
					if opt.Menus.Items == nil {
						opt.Menus.Items = map[p.ID][]p.ID{}
					}
					if opt.Menus.Entries == nil {
						opt.Menus.Entries = map[p.ID]m.Entry{}
					}
					items, err := w.Menus.Order(id, opt.Menus)
					if err != nil {
						ui.Text(err.Error())
						return
					}
					if opt.Menus.Removed == nil {
						opt.Menus.Removed = map[p.ID]map[p.ID]bool{}
					}
					update := func() { opt.Menus.Items[id] = items; refresh() }
					draft := menuDrafts[n-3]
					cmd, name, args := draft.command, draft.name, draft.params
					ui.Form(func() {
						ui.Field("命令", func() {
							ui.Combobox(cmd, commands.labels).Placeholder("查找命令").Label("菜单命令").Style(s.Width(310))
						})
						ui.Field("标题", func() { ui.TextInput(name).Placeholder("使用命令名称").Label("菜单标题").Style(s.Width(310)) })
						ui.Field("参数 JSON", func() { ui.TextInput(args).Label("菜单参数").Style(s.Width(310)) })
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						m.Button("添加入口", "plus", false, func() {
							if cmd.Peek() == "" {
								return
							}
							var params p.Args
							if err := json.Unmarshal([]byte(args.Peek()), &params); err != nil {
								w.report(err)
								return
							}
							key := p.ID(fmt.Sprintf("user:item.%d", len(opt.Menus.Entries)+1))
							opt.Menus.Entries[key] = m.Entry{ID: key, Title: name.Peek(), Action: p.Action{Command: commands.ids[cmd.Peek()], Args: params}}
							if pos := slices.Index(items, ""); def.Surface == m.Pie && pos >= 0 {
								items[pos] = key
							} else {
								items = append(items, key)
							}
							update()
						})
						m.Button("恢复默认", "undo", false, func() {
							delete(opt.Menus.Items, id)
							delete(opt.Menus.Removed, id)
							items, err = w.Menus.Order(id, opt.Menus)
							if err != nil {
								w.report(err)
								return
							}
							refresh()
						})
					})
					ui.DynamicOn(version.Get, func(_ int) {
						for i, key := range items {
							entry, ok := opt.Menus.Entries[key]
							if !ok {
								entry, _ = w.Menus.Entries.Get(key)
							}
							title := entry.Title
							if title == "" {
								command, _ := w.Editor.Commands.Get(entry.Command)
								title = command.Title
							}
							if title == "" {
								title = "空槽"
							}
							field(entry.Icon, m.SlotName(i, title), func() {
								m.Button("上移", "up", true, func() {
									if i > 0 {
										items[i-1], items[i] = items[i], items[i-1]
										update()
									}
								})
								m.Button("下移", "down", true, func() {
									if i+1 < len(items) {
										items[i+1], items[i] = items[i], items[i+1]
										update()
									}
								})
								m.Button("移除入口", "trash", true, func() {
									if key != "" && key.Owner() != "user" {
										if opt.Menus.Removed[id] == nil {
											opt.Menus.Removed[id] = map[p.ID]bool{}
										}
										opt.Menus.Removed[id][key] = true
									}
									if def.Surface == m.Pie {
										items[i] = ""
									} else {
										items = slices.Delete(items, i, i+1)
									}
									update()
								})
							})
						}
					})
				}
			})
		}
	}
	ui.TabPanels(section, panels...).Style(s.Grow(1), s.MinHeight(0))
	ui.Divider()
	ui.Row().Style(s.Justify(s.End), s.Gap(10)).Children(func() {
		m.Button("取消", "close", false, func() { w.settings.Set(false) })
		m.Primary("应用设置", "check", func() {
			opt.Timeout = int(timeout.Peek())
			if id, ok := themes.ids[theme.Peek()]; ok {
				opt.Theme = string(id)
			}
			if id, ok := profiles.ids[profile.Peek()]; ok {
				opt.Profile = id
			}
			if id, ok := policies.ids[policy.Peek()]; ok {
				opt.Policy = id
			}
			opt.Grid = grid.Peek()
			opt.Keyboard = keyboard.Peek()
			opt.Reduced = reduced.Peek()
			w.barState = ""
			if err := w.Apply(opt); err != nil {
				w.report(err)
				return
			}
			if w.Setup.Persist != nil {
				if err := w.Setup.Persist(opt); err != nil {
					w.report(err)
					return
				}
			}
			w.settings.Set(false)
		})
	})
}
