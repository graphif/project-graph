package editor

import (
	"context"
	"fmt"
	"slices"
	"time"

	g "github.com/graphif/project-graph/internal/graph"
)

type Placement struct {
	document, view           string
	revision, layouts, types uint64
	targets                  map[string]Rect
}

// Prepare the immutable inputs on the UI thread. The returned calculation may run off-thread.
func (v *View) PrepareLayout(id ID) (func(context.Context) (*Placement, error), error) {
	run, ok := v.Catalog.Layouts.Get(id)
	if !ok || run == nil || v.ReadOnly {
		return nil, fmt.Errorf("布局不可用")
	}
	snap := v.Doc.Snapshot()
	result := Placement{view: v.ID, document: snap.ID, revision: snap.Revision, layouts: v.Catalog.Layouts.Version(), types: v.Catalog.Types.Version()}
	nodes := slices.DeleteFunc(snap.Objects, func(o g.Object) bool {
		return !v.Catalog.Types.Can(o, Movable) || len(v.Selection) > 0 && !v.Selection[o.ID]
	})
	allowed := make(map[string]bool, len(nodes))
	for _, o := range nodes {
		allowed[o.ID] = true
	}
	return func(ctx context.Context) (*Placement, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next, err := run(ctx, nodes)
		if err != nil {
			return nil, err
		}
		for key := range next {
			if !allowed[key] {
				return nil, fmt.Errorf("对象 %s 在布局范围外", key)
			}
		}
		placement := result
		placement.targets = next
		return &placement, ctx.Err()
	}, nil
}
func (v *View) ApplyLayout(ctx context.Context, result *Placement, now time.Time) error {
	if result == nil || result.view != v.ID || result.document != v.Doc.ID() || result.layouts != v.Catalog.Layouts.Version() || result.types != v.Catalog.Types.Version() || v.ReadOnly || v.closed {
		return fmt.Errorf("布局上下文已失效")
	}
	from, to := map[string]Rect{}, map[string]Rect{}
	err := v.Doc.Apply(result.revision, true, func(tx *g.Tx) error {
		for id, dest := range result.targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			o, ok := tx.Get(id)
			if !ok || !v.Catalog.Types.Can(o, Movable) || !dest.Valid() {
				return fmt.Errorf("无效布局目标 %s", id)
			}
			if dest[2] != o.Bounds[2] || dest[3] != o.Bounds[3] {
				return fmt.Errorf("布局只能更改位置")
			}
			from[id], to[id] = o.Bounds, dest
			o.Bounds = dest
			tx.Put(o)
		}
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	v.Cancel()
	if !v.ReduceMotion && v.Doc.Revision() != result.revision {
		v.Animation = &Transition{From: from, To: to, Revision: v.Doc.Revision(), Start: now, Duration: 280 * time.Millisecond}
	}
	v.Update()
	return nil
}
