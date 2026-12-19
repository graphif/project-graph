package workbench

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func field(icon, title string, content func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title); ui.Spacer(); content() })
}
func (w *Window) preferences(panel ui.Element) {
	panel.Label("工作台设置").Style(s.Width(700), s.Height(462))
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
	themes, themeID := []string{}, map[string]string{}
	currentTheme := opt.Theme
	for _, id := range w.Themes.IDs() {
		item, _ := w.Themes.Get(id)
		themes = append(themes, item.Title)
		themeID[item.Title] = string(id)
		if string(id) == opt.Theme {
			currentTheme = item.Title
		}
	}
	theme := ui.NewSignal(currentTheme)
	profiles, profileID := []string{"自定义"}, map[string]p.ID{"自定义": ""}
	currentProfile := "自定义"
	for _, id := range w.Profiles.IDs() {
		item, _ := w.Profiles.Get(id)
		profiles = append(profiles, item.Title)
		profileID[item.Title] = id
		if id == opt.Profile {
			currentProfile = item.Title
		}
	}
	profile := ui.NewSignal(currentProfile)
	policy := ui.NewSignal(string(opt.Policy))
	grid := ui.NewSignal(opt.Grid)
	reduced := ui.NewSignal(opt.Reduced)
	keyboard := ui.NewSignal(opt.Keyboard)
	timeout := ui.NewSignal(strconv.Itoa(opt.Timeout))
	section := ui.NewSignal(0)
	version := ui.NewSignal(0)
	refresh := func() { version.Set(version.Peek() + 1) }
	ui.Row().Style(s.Gap(6)).Children(func() {
		for n, entry := range []struct{ name, icon string }{{"画布", "layers"}, {"创建", "plus"}, {"快捷键", "keyboard"}, {"菜单栏", "menu"}, {"右键", "select"}, {"饼盘", "palette"}} {
			m.Button(entry.name, entry.icon, false, func() { section.Set(n) })
		}
	})
	ui.Divider()
	ui.ScrollView().Style(s.Grow(1), s.Gap(12), s.Padding(6)).Children(func() {
		ui.DynamicOn(section.Get, func(n int) {
			switch n {
			case 0:
				field("layers", "配置档", func() { ui.Select(profile, profiles).Label("当前配置档") })
				if len(themes) > 0 {
					field("palette", "主题", func() { ui.Select(theme, themes).Label("主题选择") })
				}
				if w.Current != nil {
					if resolved, err := w.Effective(w.Current.Stage()); err == nil {
						ui.Text(fmt.Sprintf("当前来源    LOD · %s    点阵 · %s    动画 · %s", resolved.PolicySource, resolved.GridSource, resolved.ReducedSource)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				}
				var policies []string
				for _, id := range w.Editor.Render.Policies.IDs() {
					policies = append(policies, string(id))
				}
				field("layers", "细节策略", func() { ui.Select(policy, policies).Label("LOD 策略") })
				field("grid", "点阵背景", func() { ui.Switch(grid, "").Label("点阵背景") })
				field("keyboard", "纯键盘模式", func() { ui.Switch(keyboard, "").Label("纯键盘模式") })
				field("fit", "减少动画", func() { ui.Switch(reduced, "").Label("减少动画") })
				field("clock", "序列等待（毫秒）", func() { ui.TextInput(timeout).Label("序列等待").Style(s.Width(112)) })
			case 1:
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
					selected := b.Action.Args["preset"]
					if b.Disabled {
						selected = "禁用"
					}
					if b.Ask {
						selected = "每次询问"
					}
					pick := ui.NewSignal(selected)
					choices := []string{"禁用", "每次询问"}
					for _, key := range w.presets(strings.HasPrefix(b.Gesture, "secondary.")) {
						choices = append(choices, string(key))
					}
					field("plus", name+" · "+source, func() { ui.Select(pick, choices).Label(name) })
					ui.Watch(pick.Get, func(value, _ string) {
						b.Disabled = value == "禁用"
						b.Ask = value == "每次询问"
						if !b.Disabled && !b.Ask {
							args["preset"] = value
						}
						applyRule()
					})
					if b.Gesture == "secondary.drag.empty" {
						target := ui.NewSignal(args["targetPreset"])
						field("plus", "空白处新建节点", func() { ui.Select(target, w.targetPresets()).Label("目标节点预设") })
						ui.Watch(target.Get, func(value, _ string) {
							args["targetPreset"] = value
							applyRule()
						})
					}
				}
			case 2:
				command := ui.NewSignal("")
				keys := ui.NewSignal("")
				condition := ui.NewSignal("")
				params := ui.NewSignal("{}")
				disabled := ui.NewSignal(false)
				continuous := ui.NewSignal(false)
				var commands []string
				for _, id := range w.Editor.Commands.IDs() {
					commands = append(commands, string(id))
				}
				field("commands", "命令", func() { ui.Select(command, commands).Label("绑定命令") })
				field("keyboard", "序列", func() { ui.TextInput(keys).Placeholder("ctrl+k ctrl+c").Label("绑定按键").Style(s.Width(260)) })
				field("pencil", "参数 JSON", func() { ui.TextInput(params).Label("快捷键参数").Style(s.Width(260)) })
				field("select", "生效条件", func() { ui.TextInput(condition).Label("快捷键条件").Style(s.Width(260)) })
				field("clock", "按住时持续执行", func() { ui.Switch(continuous, "").Label("持续绑定") })
				field("lock", "禁用此按键", func() { ui.Switch(disabled, "").Label("禁用按键") })
				m.Button("添加快捷键", "plus", false, func() {
					b := p.Binding{Key: keys.Peek(), Condition: condition.Peek(), Disabled: disabled.Peek(), Continuous: continuous.Peek(), Action: p.Action{Command: p.ID(command.Peek())}}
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
						desc := string(b.Command)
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
				var choices []string
				for _, cmd := range w.Editor.Commands.IDs() {
					choices = append(choices, string(cmd))
				}
				cmd := ui.NewSignal("")
				name := ui.NewSignal("")
				args := ui.NewSignal("{}")
				field("commands", "命令", func() { ui.Select(cmd, choices).Label("菜单命令") })
				field("text", "标题", func() { ui.TextInput(name).Label("菜单标题").Style(s.Width(260)) })
				field("pencil", "参数 JSON", func() { ui.TextInput(args).Label("菜单参数").Style(s.Width(260)) })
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
						opt.Menus.Entries[key] = m.Entry{ID: key, Title: name.Peek(), Action: p.Action{Command: p.ID(cmd.Peek()), Args: params}}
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
	})
	ui.Row().Style(s.Justify(s.End), s.Gap(10)).Children(func() {
		m.Button("取消", "close", false, func() { w.settings.Set(false) })
		m.Button("应用设置", "check", false, func() {
			n, err := strconv.Atoi(timeout.Peek())
			if err != nil {
				w.report(err)
				return
			}
			opt.Timeout = n
			if id, ok := themeID[theme.Peek()]; ok {
				opt.Theme = id
			}
			opt.Profile = profileID[profile.Peek()]
			opt.Policy = p.ID(policy.Peek())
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
