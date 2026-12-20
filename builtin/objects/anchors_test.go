package objects_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/graphif/project-graph/builtin/documentio"
	"github.com/graphif/project-graph/builtin/objects"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

func stagePair(t *testing.T, kinds ...g.ID) (*e.View, []g.Object) {
	t.Helper()
	v := newView(t)
	var nodes []g.Object
	if err := v.Doc.Edit(func(tx *g.Tx) error {
		for i, kind := range kinds {
			node, err := v.Catalog.Types.Create(kind, g.Point{})
			if err != nil {
				return err
			}
			node.Bounds = g.Rect{float64(i*320) - 60, -40, 120, 80}
			tx.Put(node)
			nodes = append(nodes, node)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	v.Update()
	return v, nodes
}
func traceLink(t *testing.T, v *e.View, path ...g.Point) g.Object {
	t.Helper()
	if err := v.Press(t.Context(), v.Camera.Screen(path[0]), 1, 1, false); err != nil {
		t.Fatal(err)
	}
	for _, pos := range path[1:] {
		v.Move(v.Camera.Screen(pos))
	}
	preview, err := v.Preview()
	if err != nil || preview == nil {
		t.Fatal(preview, err)
	}
	if menu, err := v.Release(t.Context(), v.Camera.Screen(path[len(path)-1])); menu || err != nil {
		t.Fatal(menu, err)
	}
	all := v.Doc.Snapshot().Objects
	edge := all[len(all)-1]
	for key, val := range preview.Anchors {
		if !bytes.Equal(edge.Properties[key], val) {
			t.Fatal("preview mismatch", key, edge.Properties, preview.Anchors)
		}
	}
	return edge
}
func TestConnectionTrajectory(t *testing.T) {
	for _, tc := range []struct {
		name, from, to string
		via            []g.Point
	}{
		{"direct", "right", "left", nil},
		{"above", "up", "up", []g.Point{{Y: -90}, {X: 320, Y: -120}}},
		{"opposite", "down", "up", []g.Point{{Y: 120}, {X: 140, Y: 120}, {X: 320, Y: -120}}},
		{"last-crossing", "left", "down", []g.Point{{Y: -120}, {}, {X: -120}, {X: 320, Y: -120}, {X: 320}, {X: 320, Y: 90}}},
		{"corner", "up", "right", []g.Point{{X: 120, Y: -80}, {X: 450}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, zoom := range []float64{.125, 1, 4} {
				v, nodes := stagePair(t, objects.Text, objects.Text)
				v.Camera.Set(g.Point{X: 200, Y: 90}, zoom)
				track := append([]g.Point{{}}, tc.via...)
				edge := traceLink(t, v, append(track, g.Point{X: 320})...)
				if a, b := edge.Properties.String("sourcePort"), edge.Properties.String("targetPort"); a != tc.from || b != tc.to {
					t.Fatalf("%g: %q/%q", zoom, a, b)
				}
				router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
				point := func(side string, center g.Point) g.Point {
					return center.Add(map[string]g.Point{"up": {Y: -40}, "right": {X: 60}, "down": {Y: 40}, "left": {X: -60}}[side])
				}
				for _, route := range []string{"curve", "orthogonal"} {
					edge.Properties.Set("route", route)
					path := v.Scene.Route(edge, 1, router, r.Full, nil)
					start, end := point(tc.from, nodes[0].Bounds.Center()), point(tc.to, nodes[1].Bounds.Center())
					if len(path) < 2 || path[0] != start || path[len(path)-1] != end {
						t.Fatal("anchors", path, start, end)
					}
					if nodes[0].Bounds.Contains(path[1]) || nodes[1].Bounds.Contains(path[len(path)-2]) {
						t.Fatal("inward curve", path)
					}
				}
				if !v.Doc.History(false) || v.Doc.Len() != 2 || !v.Doc.History(true) {
					t.Fatal("connection undo/redo")
				}
				v.Update()
				saved, _ := v.Doc.Get(edge.ID)
				route := v.Scene.Route(saved, 1, router, r.Full, nil)
				if tc.name == "above" {
					if id, _ := v.Scene.Hit(route[len(route)/2], 1, router); id != edge.ID {
						t.Fatal("missed curved edge")
					}
					v.Select(edge.ID)
					handles, _ := v.EndHandles(edge.ID)
					if err := v.Press(t.Context(), v.Camera.Screen(handles[1]), 0, 1, false); err != nil {
						t.Fatal(err)
					}
					v.Move(v.Camera.Screen(g.Point{X: 440, Y: -100}))
					v.Move(v.Camera.Screen(g.Point{X: 440}))
					if _, err := v.Release(t.Context(), v.Camera.Screen(g.Point{X: 320})); err != nil {
						t.Fatal(err)
					}
					changed, _ := v.Doc.Get(edge.ID)
					if changed.Properties.String("targetPort") != "right" || changed.Properties.String("sourcePort") != "up" {
						t.Fatal("handle reentry", changed)
					}
				}
			}
		})
	}
}
func TestConnectToBlankAndMultiple(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		v, nodes := stagePair(t, objects.Text, objects.Text)
		v.Select(nodes[0].ID, nodes[1].ID)
		v.Behavior.FreeNewEndpoints = disabled
		traceLink(t, v, g.Point{}, g.Point{Y: 100}, g.Point{X: 400, Y: 230})
		all := v.Doc.Snapshot().Objects
		if len(all) != 5 || v.Editing != all[2].ID {
			t.Fatal("new target", all)
		}
		for _, edge := range all[3:] {
			source, target := edge.Properties.String("sourcePort"), edge.Properties.String("targetPort")
			if disabled && (source != "" || target != "") || !disabled && (source != "down" || target != "up") {
				t.Fatal("blank", source, target)
			}
		}
	}
	v, _ := stagePair(t, objects.Text, objects.Text)
	v.Behavior.FreeEndpoints = true
	edge := traceLink(t, v, g.Point{}, g.Point{Y: -100}, g.Point{X: 320, Y: -100}, g.Point{X: 320})
	if edge.Properties.String("sourcePort") != "" || edge.Properties.String("targetPort") != "" {
		t.Fatal("tracking was disabled", edge)
	}
}
func TestExactAnchorsRoundTrip(t *testing.T) {
	v, _ := stagePair(t, objects.Image, "prg:node.reference")
	start, end := g.Point{X: -30, Y: 20}, g.Point{X: 350, Y: -20}
	edge := traceLink(t, v, start, end)
	codec := documentio.PRG{}
	var buf bytes.Buffer
	if err := codec.Encode(t.Context(), v.Doc.Snapshot(), &buf); err != nil {
		t.Fatal(err)
	}
	snap, err := codec.Decode(t.Context(), buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := g.Load(v.Catalog.Types, snap)
	if err != nil {
		t.Fatal(err)
	}
	after := e.New(v.Catalog, doc)
	defer after.Close()
	ends, ok := after.EndHandles(edge.ID)
	if !ok || ends != [2]g.Point{start, end} {
		t.Fatal("reopen", ends)
	}
	after.Select(edge.ID)
	if err := after.Execute(t.Context(), "menu", p.Action{Command: "prg:graph.edge.reverse"}); err != nil {
		t.Fatal(err)
	}
	ends, _ = after.EndHandles(edge.ID)
	if !slices.Equal(ends[:], []g.Point{end, start}) {
		t.Fatal("reverse", ends)
	}
	if err := after.Execute(t.Context(), "menu", p.Action{Command: "prg:edge.source-up"}); err != nil {
		t.Fatal(err)
	}
	ends, _ = after.EndHandles(edge.ID)
	if ends[0] != (g.Point{X: 320, Y: -40}) || ends[1] != start {
		t.Fatal("source reset", ends)
	}
}
