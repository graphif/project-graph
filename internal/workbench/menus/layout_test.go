package menus_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func editMenus(t *testing.T) *m.Layout {
	t.Helper()
	c := &m.Catalog{Commands: &p.Commands{}}
	_, err := c.Commands.Register("sample", "sample:color", p.Command{Title: "颜色", Validate: func(a p.Args) error {
		if a["color"] == "" {
			return fmt.Errorf("缺少颜色")
		}
		return nil
	}, Run: func(context.Context, p.Invocation, p.Args) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"red", "blue", "green"} {
		id := p.ID("sample:" + name)
		_, err = c.Entries.Register("sample", id, m.Entry{ID: id, Title: name, Action: p.Action{Command: "sample:color", Args: p.Args{"color": name}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []p.ID{"sample:a", "sample:b"} {
		_, err = c.Menus.Register("sample", id, m.Definition{Surface: m.Popup, Items: []p.ID{"sample:red", "sample:blue"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	return c.Edit(&m.Overrides{})
}

func resolveItems(t *testing.T, layout *m.Layout, id p.ID) []m.Item {
	t.Helper()
	if err := layout.Catalog.Validate(*layout.Options); err != nil {
		t.Fatal(err)
	}
	items, err := layout.Catalog.Resolve(t.Context(), id, p.Invocation{Scope: &p.Scope{}}, *layout.Options)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestSharedAndIndependentMenuEntries(t *testing.T) {
	l := editMenus(t)
	first := m.Position{Menu: "sample:a"}
	copy := m.Position{Menu: "sample:a", Index: 1}
	other := m.Position{Menu: "sample:b"}
	if err := l.Duplicate(first, copy, true); err != nil {
		t.Fatal(err)
	}
	shared := l.At(copy)
	shared.Title = "珊瑚"
	shared.Args["color"] = "coral"
	l.Set(copy.Menu, shared)
	if l.At(first).Title != "珊瑚" || l.At(other).Args["color"] != "red" {
		t.Fatal("共享修改影响了其他挂载点", l.At(first), l.At(other))
	}
	if err := l.Duplicate(copy, other, false); err != nil {
		t.Fatal(err)
	}
	shared = l.At(first)
	shared.Args["color"] = "pink"
	shared.Hidden = true
	l.Set(first.Menu, shared)
	if l.At(copy).Hidden || l.At(copy).Args["color"] != "pink" || l.At(other).Args["color"] != "coral" {
		t.Fatal("单项隐藏或独立复制失效")
	}
	independent := l.At(other)
	independent.Args["color"] = "cyan"
	l.Set(other.Menu, independent)
	l.ResetEntry(other)
	if l.At(other).Args["color"] != "coral" {
		t.Fatal("未恢复复制时的参数")
	}
	l.Remove(first)
	l.Prune()
	data, err := l.Catalog.Export(*l.Options)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := m.ReadFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	l = l.Catalog.Edit(&saved)
	items := resolveItems(t, l, first.Menu)
	if len(items) != 2 || items[0].Args["color"] != "pink" {
		t.Fatal("删除后其他引用失效", items)
	}
	l.Reset(first.Menu)
	l.Prune()
	if l.At(first).Title != "red" || l.At(other).Title != "珊瑚" || len(l.Options.Entries) != 1 {
		t.Fatal(l.Options)
	}
}

func TestMenuDropCyclesResetAndEmptyLists(t *testing.T) {
	l := editMenus(t)
	root := m.Position{Menu: "sample:a"}
	sub := m.Position{Menu: l.NewMenu(m.Definition{Surface: m.Popup, Nested: true})}
	if err := l.Insert(root, m.Entry{Submenu: sub.Menu, Title: "工具"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Move(root, sub); err == nil || len(l.Items(root.Menu)) != 3 {
		t.Fatal("循环拖放改变了菜单")
	}
	if err := l.Insert(sub, m.Entry{Separator: true}); err != nil {
		t.Fatal(err)
	}
	if len(resolveItems(t, l, root.Menu)) != 2 {
		t.Fatal("空组应该隐藏")
	}
	if _, err := l.Move(m.Position{Menu: root.Menu, Index: 1}, sub); err != nil {
		t.Fatal(err)
	}
	if err := l.Duplicate(root, m.Position{Menu: root.Menu, Index: 1}, false); err != nil {
		t.Fatal(err)
	}
	l.Remove(sub)
	items := resolveItems(t, l, root.Menu)
	if len(items) != 2 || len(items[0].Children) != 1 || items[0].Children[0].Title != "red" {
		t.Fatal("独立副本未保留子菜单", items)
	}
	l.Reset(root.Menu)
	l.Prune()
	if len(l.Options.Definitions) != 0 || len(l.Options.Entries) != 0 {
		t.Fatal("重置后残留", l.Options)
	}
	l.Remove(root)
	l.Remove(root)
	if len(resolveItems(t, l, root.Menu)) != 0 {
		t.Fatal("空菜单被自动恢复")
	}
	l.Options.Baseline[root.Menu] = []p.ID{"sample:red"}
	delete(l.Options.Removed[root.Menu], "sample:blue")
	if !slices.Equal(l.Items(root.Menu), []p.ID{"sample:blue"}) {
		t.Fatal("默认新增项未合并", l.Items(root.Menu))
	}
}

func TestMenuOverridesWithUnavailableContributions(t *testing.T) {
	l := editMenus(t)
	c := l.Catalog
	register := func() p.Release {
		stop, err := c.Entries.Register("addon", "addon:color", m.Entry{ID: "addon:color", Action: p.Action{Command: "sample:color", Args: p.Args{"color": "a"}}})
		if err != nil {
			t.Fatal(err)
		}
		return stop
	}
	stop := register()
	l.SetItems("sample:a", []p.ID{"addon:color", "sample:red"})
	pos := m.Position{Menu: "sample:a"}
	custom := l.At(pos)
	custom.Title = "自定义"
	l.Set(pos.Menu, custom)
	stop()
	l.Prune()
	if len(resolveItems(t, l, pos.Menu)) != 1 {
		t.Fatal("扩展停用后残留入口")
	}
	for _, shared := range []bool{false, true} {
		if err := l.Duplicate(pos, m.Position{Menu: "sample:b"}, shared); err == nil {
			t.Fatal("复制了缺少提供者的入口")
		}
	}
	if len(resolveItems(t, l, "sample:b")) != 2 {
		t.Fatal("复制失败后目标菜单被修改")
	}
	stop = register()
	defer stop()
	if items := resolveItems(t, l, pos.Menu); len(items) != 2 || items[0].Title != "自定义" {
		t.Fatal(items)
	}
}

func TestCannotCopyRecursiveSubmenu(t *testing.T) {
	l := editMenus(t)
	l.Set("sample:a", m.Entry{ID: "sample:red", Submenu: "sample:a"})
	err := l.Duplicate(m.Position{Menu: "sample:a"}, m.Position{Menu: "sample:b"}, false)
	if err == nil || len(l.Options.Definitions) != 0 || len(l.Items("sample:b")) != 2 {
		t.Fatal("循环菜单已被复制", err)
	}
}

func TestValidateMenuFile(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":1}`, `{"version":1,"menus":null}`, `{"version":2,"menus":{}}`, `{"version":1,"menus":{"invalid":true}}`, `{"version":1,"menus":{}}{}`, strings.Repeat(" ", 2<<20) + "{}"} {
		if _, err := m.ReadFile(strings.NewReader(raw)); err == nil {
			t.Fatal("accepted invalid menu data")
		}
	}
	for _, test := range []struct {
		name string
		edit func(*m.Layout)
	}{
		{"cycle", func(l *m.Layout) { l.Set("sample:a", m.Entry{ID: "sample:red", Submenu: "sample:a", When: "false"}) }},
		{"missing", func(l *m.Layout) { l.SetItems("sample:a", []p.ID{"user:missing"}) }},
		{"duplicate", func(l *m.Layout) { l.SetItems("sample:a", []p.ID{"sample:red", "sample:red"}) }},
		{"invalid-args", func(l *m.Layout) {
			l.Set("sample:a", m.Entry{ID: "sample:red", Action: p.Action{Command: "sample:color"}})
		}},
		{"grid", func(l *m.Layout) {
			l.Set("sample:a", m.Entry{ID: "sample:red", Submenu: "sample:b", Layout: "grid", Columns: 11})
		}},
		{"empty-pie", func(l *m.Layout) { l.NewMenu(m.Definition{Title: "test", Surface: m.Pie}) }},
		{"duplicate-trigger", func(l *m.Layout) {
			for _, key := range []string{"Ctrl+r", "control+R"} {
				l.NewMenu(m.Definition{Title: key, Surface: m.Pie, Trigger: key, Items: []p.ID{""}})
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := editMenus(t)
			test.edit(l)
			if err := l.Catalog.Validate(*l.Options); err == nil {
				t.Fatal("invalid layout accepted")
			}
		})
	}
}
