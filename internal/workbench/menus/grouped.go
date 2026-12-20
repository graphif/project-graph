package menus

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func HasGroups(items []Item) bool {
	for _, item := range items {
		if item.Layout != "" || HasGroups(item.Children) {
			return true
		}
	}
	return false
}

// GroupMenu uses MyGo's menu focus, type-ahead, submenu navigation and
// dismissal, including arrow-key navigation inside each horizontal group.
func GroupMenu(menu *ui.MenuParts, content func() ([]Item, func(Entry))) {
	menu.Popup(func(panel ui.Element) {
		panel.Style(s.Width(268), s.MaxWidth(s.Percent(98)), s.MaxHeight(s.Percent(94)), s.Overflow(s.Scroll),
			s.Padding(5), s.Gap(2), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(10), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, .18)}),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}), s.Enter(s.Opacity(0), s.Scale(.97)))
		ui.Dynamic(func() {
			items, run := content()
			for len(items) > 0 {
				item := items[0]
				items = items[1:]
				switch {
				case item.Separator:
					menu.Separator().Style(s.Height(1), s.Margin(3, 5), s.Background(s.Palette.Border))
				case item.Layout == "grid" && len(items) > 0 && items[0].Layout == "grid" && item.Columns == items[0].Columns && item.Columns <= 4:
					menuGrids(menu, item, items[0], run)
					items = items[1:]
				case item.Layout != "":
					menuRows(menu, item, run)
				default:
					menuItem(menu, item, run, false)
				}
			}
		})
	}, ui.Placement{Side: ui.SideRight, Offset: 2})
}

// Small consecutive grids share horizontal space. Each visual row is also
// a single native keyboard group, including across the two grids.
func menuGrids(menu *ui.MenuParts, left, right Item, run func(Entry)) {
	columns := left.Columns
	if columns <= 0 {
		columns = 3
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(3, 0)).Children(func() {
		for _, group := range []Item{left, right} {
			ui.Box().Style(s.Grow(1), s.Width(0), s.Align(s.Center)).Children(func() {
				ui.Text(group.Title).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.NoWrap(true)).TooltipTruncated()
			})
		}
	})
	for start := 0; start < max(len(left.Children), len(right.Children)); start += columns {
		menu.Group(func(el ui.Element) {
			el.Label(left.Title+" · "+right.Title).Style(s.Width(s.Fill), s.Gap(2), s.Padding(1, 2))
			for _, group := range []Item{left, right} {
				end := min(start+columns, len(group.Children))
				menuCells(menu, group.Children[min(start, end):end], columns, run)
			}
		})
	}
}

func menuRows(menu *ui.MenuParts, group Item, run func(Entry)) {
	columns := min(len(group.Children), 8)
	if group.Layout == "grid" {
		columns = group.Columns
		if columns == 0 {
			columns = 3
		}
	}
	for row := range slices.Chunk(group.Children, max(1, columns)) {
		menu.Group(func(el ui.Element) {
			el.Label(group.Title).Style(s.Width(s.Fill), s.Gap(2), s.Padding(1, 2))
			menuCells(menu, row, columns, run)
		})
	}
}

func menuCells(menu *ui.MenuParts, row []Item, columns int, run func(Entry)) {
	for i := range columns {
		if i >= len(row) || row[i].Separator {
			ui.Spacer()
			continue
		}
		menuItem(menu, row[i], run, true)
	}
}

func menuItem(menu *ui.MenuParts, item Item, run func(Entry), compact bool) {
	var el ui.Element
	if len(item.Children) > 0 {
		sub := menu.Submenu()
		el = sub.Trigger
		GroupMenu(sub, func() ([]Item, func(Entry)) { return item.Children, run })
	} else {
		if item.Checked {
			el = menu.CheckItem(ui.NewSignal(true))
		} else {
			el = menu.Item()
		}
		el.OnClick(func() { run(item.Entry) })
	}
	el.Label(item.Title).Disabled(!item.Enabled).FocusRing(false).Style(s.Height(30), s.Radius(5), s.Direction(s.Horizontal), s.Align(s.Center), s.FontSize(13),
		s.Focused(s.Background(s.Palette.Selection)), s.Disabled(s.Opacity(.43)))
	if compact {
		tip := item.Title
		if item.Shortcut != "" {
			tip += "  " + item.Shortcut
		}
		el.Tooltip(tip).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(28), s.Justify(s.Center), s.Checked(s.Background(s.Palette.SurfacePressed)))
	} else {
		el.Style(s.Width(s.Fill), s.Padding(0, 9), s.Gap(9))
	}
	el.Children(func() {
		if color, err := s.ParseHex(item.Swatch); err == nil {
			ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(color), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		} else {
			ui.Icon(Icon(item.Icon))
		}
		if compact {
			return
		}
		ui.Text(item.Title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true)).TooltipTruncated()
		if item.Shortcut != "" {
			ui.Text(item.Shortcut).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.NoWrap(true))
		}
		if item.Checked {
			ui.Icon(Icon("check"))
		}
		if len(item.Children) > 0 {
			ui.Icon(Icon("next"))
		}
	})
}
