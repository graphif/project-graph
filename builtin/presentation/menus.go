package presentation

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func mocha() *ui.Theme {
	t := ui.DarkTheme().WithAccent(s.Hex("#a6e3a1"))
	t.Background, t.Surface = s.Hex("#1e1e2e"), s.Hex("#313244")
	t.SurfaceHover, t.SurfacePressed = s.Hex("#414359"), s.Hex("#50526b")
	t.Text, t.TextMuted, t.Border = s.Hex("#cdd6f4"), s.Hex("#9399b2"), s.Hex("#45475a")
	t.Danger, t.Warning, t.Success = s.Hex("#f38ba8"), s.Hex("#f9e2af"), t.Accent
	return t
}

func latte() *ui.Theme {
	t := ui.LightTheme().WithAccent(s.Hex("#40a02b"))
	t.Background, t.Surface = s.Hex("#eff1f5"), s.Hex("#e6e9ef")
	t.SurfaceHover, t.SurfacePressed = s.Hex("#dce0e8"), s.Hex("#ccd0da")
	t.Text, t.TextMuted, t.Border = s.Hex("#4c4f69"), s.Hex("#7c7f93"), s.Hex("#bcc0cc")
	t.Danger, t.Warning, t.Success = s.Hex("#d20f39"), s.Hex("#df8e1d"), t.Accent
	return t
}

func RegisterWorkbench(win *w.Window) (p.Release, error) {
	var group p.Group
	for _, entry := range []struct {
		id    p.ID
		theme w.Theme
	}{
		{"prg:theme.system", w.Theme{Title: "跟随系统"}},
		{"prg:theme.mocha", w.Theme{Title: "Catppuccin Mocha", Value: mocha()}},
		{"prg:theme.latte", w.Theme{Title: "Catppuccin Latte", Value: latte()}},
		{"prg:theme.light", w.Theme{Title: "浅色", Value: ui.LightTheme()}},
		{"prg:theme.dark", w.Theme{Title: "深色", Value: ui.DarkTheme()}},
	} {
		stop, err := win.Themes.Register("prg", entry.id, entry.theme)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	off, on := false, true
	for _, item := range []struct {
		id      p.ID
		profile w.Profile
	}{
		{"prg:profile.performance", w.Profile{Title: "高性能", Display: w.Display{Policy: Adaptive, Reduced: &on}}},
		{"prg:profile.presentation", w.Profile{Title: "演示", Display: w.Display{Policy: Full, Grid: &off}}},
		{"prg:profile.knowledge", w.Profile{Title: "知识图谱", Display: w.Display{Policy: Density}}},
		{"prg:profile.minimal", w.Profile{Title: "极简", Display: w.Display{Grid: &off}}},
	} {
		stop, err := win.Profiles.Register("prg", item.id, item.profile)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	if err := registerQuick(win, &group); err != nil {
		group.Close()
		return nil, err
	}
	catalog := win.Editor
	menus := win.Menus
	win.Setup.Bar = "prg:menu.bar"
	win.Setup.Popup = "prg:menu.context"
	win.Setup.Pie = "prg:menu.pie"
	win.Setup.TabMenu = "prg:menu.tab"
	win.Setup.ToolbarMenus = map[p.ID]p.ID{"prg:file.open": "prg:menu.open", "prg:file.save": "prg:menu.save"}
	for id, binding := range map[p.ID]e.Binding{
		"prg:gesture.open-content": {Gesture: "primary.double.object", When: func(s *p.Scope) bool { return s.Can("prg:openable") }, Action: p.Action{Command: "prg:workbench.open-content"}},
		"prg:gesture.inspect":      {Gesture: "primary.double.modified", When: func(s *p.Scope) bool { return s.Lookup("prg:selection.nodes") == 1 }, Action: p.Action{Command: "prg:workbench.properties"}},
	} {
		stop, err := catalog.Gestures.Register("prg", id, binding)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	switchTab := func(delta int) func(p.Args) error {
		return func(p.Args) error {
			if len(win.Tabs) < 2 {
				return nil
			}
			i := slices.Index(win.Tabs, win.Current)
			return win.Switch(win.Tabs[(i+delta+len(win.Tabs))%len(win.Tabs)])
		}
	}
	change := func(apply func(*w.Options)) func(p.Args) error {
		return func(p.Args) error {
			opt := win.Options
			apply(&opt)
			if err := win.Validate(opt); err != nil {
				return err
			}
			if win.Setup.Persist != nil {
				if err := win.Setup.Persist(opt); err != nil {
					return err
				}
			}
			return win.Apply(opt)
		}
	}
	importAsset := func(preset string) func(p.Args) error {
		return func(p.Args) error {
			v := win.Current.Stage().View
			return v.Create(context.Background(), &e.Plan{At: v.Camera.Center, Action: p.Action{Command: "prg:object.create", Args: p.Args{"preset": preset}}})
		}
	}
	for _, item := range []struct {
		id               p.ID
		title, icon, key string
		run              func(p.Args) error
	}{
		{"prg:export.tree-text", "复制树结构为缩进文本", "copy", "shift+e t p", copyStructure(win, true, false)},
		{"prg:export.tree-markdown", "复制树结构为 Markdown", "copy", "shift+e t m", copyStructure(win, true, true)},
		{"prg:export.network-text", "复制网状结构为纯文本", "copy", "shift+e n p", copyStructure(win, false, false)},
		{"prg:export.network-mermaid", "复制网状结构为 Mermaid", "copy", "shift+e n m", copyStructure(win, false, true)},
		{"prg:file.new", "新建工程", "plus", "mod+n", func(p.Args) error { return win.New(context.Background()) }},
		{"prg:file.close", "关闭标签页", "close", "alt+shift+q", func(p.Args) error { win.CloseTab(win.Current); return nil }},
		{"prg:file.open", "从本地打开", "open", "mod+o", func(a p.Args) error {
			var u base.URI
			if a["uri"] != "" {
				var err error
				u, err = base.ParseURI(a["uri"])
				if err != nil {
					return err
				}
			}
			win.Open(u)
			return nil
		}},
		{"prg:file.save", "保存", "save", "mod+s", func(p.Args) error { win.Save(win.Current, win.Current.Draft, base.URI{}, nil); return nil }},
		{"prg:file.save-as", "保存到本地", "save-as", "mod+shift+s", func(p.Args) error { win.Save(win.Current, true, base.URI{}, nil); return nil }},
		{"prg:file.export", "导出到本地", "save-as", "", func(p.Args) error { win.Export(win.Current, base.URI{}, nil); return nil }},
		{"prg:file.location", "从远程打开", "server", "", func(p.Args) error { return win.PickRemote(w.RemoteOpen) }},
		{"prg:file.save-to-location", "保存到远程", "server", "", func(p.Args) error { return win.PickRemote(w.RemoteSave) }},
		{"prg:file.export-remote", "导出到远程", "server", "", func(p.Args) error { return win.PickRemote(w.RemoteExport) }},
		{"prg:workbench.settings", "设置", "settings", "shift+1", func(p.Args) error { win.Settings(); return nil }},
		{"prg:workbench.create", "选择创建类型", "plus", "", func(p.Args) error { return win.ChooseObject("prg:object.create") }},
		{"prg:workbench.properties", "对象属性", "pencil", "alt+enter", func(p.Args) error { return win.Inspect("prg:graph.property") }},
		{"prg:workbench.open-content", "打开内容", "play", "mod+e", func(p.Args) error { return openContent(win) }},
		{"prg:workbench.commands", "命令面板", "commands", "mod+shift+p", func(p.Args) error { win.Quick("> "); return nil }},
		{"prg:workbench.quick", "快速访问", "search", "mod+p", func(p.Args) error { win.Quick(""); return nil }},
		{"prg:workbench.search", "查找节点", "search", "mod+f", func(p.Args) error { win.Quick("@ "); return nil }},
		{"prg:workbench.next-tab", "下一个工程", "right", "mod+tab", switchTab(1)},
		{"prg:workbench.previous-tab", "上一个工程", "left", "mod+shift+tab", switchTab(-1)},
		{"prg:workbench.tags", "查找标签", "search", "shift+2", func(p.Args) error { win.Quick("# "); return nil }},
		{"prg:workbench.recent", "最近文件与草稿", "file", "shift+3", func(p.Args) error { win.Quick(""); return nil }},
		{"prg:workbench.extensions", "管理扩展", "extension", "", func(p.Args) error { win.Extensions(); return nil }},
		{"prg:workbench.contributions", "调试窗口 · Contributions", "layers", "", func(p.Args) error { win.ShowContributions(); return nil }},
		{"prg:workbench.fullscreen", "切换全屏", "expand", "mod+f11", func(p.Args) error {
			if win.Native == nil {
				return fmt.Errorf("当前窗口不支持全屏")
			}
			win.Native.ToggleFullScreen()
			return nil
		}},
		{"prg:workbench.maximize", "切换最大化", "window", "mod+shift+f11", func(p.Args) error {
			if win.Native == nil {
				return fmt.Errorf("当前窗口不支持最大化")
			}
			win.Native.ToggleMaximize()
			return nil
		}},
		{"prg:workbench.dark", "切换到深色主题", "palette", "b l a c k k", change(func(opt *w.Options) { opt.Theme = "prg:theme.dark" })},
		{"prg:workbench.light", "切换到浅色主题", "palette", "w h i t e e", change(func(opt *w.Options) { opt.Theme = "prg:theme.light" })},
		{"prg:workbench.grid-dots", "切换背景点阵", "grid", "", change(func(opt *w.Options) { opt.Grid = !opt.Grid })},
		{"prg:workbench.grid-horizontal", "切换背景水平线", "grid", "", change(func(opt *w.Options) { opt.Canvas.Horizontal = !opt.Canvas.Horizontal })},
		{"prg:workbench.grid-vertical", "切换背景垂直线", "grid", "", change(func(opt *w.Options) { opt.Canvas.Vertical = !opt.Canvas.Vertical })},
		{"prg:workbench.grid-cartesian", "切换直角坐标系", "grid", "", change(func(opt *w.Options) { opt.Canvas.Cartesian = !opt.Canvas.Cartesian })},
		{"prg:workbench.keyboard", "切换纯键盘作图", "settings", "", change(func(opt *w.Options) { opt.Keyboard = !opt.Keyboard })},
		{"prg:workbench.select-mode", "左键选择和移动", "select", "v v v", func(p.Args) error { v := win.Current.Stage().View; v.Cancel(); v.Tool = ""; return nil }},
		{"prg:workbench.draw-mode", "左键绘制", "pen", "b b b", func(p.Args) error { v := win.Current.Stage().View; v.Cancel(); v.Tool = "prg:tool.pen"; return nil }},
		{"prg:file.import-image", "导入图片", "image", "", importAsset("prg:create.image")},
		{"prg:file.import-svg", "导入 SVG", "image", "", importAsset("prg:create.svg")},
		{"prg:workbench.split", "切换分屏", "split", "", func(p.Args) error { return win.Split(context.Background()) }},
		{"prg:workbench.new-window", "新窗口", "window", "mod+shift+n", func(p.Args) error {
			if win.Setup.NewWindow != nil {
				win.Setup.NewWindow()
			}
			return nil
		}},
		{"prg:workbench.pen", "切换画笔", "pen", "b", func(p.Args) error {
			v := win.Current.Stage().View
			v.Cancel()
			if v.Tool == "" {
				v.Tool = "prg:tool.pen"
			} else {
				v.Tool = ""
			}
			return nil
		}},
	} {
		cmd := p.Command{Title: item.title, Icon: item.icon, Run: func(_ context.Context, _ p.Invocation, args p.Args) error { return item.run(args) }}
		switch item.id {
		case "prg:export.tree-text", "prg:export.tree-markdown":
			cmd.Enabled = func(s *p.Scope) bool {
				return s.Lookup("prg:selection.count") == 1 && s.Lookup("prg:selection.type") == string(objects.Text)
			}
		case "prg:export.network-text", "prg:export.network-mermaid":
			cmd.Enabled = func(s *p.Scope) bool { n, _ := s.Lookup("prg:selection.nodes").(int); return n > 0 }
		}
		if item.id == "prg:file.save" {
			cmd.Enabled = func(s *p.Scope) bool { return s.Can("prg:document.save") }
		}
		if item.id == "prg:workbench.pen" {
			cmd.Checked = func(s *p.Scope) bool { return s.Lookup("prg:tool.active") == "prg:tool.pen" }
		}
		if item.id == "prg:workbench.create" || item.id == "prg:file.import-image" || item.id == "prg:file.import-svg" {
			cmd.Enabled = func(s *p.Scope) bool { return s.Lookup("prg:document.read-only") != true }
		}
		if item.id == "prg:workbench.properties" {
			cmd.Enabled = func(s *p.Scope) bool { return s.Lookup("prg:selection.count") == 1 }
		}
		if item.id == "prg:workbench.open-content" {
			cmd.Enabled = func(s *p.Scope) bool { return s.Lookup("prg:selection.count") == 1 && s.Can("prg:openable") }
		}
		stop, err := catalog.Commands.Register("prg", item.id, cmd)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
		if item.key != "" {
			stop, err = catalog.Bindings.Register("prg", p.KeybindingID(item.id), p.Binding{Key: item.key, Action: p.Action{Command: item.id}})
			if err != nil {
				group.Close()
				return nil, err
			}
			group.Add(stop)
		}
	}
	for _, binding := range []p.Binding{
		{Action: p.Action{Command: "prg:workbench.commands"}, Key: "mod+k"},
		{Action: p.Action{Command: "prg:file.close"}, Key: "mod+w", Condition: "!prg:keyboard-only || prg:selection.count == 0", Priority: -1},
	} {
		release, err := catalog.Bindings.Register("prg", p.KeybindingID(binding.Command)+".alternate", binding)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(release)
	}
	win.PieCommand = "prg:menu.open"
	stop, err := catalog.Commands.Register("prg", win.PieCommand, p.Command{Title: "打开饼盘", Icon: "menu",
		Run: func(_ context.Context, _ p.Invocation, args p.Args) error {
			win.OpenPie(p.ID(args["menu"]), "")
			return nil
		},
		Hold: func(in p.Invocation, args p.Args) (p.Release, error) {
			win.OpenPie(p.ID(args["menu"]), in.Trigger)
			return nil, nil
		},
	})
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(stop)
	if err := registerClipboard(win, &group); err != nil {
		group.Close()
		return nil, err
	}
	for _, id := range catalog.Commands.IDs() {
		if id.Owner() != "prg" {
			continue
		}
		stop, err = menus.Entries.Register("prg", id, m.Entry{ID: id, Action: p.Action{Command: id}})
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	for _, entry := range []m.Entry{
		{ID: "prg:red", Action: p.Action{Command: "prg:graph.node.set-color", Args: p.Args{"color": "#ff8888"}}, Title: "红色"},
		{ID: "prg:blue", Action: p.Action{Command: "prg:graph.node.set-color", Args: p.Args{"color": "#8bbcff"}}, Title: "蓝色"},
		{ID: "prg:recent", Dynamic: "prg:recent", Title: "最近打开的工程", Icon: "clock"},
		{ID: "prg:palette", Dynamic: "prg:palette", Title: "更改颜色", Icon: "palette", Layout: "grid", Columns: 6, When: "hasCapability('prg:styleable')"},
		{ID: "prg:context.create", Action: p.Action{Command: "prg:object.create"}, When: "prg:selection.edges == 0"},
		{ID: "prg:context.open", Action: p.Action{Command: "prg:workbench.open-content"}, When: "prg:selection.count == 1 && hasCapability('prg:openable')"},
		{ID: "prg:context.tree", Action: p.Action{Command: "prg:tree.layout-down"}, When: "prg:selection.connectable > 0"},
	} {
		stop, err = menus.Entries.Register("prg", entry.ID, entry)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	// Disambiguate identical filenames without exposing the full URI in the ID.
	stop, err = menus.Providers.Register("prg", "prg:recent", func(ctx context.Context, in p.Invocation) ([]m.Entry, error) {
		var out []m.Entry
		for _, u := range win.Documents.Recent() {
			name := strings.FieldsFunc(strings.ToLower(path.Base(u.Path())), func(ch rune) bool { return !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9') })
			hash := sha256.Sum256([]byte(u.String()))
			id := p.ID(fmt.Sprintf("prg:recent.file-%s-%x", strings.Join(name, "-"), hash[:10]))
			out = append(out, m.Entry{ID: id, Title: win.FileTitle(u), Icon: "clock", Action: p.Action{Command: "prg:file.open", Args: p.Args{"uri": u.String()}}})
		}
		return out, nil
	})
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(stop)
	stop, err = menus.Providers.Register("prg", "prg:palette", colorPalette)
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(stop)
	if err := contextGroups(menus, &group); err != nil {
		group.Close()
		return nil, err
	}
	var bar []p.ID
	for _, def := range []struct {
		id          p.ID
		title, icon string
		items       []p.ID
	}{
		{"prg:menu.file", "文件", "file", []p.ID{"prg:file.new", "prg:file.open", "prg:file.location", "prg:file.save", "prg:file.save-as", "prg:file.save-to-location", "prg:file.export", "prg:file.export-remote", "prg:recent"}},
		{"prg:menu.edit", "编辑", "pencil", []p.ID{"prg:editor.undo", "prg:editor.redo", "prg:editor.copy", "prg:editor.paste", "prg:editor.select-all", "prg:graph.node.edit", "prg:workbench.properties", "prg:graph.toggle-lock", "prg:editor.delete-selection", "prg:workbench.search"}},
		{"prg:menu.graph", "图形", "layers", []p.ID{"prg:workbench.create", "prg:object.create", "prg:relation.create", "prg:layout.align-bottom", "prg:tree.layout-down", "prg:text.toggle-width", "prg:graph.edge.reverse", "prg:menu.edge-direction", "prg:menu.source-port", "prg:menu.target-port", "prg:section.group", "prg:section.ungroup", "prg:section.collapse", "prg:red", "prg:blue"}},
		{"prg:menu.view", "视图", "window", []p.ID{"prg:workbench.commands", "prg:camera.fit-selection", "prg:camera.reset", "prg:workbench.pen", "prg:workbench.split", "prg:workbench.new-window", "prg:workbench.settings", "prg:workbench.contributions"}},
	} {
		stop, err = menus.Menus.Register("prg", def.id, m.Definition{Surface: m.Bar, Title: def.title, Items: def.items})
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
		stop, err = menus.Entries.Register("prg", def.id, m.Entry{ID: def.id, Submenu: def.id, Title: def.title, Icon: def.icon})
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
		bar = append(bar, def.id)
	}
	for id, menu := range map[p.ID]m.Definition{
		"prg:menu.open":   {Title: "打开方式", Surface: m.Popup, Items: []p.ID{"prg:file.open", "prg:file.location", "prg:recent"}},
		"prg:menu.save":   {Title: "保存方式", Surface: m.Popup, Items: []p.ID{"prg:file.save-as", "prg:file.save-to-location", "prg:file.export", "prg:file.export-remote"}},
		win.Setup.TabMenu: {Surface: m.Popup, Items: []p.ID{"prg:file.save", "prg:file.save-as", "prg:file.save-to-location", "prg:file.export", "prg:file.export-remote", "prg:workbench.split", "prg:file.close"}},
		win.Setup.Bar:     {Surface: m.Bar, Items: bar},
		win.Setup.Popup: {Surface: m.Popup, Items: []p.ID{
			"prg:menu.clipboard", "prg:palette", "prg:menu.context-source-port", "prg:menu.context-target-port",
			"prg:menu.context-edge-direction", "prg:menu.edge.line", "prg:menu.edge.arrow", "prg:menu.align",
			"prg:menu.text-size", "prg:menu.text.border", "prg:menu.section.border",
			"prg:context.create", "prg:context.open", "prg:graph.node.edit", "prg:workbench.properties",
			"prg:graph.toggle-lock", "prg:context.tree", "prg:menu.context-graph", "prg:camera.fit-selection",
		}},
		win.Setup.Pie: {Surface: m.Pie, Title: "快捷操作", Icon: "circle", Trigger: "q", Radius: 146, Items: []p.ID{"prg:object.create", "prg:red", "prg:graph.node.edit", "prg:blue", "prg:layout.align-bottom", "prg:editor.delete-selection", "prg:editor.undo", "prg:camera.fit-selection"}},
	} {
		stop, err = menus.Menus.Register("prg", id, menu)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	for _, id := range []p.ID{"prg:file.open", "prg:file.save", "prg:editor.undo", "prg:editor.redo", "prg:workbench.create", "prg:workbench.pen", "prg:camera.fit-selection", "prg:layout.align-bottom"} {
		win.Setup.Toolbar = append(win.Setup.Toolbar, p.Action{Command: id})
	}
	migrateContributionIDs(win)
	return group.Close, nil
}

func colorPalette(ctx context.Context, _ p.Invocation) ([]m.Entry, error) {
	colors := []struct{ id, title, hex string }{
		{"red", "红色", "#f38ba8"}, {"peach", "橙色", "#fab387"}, {"yellow", "黄色", "#f9e2af"},
		{"green", "绿色", "#a6e3a1"}, {"teal", "青色", "#94e2d5"}, {"sky", "天蓝色", "#89dceb"},
		{"blue", "蓝色", "#89b4fa"}, {"lavender", "淡紫色", "#b4befe"}, {"mauve", "紫色", "#cba6f7"},
		{"pink", "粉色", "#f5c2e7"}, {"gray", "灰色", "#9399b2"}, {"clear", "清除颜色", ""},
	}
	list := make([]m.Entry, 0, len(colors))
	for _, color := range colors {
		icon := "circle"
		if color.hex == "" {
			icon = "reset"
		}
		list = append(list, m.Entry{ID: p.ID("prg:palette." + color.id), Title: color.title, Icon: icon, Swatch: color.hex, Action: p.Action{Command: "prg:graph.node.set-color", Args: p.Args{"color": color.hex}}})
	}
	return list, ctx.Err()
}

func contextGroups(c *m.Catalog, group *p.Group) error {
	register := func(surface m.Surface, entry m.Entry, items []p.ID) error {
		entry.Submenu = entry.ID
		stop, err := c.Menus.Register("prg", entry.ID, m.Definition{Surface: surface, Title: entry.Title, Icon: entry.Icon, Items: items, Nested: true})
		if err != nil {
			return err
		}
		group.Add(stop)
		stop, err = c.Entries.Register("prg", entry.ID, entry)
		if err != nil {
			return err
		}
		group.Add(stop)
		return nil
	}
	// Each menu owns its children. A reorder in the context menu must not
	// move the corresponding item in the application menu bar.
	for i, label := range []string{"起点位置", "终点位置", "连线方向"} {
		name := []string{"source-port", "target-port", "edge-direction"}[i]
		var items []p.ID
		for _, side := range objects.PortOptions {
			items = append(items, objects.PortCommand(i, side.Side))
		}
		for _, surface := range []m.Surface{m.Bar, m.Popup} {
			prefix := "prg:menu."
			if surface == m.Popup {
				prefix += "context-"
			}
			entry := m.Entry{ID: p.ID(prefix + name), Icon: "route", Title: label, When: "prg:selection.adjustable-edges > 0"}
			children := items
			if surface == m.Popup && i < 2 {
				entry.Layout, entry.Columns = "grid", 3
				var corners [4]p.ID
				for index, position := range []string{"top-left", "top-right", "bottom-left", "bottom-right"} {
					key := entry.ID + ".corner-" + p.ID(position)
					stop, err := c.Entries.Register("prg", key, m.Entry{ID: key, Separator: true})
					if err != nil {
						return err
					}
					group.Add(stop)
					corners[index] = key
				}
				children = []p.ID{
					corners[0], items[0], corners[1],
					items[1], items[2], items[3],
					corners[2], items[4], corners[3],
				}
			}
			if err := register(surface, entry, children); err != nil {
				return err
			}
		}
	}
	for _, style := range objects.StyleGroups {
		entry := m.Entry{ID: p.ID("prg:menu." + style.Name), Icon: style.Icon, Title: style.Title, When: style.When()}
		var children []p.ID
		for _, choice := range style.Choices {
			id := entry.ID + "." + p.ID(choice.Value)
			item := m.Entry{ID: id, Title: choice.Title, Action: p.Action{Command: style.Command(choice.Value)}}
			stop, err := c.Entries.Register("prg", id, item)
			if err != nil {
				return err
			}
			group.Add(stop)
			children = append(children, id)
		}
		if err := register(m.Popup, entry, children); err != nil {
			return err
		}
	}
	if err := register(m.Popup, m.Entry{ID: "prg:menu.text-size", Title: "文字大小与换行", Icon: "text", Layout: "row", When: "prg:selection.width-mode > 0"},
		[]p.ID{"prg:text.font-larger", "prg:text.font-smaller", "prg:text.toggle-width"}); err != nil {
		return err
	}
	if err := register(m.Popup, m.Entry{ID: "prg:menu.align", Title: "对齐", Icon: "align", Layout: "grid", Columns: 3, When: "prg:selection.alignable >= 2"},
		[]p.ID{"prg:layout.align-top", "prg:layout.align-horizontal", "prg:layout.align-bottom", "prg:layout.align-left", "prg:layout.align-vertical", "prg:layout.align-right"}); err != nil {
		return err
	}
	if err := register(m.Popup, m.Entry{ID: "prg:menu.clipboard", Title: "剪贴板与历史", Icon: "copy", Layout: "row"},
		[]p.ID{"prg:editor.copy", "prg:editor.paste", "prg:editor.delete-selection", "prg:editor.undo", "prg:editor.redo"}); err != nil {
		return err
	}
	return register(m.Popup, m.Entry{ID: "prg:menu.context-graph", Title: "图形", Icon: "layers"},
		[]p.ID{"prg:workbench.create", "prg:relation.create", "prg:text.toggle-width", "prg:graph.edge.reverse", "prg:section.group", "prg:section.ungroup", "prg:section.collapse"})
}
