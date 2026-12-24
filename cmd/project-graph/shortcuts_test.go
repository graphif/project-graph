package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
)

func TestMasterCommandEntryPoints(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	stage := s.win.Current.Stage()
	v := stage.View
	t.Logf("%d commands, %d bindings", len(s.win.Editor.Commands.IDs()), len(s.win.Editor.Bindings.IDs()))
	for _, id := range s.win.Editor.Bindings.IDs() {
		binding, _ := s.win.Editor.Bindings.Get(id)
		if _, ok := s.win.Editor.Commands.Get(binding.Command); !ok {
			t.Errorf("%s: unknown command %s", id, binding.Command)
		}
		if _, ok := s.win.Menus.Entries.Get(binding.Command); !ok {
			t.Errorf("%s absent from menu editor", binding.Command)
		}
	}
	s.ClickAt(stage.Canvas.Bounds().Center())
	s.Key(0, ui.KeyInsert)
	s.Type("甲,乙")
	s.Key(0, ui.KeyEnter)
	if len(v.Selected()) != 1 {
		t.Fatal(v.Selected(), s.Texts())
	}
	root := v.Selected()[0]
	s.Key(0, ui.KeyK)
	s.Key(0, ui.KeyE)
	s.Key(0, ui.KeyI)
	s.Advance(time.Second)
	s.input("分隔符（n 换行，t 制表符）", ",")
	s.click("应用")
	if v.Doc.Len() != 2 {
		t.Fatal(v.Doc.Snapshot(), s.Texts())
	}
	s.win.Execute(p.Action{Command: "prg:text.merge", Args: p.Args{"separator": "-"}})
	if v.Scene.Get(root).Object.Properties.String("text") != "甲-乙" {
		t.Fatal(v.Doc.Snapshot())
	}
	s.Key(ui.Alt, ui.KeyRight)
	s.Type("子节点")
	s.Key(0, ui.KeyEnter)
	if v.Doc.Len() != 3 {
		t.Fatal(v.Doc.Snapshot(), s.Texts())
	}
	child := v.Selected()[0]
	v.Select(root)
	s.Key(ui.Cmd, ui.KeyW)
	if s.win.Current == nil || !v.Selection[child] || len(s.win.Tabs) != 1 {
		t.Fatal("Ctrl+W", v.Selected(), s.Texts())
	}
	s.Key(0, ui.KeyQ)
	s.Key(0, ui.KeyF)
	if v.Camera.Center != v.Scene.Get(child).Bounds.Center() {
		t.Fatal("Q F", v.Camera.Center, v.Keys.Trace)
	}
	v.Select(root)
	s.Key(0, ui.KeyQ)
	s.Key(0, ui.KeyQ)
	if !v.Selection[child] {
		t.Fatal("Q Q", v.Selected(), v.Keys.Trace)
	}
	s.Key(ui.Cmd, ui.KeyK)
	s.Advance(time.Second)
	s.Type("从左到右串联")
	s.Advance(time.Second)
	if !s.HasExactText("从左到右串联") {
		t.Fatal(s.Texts())
	}
}
