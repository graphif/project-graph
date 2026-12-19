package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/graphif/project-graph/internal/testserver"
	"github.com/graphif/project-graph/sdk/mindmap"
)

func TestExtensionWindowLifetime(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	app, err := newDesktop(t.TempDir())
	check(err)
	first, stop, err := app.window()
	check(err)
	defer stop()
	second, closeSecond, err := app.window()
	check(err)
	defer closeSecond()
	check(first.Install(mindmap.Files))
	third, closeThird, err := app.window()
	check(err)
	defer closeThird()
	stop()
	if len(second.Host.Installed()) != 1 || len(third.Host.Panels.IDs()) != 1 {
		t.Fatal("shared extension missing")
	}
	check(second.New(t.Context()))
	v := second.Current.Stage().View
	check(v.Execute(t.Context(), "palette", p.Action{Command: "mindmap:create.topic"}))
	check(v.CommitText("跨窗口"))
	third.Disable()
	if _, ok := second.Editor.Commands.Get("mindmap:create.topic"); ok || len(second.Host.Panels.IDs()) != 0 {
		t.Fatal("stale extension")
	}
	check(second.Install(mindmap.Files))
	if _, ok := third.Editor.Commands.Get("mindmap:create.topic"); !ok {
		t.Fatal("not restored")
	}
	check(second.Close(second.Current, true))
}

func TestTargetPresetSettings(t *testing.T) {
	app, err := newDesktop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := win.Install(mindmap.Files); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(win.Show, 1120, 780)
	defer tt.Close()
	for _, name := range []string{"设置", "创建", "右拖到空白", "思维导图分支", "目标节点预设", "创建思维导图主题", "应用设置"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(name, err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
	}
	v := win.Current.Stage().View
	b, ok := v.Resolve("secondary.drag.empty")
	double, _ := v.Resolve("primary.double.empty")
	if !ok || b.Action.Args["preset"] != "mindmap:create.branch" || b.Action.Args["targetPreset"] != "mindmap:create.topic" || double.Action.Args["preset"] != "prg:create.text" {
		t.Fatal(b, double)
	}
}

func TestSettingsTabsPreserveInput(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	app, err := newDesktop(t.TempDir())
	check(err)
	win, release, err := app.window()
	check(err)
	defer release()
	tt := ui.NewTester(win.Show, 760, 520)
	defer tt.Close()
	tt.SetReduceMotion(true)
	check(tt.Click("设置"))
	check(tt.Click("画布"))
	for _, title := range []string{"创建", "快捷键", "菜单栏", "右键菜单", "饼盘", "画布"} {
		tt.Key(0, ui.KeyRight)
		if !tt.Focused(title) {
			t.Fatal(title, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEnd)
	if !tt.Focused("饼盘") {
		t.Fatal("End")
	}
	tt.Key(0, ui.KeyHome)
	if !tt.Focused("画布") {
		t.Fatal("Home")
	}
	check(tt.Click("快捷键"))
	check(tt.Click("绑定按键"))
	tt.Type("alt+j")
	check(tt.Click("菜单栏"))
	check(tt.Click("菜单标题"))
	tt.Type("我的命令")
	check(tt.Click("右键菜单"))
	check(tt.Click("菜单标题"))
	if tt.TextInputState().Text != "" {
		t.Fatal("draft leaked into another menu")
	}
	check(tt.Click("菜单栏"))
	check(tt.Click("菜单标题"))
	if tt.TextInputState().Text != "我的命令" {
		t.Fatal("menu draft lost", tt.Texts())
	}
	check(tt.Click("快捷键"))
	check(tt.Click("绑定按键"))
	if tt.TextInputState().Text != "alt+j" {
		t.Fatal("binding draft lost", tt.Texts())
	}
	check(tt.Click("取消"))
	check(tt.Click("设置"))
	check(tt.Click("快捷键"))
	check(tt.Click("绑定按键"))
	if tt.TextInputState().Text != "" {
		t.Fatal("cancelled draft still present")
	}
}

func TestSFTPWorkspaceLifecycle(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	app, err := newDesktop(t.TempDir())
	check(err)
	host, port, known := testserver.SFTP(t)
	remote := &filesystem.Remote{Connections: map[string]filesystem.Connection{"loop": {Scheme: "sftp", Host: host, Port: port, Username: "test", KnownHosts: known}}, Secret: filesystem.Password}
	local := new(r.Service)
	stop, err := remote.Register(local)
	check(err)
	defer stop()
	app.documents.Resources = local
	u, err := base.ParseURI("ssh://loop/map.prg")
	check(err)
	win, release, err := app.window()
	check(err)
	defer release()
	h, err := app.documents.Create(ctx, u)
	check(err)
	check(h.Save(ctx))
	check(h.Close(false))
	h, err = app.documents.Open(ctx, u)
	check(err)
	check(win.Add(ctx, h, false))
	tt := ui.NewTester(win.Show, 1120, 720)
	defer tt.Close()
	check(tt.Click("扩展"))
	check(tt.Click("安装思维导图示例"))
	if !tt.HasText("节点间距") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	v := win.Current.Stage().View
	v.Cursor = g.Point{X: 300, Y: 150}
	check(v.Execute(ctx, "palette", p.Action{Command: "mindmap:create.topic"}))
	check(v.CommitText("主题一"))
	id := v.Selected()[0]
	opt := win.Options
	opt.Policy = "mindmap:lod.semantic"
	check(win.Apply(opt))
	start := v.Scene.Bounds(id)
	now := time.Now()
	check(v.Key(ctx, "ctrl+alt+l", true, now))
	check(v.Key(ctx, "l", false, now))
	if v.Animation == nil {
		t.Fatal("layout did not run")
	}
	v.Advance(now.Add(120 * time.Millisecond))
	v.Cancel()
	check(v.Execute(ctx, "keyboard", p.Action{Command: "prg:editor.undo"}))
	if v.Scene.Bounds(id) != start {
		t.Fatal("interrupted undo")
	}
	check(h.Save(ctx))
	check(win.Close(win.Current, false))
	win.Disable()
	h, err = app.documents.Open(ctx, u)
	check(err)
	check(win.Add(ctx, h, false))
	obj, ok := h.Document.Get(id)
	if !ok || obj.Type != "mindmap:topic" || obj.Properties.String("text") != "主题一" {
		t.Fatal(obj)
	}
	check(h.Save(ctx))
	check(win.Close(win.Current, false))
	check(win.Install(mindmap.Files))
	h, err = app.documents.Open(ctx, u)
	check(err)
	check(win.Add(ctx, h, false))
	v = win.Current.Stage().View
	check(v.BeginEdit(id))
	check(v.CommitText("主题二"))
	check(h.Save(ctx))
	obj, ok = h.Document.Get(id)
	if !ok || !bytes.Equal(obj.Properties["text"], []byte(`"主题二"`)) {
		t.Fatal(obj)
	}
}
