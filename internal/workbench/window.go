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
	"github.com/egoist/mygo/ui/command"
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
	ToolbarMenus             map[p.ID]p.ID
	LocalURI                 func(string) (base.URI, error)
	NewWindow                func()
	NewRemote                RemoteForm
	ManageRemote             func(base.URI) RemoteActions
	MigrateMenus             func(*m.Overrides)
	Persist                  func(Options) error
	Example                  fs.FS
	Package                  func(string) (fs.FS, func() error, error)
}
type Window struct {
	*Workspace
	Setup           Setup
	Native          *mygo.Window
	Context         *ui.Context
	current         *ui.Signal[*Tab]
	tabs            *ui.Signal[[]*Tab]
	activeTab       *ui.Signal[int]
	commands        *command.State
	commandMode     bool
	quickActions    map[string]func()
	list            *ui.Signal[int]
	split           *ui.Signal[bool]
	message, status *ui.Signal[string]
	settings        *ui.Signal[bool]
	remote          *ui.Signal[*remotePicker]
	draftResults    *ui.Signal[[]Result]
	overlay         m.Overlay
	popup           *ui.Signal[*p.Invocation]
	popupAt         *ui.Signal[ui.Point]
	closing         *ui.Signal[*Tab]
	creating        *ui.Signal[*creation]
	inspector       *ui.Signal[*inspection]
	arguments       *ui.Signal[*argumentRequest]
	media           *ui.Signal[*mediaView]
	timer           *time.Timer
	jobs            []*fileJob
	jobVersion      *ui.Signal[int]
	lifetime        context.Context
	shutdown        context.CancelFunc
	quitting        bool
	barState        string
	Host            *extension.Host
	QuickProviders  p.Registry[QuickProvider]
	extensions      *ui.Signal[bool]
	debug           *ui.Signal[bool]
	loaded          *ui.Signal[int]
	manager         *extension.Manager
	detach          p.Release
}

func NewWindow(w *Workspace, setup Setup) *Window {
	win := &Window{Workspace: w, Setup: setup, current: ui.NewSignal[*Tab](nil), list: ui.NewSignal(0), split: ui.NewSignal(false), message: ui.NewSignal(""), status: ui.NewSignal(""), settings: ui.NewSignal(false), remote: ui.NewSignal[*remotePicker](nil), closing: ui.NewSignal[*Tab](nil)}
	win.overlay = m.Overlay{Session: ui.NewSignal[*m.Session](nil), Hover: ui.NewSignal(-1), Confirm: win.confirm, Cancel: win.cancelMenu}
	w.Report = win.report
	w.Menus.Target = menuTarget
	win.extensions = ui.NewSignal(false)
	win.debug = ui.NewSignal(false)
	win.popup = ui.NewSignal[*p.Invocation](nil)
	win.popupAt = ui.NewSignal(ui.Point{})
	win.commands = command.NewState()
	win.commands.Label = "命令面板"
	win.commands.Placeholder = "查找命令…"
	win.commands.EmptyText = "没有匹配的命令"
	win.tabs = ui.NewSignalFunc([]*Tab(nil), slices.Equal)
	win.activeTab = ui.NewSignal(0)
	win.jobVersion = ui.NewSignal(0)
	win.draftResults = ui.NewSignalFunc([]Result(nil), nil)
	win.lifetime, win.shutdown = context.WithCancel(context.Background())
	win.creating = ui.NewSignal[*creation](nil)
	win.inspector = ui.NewSignal[*inspection](nil)
	win.arguments = ui.NewSignal[*argumentRequest](nil)
	win.media = ui.NewSignal[*mediaView](nil)
	win.loaded = ui.NewSignal(0)
	win.Host = &extension.Host{Catalog: w.Editor, Changed: win.reload, RegisterMenus: w.Menus.RegisterExtension}
	w.Changed = win.refresh
	w.Attach = win.attach
	w.Observe = win.observe
	return win
}
func (w *Window) Apply(opt Options) error {
	w.barState = ""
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
	stage.View.AskArguments = func(in p.Invocation, a p.Action, cmd p.Command) {
		w.arguments.Set(&argumentRequest{stage: stage, in: in, action: a, cmd: cmd, revision: stage.View.Doc.Revision()})
	}
	stage.Context = func(at ui.Point, local e.Point, hit string) {
		if hit != "" && !stage.View.Selection[hit] {
			stage.View.Select(hit)
		}
		w.cancelMenu()
		stage.View.Keys.Clear()
		in := stage.View.Invocation("menu")
		e.From(in).Hit = hit
		e.From(in).Plan = &e.Plan{At: stage.View.Camera.World(local)}
		w.popupAt.Set(at)
		w.popup.Set(&in)
	}
	stage.Intercept = func(k string, down bool) bool {
		session := w.overlay.Session.Peek()
		if session == nil {
			return false
		}
		if k == "escape" {
			stage.View.Keys.Clear()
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
	if !slices.Equal(w.tabs.Peek(), w.Tabs) {
		w.tabs.Set(slices.Clone(w.Tabs))
	}
	w.activeTab.Set(max(0, slices.Index(w.Tabs, t)))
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
						w.runMenu(stage, in, entry)
					}
				})
			}
			w.report(err)
		}
	}
}
func menuTarget(in p.Invocation, target string) (p.Invocation, bool) {
	if target == "resource" {
		return in, in.Document != ""
	}
	original, ok := in.Target.(*e.Target)
	if !ok || original.Hit == "" || original.View.Scene.Get(original.Hit) == nil {
		return in, false
	}
	in.Selection = []string{original.Hit}
	in.Scope = original.View.InvocationFor(in.Source, in.Selection).Scope
	return in, true
}

func (w *Window) runMenu(stage *Stage, in p.Invocation, entry m.Entry) {
	if w.Current == nil || w.Current.Stage() != stage || stage.View.ID != in.Editor || !slices.Equal(stage.View.Selected(), in.Selection) {
		return
	}
	in.Scope = stage.View.Invocation(in.Source).Scope
	cond, err := p.Compile(entry.When)
	if err != nil || !cond.Allows(in.Scope) {
		return
	}
	target, ok := w.Menus.ForTarget(in, entry.Target)
	if !ok || !w.Editor.Commands.Available(entry.Action, target) {
		return
	}
	if entry.Target == "hit" {
		stage.View.Select(target.Selection...)
	}
	w.dispatch(stage, target, entry.Action)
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
	if stage.Editing.Peek() == "" && !w.settings.Peek() && !w.commands.Open.Peek() && w.remote.Peek() == nil && w.arguments.Peek() == nil {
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
	w.popup.Set(nil)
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
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	e.From(in).Hit, _ = v.Scene.Hit(e.From(in).Plan.At, 5/v.Camera.Zoom(), router)
	def, ok := w.Menus.Definition(id, w.Options.Menus)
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
	w.overlay.Session.Set(&m.Session{Menu: id, Layout: def, Surface: def.Surface, Items: items, Input: in, Trigger: trigger, X: float64(at.X), Y: float64(at.Y), Radius: def.PieRadius(), Active: -1})
}
func (w *Window) Pie(trigger string) {
	w.OpenPie(w.Setup.Pie, trigger)
}

func (w *Window) OpenPie(id p.ID, trigger string) {
	if w.Current == nil {
		return
	}
	if id == "" {
		id = w.Setup.Pie
	}
	stage := w.Current.Stage()
	b := stage.Canvas.Bounds()
	pos := stage.View.Cursor
	w.openMenu(id, ui.Point{X: b.X + float32(pos.X), Y: b.Y + float32(pos.Y)}, trigger)
}
func (w *Window) confirm(i int) {
	session := w.overlay.Session.Peek()
	if session == nil || w.Current == nil {
		return
	}
	session.Select(i)
	if i >= 0 {
		w.Current.Stage().View.Keys.Clear()
	}
	if i >= 0 && i < len(session.Items) && len(session.Items[i].Children) > 0 {
		next := *session
		session.Closed = true
		next.Items = session.Items[i].Children
		next.Menu = session.Items[i].Submenu
		next.Layout, _ = w.Menus.Definition(next.Menu, w.Options.Menus)
		next.Radius = next.Layout.PieRadius()
		next.Active = -1
		w.overlay.Hover.Set(-1)
		w.overlay.Session.Set(&next)
		return
	}
	st := w.Current.Stage()
	now := st.View.Invocation("menu")
	now.Target = session.Input.Target
	entry, ok := session.Confirm(session.Trigger, now, w.Menus)
	w.cancelMenu()
	if ok {
		w.runMenu(st, session.Input, entry)
	}
}
func (w *Window) Quick(query string) {
	rest, commands := strings.CutPrefix(query, ">")
	w.commandMode = commands
	if commands {
		query = strings.TrimSpace(rest)
	}
	w.commands.Query.Set(query)
	w.commands.Open.Set(true)
}
func (w *Window) Settings()   { w.settings.Set(true) }
func (w *Window) Extensions() { w.extensions.Set(true) }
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
	w.Context.SetMenuPresentation(ui.PopoverMenus)
	vibrant := w.Context.Vibrancy()
	w.Context.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() && !w.Context.Preferences().ReduceTransparency {
			return s.Background(s.Transparent)
		}
		return s.Background(s.Palette.Background)
	}))
	for _, t := range w.Tabs {
		if t.observe == nil {
			t.observe = w.observe(t)
		}
	}
	w.setTheme()
	w.Context.Post(func() {
		if w.lifetime.Err() != nil {
			return
		}
		if w.Current == nil && w.Draft != nil {
			w.report(w.New(w.lifetime))
			return
		}
		w.refresh()
	})
	ui.OnCleanup(func() {
		w.shutdown()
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
		w.documentTabs()
		w.tools()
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
			ui.DynamicOn(w.jobVersion.Get, func(_ int) {
				for _, job := range w.jobs {
					m.Button("取消"+job.label, "close", false, job.cancel)
				}
			})
		})
	})
	w.canvasMenu()
	w.overlay.Show()
	w.commandPalette()
	w.dialogs()
	ui.DialogFor(w.creating, w.presetDialog)
	ui.DialogFor(w.inspector, w.propertyDialog)
	ui.DialogFor(w.arguments, w.argumentDialog)
	ui.DialogFor(w.media, w.mediaDialog)
	ui.Dialog(w.extensions, w.extensionPanel)
	ui.Dialog(w.debug, w.contributionPanel)
	w.schedule()
}
