package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
)

func TestContributionIDs(t *testing.T) {
	app, err := newDesktop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.options.DisabledKeys = map[p.ID]bool{"prg:key.12": true, "prg:editor.copy": true, "mindmap:key.0": true}
	app.options.Keys = []p.Binding{{Replaces: "prg:key.12", Key: "mod+u", Action: p.Action{Command: "prg:editor.undo"}}}
	app.options.Rules = []e.Binding{{Base: "prg:gesture.1", Gesture: "primary.double.empty", Disabled: true}}
	app.options.Menus.Items = map[p.ID][]p.ID{"prg:menu.context-source-port": {"prg:menu.context-source-port.corner-0"}}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := win.Install(win.Setup.Example); err != nil {
		t.Fatal(err)
	}
	for _, id := range []p.ID{"prg:key.editor.undo", "prg:key.editor.copy", "mindmap:key.layout.tree"} {
		if !win.Options.DisabledKeys[id] {
			t.Errorf("missing disabled key %s", id)
		}
	}
	if win.Options.Keys[0].Replaces != "prg:key.editor.undo" || win.Options.Rules[0].Base != "prg:gesture.create-point" || win.Options.Menus.Items["prg:menu.context-source-port"][0] != "prg:menu.context-source-port.corner-top-left" {
		t.Fatal("legacy references", win.Options)
	}
	if field, ok := win.Editor.PropertyEditors.Get("prg:property.font-size"); !ok || field.Field != "fontSize" {
		t.Fatal(field)
	}
	numeric := regexp.MustCompile(`[.:][0-9]+$|.corner-[0-9]+$`)
	for _, ids := range [][]p.ID{win.Editor.Bindings.IDs(), win.Editor.PropertyEditors.IDs(), win.Editor.Gestures.IDs(), win.Menus.Entries.IDs()} {
		for _, id := range ids {
			if numeric.MatchString(string(id)) {
				t.Errorf("positional contribution %s", id)
			}
		}
	}
	for _, id := range win.Editor.Bindings.IDs() {
		b, _ := win.Editor.Bindings.Get(id)
		if !strings.HasPrefix(string(id), string(p.KeybindingID(b.Command))) {
			t.Errorf("%s does not identify %s", id, b.Command)
		}
	}
}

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
	s.ClickAt(s.point(ui.RoleListItem, "keybindings/prg:key.text.split"))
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
