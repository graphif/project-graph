package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/graph"
)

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
