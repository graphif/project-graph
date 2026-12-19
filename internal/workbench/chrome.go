package workbench

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

var tabMotion = &ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: .07}}, Position: true, Pose: true, Colors: true, Opacity: true}
var feedback = &ui.Transition{Animation: ui.Animation{Duration: 125 * time.Millisecond, Ease: ui.EaseOut}}
var panelMotion = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 245 * time.Millisecond}}}), s.Enter(s.Opacity(0), s.Scale(.98), s.Y(7)), s.Exit(s.Opacity(0), s.Scale(.985), s.Y(4)))

func (w *Window) documentTabs() {
	ui.Watch(w.activeTab.Get, func(index, old int) {
		if index >= 0 && index < len(w.Tabs) && w.Current != w.Tabs[index] {
			if err := w.Switch(w.Tabs[index]); err != nil {
				w.activeTab.Set(old)
				w.report(err)
			}
		}
	})
	bar, vibrant := w.Context.TitleBar(), w.Context.Vibrancy()
	ui.Row().DragWindow().Style(s.Align(s.Center), s.Gap(4), s.Dynamic(func() s.Attr {
		b := bar.Get()
		bg := s.Palette.Surface
		if vibrant.Get() && !w.Context.Preferences().ReduceTransparency {
			bg = s.Transparent
		}
		return s.Of(s.Height(max(44, b.Height)), s.Padding(5, b.Right+10, 0, b.Left+10), s.Background(bg))
	})).Children(func() {
		tabs := ui.TabsBase(w.activeTab)
		tabs.Reorder(func(from, to int) {
			if from < 0 || from >= len(w.Tabs) {
				return
			}
			chosen := w.Tabs[from]
			w.Tabs = ui.MoveItems(slices.Clone(w.Tabs), []int{from}, to)
			w.report(w.Switch(chosen))
		})
		tabs.OnClose(func(i int) {
			if i >= 0 && i < len(w.Tabs) {
				w.CloseTab(w.Tabs[i])
			}
		})
		tabs.List.Label("工程标签页").Style(s.Direction(s.Horizontal), s.Height(s.Fill), s.MinWidth(0), s.Gap(3), s.Overflow(s.ScrollX)).Scrollbars(false).Children(func() {
			ui.For(w.tabs, func(tab *Tab) *Tab { return tab }, func(tab *Tab) {
				title := func() string { w.list.Get(); return tab.Title() }
				t := tabs.Tab().Label(tab.Title()).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 8, 0, 13), s.Gap(9), s.Height(s.Fill), s.Radius(8, 8, 0, 0), s.MinWidth(150), s.MaxWidth(245), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text)), ui.Animate(tabMotion), s.Enter(s.X(-10), s.Opacity(0)), s.Exit(s.Y(4), s.Opacity(0)))
				t.OnMenuPress(func(ui.Point) { w.report(w.Switch(tab)) }).PopoverMenu(func(menu *ui.Menu) {
					if w.current.Get() != tab || w.Setup.TabMenu == "" {
						return
					}
					w.fillPopup(menu, w.Setup.TabMenu, tab.Stage().View.Invocation("menu"))
				})
				t.Children(func() {
					ui.Icon(m.Icon("file"))
					ui.Text(title).Style(s.NoWrap(true), s.Grow(1), s.MinWidth(0))
					tabs.CloseButton().Label("关闭 "+tab.Title()).Style(s.Radius(5), s.Padding(4), s.FontSize(13), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Scale(.91)), ui.Animate(feedback)).Children(func() { ui.Icon(m.Icon("close")) })
				})
			})
		})
		ui.Toolbar(func() { m.Button("新建工程", "plus", true, func() { w.report(w.New(context.Background())) }) }).Label("新建")
		ui.Spacer()
		ui.Toolbar(func() {
			m.Button("命令面板", "search", false, func() { w.Quick("> ") })
			m.Button("扩展", "extension", true, func() { w.extensions.Set(true) })
			m.Button("设置", "settings", true, w.Settings)
		}).Label("工作台")
	})
}

func (w *Window) fillPopup(menu *ui.Menu, id p.ID, in p.Invocation) {
	w.list.Get()
	tab := w.current.Get()
	if tab == nil || tab.Stage().View.ID != in.Editor {
		return
	}
	stage := tab.Stage()
	now := stage.View.Invocation(in.Source)
	if !slices.Equal(now.Selection, in.Selection) {
		return
	}
	in.Scope = now.Scope
	items, err := w.Menus.Resolve(w.lifetime, id, in, w.Options.Menus)
	if err != nil {
		w.report(err)
		return
	}
	w.report(m.FillMenu(menu, items, func(entry m.Entry) {
		if w.Current == tab && tab.Stage() == stage {
			w.dispatch(stage, in, entry.Action)
		}
	}))
}

func (w *Window) canvasMenu() {
	shield := ui.NewSignal(false)
	ui.Show(shield, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill)).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				w.popup.Set(false)
			}
		})
	})
	ui.Watch(w.popup.Get, func(open, _ bool) {
		if open {
			shield.Set(true)
		} else {
			w.Context.Post(func() {
				if !w.popup.Peek() {
					shield.Set(false)
				}
			})
		}
		if !open && w.Current != nil && w.Current.Stage().View.ID == w.popupInput.Editor && w.Current.Stage().Editing.Peek() == "" {
			w.Current.Stage().Canvas.Focus()
		}
	})
	// Wait for release so a secondary drag can connect or cut before a menu takes focus.
	ui.Box().Style(s.Position(s.Absolute), s.Width(0), s.Height(0), s.Dynamic(func() s.Attr {
		at := w.popupAt.Get()
		return s.Of(s.Left(at.X), s.Top(at.Y))
	})).PopoverMenuButton(func(menu *ui.Menu) {
		w.fillPopup(menu, w.Setup.Popup, w.popupInput)
	}, ui.PopoverMenuButtonOptions{Open: w.popup}).TabStop(false)
}

func (w *Window) tools() {
	ui.Toolbar(func() {
		if runtime.GOOS == "windows" {
			def, _ := w.Menus.Menus.Get(w.Setup.Bar)
			if def.Surface == m.Bar {
				ui.DynamicOn(w.list.Get, func(_ int) {
					if w.Current == nil {
						return
					}
					st := w.Current.Stage()
					in := st.View.Invocation("bar")
					items, err := w.Menus.Resolve(context.Background(), w.Setup.Bar, in, w.Options.Menus)
					if err != nil {
						w.report(err)
						return
					}
					for _, it := range items {
						run := func(entry m.Entry) {
							if w.Current != nil && w.Current.Stage() == st {
								w.dispatch(st, in, entry.Action)
							}
						}
						if len(it.Children) == 0 {
							m.Button(it.Title, it.Icon, false, func() { run(it.Entry) }).Disabled(!it.Enabled)
							continue
						}
						ui.Button("").Label(it.Title).Style(ui.Animate(feedback), s.Gap(5)).Children(func() {
							ui.Icon(m.Icon(it.Icon))
							ui.Text(it.Title)
						}).PopoverMenuButton(func(menu *ui.Menu) { w.report(m.FillMenu(menu, it.Children, run)) })
					}
				})
			}
		}
		for _, action := range w.Setup.Toolbar {
			cmd, ok := w.Editor.Commands.Get(action.Command)
			if !ok {
				continue
			}
			disabled := func() bool {
				w.list.Get()
				return w.Current == nil || !w.Editor.Commands.Available(action, w.Current.Stage().View.Invocation("toolbar"))
			}
			run := func() { w.Execute(action) }
			var button ui.Element
			if id, ok := w.Setup.ToolbarMenus[action.Command]; ok {
				menu, _ := w.Menus.Menus.Get(id)
				split := ui.SplitButton("")
				button = split.Button.Label(cmd.Title).Tooltip(cmd.Title).OnClick(run)
				button.Children(func() { ui.Icon(m.Icon(cmd.Icon)) })
				split.Arrow.Label(menu.Title).Tooltip(menu.Title).PopoverMenuButton(func(popup *ui.Menu) {
					if tab := w.current.Get(); tab != nil {
						w.fillPopup(popup, id, tab.Stage().View.Invocation("toolbar"))
					}
				})
			} else {
				button = m.Button(cmd.Title, cmd.Icon, true, run)
			}
			button.Disabled(disabled)
			if cmd.Checked != nil {
				button.Checked(func() bool {
					w.list.Get()
					return w.Current != nil && cmd.Checked.Allows(w.Current.Stage().View.Invocation("toolbar").Scope)
				}).Style(s.Checked(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent)))
			}
			button.Style(ui.Animate(feedback), s.Pressed(s.Scale(.93)))
		}
		ui.Spacer()
		m.Button("分屏", "split", true, func() { w.report(w.Split(context.Background())) }).Checked(w.split).Style(s.Checked(s.Background(s.Palette.Selection)), ui.Animate(feedback))
		m.Button("新窗口", "window", true, func() {
			if w.Setup.NewWindow != nil {
				w.Setup.NewWindow()
			}
		})
	}).Label("画布工具栏").Style(s.Width(s.Fill), s.Height(44), s.Padding(4, 10), s.Gap(4), s.Dynamic(func() s.Attr {
		if w.Context.Vibrancy().Get() && !w.Context.Preferences().ReduceTransparency {
			return s.Background(s.Palette.Background.Alpha(.34))
		}
		return s.Background(s.Palette.Background)
	}))
}

func (w *Window) commandPalette() {
	ui.Effect(func() {
		if !w.commands.Open.Get() || w.commandMode {
			return
		}
		ctx, cancel := context.WithCancel(w.lifetime)
		ui.OnCleanup(cancel)
		go func() {
			list := w.loadDrafts(ctx)
			w.Context.Post(func() {
				if ctx.Err() == nil {
					w.draftResults.Set(list)
				}
			})
		}()
	})
	command.Palette(w.commands, w.commandItems, func(id string) {
		if run, ok := w.quickActions[id]; ok {
			run()
			return
		}
		w.Execute(p.Action{Command: p.ID(id)})
	})
}

func (w *Window) commandItems() []command.Item {
	if !w.commands.Open.Get() {
		return nil
	}
	query := w.commands.Query.Get()
	prefix := ""
	if !w.commandMode && !strings.HasPrefix(query, ">") {
		w.quickActions = map[string]func(){}
		var items []command.Item
		for i, r := range w.results(query) {
			id := fmt.Sprintf("result/%d/%s", i, r.Title)
			w.quickActions[id] = r.Run
			items = append(items, command.Item{ID: id, Title: r.Title, Keywords: query})
		}
		return items
	}
	if !w.commandMode {
		prefix = "> "
	}
	w.list.Get()
	tab := w.current.Get()
	if tab == nil {
		return nil
	}
	in := tab.Stage().View.Invocation("palette")
	var list []command.Item
	for _, id := range w.Editor.Commands.IDs() {
		cmd, ok := w.Editor.Commands.Get(id)
		if !ok || cmd.Run == nil && len(cmd.Macro) == 0 || cmd.Title == "" {
			continue
		}
		a := p.Action{Command: id}
		if cmd.Validate != nil && cmd.Validate(nil) != nil {
			continue
		}
		list = append(list, command.Item{ID: string(id), Title: cmd.Title, Keywords: prefix + cmd.Title + " " + string(id), Detail: in.Keys.Shortcut(&w.Editor.Commands, in, a), Disabled: !w.Editor.Commands.Available(a, in)})
	}
	return list
}
