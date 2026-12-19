package workbench

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/platform/resources"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func heading(icon, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.FontSize(17), s.FontWeight(s.Bold)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title) })
}
func (w *Window) dialogs() {
	ui.DialogFor(w.message, func(msg string, panel ui.Element) {
		panel.Label("操作提示").Style(panelMotion)
		heading("info", "操作提示")
		ui.Text(msg).Style(s.MaxWidth(480))
		ui.PrimaryButton("关闭").OnClick(func() { w.message.Set("") }).Focus()
	})
	ui.DialogFor(w.closing, func(tab *Tab, panel ui.Element) {
		panel.Label("保存更改").Style(panelMotion)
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
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			m.Button("取消", "close", false, func() { w.quitting = false; w.closing.Set(nil) })
			m.Button("放弃更改", "trash", false, func() { closeTab(true) }).Style(s.TextColor(s.Palette.Danger))
			ui.PrimaryButton("保存").OnClick(func() { w.Save(tab, tab.Draft, base.URI{}, func() { closeTab(false) }) }).Focus()
		})
	})
	ui.DialogFor(w.remote, func(browser *remotePicker, panel ui.Element) {
		panel.Label(browser.title).Style(s.Width(s.Percent(96)), s.Height(s.Percent(94)), s.MaxWidth(1040), s.MaxHeight(680), s.Padding(0), s.Overflow(s.Clip), panelMotion)
		browser.show()
	})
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
func (w *Window) FileTitle(u base.URI) string {
	if resource, err := w.Documents.Resources.Lookup(u); err == nil && resource.Title != "" {
		return resource.Title
	}
	if u.Path() != "" && u.Path() != "/" {
		return u.Path()
	}
	return u.Authority()
}

func (w *Window) FileResults(q string) []Result {
	var list []Result
	for _, u := range w.Documents.Recent() {
		title := w.FileTitle(u)
		if strings.Contains(strings.ToLower(title+" "+u.Path()+" "+u.String()), strings.ToLower(q)) {
			list = append(list, Result{title, "file", func() { w.Open(u) }})
		}
	}
	for _, entry := range w.draftResults.Get() {
		if strings.Contains(strings.ToLower(entry.Title), strings.ToLower(q)) {
			list = append(list, entry)
		}
	}
	return list
}
func (w *Window) loadDrafts(ctx context.Context) []Result {
	var list []Result
	drafts, err := w.Drafts(ctx)
	if err != nil {
		list = append(list, Result{err.Error(), "info", func() {}})
	}
	slices.SortStableFunc(drafts, func(a, b r.Info) int { return b.Modified.Compare(a.Modified) })
	for _, file := range drafts {
		if ctx.Err() != nil {
			return nil
		}
		label := file.Modified.Format("01-02 15:04") + "   " + file.Name
		meta, err := w.Documents.Manifest(ctx, file.URI)
		if err != nil {
			label += " · " + err.Error()
		} else if src := meta.String("source"); src != "" {
			recovered, err := time.Parse(time.RFC3339Nano, meta.String("recoveredAt"))
			if err != nil {
				recovered = file.Modified
			}
			label = fmt.Sprintf("恢复 · %s · 版本 %s · %s", src, meta["sourceRevision"], recovered.Local().Format("2006-01-02 15:04"))
		}
		list = append(list, Result{label, "clock", func() { w.openFile(file.URI, true) }})
	}
	return list
}
