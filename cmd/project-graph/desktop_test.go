package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

func TestShareWindows(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	app, err := newDesktop(t.TempDir())
	check(err)
	a, closeA, err := app.window()
	check(err)
	defer closeA()
	b, closeB, err := app.window()
	check(err)
	defer closeB()
	u, err := base.ParseURI("memory:///windows.prg")
	check(err)
	h, err := app.documents.Create(t.Context(), u)
	check(err)
	check(a.Add(t.Context(), h, false))
	other, err := app.documents.Open(t.Context(), u)
	check(err)
	check(b.Add(t.Context(), other, false))
	ta := ui.NewTester(a.Show, 950, 620)
	defer ta.Close()
	tb := ui.NewTester(b.Show, 950, 620)
	defer tb.Close()
	first := a.Current.Stage().View
	second := b.Current.Stage().View
	check(first.Execute(t.Context(), "palette", p.Action{Command: "prg:object.create", Args: p.Args{"text": "初始"}}))
	id := first.Selected()[0]
	syncView := func() {
		deadline := time.Now().Add(3 * time.Second)
		for second.Scene.Revision() != first.Doc.Revision() {
			tb.Frame()
			if time.Now().After(deadline) {
				t.Fatal("view did not follow document")
			}
		}
	}
	syncView()
	if second.Scene.Get(id) == nil || len(second.Selection) != 0 || h.LastView() {
		t.Fatal("view isolation")
	}
	check(first.BeginEdit(id))
	check(second.BeginEdit(id))
	check(first.CommitText("左"))
	syncView()
	if second.CommitText("右") == nil || second.Text() != "左" {
		t.Fatal("lost concurrent edit")
	}
	second.Editing = ""
	check(a.Close(a.Current, false))
	if !other.LastView() || !second.Doc.Dirty() {
		t.Fatal("last window must own unsaved changes")
	}
	check(other.Save(t.Context()))
}

func TestQuickAccessProviders(t *testing.T) {
	app, err := newDesktop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tt := ui.NewTester(win.Show, 940, 648)
	defer tt.Close()
	win.Quick("= (2560 + 320) / 240")
	tt.Advance(time.Second)
	if !tt.HasExactText("12") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	called := false
	stop, err := win.QuickProviders.Register("extra", "extra:finder", w.QuickProvider{Prefix: "@@", Title: "外部查找", Search: func(q string) []w.Result {
		return []w.Result{{Icon: "search", Title: "定位 " + q, Run: func() { called = true }}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	win.Quick("@@ 图谱")
	tt.Advance(time.Second)
	if err := tt.Click("定位 图谱"); err != nil || !called {
		t.Fatal(err, tt.Texts())
	}
	stop()
	win.Quick("?")
	tt.Advance(time.Second)
	if tt.HasText("外部查找") || !tt.HasText("计算") {
		t.Fatal(tt.Texts())
	}
}

func TestPresetSelectionAndDrawing(t *testing.T) {
	app, err := newDesktop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tt := ui.NewTester(win.Show, 1100, 720)
	defer tt.Close()
	stage := win.Current.Stage()
	v := stage.View
	opt := win.Options
	opt.Rules = []e.Binding{{Gesture: "primary.double.empty", Ask: true, Action: p.Action{Command: "prg:object.create"}}}
	if err := win.Apply(opt); err != nil {
		t.Fatal(err)
	}
	b := stage.Canvas.Bounds()
	at := ui.Point{X: b.X + 210, Y: b.Y + 165}
	tt.ClickCount(at, 2)
	tt.Advance(time.Second)
	if v.Doc.Len() != 0 || tt.HasExactText("圆弧连线") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("连接点"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	if v.Doc.Len() != 1 || v.Doc.Snapshot().Objects[0].Bounds.Center() != v.Camera.World(graph.Point{X: 210, Y: 165}) {
		t.Fatal(v.Doc.Snapshot())
	}
	content := []byte(`<svg width="100" height="60" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="60" fill="#eb0711"/></svg>`)
	plan := &e.Plan{At: v.Camera.Center, Action: p.Action{Command: "prg:object.create", Args: p.Args{"preset": "prg:create.svg"}}, Attachment: &e.Attachment{Data: content, Name: "图形.svg", Size: graph.Point{X: 100, Y: 60}}}
	if err := v.Create(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	stage.Refresh(nil)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		pixel := tt.Image().RGBAAt(int(b.X+b.W/2), int(b.Y+b.H/2))
		if pixel.R > 200 && pixel.B < 50 && pixel.G < 50 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("SVG pixels", pixel, tt.Texts())
		}
	}
	if len(v.Doc.Snapshot().Files) != 1 || !v.Doc.History(false) || len(v.Doc.Snapshot().Files) != 0 || v.Doc.Len() != 1 {
		t.Fatal("attachment undo")
	}
	if !v.Doc.History(true) {
		t.Fatal("attachment redo")
	}
	v.Update()
	v.Select(v.Doc.Snapshot().Objects[1].ID)
	win.Execute(p.Action{Command: "prg:workbench.open-content"})
	tt.Advance(time.Second)
	if !tt.HasExactText("媒体预览") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasExactText("媒体预览") {
		t.Fatal("media dialog not dismissed")
	}
}

func TestHeldPieAndContext(t *testing.T) {
	app, err := newDesktop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tt := ui.NewTester(win.Show, 1100, 720)
	defer tt.Close()
	tt.SetScale(1.25)
	stage := win.Current.Stage()
	box := stage.Canvas.Bounds()
	at := ui.Point{X: box.X + 350, Y: box.Y + 290}
	tt.ClickAt(at)
	tt.MoveTo(at)
	generated := stage.Generated
	tt.KeyPress(0, ui.KeyQ)
	tt.MoveTo(ui.Point{X: at.X, Y: at.Y - 140})
	tt.KeyRelease(0, ui.KeyW)
	if stage.Generated != generated {
		t.Fatalf("menu regenerated static scene %d -> %d", generated, stage.Generated)
	}
	if !tt.HasExactText("创建节点") || stage.View.Doc.Len() != 0 {
		t.Fatal("unrelated release", tt.Texts())
	}
	tt.KeyRelease(0, ui.KeyQ)
	if stage.View.Doc.Len() != 1 || tt.HasExactText("创建节点") {
		t.Fatal("release", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.KeyPress(0, ui.KeyQ)
	tt.Key(0, ui.KeyEscape)
	tt.KeyRelease(0, ui.KeyQ)
	if stage.View.Doc.Len() != 1 || tt.HasExactText("创建节点") {
		t.Fatal("cancel", tt.Texts())
	}
	blank := ui.Point{X: box.X + 700, Y: box.Y + 320}
	tt.PressButton(blank, 1, 1)
	tt.ReleaseButton(blank, 1)
	if !tt.HasExactText("对象属性") {
		t.Fatal("popup", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + 40, Y: box.Y + 40})
	if stage.View.Doc.Len() != 1 || tt.HasExactText("对象属性") || len(stage.View.Selection) != 1 {
		t.Fatal("outside", tt.Texts())
	}
}

func TestTabMenuAndCustomTrigger(t *testing.T) {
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
	tt := ui.NewTester(win.Show, 1100, 720)
	defer tt.Close()
	first := win.Current
	check(tt.Click("新建工程"))
	second := win.Current
	check(tt.RightClick(first.Title()))
	if win.Current != first || !tt.HasExactText("关闭标签页") {
		t.Fatal("tab menu", tt.Texts())
	}
	check(win.Switch(second))
	tt.Frame()
	if tt.HasExactText("关闭标签页") {
		t.Fatal("stale menu")
	}
	check(tt.RightClick(first.Title()))
	check(tt.Click("关闭标签页"))
	if len(win.Tabs) != 1 || win.Current != second {
		t.Fatal("closed wrong document")
	}
	opt := win.Options
	opt.Keys = []p.Binding{{Key: "shift+r", Continuous: true, Action: p.Action{Command: "prg:menu.open"}}}
	check(win.Apply(opt))
	st := second.Stage()
	at := ui.Point{X: 400, Y: 400}
	tt.ClickAt(at)
	tt.MoveTo(at)
	tt.KeyPress(ui.Shift, ui.KeyR)
	tt.MoveTo(ui.Point{X: 400, Y: 250})
	tt.KeyRelease(0, ui.KeyQ)
	if !tt.HasExactText("创建节点") || st.View.Doc.Len() != 0 {
		t.Fatal("wrong trigger", tt.Texts())
	}
	tt.KeyRelease(0, ui.KeyR)
	if tt.HasExactText("创建节点") || st.View.Doc.Len() != 1 {
		t.Fatal("custom release", tt.Texts())
	}
}

func TestNativeClipboard(t *testing.T) {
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
	tt := ui.NewTester(win.Show, 980, 640)
	defer tt.Close()
	v := win.Current.Stage().View
	var ids []string
	for _, title := range []string{"甲", "乙"} {
		v.Cursor.X += 120
		check(v.Execute(t.Context(), "palette", p.Action{Command: "prg:object.create", Args: p.Args{"text": title}}))
		ids = append(ids, v.Selected()[0])
	}
	v.Select(ids...)
	check(v.Execute(t.Context(), "palette", p.Action{Command: "prg:relation.create"}))
	check(v.Execute(t.Context(), "palette", p.Action{Command: "prg:section.group"}))
	check(v.Execute(t.Context(), "keyboard", p.Action{Command: "prg:editor.copy"}))
	check(win.New(t.Context()))
	tt.Frame()
	v = win.Current.Stage().View
	check(v.Execute(t.Context(), "keyboard", p.Action{Command: "prg:editor.paste"}))
	items := v.Doc.Snapshot().Objects
	if len(items) != 4 || items[0].ID == ids[0] || items[0].Parent != items[3].ID || len(items[2].Ends) != 2 {
		t.Fatal(items)
	}
	if !v.Doc.History(false) || v.Doc.Len() != 0 {
		t.Fatal("fragment undo")
	}
}

func TestDesktop(t *testing.T) {
	dir := t.TempDir()
	app, err := newDesktop(dir)
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tt := ui.NewTester(win.Show, 1120, 720)
	defer tt.Close()
	if win.Current == nil {
		t.Fatal(tt.Texts())
	}
	tab := win.Current
	b := tab.Stage().Canvas.Bounds()
	at := ui.Point{X: b.X + 220, Y: b.Y + 210}
	tt.ClickCount(at, 2)
	tt.Type("原生工程")
	tt.Key(0, ui.KeyEnter)
	if tab.Handle.Document.Len() != 1 {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("分屏"); err != nil {
		t.Fatal(err)
	}
	if len(tab.Stages) != 2 || tab.Stages[0].View.Doc != tab.Stages[1].View.Doc {
		t.Fatal("split")
	}
	tab.Stages[0].View.Camera.Set(graph.Point{X: 55}, 2)
	if tab.Stages[1].View.Camera.Zoom() != 1 || len(tab.Stages[1].View.Selection) != 0 {
		t.Fatal("shared view state")
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("应用设置"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if _, err := newDesktop(dir); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("新建工程"); err != nil {
		t.Fatal(err)
	}
	if win.Current == tab || len(win.Tabs) != 2 {
		t.Fatal("new tab")
	}
}
