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
	}
	if len(b.Held) > 0 {
		title += " + " + strings.Join(b.Held, "+")
	}
	return title
}

func (w *Window) targetPresets() []string {
	var choices []string
	for _, id := range w.presets(false) {
		preset, _ := w.Editor.Presets.Get(id)
		typ, ok := w.Editor.Types.Resolve(preset.Type)
		if ok && typ.Caps[e.Connectable] && preset.AssetKey == "" {
			choices = append(choices, string(id))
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
	panel.Label("选择创建类型").Style(s.Width(360), s.MaxHeight(440))
	title := "创建节点"
	relation := len(q.plan.From) > 0
	if relation {
		title = "选择连线"
	}
	heading("plus", title)
	ui.ScrollView().Style(s.Height(310), s.Gap(5)).Children(func() {
		for _, id := range w.presets(relation) {
			preset, _ := w.Editor.Presets.Get(id)
			icon := "plus"
			if relation {
				icon = "link"
			} else if preset.Image {
				icon = "image"
			} else if preset.AssetKey != "" {
				icon = "file"
			}
			m.Button(preset.Title, icon, false, func() {
				w.creating.Set(nil)
				st := q.stage
				if w.Current == nil || w.Current.Stage() != st || q.revision != st.View.Doc.Revision() || q.types != w.Editor.Types.Version() || q.presets != w.Editor.Presets.Version() || !slices.Equal(q.selection, st.View.Selected()) {
					w.report(fmt.Errorf("创建目标或预设已改变"))
					return
				}
				q.plan.Ask = false
				q.plan.Action.Args["preset"] = string(id)
				st.Refresh(st.View.Create(context.Background(), &q.plan))
				if !st.Editing.Peek() {
					st.Canvas.Focus()
				}
			})
		}
	})
	m.Button("取消", "close", false, func() { w.creating.Set(nil) })
}
