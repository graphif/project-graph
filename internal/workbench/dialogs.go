package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (w *Window) setTheme() {
	switch w.Options.Theme {
	case "浅色":
		w.Context.SetTheme(ui.LightTheme())
	case "深色":
		w.Context.SetTheme(ui.DarkTheme())
	default:
		w.Context.SetTheme(nil)
	}
}
func heading(icon, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.FontSize(17), s.FontWeight(s.Bold)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title) })
}
func (w *Window) dialogs() {
	ui.DialogFor(w.message, func(msg string, panel ui.Element) {
		panel.Label("操作提示")
		heading("info", "操作提示")
		ui.Text(msg).Style(s.MaxWidth(480))
		m.Button("关闭", "close", false, func() { w.message.Set("") })
	})
	ui.DialogFor(w.closing, func(tab *Tab, panel ui.Element) {
		panel.Label("保存更改")
		heading("save", "保存对「"+tab.Title()+"」的更改？")
		closeTab := func(discard bool) {
			w.closing.Set(nil)
			if err := w.Close(tab, discard); err != nil {
				w.report(err)
				return
			}
			if w.quitting && w.Native != nil {
				w.Native.Close()
			} else if w.Current == nil {
				w.report(w.New(context.Background()))
			}
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			m.Button("取消", "close", false, func() { w.quitting = false; w.closing.Set(nil) })
			m.Button("放弃更改", "trash", false, func() { closeTab(true) })
			m.Button("保存", "save", false, func() { w.Save(tab, tab.Draft, base.URI{}, func() { closeTab(false) }) })
		})
	})
	ui.Dialog(w.location, func(panel ui.Element) {
		panel.Label("资源地址").Style(s.Width(520))
		heading("link", "打开或另存到资源地址")
		address := ui.NewSignal("")
		goTo := func(save bool) {
			u, err := base.ParseURI(strings.TrimSpace(address.Peek()))
			if err != nil {
				w.report(err)
				return
			}
			w.location.Set(false)
			if save {
				w.Save(w.Current, true, u, nil)
			} else {
				w.Open(u)
			}
		}
		ui.TextInput(address).OnSubmit(func() { goTo(false) }).Placeholder("scheme://host/path.prg").Label("资源 URI").Focus()
		ui.Row().Style(s.Gap(8)).Children(func() {
			m.Button("打开", "open", false, func() { goTo(false) })
			m.Button("另存为", "save-as", false, func() { goTo(true) })
		})
	})
	ui.Dialog(w.palette, w.quickView)
	ui.Dialog(w.settings, w.preferences)
}

type Result struct {
	Title, Icon string
	Run         func()
}
type QuickProvider struct {
	Prefix, Title, Icon string
	Search              func(string) []Result
}

func (w *Window) results(q string) []Result {
	q = strings.TrimSpace(q)
	var selected QuickProvider
	for _, id := range w.QuickProviders.IDs() {
		provider, ok := w.QuickProviders.Get(id)
		if ok && strings.HasPrefix(q, provider.Prefix) && len(provider.Prefix) >= len(selected.Prefix) {
			selected = provider
		}
	}
	if selected.Search == nil {
		return nil
	}
	return selected.Search(strings.TrimSpace(strings.TrimPrefix(q, selected.Prefix)))
}
func (w *Window) QuickHelp(_ string) []Result {
	var list []Result
	for _, id := range w.QuickProviders.IDs() {
		provider, ok := w.QuickProviders.Get(id)
		if !ok {
			continue
		}
		list = append(list, Result{provider.Prefix + "  " + provider.Title, provider.Icon, func() { w.Quick(provider.Prefix + " ") }})
	}
	return list
}
func (w *Window) CommandResults(search string) []Result {
	if w.Current == nil {
		return nil
	}
	v := w.Current.Stage().View
	var list []Result
	in := v.Invocation("palette")
	for _, id := range w.Editor.Commands.Search(search) {
		cmd, _ := w.Editor.Commands.Get(id)
		action := p.Action{Command: id}
		if cmd.Run == nil && len(cmd.Macro) == 0 || !w.Editor.Commands.Available(action, in) {
			continue
		}
		list = append(list, Result{cmd.Title, cmd.Icon, func() { w.Execute(action) }})
	}
	return list
}
func (w *Window) ObjectResults(query string, tags bool) []Result {
	if w.Current == nil {
		return nil
	}
	stage := w.Current.Stage()
	v := stage.View
	var list []Result
	term := strings.ToLower(query)
	for _, o := range v.Doc.Snapshot().Objects {
		def, _ := w.Editor.Types.Resolve(o.Type)
		label := o.Properties.String(def.TextKey)
		key := label
		if tags {
			key = string(o.Properties["tags"])
		}
		if key == "" || !strings.Contains(strings.ToLower(key), term) {
			continue
		}
		list = append(list, Result{label, "search", func() {
			if w.Current == nil || w.Current.Stage() != stage {
				return
			}
			v.Select(o.ID)
			v.Camera.Fit(o.Bounds, 280*time.Millisecond, time.Now())
			w.Current.Stage().Refresh(nil)
		}})
		if len(list) == 60 {
			break
		}
	}
	return list
}
func (w *Window) LocationResults(q string) []Result {
	if w.Current == nil {
		return nil
	}
	v := w.Current.Stage().View
	var list []Result
	var x, y float64
	if _, err := fmt.Sscanf(strings.ReplaceAll(q, " ", ""), "%f,%f", &x, &y); err == nil && (g.Rect{x, y, 0, 0}).Valid() {
		list = append(list, Result{fmt.Sprintf("定位到 %.2f, %.2f", x, y), "center", func() { v.Camera.Set(g.Point{X: x, Y: y}, v.Camera.Zoom()); w.Current.Stage().Refresh(nil) }})
	}
	return list
}
func (w *Window) FileResults(q string) []Result {
	var list []Result
	for _, u := range w.Documents.Recent() {
		if strings.Contains(strings.ToLower(u.String()), strings.ToLower(q)) {
			list = append(list, Result{u.String(), "file", func() { w.Open(u) }})
		}
	}
	drafts, err := w.Drafts(context.Background())
	if err != nil {
		list = append(list, Result{err.Error(), "info", func() {}})
	}
	for _, file := range drafts {
		if strings.Contains(file.Name, q) {
			list = append(list, Result{file.Modified.Format("01-02 15:04") + "   " + file.Name, "clock", func() { w.Open(file.URI) }})
		}
	}
	return list
}
func (w *Window) quickView(panel ui.Element) {
	panel.Label("快速访问").Style(s.Width(540), s.Height(428))
	heading("commands", "快速访问")
	run := func(result Result) { w.palette.Set(false); result.Run() }
	ui.TextInput(w.query).OnSubmit(func() {
		results := w.results(w.query.Peek())
		if len(results) > 0 {
			run(results[0])
		}
	}).Placeholder("> 命令    @ 节点    # 标签    : 坐标    = 计算    ? 帮助").Label("搜索命令和节点").Focus()
	ui.ScrollView().Style(s.Grow(1), s.Gap(5)).Children(func() {
		ui.DynamicOn(w.query.Get, func(q string) {
			for _, result := range w.results(q) {
				m.Button(result.Title, result.Icon, false, func() { run(result) })
			}
		})
	})
}
