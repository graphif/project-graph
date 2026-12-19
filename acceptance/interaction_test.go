package acceptance_test

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func TestSettingsAndThemeReplacement(t *testing.T) {
	c := &e.Catalog{Types: new(g.Types)}
	space := &w.Workspace{Editor: c, Menus: &m.Catalog{Commands: &c.Commands}}
	win := w.NewWindow(space, w.Setup{})
	tt := ui.NewTester(win.Show, 950, 600)
	defer tt.Close()
	if win.Current != nil {
		t.Fatal("empty window created data")
	}
	ns := "settings" + g.NewID()
	id := g.ID(ns + ":a")
	theme := ui.DarkTheme()
	stop, err := win.Themes.Register(ns, id, w.Theme{Title: "测试主题", Value: theme})
	if err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	_, err = win.Profiles.Register(ns, id, w.Profile{Title: "自定义配置", Display: w.Display{Grid: &on}})
	if err != nil {
		t.Fatal(err)
	}
	if err := win.Apply(w.Options{Theme: string(id), Profile: id}); err != nil {
		t.Fatal(err)
	}
	if win.Context.Theme().Background != theme.Background {
		t.Fatal("custom theme ignored")
	}
	stop()
	doc, err := g.Load(c.Types, g.Snapshot{ID: "display", Manifest: g.Props{"display": []byte(`{"grid":false,"keys":[{"key":"a"}]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	v := e.New(c, doc)
	defer v.Close()
	st := w.NewStage(v, func(err error) { t.Error(err) })
	space.Display.Grid = &on
	st.Display.Grid = &on
	st.Temporary.Grid = &off
	for _, test := range []struct {
		source string
		grid   bool
	}{{"临时", false}, {"视图", true}, {"文档", false}} {
		d, err := space.Effective(st)
		if err != nil || d.Grid != test.grid || d.GridSource != test.source {
			t.Fatal(err, d)
		}
		if st.Temporary.Grid != nil {
			st.Temporary.Grid = nil
		} else {
			st.Display.Grid = nil
		}
	}
}

type gesture struct{ moves, commits, cancels int }

func (t *gesture) Move(g.Point)         { t.moves++ }
func (t *gesture) Commit(g.Point) error { t.commits++; return nil }
func (t *gesture) Cancel()              { t.cancels++ }

func TestToolAndLayoutReplacement(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ns := "extension" + g.NewID()
	key := func(path string) g.ID { return g.ID(ns + ":" + path) }
	c := &e.Catalog{Types: new(g.Types)}
	_, err := c.Types.Register(ns, g.Type{ID: key("object"), Version: 1, Caps: map[g.ID]bool{e.Movable: true, e.Selectable: true}})
	check(err)
	obj, err := c.Types.Create(key("object"), g.Point{})
	check(err)
	doc := g.New(c.Types)
	check(doc.Edit(func(tx *g.Tx) error { return tx.Insert(obj) }))
	v := e.New(c, doc)
	defer v.Close()
	ctx := t.Context()
	for _, id := range []g.ID{key("tool"), key("replacement")} {
		handler := &gesture{}
		stop, err := c.Tools.Register(ns, id, e.Tool{Begin: func(*e.View, g.Point) (e.Interaction, error) { return handler, nil }})
		check(err)
		v.Tool = id
		check(v.Press(ctx, g.Point{}, 0, 1, false))
		v.Move(g.Point{X: 10})
		v.Cancel()
		check(v.Press(ctx, g.Point{}, 0, 1, false))
		_, err = v.Release(ctx, g.Point{})
		check(err)
		check(v.Press(ctx, g.Point{}, 0, 1, false))
		stop()
		_, err = v.Release(ctx, g.Point{})
		if err == nil || handler.cancels != 2 || handler.moves != 1 || handler.commits != 1 {
			t.Fatal(handler, err)
		}
	}
	stop, err := c.Layouts.Register(ns, key("layout"), func(ctx context.Context, objects []g.Object) (map[string]g.Rect, error) {
		return map[string]g.Rect{objects[0].ID: objects[0].Bounds.Move(g.Point{X: 100})}, ctx.Err()
	})
	check(err)
	v.Motion = key("motion")
	_, err = c.Motions.Register(ns, v.Motion, func(f float64) float64 { return f * f })
	check(err)
	calculate, err := v.PrepareLayout(key("layout"))
	check(err)
	result, err := calculate(ctx)
	check(err)
	start := time.Now()
	check(v.ApplyLayout(ctx, result, start))
	v.Advance(start.Add(140 * time.Millisecond))
	if v.Scene.Bounds(obj.ID)[0] != 25 {
		t.Fatal("motion ignored")
	}
	v.Cancel()
	if v.Scene.Bounds(obj.ID)[0] != 100 || doc.Revision() != 2 || !doc.History(false) {
		t.Fatal("duplicate commit")
	}
	v.Update()
	if v.Scene.Bounds(obj.ID) != obj.Bounds || v.ApplyLayout(ctx, result, start) == nil {
		t.Fatal("stale placement")
	}
	calculate, err = v.PrepareLayout(key("layout"))
	check(err)
	result, err = calculate(ctx)
	check(err)
	stop()
	if v.ApplyLayout(ctx, result, start) == nil || doc.Revision() != 3 {
		t.Fatal("late callback after uninstall")
	}
}
