package objects

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
)

type Fragment struct {
	Objects []g.Object        `json:"objects"`
	Files   map[string][]byte `json:"files,omitempty"`
}

func Copy(v *e.View) (Fragment, string, error) {
	v.Update()
	var part Fragment
	included := map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if included[id] {
			return
		}
		item := v.Scene.Get(id)
		if item == nil || len(item.Object.Ends) != 0 {
			return
		}
		included[id] = true
		for _, key := range v.Doc.Related(id) {
			if child := v.Scene.Get(key); child != nil && child.Object.Parent == id {
				visit(key)
			}
		}
	}
	for id := range v.Selection {
		visit(id)
	}
	if len(included) == 0 {
		return part, "", fmt.Errorf("请先选择节点")
	}
	var labels []string
	var items []*g.Entry
	edges := map[string]bool{}
	for id := range included {
		items = append(items, v.Scene.Get(id))
		for _, key := range v.Doc.Related(id) {
			edge := v.Scene.Get(key)
			if edge == nil || len(edge.Object.Ends) == 0 || edges[key] {
				continue
			}
			connected := true
			for _, end := range edge.Object.Ends {
				if !included[end] {
					connected = false
					break
				}
			}
			if connected {
				items = append(items, edge)
				edges[key] = true
			}
		}
	}
	slices.SortFunc(items, func(a, b *g.Entry) int { return a.Order - b.Order })
	for _, item := range items {
		o := item.Object.Clone()
		if !included[o.Parent] {
			o.Parent = ""
		}
		if key := o.Properties.String("asset"); strings.HasPrefix(key, "assets/") {
			if part.Files == nil {
				part.Files = map[string][]byte{}
			}
			if _, ok := part.Files[key]; !ok {
				part.Files[key] = v.Doc.File(key)
			}
		}
		if text := o.Properties.String("text"); text != "" {
			labels = append(labels, text)
		}
		part.Objects = append(part.Objects, o)
	}
	return part, strings.Join(labels, "\n"), nil
}
func Paste(ctx context.Context, v *e.View, part Fragment, at g.Point) error {
	return paste(ctx, v, part, &at)
}

func PasteOriginal(ctx context.Context, v *e.View, part Fragment) error {
	return paste(ctx, v, part, nil)
}

func paste(ctx context.Context, v *e.View, part Fragment, at *g.Point) error {
	if v.ReadOnly || len(part.Objects) == 0 {
		return fmt.Errorf("无法粘贴")
	}
	ids := map[string]string{}
	var selection []string
	var box g.Rect
	for _, o := range part.Objects {
		if o.ID == "" || ids[o.ID] != "" || !o.Bounds.Valid() {
			return fmt.Errorf("剪贴板对象无效")
		}
		ids[o.ID] = g.NewID()
		if len(o.Ends) == 0 {
			if len(selection) == 0 {
				box = o.Bounds
			} else {
				box = box.Union(o.Bounds)
			}
			selection = append(selection, ids[o.ID])
		}
	}
	if len(selection) == 0 {
		return fmt.Errorf("缺少粘贴目标")
	}
	var shift g.Point
	if at != nil {
		shift = at.Sub(box.Center())
	}
	err := v.Doc.Apply(v.Scene.Revision(), true, func(tx *g.Tx) error {
		files := map[string]string{}
		for _, original := range part.Objects {
			if err := ctx.Err(); err != nil {
				return err
			}
			o := original.Clone()
			o.ID = ids[o.ID]
			o.Bounds = o.Bounds.Move(shift)
			o.Parent = ids[o.Parent]
			for i, id := range o.Ends {
				o.Ends[i] = ids[id]
			}
			if points := Controls(o); len(points) > 0 {
				for i := range points {
					points[i] = points[i].Add(shift)
				}
				if err := o.Properties.Put("controls", points); err != nil {
					return err
				}
			}
			if key := o.Properties.String("asset"); key != "" {
				data, ok := part.Files[key]
				if !ok || data == nil {
					return fmt.Errorf("剪贴板缺少附件")
				}
				if files[key] == "" {
					files[key] = "assets/" + o.ID + "/" + path.Base(key)
					if err := tx.SetFile(files[key], data); err != nil {
						return err
					}
				}
				o.Properties.Set("asset", files[key])
			}
			if err := tx.Insert(o); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	v.Update()
	v.Select(selection...)
	return nil
}
