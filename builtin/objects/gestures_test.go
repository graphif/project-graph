package objects_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

func TestCurvedRouteAndPort(t *testing.T) {
	v := newView(t)
	router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
	arc, _ := v.Catalog.Types.Create(objects.Arc, g.Point{})
	arc.Properties.Put("offset", 50)
	end := g.Point{X: 100}
	path := router(arc, g.Point{}, end, r.Full, nil)
	for _, pt := range path {
		if math.Abs(pt.Sub(g.Point{X: 50}).Length()-50) > 1e-6 || pt.Y < -1e-6 {
			t.Fatal("not a semicircle", pt)
		}
	}
	curve, _ := v.Catalog.Types.Create(objects.Spline, g.Point{})
	control := g.Point{X: 40, Y: -300}
	curve.Properties.Put("controls", []g.Point{control})
	if !slices.Contains(router(curve, g.Point{}, end, r.Full, nil), control) {
		t.Fatal("missed control point")
	}
	a, _ := v.Catalog.Types.Create(objects.Text, g.Point{})
	b, _ := v.Catalog.Types.Create(objects.Text, g.Point{X: 300})
	line, _ := v.Catalog.Types.Create(objects.Line, g.Point{})
	line.Ends = []string{a.ID, b.ID}
	if err := v.Doc.Edit(func(tx *g.Tx) error { tx.Put(a); tx.Put(b); return tx.Insert(line) }); err != nil {
		t.Fatal(err)
	}
	v.Update()
	v.Select(line.ID)
	if err := v.Execute(t.Context(), "menu", p.Action{Command: "prg:edge.endpoint-down"}); err != nil {
		t.Fatal(err)
	}
	path = v.Scene.Route(v.Scene.Get(line.ID).Object, 1, router, r.Full, nil)
	if path[0].Y != a.Bounds[1]+a.Bounds[3] || path[len(path)-1].Y != b.Bounds[1]+b.Bounds[3] {
		t.Fatal("down ports", path)
	}
	v.Doc.History(false)
	v.Update()
	if restored := v.Scene.Route(v.Scene.Get(line.ID).Object, 1, router, r.Full, nil); restored[0].Y != a.Bounds.Center().Y {
		t.Fatal("old port cached")
	}
}

func newView(t *testing.T) *e.View {
	c := new(e.Catalog)
	for _, register := range []func(*e.Catalog) (p.Release, error){objects.Register, presentation.Register} {
		stop, err := register(c)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(stop)
	}
	v := e.New(c, g.New(c.Types))
	t.Cleanup(v.Close)
	if err := v.Bind(nil, 800*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	return v
}
func TestCreateAndConnect(t *testing.T) {
	v := newView(t)
	ctx := t.Context()
	now := time.Now()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a := g.Point{X: 100, Y: 80}
	b := g.Point{X: 450, Y: 290}
	c := g.Point{X: 900, Y: 60}
	check(v.Press(ctx, a, 0, 2, false))
	first := v.Editing
	check(v.CommitText("第一项"))
	check(v.Press(ctx, b, 0, 2, false))
	second := v.Editing
	check(v.CommitText("第二项"))
	if v.Doc.Len() != 2 || first == second {
		t.Fatal("double click")
	}
	check(v.Press(ctx, a, 1, 1, false))
	v.Move(b)
	for _, down := range []bool{true, false, true} {
		check(v.Key(ctx, "c", down, now))
		plan, err := v.Preview()
		check(err)
		if plan == nil || (plan.Action.Args["preset"] == "prg:create.spline") != down {
			t.Fatal(plan)
		}
	}
	_, err := v.Release(ctx, b)
	check(err)
	check(v.Key(ctx, "c", false, now))
	if v.Doc.Snapshot().Objects[2].Type != objects.Spline {
		t.Fatal("C")
	}
	check(v.Press(ctx, a, 1, 1, false))
	v.Move(c)
	check(v.Key(ctx, "c", true, now))
	_, err = v.Release(ctx, c)
	check(err)
	if v.Doc.Len() != 5 || v.Editing == "" || v.Doc.Snapshot().Objects[4].Type != objects.Line {
		t.Fatal("blank release")
	}
	check(v.CommitText(""))
	v.Doc.History(false)
	v.Update()
	if v.Doc.Len() != 3 {
		t.Fatal("atomic create")
	}
	v.Select(first, second)
	check(v.Press(ctx, a, 1, 1, false))
	v.Move(c)
	_, err = v.Release(ctx, c)
	check(err)
	if v.Doc.Len() != 6 {
		t.Fatal("multiple")
	}
	check(v.CommitText(""))
	v.Select(first, second, v.Doc.Snapshot().Objects[4].ID)
	key := func(k string) { check(v.Key(ctx, k, true, now)); check(v.Key(ctx, k, false, now)) }
	revision := v.Doc.Revision()
	key("2")
	key("2")
	s := v.Doc.Snapshot()
	if s.Revision != revision+1 || s.Objects[0].Bounds[1] != s.Objects[1].Bounds[1] || s.Objects[4].Properties.String("endpoint") != "down" {
		t.Fatal(s)
	}
	v.Doc.History(false)
	v.Update()
	v.Select(first)
	v.KeyboardOnly = true
	key("w")
	key("w")
	if v.Direction != "up" || v.PanVelocity.Y != 0 {
		t.Fatal("WW")
	}
	check(v.Key(ctx, "w", true, now))
	v.Cancel()
	if v.PanVelocity.Y != 0 {
		t.Fatal("lost focus")
	}
	key("t")
	key("t")
	key("t")
	if v.Scene.Get(first).Object.Properties.Number("width", 0) == 0 {
		t.Fatal("ttt")
	}
	key("t")
	key("2")
	key("2")
	if v.Direction != "down" || v.Animation == nil {
		t.Fatal("T22")
	}
	v.Cancel()
	check(v.Press(ctx, a, 0, 1, false))
	v.Move(c)
	v.Cancel()
	if v.Scene.Preview != nil {
		t.Fatal("drag cancel")
	}
}
func TestPointAndContainer(t *testing.T) {
	v := newView(t)
	ctx := t.Context()
	at := g.Point{X: 800, Y: 600}
	v.Cursor = at
	if err := v.Execute(ctx, "palette", p.Action{Command: "prg:object.create", Args: p.Args{"preset": "prg:create.section"}}); err != nil {
		t.Fatal(err)
	}
	id := v.Editing
	if err := v.CommitText("章节"); err != nil {
		t.Fatal(err)
	}
	if err := v.Key(ctx, "·", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := v.Press(ctx, at, 0, 2, false); err != nil {
		t.Fatal(err)
	}
	point := v.Doc.Snapshot().Objects[1]
	if point.Type != objects.Point || point.Parent != id {
		t.Fatal(point)
	}
	v.ReadOnly = true
	v.Press(ctx, g.Point{}, 0, 2, false)
	if v.Doc.Len() != 2 {
		t.Fatal("read-only")
	}
}

func TestGroupLifecycle(t *testing.T) {
	v := newView(t)
	var members []string
	for _, x := range []float64{120, 340} {
		v.Cursor = g.Point{X: x, Y: x}
		if err := v.Execute(t.Context(), "palette", p.Action{Command: "prg:object.create", Args: p.Args{"text": "成员"}}); err != nil {
			t.Fatal(err)
		}
		members = append(members, v.Selected()[0])
	}
	v.Select(members...)
	run := func(id p.ID) {
		t.Helper()
		if err := v.Execute(t.Context(), "menu", p.Action{Command: id}); err != nil {
			t.Fatal(err)
		}
	}
	run("prg:section.group")
	id := v.Selected()[0]
	box := v.Scene.Bounds(id)
	if len(v.Doc.Related(id)) != 2 {
		t.Fatal("missing members")
	}
	run("prg:section.collapse")
	if v.Scene.Bounds(id)[3] >= box[3] || v.Scene.IsVisible(v.Scene.Get(members[0]).Object) {
		t.Fatal("child or boundary visible")
	}
	run("prg:section.collapse")
	if v.Scene.Bounds(id) != box {
		t.Fatal("expanded bounds lost")
	}
	run("prg:graph.toggle-lock")
	if v.Catalog.Types.Can(v.Scene.Get(id).Object, e.Movable) {
		t.Fatal("lock bypassed")
	}
	run("prg:graph.toggle-lock")
	run("prg:section.ungroup")
	if v.Doc.Len() != 2 || len(v.Selection) != 2 || v.Scene.Get(members[1]).Object.Parent != "" {
		t.Fatal("ungroup")
	}
	run("prg:editor.undo")
	if v.Doc.Len() != 3 || v.Scene.Get(members[0]).Object.Parent != id {
		t.Fatal("group undo")
	}
}
