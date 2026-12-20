package workbench

import (
	"fmt"
	"maps"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (w *Workspace) presetFields() map[string]e.PropertyEditor {
	fields := map[string]e.PropertyEditor{}
	for _, id := range w.Editor.PropertyEditors.IDs() {
		spec, _ := w.Editor.PropertyEditors.Get(id)
		fields[spec.Field] = spec
	}
	return fields
}

func (w *Workspace) validatePresets(opt Options) error {
	fields := w.presetFields()
	for id, props := range opt.PresetDefaults {
		preset, ok := w.Editor.Presets.Get(id)
		if !ok {
			continue
		}
		for _, key := range preset.Settings {
			spec, ok := fields[key]
			if !ok || props[key] == nil {
				continue
			}
			value := props.String(key)
			if spec.Number != nil {
				value = string(props[key])
			}
			if spec.Validate != nil {
				if err := spec.Validate(value); err != nil {
					return fmt.Errorf("%s · %s · %w", preset.Title, spec.Label, err)
				}
			}
			if len(spec.Options) > 0 && !slices.Contains(spec.Options, value) {
				return fmt.Errorf("%s · %s 的选项无效", preset.Title, spec.Label)
			}
		}
	}
	return nil
}

func (w *Window) creationSettings(opt *Options) func() {
	if opt.PresetDefaults == nil {
		opt.PresetDefaults = map[p.ID]g.Props{}
	}
	gestures := settingsGroup{title: "创建行为", icon: "mouse"}
	for _, id := range w.Editor.Gestures.IDs() {
		b, _ := w.Editor.Gestures.Get(id)
		gestures.items = append(gestures.items, w.gestureSettings(opt, id, b)...)
	}
	groups := []settingsGroup{gestures}
	specs := w.presetFields()
	for _, id := range w.Editor.Presets.IDs() {
		preset, _ := w.Editor.Presets.Get(id)
		if len(preset.Settings) == 0 {
			continue
		}
		def, ok := w.Editor.Types.Resolve(preset.Type)
		if !ok {
			continue
		}
		values := def.Defaults
		maps.Copy(values, preset.Properties)
		group := settingsGroup{title: preset.Title, icon: preset.Icon}
		version := ui.NewSignal(0)
		for _, key := range preset.Settings {
			spec, ok := specs[key]
			if !ok || spec.Hidden || spec.ReadOnly {
				continue
			}
			group.items = append(group.items, presetSetting(id, preset, spec, values, opt, version))
		}
		group.items = append(group.items, setting{"reset", "恢复预设", "恢复新建" + preset.Title + "的全部默认样式。", func() {
			m.Button("恢复默认", "reset", false, func() { delete(opt.PresetDefaults, id); version.Update(func(i int) int { return i + 1 }) })
		}})
		groups = append(groups, group)
	}
	return settingsBrowser(groups)
}
func (w *Window) gestureSettings(opt *Options, id p.ID, base e.Binding) []setting {
	title := gestureTitle(base)
	cmd, _ := w.Editor.Commands.Get(base.Action.Command)
	presetName := func(id p.ID) string { p, _ := w.Editor.Presets.Get(id); return p.Title }
	find := func() int {
		return slices.IndexFunc(opt.Rules, func(rule e.Binding) bool {
			return rule.Base == id || rule.Base == "" && rule.Gesture == base.Gesture && slices.Equal(rule.Held, base.Held)
		})
	}
	get := func() e.Binding {
		b := base
		if i := find(); i >= 0 {
			b = opt.Rules[i]
		}
		b.Action.Args = maps.Clone(b.Action.Args)
		b.Base = id
		return b
	}
	update := func(b e.Binding) {
		index := find()
		if b.Disabled == base.Disabled && b.Ask == base.Ask && maps.Equal(b.Action.Args, base.Action.Args) {
			if index >= 0 {
				opt.Rules = slices.Delete(opt.Rules, index, index+1)
			}
		} else if index < 0 {
			opt.Rules = append(opt.Rules, b)
		} else {
			opt.Rules[index] = b
		}
	}
	icon := cmd.Icon
	if icon == "" {
		icon = "mouse"
	}
	if base.Action.Args["preset"] == "" {
		return []setting{{icon, title, cmd.Title, func() {
			active := ui.NewSignal(!get().Disabled)
			ui.Switch(active, "").Label(title)
			onChange(active, func(value bool) { b := get(); b.Disabled = !value; update(b) })
		}}}
	}
	var rows []setting
	for _, arg := range []string{"preset", "targetPreset"} {
		defaultID := p.ID(base.Action.Args[arg])
		if defaultID == "" {
			continue
		}
		def, _ := w.Editor.Presets.Get(defaultID)
		name := title
		extras := []string{"禁用", "每次询问"}
		ids := w.presets(def.Relation)
		if base.Gesture == "text.tab" {
			extras = []string{"禁用"}
		}
		if arg == "targetPreset" {
			ids = w.targetPresets()
			name = title + " · 新节点"
			extras = nil
		}
		control := name
		if arg == "targetPreset" && base.Gesture == "secondary.drag.empty" {
			control = "目标节点预设"
		}
		items := titles(ids, presetName, extras...)
		rows = append(rows, setting{icon, name, "默认 · " + items.label(defaultID), func() {
			read := func() string {
				b := get()
				if arg == "preset" {
					if b.Disabled {
						return "禁用"
					}
					if b.Ask {
						return "每次询问"
					}
				}
				return items.label(p.ID(b.Action.Args[arg]))
			}
			selected := ui.NewSignal(read())
			ui.Column().Style(s.Width(188), s.Gap(3)).Children(func() {
				ui.Select(selected, items.labels).Label(control).Style(s.Width(s.Fill))
				ui.Text(func() string {
					value := selected.Get()
					if value == "禁用" || value == "每次询问" {
						return "用户选择"
					}
					key := items.ids[value]
					item, ok := w.Editor.Presets.Get(key)
					if !ok {
						return "预设未加载"
					}
					source := "用户"
					if key == defaultID {
						source = "默认"
					}
					return source + " · " + string(item.Type)
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			})
			onChange(selected, func(value string) {
				b := get()
				if arg == "preset" {
					b.Disabled = value == "禁用"
					b.Ask = value == "每次询问"
				}
				if next := items.ids[value]; next != "" {
					b.Action.Args[arg] = string(next)
				}
				update(b)
			})
		}})
	}
	return rows
}
func presetSetting(id p.ID, preset e.Preset, spec e.PropertyEditor, base g.Props, opt *Options, version *ui.Signal[int]) setting {
	key := spec.Field
	icon := preset.Icon
	if spec.Color {
		icon = "palette"
	}
	if spec.Number != nil {
		icon = "ruler"
	}
	notes := map[string]string{
		"fontSize":    "画布缩放到 100% 时的文字大小，同时影响节点内边距。",
		"fontFamily":  "输入本机安装的字体名称，留空使用默认字体。",
		"fontWeight":  "400 为常规字重，700 为粗体。",
		"borderStyle": "选择实线、虚线或隐藏外框。",
		"color":       "点击色块选色，清空色值可跟随主题。",
		"stroke":      "只设置外框颜色，填充颜色单独指定。",
		"lineType":    "选择实线、虚线或双线。",
		"arrow":       "指定在起点、终点或两端绘制箭头。",
		"arrowType":   "设置箭头形状和填充方式。",
		"route":       "选择两个端点之间的走线方式。",
	}
	return setting{icon, spec.Label, notes[key], func() {
		ui.DynamicOn(version.Get, func(int) {
			props := opt.PresetDefaults[id]
			set := func(value any) {
				if opt.PresetDefaults[id] == nil {
					opt.PresetDefaults[id] = g.Props{}
				}
				if value == "" {
					delete(opt.PresetDefaults[id], key)
					return
				}
				_ = opt.PresetDefaults[id].Put(key, value)
			}
			if limits := spec.Number; limits != nil {
				value := ui.NewSignal(props.Number(key, base.Number(key, limits.Default)))
				ui.NumberInput(value, limits.Min, limits.Max, limits.Step).Label(spec.Label).Style(s.Width(150))
				onChange(value, func(v float64) { set(v) })
				return
			}
			initial := base.String(key)
			if props[key] != nil {
				initial = props.String(key)
			}
			if initial == "" && len(spec.Options) > 0 {
				initial = spec.Options[0]
			}
			value := ui.NewSignal(initial)
			switch {
			case spec.Color:
				colorField(spec.Label, value)
			case len(spec.Options) > 0:
				ui.SelectNamed(value, spec.Options, optionTitle).Label(spec.Label).Style(s.Width(185))
			default:
				ui.TextInput(value).Label(spec.Label).Placeholder("系统默认").Style(s.Width(185))
			}
			onChange(value, func(v string) { set(v) })
		})
	}}
}
