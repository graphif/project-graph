package workbench

import (
	"encoding/json"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

func field(icon, title string, content func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title); ui.Spacer(); content() })
}
func (w *Window) preferences(panel ui.Element) {
	panel.Label("工作台设置").Style(s.Width(s.Percent(96)), s.MaxWidth(1240), s.Height(s.Percent(94)), s.MaxHeight(808), s.Gap(0), s.Padding(0), s.Overflow(s.Clip), panelMotion)
	raw, err := json.Marshal(w.Options)
	var opt Options
	if err == nil {
		err = json.Unmarshal(raw, &opt)
	}
	if err != nil {
		ui.Text(err.Error())
		return
	}
	layout := w.Menus.Edit(&opt.Menus)
	section := ui.NewSignal(0)
	labels := []string{"画布", "创建", "快捷键", "菜单栏", "右键菜单", "饼盘"}
	icons := []string{"layers", "plus", "keyboard", "menu", "select", "circle"}
	ui.Row().Style(s.Align(s.Center), s.Padding(12, 18, 10, 18), s.Gap(12)).Children(func() {
		heading("settings", "设置")
		tabs := ui.Tabs(section, make([]string, len(labels))...)
		tabs.Label("设置分类").Style(s.Grow(1), s.MinWidth(0))
		for i, label := range labels {
			tabs.Choice(i).Label(label).Style(ui.Animate(feedback), s.Gap(5), s.Padding(9, 12)).Children(func() { ui.Icon(m.Icon(icons[i])); ui.Text(label).Style(s.NoWrap(true)) })
		}
	})
	ui.Divider()
	bar := w.newMenuEditor(layout, m.Bar, w.Setup.Bar)
	popup := w.newMenuEditor(layout, m.Popup, w.Setup.Popup)
	pie := w.newMenuEditor(layout, m.Pie, w.Setup.Pie)
	keys := w.newKeyEditor(&opt)
	canvas := w.canvasSettings(&opt)
	create := w.creationSettings(&opt)
	ui.TabPanels(section, canvas, create, keys.show, bar.show, popup.show, pie.show).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip))
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(12, 18)).Children(func() {
		ui.Show(func() bool { return section.Get() >= 3 }, func() {
			ui.Toolbar(func() {
				m.Button("导入菜单", "import", false, func() { w.importMenus(layout, func() { bar.resetView(); popup.resetView(); pie.resetView() }) })
				m.Button("导出菜单", "export", false, func() { w.exportMenus(opt.Menus) })
			}).Label("菜单配置文件")
		})
		ui.Spacer()
		m.Button("取消", "close", false, func() { w.settings.Set(false) })
		m.Primary("应用设置", "check", func() {
			if err := keys.finish(); err != nil {
				w.report(err)
				return
			}
			layout.Prune()
			if err := w.Validate(opt); err != nil {
				w.report(err)
				return
			}
			if w.Setup.Persist != nil {
				if err := w.Setup.Persist(opt); err != nil {
					w.report(err)
					return
				}
			}
			if err := w.Apply(opt); err != nil {
				w.report(err)
				return
			}
			w.settings.Set(false)
		})
	})
}
