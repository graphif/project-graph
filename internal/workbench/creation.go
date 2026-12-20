package workbench

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type creation struct {
	stage                    *Stage
	plan                     e.Plan
	revision, presets, types uint64
	selection                []string
}

func gestureTitle(b e.Binding) string {
	title := b.Gesture
	switch b.Gesture {
	case "primary.double.empty":
		title = "双击空白"
	case "secondary.drag.target":
		title = "右拖到目标"
	case "secondary.drag.empty":
		title = "右拖到空白"
	case "secondary.click.target":
		title = "右键单击连接"
	case "text.tab":
		title = "编辑文字时按 Tab"
	case "primary.double.object":
		title = "双击可打开的对象"
	case "primary.double.modified":
		title = "Ctrl + 双击对象"
	}
	if len(b.Held) > 0 {
		keys := slices.Clone(b.Held)
		for i, key := range keys {
			if key == "backquote" {
				keys[i] = "`"
			} else {
				keys[i] = strings.ToUpper(key)
			}
		}
		title += " + " + strings.Join(keys, "+")
	}
	return title
}

func (w *Window) targetPresets() []p.ID {
	var choices []p.ID
	for _, id := range w.presets(false) {
		preset, _ := w.Editor.Presets.Get(id)
		typ, ok := w.Editor.Types.Resolve(preset.Type)
		if ok && typ.Caps[e.Connectable] && preset.AssetKey == "" {
			choices = append(choices, id)
		}
	}
	return choices
}

func (w *Window) ChooseObject(command p.ID) error {
	if w.Current == nil {
		return fmt.Errorf("请先打开工程")
	}
	st := w.Current.Stage()
	return st.View.Create(context.Background(), &e.Plan{Ask: true, At: st.View.Camera.Center, Action: p.Action{Command: command}})
}
func (w *Window) presets(relation bool) []p.ID {
	var ids []p.ID
	for _, id := range w.Editor.Presets.IDs() {
		preset, ok := w.Editor.Presets.Get(id)
		if !ok || preset.Relation != relation {
			continue
		}
		if _, ok := w.Editor.Types.Resolve(preset.Type); ok {
			ids = append(ids, id)
		}
	}
	return ids
}
func (w *Window) choosePreset(st *Stage, plan *e.Plan) {
	q := &creation{stage: st, plan: *plan, revision: st.View.Doc.Revision(), presets: w.Editor.Presets.Version(), types: w.Editor.Types.Version(), selection: st.View.Selected()}
	q.plan.Action.Args = p.Args{}
	maps.Copy(q.plan.Action.Args, plan.Action.Args)
	w.creating.Set(q)
}
func (w *Window) presetDialog(q *creation, panel ui.Element) {
	panel.Label("选择创建类型").Style(s.Width(394), s.Height(s.Percent(88)), s.MaxHeight(490), panelMotion)
	title := "创建节点"
	relation := len(q.plan.From) > 0
	if relation {
		title = "选择连线"
	}
	heading("plus", title)
	ids := w.presets(relation)
	var first p.ID
	if len(ids) > 0 {
		first = ids[0]
	}
	selected := ui.NewSignal(first)
	create := func(id p.ID) {
		if id == "" || w.creating.Peek() != q {
			return
		}
		w.creating.Set(nil)
		st := q.stage
		if w.Current == nil || w.Current.Stage() != st || q.revision != st.View.Doc.Revision() || q.types != w.Editor.Types.Version() || q.presets != w.Editor.Presets.Version() || !slices.Equal(q.selection, st.View.Selected()) {
			w.report(fmt.Errorf("创建目标或预设已改变"))
			return
		}
		q.plan.Ask = false
		q.plan.Action.Args["preset"] = string(id)
		st.Refresh(st.View.Create(context.Background(), &q.plan))
		if st.Editing.Peek() == "" {
			st.Canvas.Focus()
		}
	}
	label := func(id p.ID) string { preset, _ := w.Editor.Presets.Get(id); return preset.Title }
	ui.List(ids, func(id p.ID) p.ID { return id }, func(id p.ID, row ui.ListRow) {
		preset, _ := w.Editor.Presets.Get(id)
		icon := "text"
		switch {
		case relation:
			icon = "link"
		case preset.Image:
			icon = "image"
		case preset.AssetKey != "":
			icon = "file"
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Padding(8, 10), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover)), ui.Animate(feedback)).OnClick(func() { create(id) }).Children(func() {
			ui.Icon(m.Icon(icon))
			ui.Text(preset.Title)
		})
	}).Select(selected).RowLabel(label).OnActivate(create).Label("创建预设").Style(s.Grow(1), s.MinHeight(0))
	ui.Divider()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		m.Button("取消", "close", false, func() { w.creating.Set(nil) })
		ui.PrimaryButton("创建").Disabled(func() bool { return selected.Get() == "" }).OnClick(func() { create(selected.Peek()) })
	})
}
