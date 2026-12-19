package workbench

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
)

type Theme struct {
	Title string
	Value *ui.Theme
}
type Display struct {
	Grid    *bool `json:"grid,omitempty"`
	Reduced *bool `json:"reducedMotion,omitempty"`
	Policy  p.ID  `json:"lod,omitempty"`
}
type Profile struct {
	Title   string
	Display Display
	Keys    []p.Binding
	Theme   string
}
type Effective struct {
	Grid, Reduced                           bool
	Policy                                  p.ID
	GridSource, ReducedSource, PolicySource string
}

func (w *Workspace) Effective(st *Stage) (Effective, error) {
	opt := w.Options
	result := Effective{Grid: opt.Grid, Reduced: opt.Reduced, Policy: opt.Policy, GridSource: "用户", ReducedSource: "用户", PolicySource: "用户"}
	if result.Policy == "" {
		result.Policy = w.Editor.Defaults.Policy
		result.PolicySource = "默认"
	}
	apply := func(source string, d Display) {
		if d.Grid != nil {
			result.Grid, result.GridSource = *d.Grid, source
		}
		if d.Reduced != nil {
			result.Reduced, result.ReducedSource = *d.Reduced, source
		}
		if d.Policy != "" {
			result.Policy, result.PolicySource = d.Policy, source
		}
	}
	if profile, ok := w.Profiles.Get(opt.Profile); ok {
		apply(profile.Title, profile.Display)
	}
	apply("工作区", w.Display)
	if raw := st.View.Doc.Metadata("display"); len(raw) > 0 {
		var d Display
		if err := json.Unmarshal(raw, &d); err != nil {
			return result, fmt.Errorf("文档展示设置无效: %w", err)
		}
		apply("文档", d)
	}
	apply("视图", st.Display)
	apply("临时", st.Temporary)
	if _, ok := w.Editor.Render.Policies.Get(result.Policy); !ok {
		result.Policy = w.Editor.Defaults.Policy
		result.PolicySource = "默认"
	}
	return result, nil
}
func (w *Workspace) keys(opt Options) []p.Binding {
	if profile, ok := w.Profiles.Get(opt.Profile); ok {
		return append(slices.Clone(opt.Keys), profile.Keys...)
	}
	return opt.Keys
}
func (w *Window) setTheme() {
	id := w.Options.Theme
	if profile, ok := w.Profiles.Get(w.Options.Profile); ok && profile.Theme != "" {
		id = profile.Theme
	}
	theme, ok := w.Themes.Get(p.ID(id))
	if !ok {
		for _, key := range w.Themes.IDs() {
			item, _ := w.Themes.Get(key)
			if item.Title == id {
				theme = item
				break
			}
		}
	}
	if w.Context != nil {
		w.Context.SetTheme(theme.Value)
		reduced := w.Options.Reduced
		if w.Current != nil {
			reduced = w.Current.Stage().View.ReduceMotion
		}
		if reduced {
			w.Context.SetMotion(ui.MotionReduced)
		} else {
			w.Context.SetMotion(ui.MotionSystem)
		}
	}
}
