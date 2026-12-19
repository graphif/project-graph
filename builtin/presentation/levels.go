package presentation

import (
	"math"

	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

const Screen r.ID = "prg:lod.screen-size"
const Adaptive r.ID = "prg:lod.adaptive"
const Density r.ID = "prg:lod.density"
const Full r.ID = "prg:lod.full"

func screen(_ r.Object, m r.Metrics) r.Detail {
	thresholds := [...]float64{2, 6, 16, 32}
	for i, v := range thresholds {
		if m.HasPrevious {
			if m.Previous > r.Detail(i) {
				v *= 1 - m.Hysteresis
			} else {
				v *= 1 + m.Hysteresis
			}
		}
		if m.Height < v {
			return r.Detail(i)
		}
	}
	return r.Full
}
func RegisterLevels(reg *r.Registry) (p.Release, error) {
	var group p.Group
	for _, entry := range []struct {
		id     r.ID
		policy r.Policy
	}{
		{Full, r.Policy{Title: "完整细节"}},
		{Screen, r.Policy{Title: "屏幕尺寸", Evaluate: screen}},
		{Adaptive, r.Policy{Title: "自适应", Evaluate: func(o r.Object, m r.Metrics) r.Detail {
			m.Height /= math.Max(1, math.Sqrt(float64(m.Count)/500))
			return screen(o, m)
		}}},
		{Density, r.Policy{Title: "密度", Evaluate: func(o r.Object, m r.Metrics) r.Detail {
			if m.Height < 16 {
				return r.Density
			}
			return screen(o, m)
		}}},
	} {
		stop, err := reg.Policies.Register("prg", entry.id, entry.policy)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	return group.Close, nil
}
