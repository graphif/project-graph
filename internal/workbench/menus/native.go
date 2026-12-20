package menus

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var icons = map[string]func() *ui.SVG{
	"add-file":         lucide.FilePlus,
	"align":            lucide.AlignEndHorizontal,
	"align-horizontal": lucide.AlignCenterHorizontal,
	"align-left":       lucide.AlignStartVertical,
	"align-right":      lucide.AlignEndVertical,
	"align-top":        lucide.AlignStartHorizontal,
	"align-vertical":   lucide.AlignCenterVertical,
	"back":             lucide.ChevronLeft,
	"center":           lucide.Focus,
	"check":            lucide.Check,
	"child":            lucide.FolderPlus,
	"circle":           lucide.CircleDot,
	"clock":            lucide.Clock,
	"close":            lucide.X,
	"commands":         lucide.Command,
	"copy":             lucide.Copy,
	"cut":              lucide.Scissors,
	"diamond":          lucide.Diamond,
	"dots":             lucide.Ellipsis,
	"double":           lucide.Equal,
	"down":             lucide.ArrowDown,
	"drag":             lucide.GripVertical,
	"edit":             lucide.SquarePen,
	"effect":           lucide.Sparkles,
	"expand":           lucide.Expand,
	"export":           lucide.Download,
	"extension":        lucide.Puzzle,
	"file":             lucide.File,
	"filter":           lucide.ListFilter,
	"fit":              lucide.Maximize,
	"folder":           lucide.Folder,
	"from-down":        lucide.ArrowDownFromLine,
	"from-left":        lucide.ArrowLeftFromLine,
	"from-right":       lucide.ArrowRightFromLine,
	"from-up":          lucide.ArrowUpFromLine,
	"gauge":            lucide.Gauge,
	"gem":              lucide.Gem,
	"grid":             lucide.Grid2x2,
	"group":            lucide.Group,
	"hash":             lucide.Hash,
	"hidden":           lucide.EyeOff,
	"image":            lucide.Image,
	"import":           lucide.Import,
	"info":             lucide.Info,
	"keyboard":         lucide.Keyboard,
	"layers":           lucide.Layers,
	"left":             lucide.ArrowLeft,
	"line":             lucide.MoveRight,
	"link":             lucide.Link,
	"lock":             lucide.Lock,
	"menu":             lucide.Menu,
	"mouse":            lucide.MousePointerClick,
	"next":             lucide.ChevronRight,
	"open":             lucide.FolderOpen,
	"palette":          lucide.Palette,
	"parent":           lucide.CornerLeftUp,
	"paste":            lucide.Clipboard,
	"pause":            lucide.Pause,
	"pen":              lucide.PenTool,
	"pencil":           lucide.Pencil,
	"play":             lucide.Play,
	"plus":             lucide.Plus,
	"redo":             lucide.Redo2,
	"refresh":          lucide.RefreshCw,
	"reset":            lucide.RotateCcw,
	"reverse":          lucide.ArrowLeftRight,
	"right":            lucide.ArrowRight,
	"rotate":           lucide.RotateCw,
	"route":            lucide.Route,
	"ruler":            lucide.Ruler,
	"save":             lucide.Save,
	"save-as":          lucide.SaveAll,
	"search":           lucide.Search,
	"select":           lucide.MousePointer2,
	"separator":        lucide.Minus,
	"server":           lucide.Server,
	"settings":         lucide.Settings,
	"settings-2":       lucide.SlidersHorizontal,
	"shrink":           lucide.Shrink,
	"slash":            lucide.Slash,
	"split":            lucide.Columns2,
	"square":           lucide.Square,
	"square-dashed":    lucide.SquareDashed,
	"square-dot":       lucide.SquareDot,
	"target":           lucide.Target,
	"text":             lucide.Type,
	"to-down":          lucide.ArrowUpToLine,
	"to-left":          lucide.ArrowRightToLine,
	"to-right":         lucide.ArrowLeftToLine,
	"to-up":            lucide.ArrowDownToLine,
	"trash":            lucide.Trash2,
	"tree":             lucide.Network,
	"triangle":         lucide.Triangle,
	"type":             lucide.Type,
	"undo":             lucide.Undo2,
	"up":               lucide.ArrowUp,
	"visible":          lucide.Eye,
	"warning":          lucide.TriangleAlert,
	"width":            lucide.MoveHorizontal,
	"window":           lucide.AppWindow,
	"zoom":             lucide.ZoomIn,
}

func IconNames() []string { return slices.Sorted(maps.Keys(icons)) }

func MenuAction(menu *ui.Menu, title, icon string, run func()) *ui.MenuItem {
	item := menu.Item(title).OnClick(run)
	if glyph, err := mygo.NewMenuIconSVG(Icon(icon), true); err == nil {
		item.Icon(glyph)
	}
	return item
}

func Icon(name string) *ui.SVG {
	if create, ok := icons[name]; ok {
		return create()
	}
	return lucide.CircleDot()
}
func Primary(title, icon string, run func()) {
	ui.PrimaryButton("").Label(title).OnClick(run).Children(func() { ui.Icon(Icon(icon)); ui.Text(title).Style(s.NoWrap(true)) })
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
func FillMenu(menu *ui.Menu, items []Item, execute func(Entry)) error {
	menu.Style(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}), s.Enter(s.Opacity(0), s.Scale(.97)), s.Exit(s.Opacity(0)))
	for _, item := range items {
		if item.Separator {
			menu.Separator()
			continue
		}
		if item.ID == "" {
			continue
		}
		icon, err := mygo.NewMenuIconSVG(Icon(item.Icon), true)
		if err != nil {
			return err
		}
		if len(item.Children) > 0 {
			menu.Submenu(item.Title, func(sub *ui.Menu) { err = FillMenu(sub, item.Children, execute) }).ID(string(item.ID)).Icon(icon)
			if err != nil {
				return err
			}
			continue
		}
		entry := menu.Item(item.Title).ID(string(item.ID)).Icon(icon).Disabled(!item.Enabled)
		if color, err := s.ParseHex(item.Swatch); err == nil {
			entry.IconColor(color)
		}
		if item.Shortcut != "" {
			entry.Trailing(item.Shortcut)
		}
		if item.Checked {
			entry.Checked(true)
		}
		entry.OnClick(func() { execute(item.Entry) })
	}
	return nil
}

func BarMenu(window *mygo.Window, items []Item, execute func(Entry)) error {
	var convert func([]Item) ([]*mygo.MenuItem, error)
	convert = func(items []Item) ([]*mygo.MenuItem, error) {
		var list []*mygo.MenuItem
		for _, it := range items {
			if it.Separator {
				list = append(list, mygo.Separator())
				continue
			}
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
		if session == nil || session.Surface != Pie {
			return
		}
		ui.Overlay(func() {
			size := ui.Current().Size().Peek()
			w, h := float64(size.Width), float64(size.Height)
			x, y, radius := session.Locate(w, h)
			layer := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill)).OnClick(o.Cancel)
			layer.OverlayShortcut(0, ui.KeyEscape, o.Cancel)
			if radius <= 0 || len(session.Items) > 10 {
				layer.Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(6)).Children(func() {
					var slots []int
					for i, it := range session.Items {
						if it.ID != "" {
							slots = append(slots, i)
						}
					}
					ui.List(slots, func(i int) int { return i }, func(i int, row ui.ListRow) {
						it := session.Items[i]
						row.Element().Disabled(!it.Enabled).OnPointerMove(func(_, _ float32) { session.Select(i); o.Hover.Set(i) }).OnClick(func() { o.Confirm(i) })
						ui.Row().Style(s.Align(s.Center), s.Padding(7), s.Gap(8), s.Disabled(s.Opacity(.5))).Children(func() { ui.Icon(Icon(it.Icon)); ui.Text(it.Title) })
					}).RowLabel(func(i int) string { return session.Items[i].Title }).Select(o.Hover).OnActivate(o.Confirm).Label("饼盘操作").Style(s.MaxHeight(s.Percent(100)), s.Width(s.Fill), s.MaxWidth(282), s.Background(s.Palette.Surface), s.Radius(10), s.Padding(5))
				})
				return
			}
			layer.OnPointerMove(func(px, py float32) { session.Move(float64(px), float64(py)); o.Hover.Set(session.Active) })
			layer.Children(func() {
				for i, it := range session.Items {
					if it.ID == "" {
						continue
					}
					dx, dy := session.Layout.SlotOffset(i, len(session.Items), radius)
					b := ui.Button("").Tooltip(it.Title).Role(ui.RoleMenuItem).Label(it.Title).Disabled(!it.Enabled).OnClick(func() { o.Confirm(i) }).Style(s.Position(s.Absolute), s.Left(float32(x)-54+dx), s.Top(float32(y)-20+dy), s.Width(108), s.Height(40), s.Radius(18), s.Direction(s.Horizontal), s.Justify(s.Center), s.Align(s.Center), s.Gap(6), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Disabled(s.Opacity(.5)), ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Opacity(0), s.X(-dx*.35), s.Y(-dy*.35), s.Scale(.8)), s.Exit(s.Opacity(0), s.Scale(.88)), s.Dynamic(func() s.Attr {
						if o.Hover.Get() == i {
							return s.Of(s.Background(s.Palette.Selection), s.Scale(1.08), s.BorderColor(s.Palette.Accent))
						}
						return s.Background(s.Palette.Surface)
					}))
					title := it.ShortTitle
					if title == "" {
						title = it.Title
					}
					b.Children(func() { ui.Icon(Icon(it.Icon)); ui.Text(title).Style(s.NoWrap(true), s.FontSize(12), s.MinWidth(0)) })
				}
			})
		})
	})
}
func SlotName(i int, title string) string { return fmt.Sprintf("%d · %s", i+1, title) }
