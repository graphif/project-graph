package workbench

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	d "github.com/graphif/project-graph/internal/platform/documents"
	r "github.com/graphif/project-graph/internal/platform/resources"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type Options struct {
	Detail          DetailOptions    `json:"detail,omitempty"`
	RecoverySeconds int              `json:"recoverySeconds,omitempty"`
	Canvas          CanvasStyle      `json:"canvas,omitempty"`
	Profile         p.ID             `json:"profile,omitempty"`
	Theme           string           `json:"theme"`
	Policy          p.ID             `json:"lod"`
	Grid            bool             `json:"grid"`
	Keyboard        bool             `json:"keyboard"`
	Reduced         bool             `json:"reducedMotion"`
	Timeout         int              `json:"timeoutMs"`
	Keys            []p.Binding      `json:"keybindings,omitempty"`
	DisabledKeys    map[p.ID]bool    `json:"disabledKeys,omitempty"`
	Rules           []e.Binding      `json:"gestures,omitempty"`
	Behavior        e.Behavior       `json:"behavior,omitempty"`
	PresetDefaults  map[p.ID]g.Props `json:"presetDefaults,omitempty"`
	Menus           m.Overrides      `json:"menus"`
}

// Rename both ends of a saved shortcut override together.
func (opt *Options) RenameBinding(oldID, newID p.ID) {
	if oldID == newID {
		return
	}
	if disabled, ok := opt.DisabledKeys[oldID]; ok {
		if _, exists := opt.DisabledKeys[newID]; !exists {
			opt.DisabledKeys[newID] = disabled
		}
		delete(opt.DisabledKeys, oldID)
	}
	for i := range opt.Keys {
		if opt.Keys[i].Replaces == oldID {
			opt.Keys[i].Replaces = newID
		}
	}
}

type Tab struct {
	Handle  *d.Handle
	Stages  []*Stage
	Active  int
	Draft   bool
	Name    string
	observe p.Release
	bound   d.Binding
}

func (t *Tab) Stage() *Stage { return t.Stages[t.Active] }
func (t *Tab) Title() string {
	title := t.Handle.Binding().Title
	if t.Draft {
		title = t.Name
	}
	if t.Handle.Document.Dirty() {
		title += " •"
	}
	return title
}

type Workspace struct {
	Display    Display
	Themes     p.Registry[Theme]
	Profiles   p.Registry[Profile]
	Editor     *e.Catalog
	Menus      *m.Catalog
	PieCommand p.ID
	Documents  *d.Service
	Draft      func(string) base.URI
	Tabs       []*Tab
	Current    *Tab
	Options    Options
	Report     func(error)
	Changed    func()
	Attach     func(*Stage)
	Observe    func(*Tab) p.Release
	next       int
}

func (w *Workspace) New(ctx context.Context) error {
	if w.Draft == nil {
		return fmt.Errorf("请选择可用的草稿提供者")
	}
	h, err := w.Documents.Create(ctx, w.Draft(g.NewID()))
	if err != nil {
		return err
	}
	w.next++
	return w.Add(ctx, h, true)
}
func (w *Workspace) Add(ctx context.Context, h *d.Handle, draft bool) error {
	for _, tab := range w.Tabs {
		if tab.Handle == h {
			if err := h.Close(false); err != nil {
				return err
			}
			return w.Switch(tab)
		}
	}
	tab := &Tab{Handle: h, Draft: draft, Name: fmt.Sprintf("未命名 %d", w.next), bound: h.Binding()}
	if err := w.addStage(ctx, tab); err != nil {
		h.Close(true)
		return err
	}
	w.Tabs = append(w.Tabs, tab)
	if err := w.Switch(tab); err != nil {
		w.Tabs = w.Tabs[:len(w.Tabs)-1]
		tab.Stage().View.Close()
		h.Close(true)
		return err
	}
	if w.Observe != nil {
		tab.observe = w.Observe(tab)
	}
	return nil
}
func (w *Workspace) addStage(ctx context.Context, t *Tab) error {
	caps, err := t.Handle.Capabilities(ctx)
	if err != nil {
		return err
	}
	v := e.New(w.Editor, t.Handle.Document)
	v.ReadOnly = !caps[r.Write]
	v.Scope = &p.Scope{Values: map[p.ID]any{"prg:resource.scheme": t.Handle.Binding().URI.Scheme()}, Capabilities: map[p.ID]bool{"prg:document.save": caps[r.Write], "prg:document.save-as": true}}
	st := NewStage(v, w.Report)
	if err := w.apply(st); err != nil {
		v.Close()
		return err
	}
	st.Focus = func() {
		if w.Current == t {
			if index := slices.Index(t.Stages, st); index >= 0 && t.Active != index {
				t.Stage().View.Cancel()
				t.Active = index
				w.notify()
			}
		}
	}
	st.Update = func() {
		for _, other := range t.Stages {
			if other != st && other.View.Scene.Revision() != t.Handle.Document.Revision() {
				other.View.Update()
				other.Canvas.Repaint()
			}
		}
		w.notify()
	}
	if w.Attach != nil {
		w.Attach(st)
	}
	t.Stages = append(t.Stages, st)
	return nil
}
func (w *Workspace) apply(st *Stage) error {
	v := st.View
	opt := w.Options
	resolved, err := w.Effective(st)
	if err != nil {
		return err
	}
	if err := v.ConfigureKeys(w.keys(opt), opt.DisabledKeys, time.Duration(opt.Timeout)*time.Millisecond); err != nil {
		return err
	}
	v.KeyboardOnly = opt.Keyboard
	v.ReduceMotion = resolved.Reduced
	v.Rules = opt.Rules
	v.Behavior = opt.Behavior
	if opt.Canvas.Snap {
		v.Behavior.SnapSpacing = opt.Canvas.spacing()
	}
	v.Camera.Step = 1 + float64(opt.Canvas.ZoomPercent)/100
	v.Camera.Response = float64(opt.Canvas.ZoomResponse) / 1000
	v.PresetDefaults = opt.PresetDefaults
	st.Grid = resolved.Grid
	st.Style = opt.Canvas
	c := w.Editor.Defaults
	c.Policy = resolved.Policy
	c.Disabled = opt.Detail.Disabled
	c.MinText, c.MinLabel, c.MinImage = opt.Detail.thresholds()
	if opt.Detail.Hysteresis != nil {
		c.Hysteresis = *opt.Detail.Hysteresis
	}
	if opt.Detail.Preserve != nil {
		c.PreserveSelection = *opt.Detail.Preserve
	}
	v.Pipeline.Configure(c)
	return nil
}
func (w *Workspace) Validate(opt Options) error {
	if opt.Timeout < 0 || opt.Timeout > 60000 {
		return fmt.Errorf("序列等待时间须在 0 至 60000 毫秒之间")
	}
	lineBreak, submit := editKeys(opt.Behavior)
	if !slices.Contains(enterKeys, lineBreak) || !slices.Contains(enterKeys, submit) || lineBreak == submit {
		return fmt.Errorf("请在「文字编辑」中为换行和提交选择不同的有效按键")
	}
	if !slices.Contains([]string{"", "cover", "top", "none"}, opt.Canvas.GroupTitles) {
		return fmt.Errorf("分组标题的显示方式无效")
	}
	for _, value := range []*float64{opt.Canvas.GroupRatio, opt.Canvas.GroupZoom, opt.Canvas.GroupOpacity, opt.Canvas.EditOpacity} {
		if value != nil && !(*value >= 0 && *value <= 1) {
			return fmt.Errorf("分组和编辑提示的比例须在 0 至 100%% 之间")
		}
	}
	if fallback(opt.Canvas.GroupZoom, .45) < .01 {
		return fmt.Errorf("大标题缩放上限须至少为 1%%")
	}
	if err := w.Menus.Validate(opt.Menus); err != nil {
		return err
	}
	if err := w.validatePresets(opt); err != nil {
		return err
	}
	for _, b := range opt.Keys {
		if err := validateBinding(w.Editor.Commands.Get, b); err != nil {
			return err
		}
	}
	if _, err := w.Editor.Keys(w.keys(opt), opt.DisabledKeys, time.Duration(opt.Timeout)*time.Millisecond); err != nil {
		return err
	}
	for _, tab := range w.Tabs {
		for _, st := range tab.Stages {
			if _, err := w.resolve(st, opt); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *Workspace) Apply(opt Options) error {
	if err := w.Validate(opt); err != nil {
		return err
	}
	w.Options = opt
	for _, tab := range w.Tabs {
		for _, st := range tab.Stages {
			if err := w.apply(st); err != nil {
				return err
			}
			st.Canvas.Repaint()
		}
	}
	w.notify()
	return nil
}
func (w *Workspace) notify() {
	if w.Changed != nil {
		w.Changed()
	}
}
func (w *Workspace) Switch(t *Tab) error {
	if w.Current != nil && t != w.Current {
		if err := w.Current.Stage().Finish(); err != nil {
			return err
		}
		w.Current.Stage().View.Cancel()
	}
	w.Current = t
	w.notify()
	return nil
}
func (w *Workspace) Split(ctx context.Context) error {
	t := w.Current
	if t == nil {
		return fmt.Errorf("请先打开文档")
	}
	if err := t.Stage().Finish(); err != nil {
		return err
	}
	if len(t.Stages) > 1 {
		t.Stages[1].View.Close()
		t.Stages = t.Stages[:1]
		t.Active = 0
	} else if err := w.addStage(ctx, t); err != nil {
		return err
	}
	w.notify()
	return nil
}
func (w *Workspace) Close(t *Tab, discard bool) error {
	i := slices.Index(w.Tabs, t)
	if i < 0 {
		return nil
	}
	if !discard {
		if err := t.Stage().Finish(); err != nil {
			return err
		}
	}
	if err := t.Handle.Close(discard); err != nil {
		return err
	}
	if t.observe != nil {
		t.observe()
		t.observe = nil
	}
	for _, st := range t.Stages {
		st.View.Close()
	}
	w.Tabs = slices.Delete(w.Tabs, i, i+1)
	if t == w.Current {
		w.Current = nil
		if len(w.Tabs) > 0 {
			w.Current = w.Tabs[min(i, len(w.Tabs)-1)]
		}
	}
	w.notify()
	return nil
}
