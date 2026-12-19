package graph_test

import (
	"math/rand/v2"
	"strconv"
	"testing"

	g "github.com/graphif/project-graph/internal/graph"
)

func TestSpatialUpdates(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var idx g.Spatial
	var model [1500]*g.Entry
	for iteration := 0; iteration < 6000; iteration++ {
		n := r.IntN(len(model))
		id := strconv.Itoa(n)
		if r.IntN(5) == 0 {
			idx.Delete(id)
			model[n] = nil
		} else {
			model[n] = &g.Entry{Order: n, Object: g.Object{ID: id}, Bounds: g.Rect{r.Float64() * 5000, r.Float64() * 5000, 200, 70}}
			idx.Set(model[n])
		}
		if iteration%30 != 0 {
			continue
		}
		q := g.Rect{r.Float64() * 4500, r.Float64() * 4500, 500, 500}
		hits := idx.Query(q, nil)
		for _, m := range model {
			if m != nil && m.Bounds.Intersects(q) {
				if len(hits) == 0 || hits[0] != m {
					t.Fatal(iteration, m)
				}
				hits = hits[1:]
			}
		}
		if len(hits) > 0 {
			t.Fatal("duplicate")
		}
	}
}
