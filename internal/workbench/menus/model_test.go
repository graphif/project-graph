package menus_test

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
	"github.com/graphif/project-graph/sdk"
)

func TestExtensionMenus(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var cmds p.Commands
	c := m.Catalog{Commands: &cmds}
	for _, surface := range []m.Surface{m.Bar, m.Popup, m.Pie} {
		_, err := c.Menus.Register("host", p.ID("host:"+surface), m.Definition{Surface: surface, Items: []p.ID{"host:base", "", ""}})
		check(err)
	}
	_, err := cmds.Register("addon", "addon:create", p.Command{Title: "新增", Run: func(context.Context, p.Invocation, p.Args) error { return nil }})
	check(err)
	slot := 2
	contrib := sdk.Contributions{MenuEntries: []sdk.MenuEntry{{ID: "addon:dynamic", Dynamic: "addon:choices"}, {ID: "addon:new", Command: "addon:create"}}, MenuProviders: []sdk.MenuProvider{{ID: "addon:choices", Items: []sdk.MenuEntry{{ID: "addon:optional", Command: "addon:create", When: "addon:open"}}}}, Menus: []sdk.MenuMount{
		{ID: "addon:bar", Menu: "host:bar", Entry: "addon:new", After: "host:base"},
		{ID: "addon:popup", Menu: "host:context", Entry: "addon:dynamic"},
		{ID: "addon:pie", Menu: "host:pie", Entry: "addon:new", Slot: &slot},
	}}
	in := p.Invocation{Scope: &p.Scope{Values: map[p.ID]any{"addon:open": true}}}
	opts := m.Overrides{Items: map[p.ID][]p.ID{"host:bar": {"user:other", "host:base"}}}
	get := func(id p.ID) []m.Item {
		t.Helper()
		items, err := c.Resolve(t.Context(), id, in, opts)
		check(err)
		return items
	}
	for range 2 {
		stop, err := c.RegisterExtension("addon", contrib)
		check(err)
		if len(get("host:bar")) != 1 || len(get("host:context")) != 1 || get("host:pie")[2].ID != "addon:new" {
			t.Fatal("missing extension menus")
		}
		in.Scope.Values["addon:open"] = false
		if len(get("host:context")) != 0 {
			t.Fatal("stale dynamic entry")
		}
		in.Scope.Values["addon:open"] = true
		opts.Items["host:pie"] = []p.ID{"addon:new", "", ""}
		if get("host:pie")[0].ID != "addon:new" || get("host:pie")[2].ID != "" {
			t.Fatal("custom layout")
		}
		opts.Removed = map[p.ID]map[p.ID]bool{"host:bar": {"addon:new": true}}
		if len(get("host:bar")) != 0 {
			t.Fatal("hidden entry")
		}
		stop()
		if get("host:pie")[0].ID != "" || len(get("host:context")) != 0 {
			t.Fatal("residual menu")
		}
		delete(opts.Items, "host:pie")
		opts.Removed = nil
	}
	slot = 100
	if _, err := c.RegisterExtension("addon", contrib); err == nil || len(c.Entries.IDs()) != 0 || len(c.Providers.IDs()) != 0 || len(c.Mounts.IDs()) != 0 {
		t.Fatal("failed installation leaked contributions")
	}
}

func TestMenuLifecycle(t *testing.T) {
	var cmds p.Commands
	c := m.Catalog{Commands: &cmds}
	in := p.Invocation{Editor: "e", Document: "d", Scope: &p.Scope{Values: map[p.ID]any{}}}
	times := 0
	stop, err := cmds.Register("test", "test:color", p.Command{Enabled: func(s *p.Scope) bool { return s.Lookup("test:locked") != true }, Run: func(_ context.Context, _ p.Invocation, a p.Args) error {
		if a["color"] != "red" {
			t.Error(a)
		}
		times++
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []p.ID{"test:red", "test:blue"} {
		_, err := c.Entries.Register("test", id, m.Entry{ID: id, Title: string(id), Action: p.Action{Command: "test:color", Args: p.Args{"color": string(id)[5:]}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	red, _ := c.Entries.Get("test:red")
	blue, _ := c.Entries.Get("test:blue")
	keys, err := p.NewKeys([]p.Binding{{Key: "r", Action: red.Action}, {Key: "r", Priority: 2, Disabled: true}, {Key: "r r", Action: blue.Action}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	in.Keys = keys
	keys.Pending = []string{"b"}
	if keys.Shortcut(&cmds, in, red.Action) != "" || keys.Shortcut(&cmds, in, blue.Action) != "r r" || len(keys.Pending) != 1 {
		t.Fatal("wrong shortcut for parameterized action")
	}
	_, err = c.Menus.Register("test", "test:pie", m.Definition{Surface: m.Pie, Items: []p.ID{"test:red", "test:blue", "", ""}})
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Resolve(t.Context(), "test:pie", in, m.Overrides{Hidden: map[p.ID]bool{"test:blue": true}})
	if err != nil || len(items) != 4 || items[1].ID != "" {
		t.Fatal(items, err)
	}
	session := &m.Session{Surface: m.Pie, Items: items, X: 8, Y: 8, Trigger: "q", Radius: 128, Input: in, Active: -1}
	x, y, r := session.Locate(800, 600)
	if x < r+54 || y < r+20 {
		t.Fatal(x, y, r)
	}
	if _, _, r := session.Locate(130, 110); r != 0 {
		t.Fatal("narrow")
	}
	session.Move(8, 7)
	if session.Active != -1 {
		t.Fatal("dead zone")
	}
	session.Move(8, -92)
	if _, ok := session.Confirm("x", in, &c); ok || session.Closed {
		t.Fatal("unrelated key")
	}
	entry, ok := session.Confirm("q", in, &c)
	if !ok {
		t.Fatal("release")
	}
	if err := cmds.Execute(t.Context(), in, entry.Action); err != nil {
		t.Fatal(err)
	}
	if _, ok = session.Confirm("q", in, &c); ok || times != 1 {
		t.Fatal("duplicate")
	}
	session.Closed = false
	in.Scope.Values["test:locked"] = true
	if _, ok = session.Confirm("q", in, &c); ok {
		t.Fatal("late permission")
	}
	session.Closed = false
	overlay := m.Overlay{Session: ui.NewSignal(session), Hover: ui.NewSignal(-1), Confirm: func(i int) {
		if i != 0 {
			t.Error(i)
		}
		times++
	}, Cancel: func() {}}
	tt := ui.NewTester(overlay.Show, 800, 600)
	defer tt.Close()
	tt.SetScale(1.5)
	if err := tt.Click("test:red"); err != nil || times != 2 {
		t.Fatal(err, tt.Texts(), times)
	}
	stop()
	empty, err := c.Resolve(t.Context(), "test:pie", in, m.Overrides{})
	if err != nil || empty[0].ID != "" {
		t.Fatal(empty, err)
	}
}
