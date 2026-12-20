package workbench

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	r "github.com/graphif/project-graph/internal/platform/resources"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type RemoteAction int

type RemoteForm func(*mygo.Window, ui.Element, func(base.URI, error), func())

type RemoteActions struct {
	Edit   RemoteForm
	Delete func(context.Context) error
}

const (
	RemoteOpen RemoteAction = iota
	RemoteSave
	RemoteExport
)

type remotePicker struct {
	owner                                     *Window
	source                                    *Tab
	native                                    *mygo.Window
	mode                                      RemoteAction
	title, action                             string
	places                                    []r.Location
	history                                   []r.URI
	index                                     *ui.Signal[int]
	dir                                       *ui.Signal[r.URI]
	sidebar, address, name, selected, problem *ui.Signal[string]
	editing                                   *ui.Signal[bool]
	generation                                *ui.Signal[int]
	entries                                   *ui.Signal[[]r.Info]
	ready                                     *ui.Signal[bool]
	closed                                    bool
}

func (w *Window) PickRemote(mode RemoteAction) error {
	if mode < RemoteOpen || mode > RemoteExport || mode != RemoteOpen && w.Current == nil {
		return fmt.Errorf("请选择工程")
	}
	b := &remotePicker{owner: w, source: w.Current, mode: mode, places: w.Documents.Resources.Locations()}
	b.title = []string{"从远程打开", "保存到远程", "导出到远程"}[mode]
	b.action = []string{"打开", "保存", "导出"}[mode]
	b.sidebar = ui.NewSignal("")
	b.address = ui.NewSignal("")
	b.dir = ui.NewSignal(r.URI{})
	b.index = ui.NewSignal(-1)
	b.name = ui.NewSignal("")
	b.selected = ui.NewSignal("")
	b.editing = ui.NewSignal(false)
	b.problem = ui.NewSignal("")
	b.generation = ui.NewSignal(0)
	b.ready = ui.NewSignal(false)
	b.entries = ui.NewSignalFunc([]r.Info(nil), nil)
	var initial r.URI
	if len(b.places) > 0 {
		initial = b.places[0].Root
		if mode != RemoteOpen {
			for _, place := range b.places {
				if !place.ReadOnly {
					initial = place.Root
					break
				}
			}
		}
	}
	if b.source != nil {
		bound := b.source.Handle.Binding().URI
		for _, place := range b.places {
			if samePlace(bound, place.Root) && (mode == RemoteOpen || !place.ReadOnly) {
				initial, _ = base.NewURI(bound.Scheme(), bound.Authority(), path.Dir(bound.Path()))
				break
			}
		}
		if mode != RemoteOpen {
			_, ext := w.filters()
			name := path.Base(bound.Path())
			if b.source.Draft {
				name = b.source.Name + ext
			}
			b.name.Set(name)
		}
	}
	if initial.Scheme() != "" {
		b.visit(initial)
	}
	if w.Native == nil {
		w.remote.Set(b)
		return nil
	}
	b.native = mygo.NewWindow(mygo.WindowOptions{Title: b.title, Parent: w.Native, Modal: true, Width: 1040, Height: 680, MinWidth: 740, MinHeight: 460, UseContentSize: true, Vibrancy: mygo.VibrancySidebar, Content: ui.View(b.show)})
	return nil
}
func samePlace(a, b r.URI) bool { return a.Scheme() == b.Scheme() && a.Authority() == b.Authority() }
func (b *remotePicker) place(u r.URI) (r.Location, bool) {
	for _, place := range b.places {
		if samePlace(u, place.Root) {
			return place, true
		}
	}
	return r.Location{}, false
}
func (b *remotePicker) close() {
	b.closed = true
	if b.native != nil {
		b.native.Close()
	} else if b.owner.remote.Peek() == b {
		b.owner.remote.Set(nil)
	}
}
func (b *remotePicker) visit(dir r.URI) {
	if dir != b.dir.Peek() {
		next := b.index.Peek() + 1
		b.history = append(b.history[:next], dir)
		b.index.Set(next)
	}
	b.navigate(dir)
}

func (b *remotePicker) reloadPlaces(places *ui.Signal[[]r.Location], changed, saved r.URI) {
	b.places = b.owner.Documents.Resources.Locations()
	places.Set(b.places)
	current := b.dir.Peek()
	index := b.index.Peek()
	kept := b.history[:0]
	for i, dir := range b.history {
		if _, ok := b.place(dir); ok && !samePlace(dir, changed) {
			kept = append(kept, dir)
		} else if i <= b.index.Peek() {
			index--
		}
	}
	b.history = kept
	b.index.Set(index)
	if saved.Scheme() != "" {
		if changed == current {
			b.dir.Set(r.URI{})
		}
		b.visit(saved)
		return
	}
	if _, ok := b.place(current); ok {
		return
	}
	if len(kept) > 0 {
		b.index.Set(max(0, index))
		b.navigate(kept[b.index.Peek()])
		return
	}
	if len(b.places) > 0 {
		b.visit(b.places[0].Root)
		return
	}
	b.navigate(r.URI{})
}

func (b *remotePicker) navigate(dir r.URI) {
	place, ok := b.place(dir)
	if !ok && dir.Scheme() != "" {
		b.problem.Set("请选择已保存的远程连接")
		return
	}
	b.editing.Set(false)
	b.selected.Set("")
	b.problem.Set("")
	b.ready.Set(false)
	b.entries.Set(nil)
	b.dir.Set(dir)
	b.sidebar.Set(place.Root.String())
	b.generation.Set(b.generation.Peek() + 1)
}
func (b *remotePicker) move(delta int) {
	i := b.index.Peek() + delta
	if i < 0 || i >= len(b.history) {
		return
	}
	b.index.Set(i)
	b.navigate(b.history[i])
}
func (b *remotePicker) goPath(name string) {
	current := b.dir.Peek()
	next, err := base.NewURI(current.Scheme(), current.Authority(), name)
	if err != nil {
		b.problem.Set(err.Error())
		return
	}
	b.visit(next)
}
func (b *remotePicker) edit() {
	b.address.Set(b.dir.Peek().String())
	b.editing.Set(true)
	b.problem.Set("")
}
func (b *remotePicker) goAddress() {
	uri, err := base.ParseURI(strings.TrimSpace(b.address.Peek()))
	if err != nil || uri.Query() != "" || uri.Fragment() != "" || strings.ContainsAny(uri.Path(), "\\\x00\r\n") {
		b.problem.Set("请输入有效的远程文件夹地址")
		return
	}
	resource, err := b.owner.Documents.Resources.Lookup(uri)
	if err != nil {
		b.problem.Set(err.Error())
		return
	}
	uri = resource.URI
	if _, ok := b.place(uri); !ok {
		b.problem.Set("请选择已保存的远程连接")
		return
	}
	clean := path.Clean("/" + uri.Path())
	name := ""
	for _, id := range b.owner.Documents.Formats.IDs() {
		codec, _ := b.owner.Documents.Formats.Get(id)
		if !strings.HasSuffix(uri.Path(), "/") && strings.EqualFold(path.Ext(clean), "."+codec.Extension) {
			name = path.Base(clean)
			clean = path.Dir(clean)
			break
		}
	}
	dir, err := base.NewURI(uri.Scheme(), uri.Authority(), clean)
	if err != nil {
		b.problem.Set(err.Error())
		return
	}
	b.visit(dir)
	if name != "" {
		b.selected.Set(name)
		b.name.Set(name)
	}
}
func (b *remotePicker) current(name string) (r.Info, bool) {
	for _, entry := range b.entries.Peek() {
		if entry.Name == name {
			return entry, true
		}
	}
	return r.Info{}, false
}
func (b *remotePicker) activate(item r.Info) {
	if item.Directory {
		b.visit(item.URI)
		return
	}
	b.selected.Set(item.Name)
	if b.mode != RemoteOpen {
		b.name.Set(item.Name)
	}
	b.submit()
}
func (b *remotePicker) submit() {
	if b.closed || b.editing.Peek() || !b.ready.Peek() {
		return
	}
	chosen, found := b.current(b.selected.Peek())
	if found && chosen.Directory {
		b.visit(chosen.URI)
		return
	}
	dir := b.dir.Peek()
	place, ok := b.place(dir)
	if !ok {
		return
	}
	w := b.owner
	uri := chosen.URI
	if b.mode == RemoteOpen {
		if !found {
			b.problem.Set("请选择要打开的文件")
			return
		}
	} else {
		if place.ReadOnly {
			b.problem.Set("该连接只读，请选择可写的远程连接")
			return
		}
		name := strings.TrimSpace(b.name.Peek())
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00\r\n") {
			b.problem.Set("请输入有效的文件名")
			return
		}
		_, ext := w.filters()
		if path.Ext(name) == "" {
			name += ext
		}
		var err error
		uri, err = base.NewURI(dir.Scheme(), dir.Authority(), path.Join(dir.Path(), name))
		if err != nil {
			b.problem.Set(err.Error())
			return
		}
		if item, exists := b.current(name); exists && (item.Directory || b.mode == RemoteExport || uri != b.source.Handle.Binding().URI) {
			b.problem.Set("该名称已存在，请换一个文件名")
			return
		}
	}
	b.close()
	w.Context.Post(func() {
		if w.lifetime.Err() != nil {
			return
		}
		if b.mode == RemoteOpen {
			w.Open(uri)
			return
		}
		if !slices.Contains(w.Tabs, b.source) {
			w.report(fmt.Errorf("原工程已关闭"))
			return
		}
		if b.mode == RemoteExport {
			w.Export(b.source, uri, nil)
		} else {
			w.Save(b.source, true, uri, nil)
		}
	})
}

func (b *remotePicker) addressBar() {
	ui.Row().Style(s.Padding(12, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Toolbar(func() {
			m.Button("后退", "back", true, func() { b.move(-1) }).Disabled(func() bool { return b.index.Get() <= 0 })
			m.Button("前进", "next", true, func() { b.move(1) }).Disabled(func() bool { b.generation.Get(); return b.index.Get()+1 >= len(b.history) })
			m.Button("上一级", "up", true, func() { b.goPath(path.Dir(b.dir.Peek().Path())) }).Disabled(func() bool { return b.dir.Get().Path() == "/" || b.dir.Get().Scheme() == "" })
		}).Label("文件夹导航")
		ui.Show(b.editing, func() {
			field := ui.TextInput(b.address).OnSubmit(b.goAddress).OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEscape {
					return false
				}
				b.editing.Set(false)
				b.problem.Set("")
				return true
			})
			field.Label("远程地址").Style(s.Grow(1), s.MinWidth(0)).Focus()
			field.SetTextSelection(0, utf8.RuneCountInString(b.address.Peek()))
			m.Button("前往", "next", true, b.goAddress)
		}, func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Height(34), s.Gap(8), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(7), s.Padding(0, 4, 0, 10)).Children(func() {
				ui.Icon(m.Icon("folder"))
				ui.DynamicOn(b.generation.Get, func(_ int) {
					dir := b.dir.Peek()
					place, ok := b.place(dir)
					if !ok {
						ui.Spacer()
						return
					}
					crumbs := []string{place.Title}
					if dir.Path() != "/" {
						crumbs = append(crumbs, strings.Split(strings.Trim(dir.Path(), "/"), "/")...)
					}
					ui.Breadcrumbs(crumbs, func(i int) { b.goPath("/" + strings.Join(crumbs[1:i+1], "/")) }).Label("当前文件夹").Style(s.Grow(1), s.MinWidth(0))
				})
				m.Button("编辑地址", "pencil", true, b.edit)
			})
		})
		m.Button("刷新", "refresh", true, func() { b.navigate(b.dir.Peek()) }).Disabled(func() bool { return b.dir.Get().Scheme() == "" })
	})
}

func remoteSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	size := float64(n) / 1024
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		if size < 1024 || unit == "TB" {
			return fmt.Sprintf("%.1f %s", size, unit)
		}
		size /= 1024
	}
	return ""
}
func (b *remotePicker) table() {
	order := ui.NewSignal(ui.SortOrder{Column: "名称"})
	rows := ui.NewMemoFunc(func() []r.Info {
		files := slices.Clone(b.entries.Get())
		by := order.Get()
		slices.SortStableFunc(files, func(a, c r.Info) int {
			if a.Directory != c.Directory {
				if a.Directory {
					return -1
				}
				return 1
			}
			d := 0
			switch by.Column {
			case "修改时间":
				d = a.Modified.Compare(c.Modified)
			case "大小":
				d = cmp.Compare(a.Size, c.Size)
			}
			if d == 0 {
				d = strings.Compare(strings.ToLower(a.Name), strings.ToLower(c.Name))
			}
			if by.Descending {
				return -d
			}
			return d
		})
		return files
	}, nil)
	columns := []ui.TableColumn{{Title: "名称", MinWidth: 160, Sortable: true}, {Title: "修改时间", Width: 168, Sortable: true}, {Title: "大小", Width: 96, Sortable: true, Align: s.End}}
	ui.Table(rows, func(f r.Info) string { return f.Name }, columns, func(f r.Info, col int) {
		switch col {
		case 0:
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				if f.Directory {
					ui.Icon(m.Icon("folder")).Style(s.TextColor(s.Palette.Accent))
				} else {
					ui.Icon(m.Icon("file"))
				}
				ui.Text(f.Name).Style(s.NoWrap(true), s.MinWidth(0))
			})
		case 1:
			if !f.Modified.IsZero() {
				ui.Text(f.Modified.Local().Format("2006-01-02 15:04"))
			}
		case 2:
			if !f.Directory {
				ui.Text(remoteSize(f.Size))
			}
		}
	}).Sort(order).Select(b.selected).RowLabel(func(f r.Info) string { return f.Name }).OnActivate(b.activate).Label("远程文件").Style(s.Grow(1), s.MinHeight(0))
}

func (b *remotePicker) show() {
	ctx := ui.Current()
	if b.native != nil {
		ctx.SetTheme(ui.Untrack(b.owner.Context.Theme))
		vibrant := ctx.Vibrancy()
		ctx.Root().Style(s.Dynamic(func() s.Attr {
			if vibrant.Get() && !ctx.Preferences().ReduceTransparency {
				return s.Background(s.Transparent)
			}
			return s.Background(s.Palette.Background)
		}))
	}
	life, cancel := context.WithCancel(b.owner.lifetime)
	ui.OnCleanup(cancel)
	add := ui.NewSignal(false)
	places := ui.NewSignalFunc(b.places, slices.Equal[[]r.Location])
	var sidebarOptions ui.SidebarSectionOptions
	if configure := b.owner.Setup.NewRemote; configure != nil {
		sidebarOptions.Action = &ui.SidebarAction{Icon: m.Icon("plus"), Label: "添加远程", OnClick: func() { add.Set(true) }}
		ui.Dialog(add, func(panel ui.Element) {
			configure(b.native, panel, func(root r.URI, warning error) {
				add.Set(false)
				b.reloadPlaces(places, r.URI{}, root)
				if warning != nil {
					b.problem.Set(warning.Error())
				}
			}, func() { add.Set(false) })
		})
	}
	type management struct {
		place   r.Location
		actions RemoteActions
	}
	edit := ui.NewSignal[*management](nil)
	ui.DialogFor(edit, func(item *management, panel ui.Element) {
		item.actions.Edit(b.native, panel, func(root r.URI, warning error) {
			edit.Set(nil)
			b.reloadPlaces(places, item.place.Root, root)
			if warning != nil {
				b.problem.Set(warning.Error())
			}
		}, func() { edit.Set(nil) })
	})
	askDelete := ui.NewSignal(false)
	removing := ui.NewSignal(false)
	var pending management
	ui.AlertDialog(askDelete, func() string { return "删除连接「" + pending.place.Title + "」？" }, "仅移除已保存的连接和凭据，远程文件会保留。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "确认删除", Destructive: true, OnClick: func() {
			item := pending
			removing.Set(true)
			go func() {
				err := item.actions.Delete(life)
				ctx.Post(func() {
					if life.Err() != nil {
						return
					}
					removing.Set(false)
					if err == nil || b.owner.Setup.ManageRemote(item.place.Root).Delete == nil {
						b.reloadPlaces(places, item.place.Root, r.URI{})
					}
					if err != nil {
						b.problem.Set(err.Error())
					}
				})
			}()
		}},
	)
	ui.Shortcut(ui.Cmd, ui.KeyL, b.edit)
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() { b.move(-1) })
	ui.Shortcut(ui.Alt, ui.KeyRight, func() { b.move(1) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if b.editing.Peek() {
			b.editing.Set(false)
			b.problem.Set("")
			return
		}
		b.close()
	})
	ui.Watch(b.sidebar.Get, func(id, _ string) {
		for _, place := range b.places {
			if place.Root.String() == id && !samePlace(b.dir.Peek(), place.Root) {
				b.visit(place.Root)
				return
			}
		}
	})
	ui.Watch(b.selected.Get, func(name, _ string) {
		b.problem.Set("")
		if item, ok := b.current(name); ok && !item.Directory {
			b.name.Set(name)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		b.addressBar()
		ui.Divider()
		ui.Row().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Sidebar(b.sidebar, func() {
				ui.SidebarSectionWith("已保存的远程", nil, sidebarOptions, func() {
					ui.For(places, func(place r.Location) string { return place.Root.String() }, func(place r.Location) {
						row := ui.SidebarItem(place.Root.String(), m.Icon("server"), place.Title).Children(func() {
							if place.ReadOnly {
								ui.Icon(m.Icon("lock")).Label("只读")
							}
						})
						if manage := b.owner.Setup.ManageRemote; manage != nil {
							row.PopoverMenu(func(menu *ui.Menu) {
								item := management{place, manage(place.Root)}
								modify, err := mygo.NewMenuIconSVG(m.Icon("pencil"), true)
								if err != nil {
									b.problem.Set(err.Error())
									return
								}
								trash, err := mygo.NewMenuIconSVG(m.Icon("trash"), true)
								if err != nil {
									b.problem.Set(err.Error())
									return
								}
								menu.Item("编辑连接").Icon(modify).Disabled(item.actions.Edit == nil || removing.Get()).OnClick(func() { edit.Set(&item) })
								menu.Item("删除连接").Icon(trash).Danger().Disabled(item.actions.Delete == nil || removing.Get()).OnClick(func() { pending = item; askDelete.Set(true) })
							})
						}
					})
				})
			}).Label("远程连接").Style(s.Width(208), s.Height(s.Fill), s.Dynamic(func() s.Attr {
				if ctx.Vibrancy().Get() && !ctx.Preferences().ReduceTransparency {
					return s.Background(s.Transparent)
				}
				return s.Background(s.Palette.Surface)
			}))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
				ui.DynamicOn(b.generation.Get, func(_ int) {
					dir := b.dir.Peek()
					if dir.Scheme() == "" {
						ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Icon(m.Icon("server")).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
							ui.Text("尚未保存远程连接")
							if sidebarOptions.Action != nil {
								ui.PrimaryButton("添加远程").OnClick(sidebarOptions.Action.OnClick)
							}
						})
						return
					}
					ui.Errored(func(err error, reset func()) {
						ui.Column().Style(s.Padding(24), s.Gap(10)).Children(func() { ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger)); ui.Button("重试").OnClick(reset) })
					}, func() {
						ui.Loading(func() { ui.Spinner().Label("正在读取文件夹").Style(s.Margin(24)) }, func() {
							listing := ui.NewAsync(func() r.URI { return dir }, b.owner.Documents.Resources.List)
							ui.WatchFunc(listing.Get, func(items, _ []r.Info) { b.entries.Set(items); b.ready.Set(true) }, nil)
							b.table()
							ui.Show(func() bool { return b.ready.Get() && len(b.entries.Get()) == 0 }, func() {
								ui.Text("文件夹为空").Style(s.Position(s.Absolute), s.Left(24), s.Top(60), s.TextColor(s.Palette.TextMuted))
							})
						})
					})
				})
			})
		})
		ui.Divider()
		ui.Column().Style(s.Padding(14, 18), s.Gap(10)).Children(func() {
			ui.Show(func() bool { return b.problem.Get() != "" }, func() { ui.Text(b.problem).Style(s.TextColor(s.Palette.Danger)) })
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				if b.mode != RemoteOpen {
					ui.Text("文件名")
					ui.TextInput(b.name).OnSubmit(b.submit).Label("文件名输入").Style(s.Grow(1), s.MinWidth(0))
				} else {
					ui.Text(func() string { return fmt.Sprintf("%d 个项目", len(b.entries.Get())) }).Style(s.TextColor(s.Palette.TextMuted))
					ui.Spacer()
				}
				ui.Button("取消").OnClick(b.close)
				ui.PrimaryButton(b.action).OnClick(b.submit).Disabled(func() bool {
					if !b.ready.Get() || b.editing.Get() {
						return true
					}
					if b.mode == RemoteOpen {
						return b.selected.Get() == ""
					}
					place, _ := b.place(b.dir.Get())
					return place.ReadOnly || strings.TrimSpace(b.name.Get()) == ""
				})
			})
		})
	})
}
