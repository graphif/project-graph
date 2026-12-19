package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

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
