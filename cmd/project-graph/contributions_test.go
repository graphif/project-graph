package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
)

func TestContributionInspector(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.win.Execute(p.Action{Command: "prg:workbench.contributions"})
	s.Advance(time.Second)
	if !s.HasExactText("注册详情") {
		t.Fatal(s.Texts())
	}
	s.input("搜索贡献", "prg:text.split")
	if !s.HasExactText("Keybindings") || !s.HasExactText("(prg:selection.width-mode > 0) && !prg:document.read-only") {
		t.Fatal(s.Texts())
	}
	s.ClickAt(s.point(ui.RoleListItem, "keybindings/prg:text.split"))
	s.Advance(time.Second)
	if !s.HasExactText("Condition") || !s.HasExactText("k e i") {
		t.Fatal(s.Texts())
	}
	s.input("搜索贡献", "mindmap:topic")
	if !s.HasExactText("没有匹配的贡献") {
		t.Fatal(s.Texts())
	}
	if err := s.win.Install(s.win.Setup.Example); err != nil {
		t.Fatal(err)
	}
	s.Advance(time.Second)
	if !s.HasExactText("Schema") {
		t.Fatal(s.Texts())
	}
	s.ClickAt(s.point(ui.RoleListItem, "renderers/mindmap:topic"))
	s.Advance(time.Second)
	if !s.HasExactText("Handler") {
		t.Fatal(s.Texts())
	}
	s.input("搜索贡献", "mindmap:extension")
	if !s.HasExactText("Contributes") {
		t.Fatal(s.Texts())
	}
	s.win.Disable()
	s.Advance(time.Second)
	if !s.HasExactText("没有匹配的贡献") {
		t.Fatal(s.Texts())
	}
	s.click("关闭")
	if s.HasExactText("调试窗口 · Contributions") {
		t.Fatal("window stayed open")
	}
}
