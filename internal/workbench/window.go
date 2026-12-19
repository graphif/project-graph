package workbench

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/extension"
	p "github.com/graphif/project-graph/internal/platform"
	d "github.com/graphif/project-graph/internal/platform/documents"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type Setup struct {
	Bar, Popup, Pie, TabMenu p.ID
	Toolbar                  []p.Action
	LocalURI                 func(string) (base.URI, error)
	NewWindow                func()
	Persist                  func(Options) error
	Example                  fs.FS
	Package                  func(string) (fs.FS, func() error, error)
}
type Window struct {
	*Workspace
	Setup                       Setup
	Native                      *mygo.Window
	Context                     *ui.Context
	current                     *ui.Signal[*Tab]
	list                        *ui.Signal[int]
	split                       *ui.Signal[bool]
	message, status             *ui.Signal[string]
	palette, settings, location *ui.Signal[bool]
	query                       *ui.Signal[string]
	overlay                     m.Overlay
	closing                     *ui.Signal[*Tab]
	creating                    *ui.Signal[*creation]
	inspector                   *ui.Signal[*inspection]
	media                       *ui.Signal[*mediaView]
	timer                       *time.Timer
	quitting                    bool
	barState                    string
	Host                        *extension.Host
	QuickProviders              p.Registry[QuickProvider]
	extensions                  *ui.Signal[bool]
	loaded                      *ui.Signal[int]
	manager                     *extension.Manager
	detach                      p.Release
}

func NewWindow(w *Workspace, setup Setup) *Window {
	win := &Window{Workspace: w, Setup: setup, current: ui.NewSignal[*Tab](nil), list: ui.NewSignal(0), split: ui.NewSignal(false), message: ui.NewSignal(""), status: ui.NewSignal(""), palette: ui.NewSignal(false), settings: ui.NewSignal(false), location: ui.NewSignal(false), query: ui.NewSignal(""), closing: ui.NewSignal[*Tab](nil)}
	win.overlay = m.Overlay{Session: ui.NewSignal[*m.Session](nil), Hover: ui.NewSignal(-1), Confirm: win.confirm, Cancel: win.cancelMenu}
	w.Report = win.report
	win.extensions = ui.NewSignal(false)
	win.creating = ui.NewSignal[*creation](nil)
	win.inspector = ui.NewSignal[*inspection](nil)
	win.media = ui.NewSignal[*mediaView](nil)
	win.loaded = ui.NewSignal(0)
	win.Host = &extension.Host{Catalog: w.Editor, Changed: win.reload, RegisterMenus: w.Menus.RegisterExtension}
	w.Changed = win.refresh
	w.Attach = win.attach
	w.Observe = win.observe
	return win
}
func (w *Window) Apply(opt Options) error {
	if err := w.Workspace.Apply(opt); err != nil {
		return err
	}
	w.setTheme()
	return nil
}
func (w *Window) report(err error) {
	if err != nil {
		w.message.Set(err.Error())
	}
}
func (w *Window) attach(stage *Stage) {
	stage.Context = func(at ui.Point, hit string) {
		if hit != "" && !stage.View.Selection[hit] {
			stage.View.Select(hit)
		}
		w.openMenu(w.Setup.Popup, at, "")
	}
	stage.Intercept = func(k string, down bool) bool {
		session := w.overlay.Session.Peek()
		if session == nil {
			return false
		}
		if k == "escape" {
			w.cancelMenu()
			return true
		}
		if down {
			switch k {
			case "up", "left":
				session.Step(-1)
			case "down", "right", "tab":
				session.Step(1)
			case "enter", "space":
				w.confirm(session.Active)
				return true
			}
			w.overlay.Hover.Set(session.Active)
		}
		if !down && k[strings.LastIndexByte(k, '+')+1:] == session.Trigger && session.Trigger != "" {
			w.confirm(session.Active)
		}
		return true
	}
	stage.View.Ask = func(plan *e.Plan) {
		if plan.Ask {
			w.choosePreset(stage, plan)
			return
		}
		preset, ok := w.Editor.Presets.Get(p.ID(plan.Action.Args["preset"]))
		if !ok {
			w.report(fmt.Errorf("预设已卸载"))
			return
		}
		w.chooseAttachment(stage, plan, preset)
	}
}
func (w *Window) refresh() {
	t := w.Current
	if t != w.current.Peek() {
		w.cancelMenu()
		w.current.Set(t)
		w.barState = ""
	}
	w.split.Set(t != nil && len(t.Stages) > 1)
	if t == nil {
		w.status.Set("")
		w.list.Update(func(i int) int { return i + 1 })
		return
	}
	stage := t.Stage()
	v := stage.View
	title := t.Title() + " · Project Graph"
	pending := ""
	if len(v.Keys.Pending) > 0 {
		pending = "    " + strings.Join(v.Keys.Pending, " → ") + "   下一键 " + strings.Join(v.Keys.Next, " / ")
	}
	w.status.Set(fmt.Sprintf("%d 个对象    已选 %d    %.0f%%  %s", v.Doc.Len(), len(v.Selection), 100*v.Camera.Zoom(), pending))
	signature := fmt.Sprint(title, v.ID, v.Doc.Revision(), v.Selected(), v.ReadOnly, v.Tool, v.Editing, len(t.Stages), w.Editor.Commands.Version(), w.Menus.Menus.Version(), w.Menus.Entries.Version(), w.Menus.Providers.Version())
	if w.barState != signature {
		w.barState = signature
		w.list.Update(func(i int) int { return i + 1 })
		if w.Native != nil {
			w.Native.SetTitle(title)
			in := v.Invocation("bar")
			items, err := w.Menus.Resolve(context.Background(), w.Setup.Bar, in, w.Options.Menus)
			if err == nil {
				err = m.BarMenu(w.Native, items, func(entry m.Entry) {
					if w.Current == t && t.Stage() == stage {
						w.dispatch(stage, in, entry.Action)
					}
				})
			}
			w.report(err)
		}
	}
}
func (w *Window) dispatch(stage *Stage, in p.Invocation, a p.Action) {
	if err := stage.Finish(); err != nil {
		w.report(err)
		return
	}
	err := stage.View.Run(context.Background(), in, a)
	if w.Current == nil || w.Current.Stage() != stage {
		w.report(err)
		return
	}
	stage.Refresh(err)
	if !stage.Editing.Peek() && !w.settings.Peek() && !w.palette.Peek() && !w.location.Peek() {
		stage.Canvas.Focus()
	}
}
func (w *Window) Execute(a p.Action) {
	if w.Current != nil {
		stage := w.Current.Stage()
		w.dispatch(stage, stage.View.Invocation("workbench"), a)
	}
}
func (w *Window) cancelMenu() {
	if session := w.overlay.Session.Peek(); session != nil {
		session.Closed = true
		w.overlay.Session.Set(nil)
	}
}
func (w *Window) openMenu(id p.ID, at ui.Point, trigger string) {
	if w.Current == nil {
		return
	}
	w.cancelMenu()
	v := w.Current.Stage().View
	v.Keys.Clear()
	in := v.Invocation("menu")
	e.From(in).Plan = &e.Plan{At: v.Camera.World(v.Cursor)}
	def, ok := w.Menus.Menus.Get(id)
	if !ok {
		return
	}
	items, err := w.Menus.Resolve(context.Background(), id, in, w.Options.Menus)
	if err != nil {
		w.report(err)
		return
	}
	if len(items) == 0 {
		return
	}
	w.overlay.Hover.Set(-1)
	w.overlay.Session.Set(&m.Session{Menu: id, Surface: def.Surface, Items: items, Input: in, Trigger: trigger, X: float64(at.X), Y: float64(at.Y), Radius: max(100, def.Radius), Active: -1})
}
func (w *Window) Pie(trigger string) {
	if w.Current == nil {
		return
	}
	stage := w.Current.Stage()
	b := stage.Canvas.Bounds()
	pos := stage.View.Cursor
	w.openMenu(w.Setup.Pie, ui.Point{X: b.X + float32(pos.X), Y: b.Y + float32(pos.Y)}, trigger)
}
func (w *Window) confirm(i int) {
	session := w.overlay.Session.Peek()
	if session == nil || w.Current == nil {
		return
	}
	session.Select(i)
	if i >= 0 && i < len(session.Items) && len(session.Items[i].Children) > 0 {
		next := *session
		session.Closed = true
		next.Items = session.Items[i].Children
		next.Active = -1
		w.overlay.Hover.Set(-1)
		w.overlay.Session.Set(&next)
		return
	}
	st := w.Current.Stage()
	entry, ok := session.Confirm(session.Trigger, st.View.Invocation("menu"), w.Menus)
	w.cancelMenu()
	if ok {
		w.dispatch(st, session.Input, entry.Action)
	}
}
func (w *Window) Quick(query string) { w.query.Set(query); w.palette.Set(true) }
func (w *Window) Settings()          { w.settings.Set(true) }
func (w *Window) Location()          { w.location.Set(true) }
func (w *Window) CloseTab(t *Tab) {
	err := w.Close(t, false)
	if errors.Is(err, d.ErrDirty) {
		w.closing.Set(t)
		return
	}
	if err != nil {
		w.report(err)
		return
	}
	if len(w.Tabs) == 0 {
		w.report(w.New(context.Background()))
	}
}
func (w *Window) BindNative(win *mygo.Window) {
	w.Native = win
	win.OnBlur(func() {
		w.cancelMenu()
		if w.Current != nil {
			w.Current.Stage().View.Cancel()
		}
	})
	win.OnFocus(func() {
		if runtime.GOOS == "darwin" {
			w.barState = ""
			w.refresh()
		}
	})
	win.OnClose(func(ev *mygo.CloseEvent) {
		for _, t := range w.Tabs {
			if err := t.Stage().Finish(); err != nil {
				ev.PreventDefault()
				w.report(err)
				return
			}
			if t.Handle.Document.Dirty() && t.Handle.LastView() {
				ev.PreventDefault()
				w.quitting = true
				w.closing.Set(t)
				return
			}
		}
	})
}
func (w *Window) Show() {
	w.Context = ui.Current()
	for _, t := range w.Tabs {
		if t.observe == nil {
			t.observe = w.observe(t)
		}
	}
	w.setTheme()
	if w.Current == nil && w.Draft != nil {
		w.report(w.New(context.Background()))
	}
	w.refresh()
	ui.OnCleanup(func() {
		if w.timer != nil {
			w.timer.Stop()
		}
		w.Changed = nil
		w.Host.Changed = nil
		w.DetachExtensions()
		for _, tab := range slices.Clone(w.Tabs) {
			w.Close(tab, true)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(44), s.Padding(5, 10), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.Surface)).Children(func() {
			ui.DynamicOn(w.list.Get, func(_ int) {
				for _, tab := range w.Tabs {
					ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
						m.Button(tab.Title(), "file", false, func() { w.report(w.Switch(tab)) }).OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind != ui.PointerRelease || ev.Button != 1 || w.Setup.TabMenu == "" {
								return
							}
							if err := w.Switch(tab); err != nil {
								w.report(err)
								return
							}
							w.openMenu(w.Setup.TabMenu, ev.Window, "")
						})
						m.Button("关闭 "+tab.Title(), "close", true, func() { w.CloseTab(tab) })
					})
				}
			})
			m.Button("新建工程", "plus", true, func() { w.report(w.New(context.Background())) })
			ui.Spacer()
			m.Button("命令面板", "search", false, func() { w.Quick("> ") })
			m.Button("扩展", "extension", true, func() { w.extensions.Set(true) })
			m.Button("设置", "settings", true, w.Settings)
		})
		ui.Divider()
		ui.Row().Style(s.Padding(6, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
			for _, a := range w.Setup.Toolbar {
				if cmd, ok := w.Editor.Commands.Get(a.Command); ok {
					m.Button(cmd.Title, cmd.Icon, true, func() { w.Execute(a) })
				}
			}
			ui.Spacer()
			m.Button("分屏", "split", true, func() { w.report(w.Split(context.Background())) })
			m.Button("新窗口", "window", true, func() {
				if w.Setup.NewWindow != nil {
					w.Setup.NewWindow()
				}
			})
		})
		ui.Divider()
		ui.DynamicOn(w.current.Get, func(t *Tab) {
			if t == nil {
				ui.Spacer()
				return
			}
			ui.Show(w.split, func() {
				if len(t.Stages) > 1 {
					ui.Split(ui.NewSignal[float32](500), t.Stages[0].Show, t.Stages[1].Show).Limits(ui.SplitLimits{FirstMin: 220, SecondMin: 220}).Style(s.Grow(1))
				}
			}, func() { t.Stages[0].Show() })
		})
		ui.Divider()
		ui.Row().Style(s.Padding(6, 14), s.Gap(10), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ui.Text(w.status)
			ui.Spacer()
			ui.Text("双击创建 · 右拖连线 · 按住 Q 打开饼盘")
		})
	})
	w.overlay.Show()
	w.dialogs()
	ui.DialogFor(w.creating, w.presetDialog)
	ui.DialogFor(w.inspector, w.propertyDialog)
	ui.DialogFor(w.media, w.mediaDialog)
	ui.Dialog(w.extensions, w.extensionPanel)
	w.schedule()
}
