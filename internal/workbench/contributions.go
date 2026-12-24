package workbench

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (w *Window) ShowContributions() { w.debug.Set(true) }

type contribution struct {
	ContributionID         string
	ID                     p.ID
	Category, Title, Owner string
	Fields                 map[string]any
	search                 string
}

// An extension may intentionally use the same local ID for a type and its
// renderer. Qualify it by the canonical contribution point, never its label.
func (c *contribution) key() string { return c.ContributionID }

type contributionIndex struct {
	rows       []*contribution
	categories []string
	counts     map[string]int
}

func (index *contributionIndex) add(category string, id p.ID, value any) *contribution {
	if index.counts[category] == 0 {
		index.categories = append(index.categories, category)
	}
	index.counts[category]++
	_, point, _ := strings.Cut(category, " · ")
	c := &contribution{ContributionID: point + "/" + string(id), ID: id, Category: category, Owner: id.Owner(), Fields: debugFields(value)}
	for _, key := range []string{"Title", "Label", "Name", "Gesture", "Scheme"} {
		if title, ok := c.Fields[key].(string); ok && title != "" {
			c.Title = title
			break
		}
	}
	index.rows = append(index.rows, c)
	return c
}

// Show public metadata without invoking handlers or inspecting provider state.
func debugFields(value any) map[string]any {
	fields := map[string]any{}
	callback := func(v reflect.Value) string {
		if v.IsNil() {
			return ""
		}
		if f := runtime.FuncForPC(v.Pointer()); f != nil {
			return f.Name()
		}
		return v.Type().String()
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Func {
		fields["Handler"] = callback(v)
		fields["Signature"] = v.Type().String()
		return fields
	}
	if v.Kind() != reflect.Struct {
		return fields
	}
	for i := 0; i < v.NumField(); i++ {
		field := v.Type().Field(i)
		val := v.Field(i)
		if !field.IsExported() || val.IsZero() || field.Name == "ID" {
			continue
		}
		switch val.Kind() {
		case reflect.Func:
			fields[field.Name] = callback(val)
		case reflect.Interface:
			fields[field.Name] = fmt.Sprintf("%T", val.Interface())
		case reflect.Map:
			if val.Type().Elem().Kind() == reflect.Func {
				handlers := map[string]string{}
				it := val.MapRange()
				for it.Next() {
					handlers[fmt.Sprint(it.Key().Interface())] = callback(it.Value())
				}
				fields[field.Name] = handlers
			} else {
				fields[field.Name] = val.Interface()
			}
		default:
			fields[field.Name] = val.Interface()
		}
	}
	return fields
}

func collect[T any](index *contributionIndex, category string, registry *p.Registry[T]) {
	for _, id := range registry.IDs() {
		if value, ok := registry.Get(id); ok {
			index.add(category, id, value)
		}
	}
}

func (w *Window) contributions() *contributionIndex {
	index := &contributionIndex{counts: map[string]int{}}
	editor := w.Editor
	bindings := map[p.ID][]p.Binding{}
	for _, id := range editor.Bindings.IDs() {
		b, ok := editor.Bindings.Get(id)
		if !ok {
			continue
		}
		b.Disabled = b.Disabled || w.Options.DisabledKeys[id]
		bindings[b.Command] = append(bindings[b.Command], b)
	}
	for _, binding := range w.keys(w.Options) {
		bindings[binding.Command] = append(bindings[binding.Command], binding)
	}
	for _, id := range editor.Commands.IDs() {
		if cmd, ok := editor.Commands.Get(id); ok {
			item := index.add("命令 · commands", id, cmd)
			if cmd.Condition != "" {
				delete(item.Fields, "Enabled")
			}
			if len(bindings[id]) > 0 {
				item.Fields["Keybindings"] = bindings[id]
			}
		}
	}
	for _, id := range editor.Bindings.IDs() {
		if binding, ok := editor.Bindings.Get(id); ok {
			binding.Disabled = binding.Disabled || w.Options.DisabledKeys[id]
			item := index.add("快捷键 · keybindings", id, binding)
			cmd, _ := editor.Commands.Get(binding.Command)
			item.Title = binding.Key + "  " + cmd.Title
		}
	}
	collect(index, "手势 · gestureBindings", &editor.Gestures)
	collect(index, "工具 · tools", &editor.Tools)
	capabilities := map[p.ID][]p.ID{}
	for _, id := range editor.Types.IDs() {
		if def, ok := editor.Types.Resolve(id); ok {
			index.add("对象类型 · objectTypes", id, def)
			for cap, enabled := range def.Caps {
				if enabled {
					capabilities[cap] = append(capabilities[cap], id)
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(capabilities)) {
		index.add("能力 · capabilities", id, struct{ ObjectTypes []p.ID }{capabilities[id]})
	}
	collect(index, "创建预设 · creationPresets", &editor.Presets)
	collect(index, "属性编辑器 · propertyEditors", &editor.PropertyEditors)
	collect(index, "布局 · layouts", &editor.Layouts)
	collect(index, "动画 · animations", &editor.Motions)
	collect(index, "渲染器 · renderers", &editor.Render.Renderers)
	collect(index, "连线路由 · edgeRouters", &editor.Render.Routers)
	collect(index, "细节策略 · lodPolicies", &editor.Render.Policies)
	for _, id := range editor.Render.PassIDs() {
		if pass, ok := editor.Render.Pass(id); ok {
			index.add("渲染阶段 · renderPasses", id, pass)
		}
	}
	collect(index, "菜单 · menus", &w.Menus.Menus)
	collect(index, "菜单项 · menuEntries", &w.Menus.Entries)
	collect(index, "菜单挂载 · menuMounts", &w.Menus.Mounts)
	collect(index, "菜单提供者 · menuProviders", &w.Menus.Providers)
	collect(index, "快速访问 · quickAccess", &w.QuickProviders)
	collect(index, "配置 · profiles", &w.Profiles)
	for _, id := range w.Themes.IDs() {
		if theme, ok := w.Themes.Get(id); ok {
			index.add("主题 · themes", id, struct {
				Title  string
				System bool
			}{theme.Title, theme.Value == nil})
		}
	}
	owners := map[string]string{"prg": "内置"}
	for _, id := range w.Host.Installed() {
		if manifest, ok := w.Host.Manifest(id); ok {
			index.add("扩展 · extensions", id, manifest)
			owners[id.Owner()] = manifest.Name
		}
	}
	collect(index, "扩展面板 · views", &w.Host.Panels)
	if docs := w.Documents; docs != nil {
		collect(index, "文档格式 · formats", &docs.Formats)
		collect(index, "文档提供者 · documentProviders", &docs.Providers)
		if resources := docs.Resources; resources != nil {
			for _, id := range resources.RegistrationIDs() {
				if reg, ok := resources.Registration(id); ok {
					index.add("文件系统 · fileSystems", id, reg)
				}
			}
		}
	}
	for _, row := range index.rows {
		if b, ok := row.Fields["Action"].(p.Action); ok && b.Command != "" && row.Title == "" {
			if cmd, ok := editor.Commands.Get(b.Command); ok {
				row.Title = cmd.Title
			}
		}
		if row.Title == "" {
			row.Title = string(row.ID)
		}
		row.search = strings.ToLower(row.Title + " " + row.ContributionID + " " + row.Category + " " + owners[row.Owner])
		if action, ok := row.Fields["Action"].(p.Action); ok {
			row.search += " " + string(action.Command)
		}
	}
	return index
}

func (w *Window) contributionPanel(panel ui.Element) {
	panel.Label("调试窗口 · Contributions").Style(s.Width(s.Percent(96)), s.Height(s.Percent(92)), s.MaxWidth(1180), s.MaxHeight(820), s.Padding(0), s.Gap(0), s.Overflow(s.Clip), panelMotion)
	query, category, selected := ui.NewSignal(""), ui.NewSignal("全部类别"), ui.NewSignal("")
	revision := ui.NewSignal(0)
	index := ui.NewMemoFunc(func() *contributionIndex { revision.Get(); w.loaded.Get(); return w.contributions() }, nil)
	ui.Watch(index.Get, func(data, _ *contributionIndex) {
		if data.counts[category.Peek()] == 0 {
			category.Set("全部类别")
		}
	})
	rows := ui.NewMemoFunc(func() []*contribution {
		data := index.Get()
		filter := category.Get()
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		var out []*contribution
		for _, item := range data.rows {
			if (filter == "全部类别" || item.Category == filter) && strings.Contains(item.search, q) {
				out = append(out, item)
			}
		}
		return out
	}, nil)
	current := func() *contribution {
		all := rows.Get()
		id := selected.Get()
		for _, item := range all {
			if item.key() == id {
				return item
			}
		}
		if len(all) > 0 {
			return all[0]
		}
		return nil
	}
	ui.Row().Style(s.Align(s.Center), s.Padding(12, 18), s.Gap(12)).Children(func() {
		heading("layers", "调试窗口 · Contributions")
		ui.Text(func() string { return fmt.Sprintf("%d / %d 项", len(rows.Get()), len(index.Get().rows)) }).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		m.Button("刷新注册表", "refresh", false, func() { revision.Update(func(n int) int { return n + 1 }) })
		m.Primary("关闭", "close", func() { w.debug.Set(false) })
	})
	ui.Divider()
	ui.SplitPercent(ui.NewSignal(float32(38)), func() {
		ui.Column().Style(s.Height(s.Fill), s.MinHeight(0), s.Padding(14, 16), s.Gap(10)).Children(func() {
			ui.SearchField(query).Placeholder("搜索名称、ID 或来源").Label("搜索贡献").Style(s.Width(s.Fill))
			ui.SelectNamed(category, func() []string { return append([]string{"全部类别"}, index.Get().categories...) }, func(value string) string {
				if value == "全部类别" {
					return value
				}
				return fmt.Sprintf("%s  (%d)", value, index.Get().counts[value])
			}).Label("贡献类别").Style(s.Width(s.Fill))
			list := ui.List(rows, (*contribution).key, func(item *contribution, row ui.ListRow) {
				row.Element().Tooltip(item.key())
				ui.Row().Style(s.Height(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 9)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
						ui.Text(item.Title).Style(s.FontSize(13), s.NoWrap(true))
						subtitle := string(item.ID)
						if subtitle == item.Title {
							subtitle = item.Owner
						}
						muted(subtitle).Style(s.NoWrap(true), s.FontSize(11))
					})
					name, _, _ := strings.Cut(item.Category, " · ")
					muted(name).Style(s.FontSize(11), s.NoWrap(true))
				})
			}).Select(selected).RowHeight(50).RowLabel(func(item *contribution) string { return item.key() })
			list.Label("贡献列表").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
			reset := func(string) { list.ScrollTo(0, s.Start) }
			onChange(query, reset)
			onChange(category, reset)
			ui.Watch(current, func(item, _ *contribution) {
				if item != nil && selected.Peek() != item.key() {
					selected.Set(item.key())
				}
			})
		})
	}, func() {
		ui.DynamicOn(current, func(item *contribution) {
			if item == nil {
				muted("没有匹配的贡献").Style(s.Padding(22))
				return
			}
			w.contributionDetails(item)
		})
	}).Reset(38).Limits(ui.SplitLimits{FirstMin: 240, SecondMin: 280}).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
}

func (w *Window) contributionDetails(item *contribution) {
	ui.ScrollView().Style(s.Height(s.Fill), s.MinHeight(0), s.Padding(18, 22), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			muted(item.ContributionID).Selectable().Style(s.Grow(1), s.MinWidth(0), s.BreakAll(true))
			m.Button("复制贡献 ID", "copy", true, func() { w.Context.WriteClipboardThen(item.ContributionID, w.Report) })
		})
		ui.Text(item.Title).Selectable().Style(s.FontSize(19), s.FontWeight(s.Bold), s.BreakAll(true))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(string(item.ID)).Selectable().Style(s.Grow(1), s.MinWidth(0), s.BreakAll(true))
			m.Button("复制 ID", "copy", true, func() { w.Context.WriteClipboardThen(string(item.ID), w.Report) })
		})
		owner := item.Owner
		if owner == "prg" {
			owner = "内置 · " + owner
		} else if name := w.Host.Name(p.ID(owner + ":extension")); name != "" {
			owner = name + " · " + owner
		}
		muted("来源  " + owner)
		ui.Divider()
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text("注册详情").Style(s.FontWeight(s.Bold), s.Grow(1))
			m.Button("复制 JSON", "copy", false, func() {
				raw, err := json.MarshalIndent(item, "", "  ")
				if err != nil {
					w.report(err)
					return
				}
				w.Context.WriteClipboardThen(string(raw), w.Report)
			})
		})
		for _, key := range slices.Sorted(maps.Keys(item.Fields)) {
			if key == "Title" || key == "Name" {
				continue
			}
			value := item.Fields[key]
			label, ok := value.(string)
			if !ok {
				raw, err := json.MarshalIndent(value, "", "  ")
				if err != nil {
					label = err.Error()
				} else {
					label = string(raw)
				}
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				muted(key).Style(s.Width(s.Percent(28)), s.BreakAll(true))
				ui.Text(label).Selectable().Style(s.Grow(1), s.MinWidth(0), s.BreakAll(true), s.FontSize(13))
			})
		}
	})
}
