package render_test

import (
	"strconv"
	"testing"

	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

type capture struct {
	last  r.Item
	count int
}

func (c *capture) Draw(it r.Item)           { c.last = it; c.count++ }
func (c *capture) Cluster(_ r.Point, n int) { c.count += n }
func setup(t testing.TB, n int) (*r.Pipeline, *r.Frame, *capture) {
	t.Helper()
	var reg r.Registry
	var types g.Types
	_, err := types.Register("fake", g.Type{ID: "fake:base", Renderer: "fake:renderer", Version: 1}, g.Type{ID: "fake:item", Parent: "fake:base", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Renderers.Register("fake", "fake:renderer", func(o r.Object, _ r.Detail) r.Shape { return r.Shape{Text: o.ID} })
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.RegisterPass("fake", "fake:nodes", r.Pass{Draw: func(f *r.Frame) { f.Objects(false, nil) }})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Policies.Register("fake", "fake:policy", r.Policy{Evaluate: func(o r.Object, m r.Metrics) r.Detail {
		if m.Height < 2 {
			return r.Density
		}
		return r.Title
	}})
	if err != nil {
		t.Fatal(err)
	}
	objects := make([]g.Object, n)
	for i := range objects {
		objects[i] = g.Object{ID: strconv.Itoa(i), Type: "fake:item", Version: 1, Bounds: g.Rect{float64(i%400) * 200, float64(i/400) * 120, 100, 60}}
	}
	doc, err := g.Load(&types, g.Snapshot{ID: "example", Objects: objects})
	if err != nil {
		t.Fatal(err)
	}
	sink := new(capture)
	f := &r.Frame{Scene: &r.Scene{Doc: doc}, Canvas: sink, Area: r.Rect{0, 0, 2560, 1440}, Scale: 1}
	return &r.Pipeline{Registry: &reg}, f, sink
}
func TestPipeline(t *testing.T) {
	pipe, f, sink := setup(t, 3)
	reg := pipe.Registry
	pipe.Draw(f)
	if sink.count != 3 || sink.last.Shape.Text != "2" || sink.last.Level != r.Full {
		t.Fatal(sink)
	}
	pipe.Configure(r.Config{Policy: "fake:policy", Rules: []r.Rule{{Type: "fake:base", MaxHeight: 61, Level: r.Dot}, {Type: "fake:item", MaxHeight: 62, Level: r.Silhouette}}})
	pipe.Draw(f)
	if sink.last.Level != r.Silhouette {
		t.Fatal("nearest rule")
	}
	alt, err := reg.Renderers.Register("fake", "fake:alt", func(o r.Object, l r.Detail) r.Shape { return r.Shape{Text: "custom"} })
	if err != nil {
		t.Fatal(err)
	}
	pipe.Configure(r.Config{Policy: "fake:policy", Overrides: map[r.ID]r.ID{"fake:item": "fake:alt"}})
	pipe.Draw(f)
	if sink.last.Shape.Text != "custom" || sink.last.Level != r.Title {
		t.Fatal(sink)
	}
	alt()
	pipe.Draw(f)
	if sink.last.Shape.Text != "2" {
		t.Fatal("unload")
	}
	f.Area = r.Rect{1000, 0, 200, 100}
	f.Scene.Preview = map[string]r.Rect{"0": {1010, 0, 100, 60}}
	pipe.Draw(f)
	if f.Stats.Nodes != 1 || sink.last.Shape.Text != "0" {
		t.Fatal("preview")
	}
	f.Scene.Preview = nil
	pipe.Draw(f)
	if f.Stats.Nodes != 0 {
		t.Fatal("cancel")
	}
	f.Area = r.Rect{0, 0, 2560, 1440}
	f.Scale = .001
	pipe.Draw(f)
	if f.Stats.Clusters != 1 || f.Stats.Levels[r.Density] != 3 {
		t.Fatal(f.Stats)
	}
	f.Editing = "0"
	pipe.Draw(f)
	if f.Stats.Levels[r.Full] != 1 {
		t.Fatal(f.Stats)
	}
	_, err = reg.RegisterPass("fake", "fake:extra", r.Pass{After: []r.ID{"fake:nodes"}, Before: []r.ID{"fake:nodes"}, Draw: func(*r.Frame) {}})
	if err == nil {
		t.Fatal("pass cycle")
	}
}
func BenchmarkGraph100k(b *testing.B) {
	pipe, f, _ := setup(b, 100000)
	pipe.Draw(f)
	for _, test := range []struct {
		name   string
		scale  float64
		policy r.ID
	}{{"viewport", 1, ""}, {"zoom", .5, "fake:policy"}, {"density", .02, "fake:policy"}, {"full", .02, ""}} {
		b.Run(test.name, func(b *testing.B) {
			pipe.Configure(r.Config{Policy: test.policy})
			f.Scale = test.scale
			f.Area = r.Rect{0, 0, 2560 / test.scale, 1440 / test.scale}
			pipe.Draw(f)
			b.ResetTimer()
			for b.Loop() {
				pipe.Draw(f)
			}
			b.ReportMetric(float64(f.Stats.Nodes), "visible/frame")
			b.ReportMetric(float64(f.Stats.Clusters), "clusters/frame")
		})
	}
}
