package menus

import (
	"fmt"
	"math"
	"runtime"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var icons = map[string]func() *ui.SVG{
	"play": lucide.Play, "pause": lucide.Pause,
	"lock": lucide.Lock,
	"plus": lucide.Plus, "pencil": lucide.Pencil, "align": lucide.AlignEndHorizontal, "undo": lucide.Undo2, "redo": lucide.Redo2, "save": lucide.Save, "save-as": lucide.SaveAll, "open": lucide.FolderOpen, "file": lucide.File, "search": lucide.Search, "pen": lucide.PenTool, "select": lucide.MousePointer2, "link": lucide.Link, "trash": lucide.Trash2, "settings": lucide.Settings, "palette": lucide.Palette, "keyboard": lucide.Keyboard, "fit": lucide.Maximize, "split": lucide.Columns2, "close": lucide.X, "window": lucide.AppWindow, "layers": lucide.Layers, "tree": lucide.Network, "grid": lucide.Grid2x2, "check": lucide.Check, "up": lucide.ArrowUp, "down": lucide.ArrowDown, "route": lucide.Route, "group": lucide.Group, "center": lucide.Focus, "width": lucide.MoveHorizontal, "reverse": lucide.ArrowLeftRight, "commands": lucide.Command, "menu": lucide.Menu, "extension": lucide.Puzzle, "copy": lucide.Copy, "paste": lucide.Clipboard, "clock": lucide.Clock, "image": lucide.Image, "text": lucide.Type, "info": lucide.Info,
}

func Icon(name string) *ui.SVG {
	if create, ok := icons[name]; ok {
		return create()
	}
	return lucide.CircleDot()
}
func Button(title, icon string, compact bool, run func()) ui.Element {
	b := ui.Button("").Label(title).OnClick(run)
	if compact {
		b.Tooltip(title)
	}
	b.Children(func() {
		ui.Icon(Icon(icon))
		if !compact {
			ui.Text(title).Style(s.NoWrap(true))
		}
	})
	return b
}
func BarMenu(window *mygo.Window, items []Item, execute func(Entry)) error {
	var convert func([]Item) ([]*mygo.MenuItem, error)
	convert = func(items []Item) ([]*mygo.MenuItem, error) {
		var list []*mygo.MenuItem
		for _, it := range items {
			icon, err := mygo.NewMenuIconSVG(Icon(it.Icon), true)
			if err != nil {
				return nil, err
			}
			m := &mygo.MenuItem{Label: it.Title, Disabled: !it.Enabled, Icon: icon}
			if it.Shortcut != "" {
				m.Label += "    " + it.Shortcut
			}
			if len(it.Children) > 0 {
				m.Submenu, err = convert(it.Children)
				if err != nil {
					return nil, err
				}
			} else {
				m.Click = func(*mygo.MenuItem, *mygo.Window) { execute(it.Entry) }
			}
			if it.Checked {
				m.Checked = true
				m.Type = mygo.MenuItemCheckbox
			}
			list = append(list, m)
		}
		return list, nil
	}
	entries, err := convert(items)
	if err != nil {
		return err
	}
	bar := mygo.NewMenu(entries)
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(bar)
	} else {
		window.SetMenu(bar)
	}
	return nil
}

type Overlay struct {
	Session *ui.Signal[*Session]
	Hover   *ui.Signal[int]
	Confirm func(int)
	Cancel  func()
}

func (o *Overlay) Show() {
	ui.DynamicOn(o.Session.Get, func(session *Session) {
		if session == nil {
			return
		}
		ui.Overlay(func() {
			size := ui.Current().Size().Peek()
			w, h := float64(size.Width), float64(size.Height)
			x, y, radius := session.Locate(w, h)
			pie := session.Surface == Pie && radius > 0
			layer := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill)).OnClick(o.Cancel)
			layer.OverlayShortcut(0, ui.KeyEscape, o.Cancel)
			if pie {
				layer.OnPointerMove(func(px, py float32) { session.Move(float64(px), float64(py)); o.Hover.Set(session.Active) })
			}
			layer.Children(func() {
				if pie {
					for i, it := range session.Items {
						if it.ID == "" {
							continue
						}
						angle := 2*math.Pi*float64(i)/float64(len(session.Items)) - math.Pi/2
						b := ui.Button("").Label(it.Title).Disabled(!it.Enabled).OnClick(func() { o.Confirm(i) }).Style(s.Position(s.Absolute), s.Left(float32(x+radius*math.Cos(angle)-54)), s.Top(float32(y+radius*math.Sin(angle)-20)), s.Width(108), s.Height(40), s.Radius(18), s.Dynamic(func() s.Attr {
							if o.Hover.Get() == i {
								return s.Background(s.Palette.Selection)
							}
							return s.Background(s.Palette.Surface)
						}))
						b.Children(func() { ui.Icon(Icon(it.Icon)); ui.Text(it.Title).Style(s.NoWrap(true), s.FontSize(12)) })
					}
					return
				}
				width := min(248, w-12)
				height := min(float64(len(session.Items))*38+16, h-12)
				ui.ScrollView().Style(s.Position(s.Absolute), s.Left(float32(max(6, min(session.X, w-width-6)))), s.Top(float32(max(6, min(session.Y, h-height-6)))), s.Width(float32(width)), s.Height(float32(height)), s.Padding(6), s.Gap(3), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
					for i, it := range session.Items {
						if it.ID == "" {
							continue
						}
						ui.Button("").Label(it.Title).Disabled(!it.Enabled).OnClick(func() { o.Confirm(i) }).Style(s.Height(35), s.Justify(s.Start), s.Dynamic(func() s.Attr {
							if o.Hover.Get() == i {
								return s.Background(s.Palette.Selection)
							}
							return s.Background(s.Palette.Surface)
						})).Children(func() {
							ui.Icon(Icon(it.Icon))
							ui.Text(it.Title)
							ui.Spacer()
							if it.Shortcut != "" {
								ui.Text(it.Shortcut).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							}
							if it.Checked {
								ui.Icon(Icon("check"))
							}
							if len(it.Children) > 0 {
								ui.Icon(lucide.ChevronRight())
							}
						})
					}
				})
			})
		})
	})
}
func SlotName(i int, title string) string { return fmt.Sprintf("%d · %s", i+1, title) }
