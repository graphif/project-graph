package editor

import (
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

const (
	Selectable    ID = "prg:selectable"
	Movable       ID = "prg:movable"
	Editable      ID = "prg:editable"
	Connectable   ID = "prg:connectable"
	Containable   ID = "prg:containable"
	Container     ID = "prg:container"
	Resizable     ID = "prg:resizable"
	Styleable     ID = "prg:styleable"
	WidthMode     ID = "prg:width-mode"
	Adjustable    ID = "prg:adjustable-ends"
	Reconnectable ID = "prg:reconnectable"
)

type Preset struct {
	Settings   []string
	Icon       string
	Title      string
	Type       ID
	Properties g.Props
	Edit       bool
	Relation   bool
	Extensions []string
	AssetKey   string
	Image      bool
	Trace      func(*View, *Plan, []Point) g.Props
}

type Behavior struct {
	NoSpacePan         bool   `json:"noSpacePan,omitempty"`
	ContainRight       bool   `json:"containRight,omitempty"`
	IntersectLeft      bool   `json:"intersectLeft,omitempty"`
	KeepEditingOnWheel bool   `json:"keepEditingOnWheel,omitempty"`
	SnapSpacing        int    `json:"-"`
	FreeEndpoints      bool   `json:"freeEndpoints,omitempty"`
	FreeNewEndpoints   bool   `json:"freeNewEndpoints,omitempty"`
	DisableCut         bool   `json:"disableCut,omitempty"`
	DisableRotation    bool   `json:"disableRotation,omitempty"`
	ManualCharacters   int    `json:"manualCharacters,omitempty"`
	MouseEditAtEnd     bool   `json:"mouseEditAtEnd,omitempty"`
	KeyboardSelectAll  bool   `json:"keyboardSelectAll,omitempty"`
	TabIndent          bool   `json:"tabIndent,omitempty"`
	EnterNewline       bool   `json:"enterNewline,omitempty"`
	LineBreakKey       string `json:"lineBreakKey,omitempty"`
	SubmitKey          string `json:"submitKey,omitempty"`
	EscapeCancels      bool   `json:"escapeCancels,omitempty"`
}
type Binding struct {
	Base          ID `json:"base,omitempty"`
	Gesture       string
	Held          []string
	Action        p.Action
	When          p.When `json:"-"`
	Disabled, Ask bool
	Priority      int
}
type Tool struct {
	Title, Icon string
	MatchDrag   func(*View, *Gesture) bool
	Begin       func(*View, Point) (Interaction, error)
}
type Guide struct {
	Points    []Point
	Highlight map[string]bool
	Objects   map[string]g.Object
	Danger    bool
}
type Interaction interface {
	Move(Point)
	Commit(Point) error
	Cancel()
}
type Layout func(context.Context, []g.Object) (map[string]Rect, error)
type Motion func(float64) float64
type PropertyEditor struct {
	Hidden              bool
	Field, Label        string
	Options             []string
	Multiline, ReadOnly bool
	Color, Tokens       bool
	Number              *NumberRange
	Validate            func(string) error
}
type NumberRange struct {
	Min, Max, Step, Default float64
}
type Catalog struct {
	Types           *g.Types
	Commands        p.Commands
	Render          r.Registry
	Presets         p.Registry[Preset]
	Gestures        p.Registry[Binding]
	Bindings        p.Registry[p.Binding]
	Tools           p.Registry[Tool]
	Layouts         p.Registry[Layout]
	Motions         p.Registry[Motion]
	PropertyEditors p.Registry[PropertyEditor]
	Defaults        r.Config
}
type Target struct {
	View  *View
	Hit   string
	Tx    *g.Tx
	Plan  *Plan
	After []func()
}

func From(in p.Invocation) *Target { return in.Target.(*Target) }

type View struct {
	closed                               bool
	ID                                   string
	Doc                                  *g.Document
	Catalog                              *Catalog
	Scene                                r.Scene
	Pipeline                             r.Pipeline
	Camera                               Camera
	Keys                                 *p.Keys
	Selection                            map[string]bool
	Editing                              string
	EditAtEnd                            bool
	editOriginal                         string
	ReadOnly, KeyboardOnly, ReduceMotion bool
	Direction                            string
	Scope                                *p.Scope
	Cursor                               Point
	Tool, Motion                         ID
	Rules                                []Binding
	Behavior                             Behavior
	PresetDefaults                       map[ID]g.Props
	Gesture                              *Gesture
	Guide                                *Guide
	Active                               Interaction
	toolVersion                          uint64
	Stroke                               []Point
	PanVelocity                          Point
	PreviousCamera                       *Camera
	ZoomVelocity                         float64
	Animation                            *Transition
	Last                                 time.Time
	Ask                                  func(*Plan)
	AskArguments                         func(p.Invocation, p.Action, p.Command)
	Changed                              func()
}

func New(c *Catalog, doc *g.Document) *View {
	v := &View{ID: g.NewID(), Doc: doc, Catalog: c, Selection: map[string]bool{}, Direction: "right", Scene: r.Scene{Doc: doc}, Pipeline: r.Pipeline{Registry: &c.Render, Config: c.Defaults}}
	v.Keys, _ = p.NewKeys(nil, 800*time.Millisecond)
	v.Scene.Sync()
	return v
}
func (v *View) Bind(custom []p.Binding, timeout time.Duration) error {
	return v.ConfigureKeys(custom, nil, timeout)
}
func (v *View) ConfigureKeys(custom []p.Binding, disabled map[ID]bool, timeout time.Duration) error {
	next, err := v.Catalog.Keys(custom, disabled, timeout)
	if err != nil {
		return err
	}
	v.Keys.Cancel()
	v.Keys = next
	return nil
}

func (c *Catalog) Keys(custom []p.Binding, disabled map[ID]bool, timeout time.Duration) (*p.Keys, error) {
	var keys []p.Binding
	for _, id := range c.Bindings.IDs() {
		if k, ok := c.Bindings.Get(id); ok && !disabled[id] {
			keys = append(keys, k)
		}
	}
	for _, k := range custom {
		k.Priority += 10000
		keys = append(keys, k)
	}
	return p.NewKeys(keys, timeout)
}
func (v *View) Update() {
	v.Scene.Sync()
	if len(v.Selection) > 0 || v.Editing != "" {
		for id := range v.Selection {
			if item := v.Scene.Get(id); item == nil || !v.Scene.IsVisible(item.Object) {
				delete(v.Selection, id)
			}
		}
		if v.Editing != "" && v.Scene.Get(v.Editing) == nil {
			v.Editing = ""
			v.Scene.Preview = nil
		}
	}
	if v.Changed != nil {
		v.Changed()
	}
}
func (v *View) Select(ids ...string) {
	v.Keys.Clear()
	clear(v.Selection)
	for _, id := range ids {
		if e := v.Scene.Get(id); e != nil && v.Catalog.Types.Can(e.Object, Selectable) {
			v.Selection[id] = true
		}
	}
}
func (v *View) Selected() []string { return slices.Sorted(maps.Keys(v.Selection)) }
func (v *View) Invocation(source string) p.Invocation {
	return v.InvocationFor(source, v.Selected())
}
func (v *View) InvocationFor(source string, ids []string) p.Invocation {
	var nodes, edges, connect, width, align, adjust int
	var kind ID
	caps := map[ID]bool{}
	for i, id := range ids {
		e := v.Scene.Get(id)
		if e == nil {
			continue
		}
		o := e.Object
		if i == 0 {
			kind = o.Type
		} else if kind != o.Type {
			kind = ""
		}
		if len(o.Ends) == 0 {
			nodes++
		} else {
			edges++
		}
		if def, ok := v.Catalog.Types.Resolve(o.Type); ok {
			for cap := range def.Caps {
				if v.Catalog.Types.Can(o, cap) {
					caps[cap] = true
				}
			}
		}
		if v.Catalog.Types.Can(o, Connectable) {
			connect++
		}
		if v.Catalog.Types.Can(o, WidthMode) {
			width++
		}
		if v.Catalog.Types.Can(o, Movable) {
			align++
		}
		if v.Catalog.Types.Can(o, Adjustable) {
			adjust++
		}
	}
	scope := &p.Scope{Parent: v.Scope, Capabilities: caps, Values: map[ID]any{
		"prg:editor.focus": v.Editing == "", "prg:input.focus": v.Editing != "", "prg:document.read-only": v.ReadOnly, "prg:keyboard-only": v.KeyboardOnly,
		"prg:selection.count": len(ids), "prg:selection.nodes": nodes, "prg:selection.edges": edges, "prg:selection.type": string(kind), "prg:selection.width-mode": width, "prg:selection.alignable": align, "prg:selection.adjustable-edges": adjust, "prg:selection.connectable": connect,
		"prg:tool.active": string(v.Tool), "prg:platform": runtime.GOOS, "prg:interaction.active": v.Gesture != nil,
		"prg:undo": v.Doc.CanUndo(false), "prg:redo": v.Doc.CanUndo(true),
	}}
	return p.Invocation{Source: source, Editor: v.ID, Document: v.Doc.ID(), Selection: ids, Scope: scope, Keys: v.Keys, Target: &Target{View: v}}
}
func (v *View) Run(ctx context.Context, in p.Invocation, actions ...p.Action) error {
	if v.closed || in.Editor != v.ID || in.Document != v.Doc.ID() {
		return fmt.Errorf("原视图已关闭")
	}
	if len(actions) == 0 {
		return nil
	}
	v.Update()
	if !slices.Equal(in.Selection, v.Selected()) {
		return fmt.Errorf("选区已改变")
	}
	in.Scope = v.Invocation(in.Source).Scope
	if len(actions) == 1 && len(actions[0].Args) == 0 && v.AskArguments != nil {
		action := actions[0]
		if cmd, ok := v.Catalog.Commands.Get(action.Command); ok && cmd.Prompt && cmd.Enabled.Allows(in.Scope) {
			v.AskArguments(in, action, cmd)
			return ctx.Err()
		}
	}
	defer v.Update()
	return v.Catalog.Commands.Sequence(ctx, in, actions, func(ctx context.Context, call p.Invocation, run func(p.Invocation) error) error {
		if v.ReadOnly {
			return fmt.Errorf("当前文档为只读")
		}
		target := &Target{View: v, Plan: From(call).Plan}
		call.Target = target
		err := v.Doc.Apply(v.Scene.Revision(), true, func(tx *g.Tx) error { target.Tx = tx; return run(call) })
		if err != nil {
			return err
		}
		v.Scene.Sync()
		for _, after := range target.After {
			after()
		}
		return nil
	})
}
func (v *View) Execute(ctx context.Context, source string, actions ...p.Action) error {
	return v.Run(ctx, v.Invocation(source), actions...)
}
func (v *View) Key(ctx context.Context, key string, down bool, now time.Time) error {
	if !down {
		v.Keys.Up(key)
		return nil
	}
	if p.NormalizeKey(key) == "escape" {
		v.Cancel()
		return nil
	}
	in := v.Invocation("keyboard")
	actions, err := v.Keys.Press(key, now, &v.Catalog.Commands, in)
	if err != nil {
		return err
	}
	return v.Run(ctx, in, actions...)
}
func (v *View) Cancel() {
	v.Keys.Cancel()
	v.Guide = nil
	v.Gesture = nil
	v.Animation = nil
	v.Scene.Preview = nil
	v.Camera.Stop()
	if v.Active != nil {
		v.Active.Cancel()
		v.Active = nil
	}
}
func (v *View) Close() { v.closed = true; v.Cancel(); v.Pipeline.Release(); v.Changed = nil }
func (v *View) BeginEdit(id string) error {
	e := v.Scene.Get(id)
	if e == nil || v.ReadOnly || !v.Catalog.Types.Can(e.Object, Editable) {
		return fmt.Errorf("对象无法编辑")
	}
	v.Cancel()
	v.Select(id)
	v.Editing = id
	v.EditAtEnd = v.Behavior.MouseEditAtEnd
	v.editOriginal = v.Text()
	return nil
}
func (v *View) Text() string {
	if e := v.Scene.Get(v.Editing); e != nil {
		def, _ := v.Catalog.Types.Resolve(e.Object.Type)
		return e.Object.Properties.String(def.TextKey)
	}
	return ""
}

// A different view can lock or change the node while the input is focused.
// Esc must still dismiss the draft when committing it is no longer possible.
func (v *View) ShouldCommitOnEscape() bool {
	if v.Behavior.EscapeCancels || v.ReadOnly || v.Editing == "" {
		return false
	}
	v.Scene.Sync()
	node := v.Scene.Nodes.Get(v.Editing)
	return node != nil && v.Catalog.Types.Can(node.Object, Editable) &&
		v.Catalog.Types.Can(node.Object, WidthMode) && v.Text() == v.editOriginal
}

func (v *View) PreviewText(text string) Rect {
	item := v.Scene.Get(v.Editing)
	if item == nil {
		return Rect{}
	}
	o := item.Object.Clone()
	def, ok := v.Catalog.Types.Resolve(o.Type)
	if ok && def.Measure != nil && def.TextKey != "" {
		o.Properties.Set(def.TextKey, text)
		o.Bounds = def.Measure(o)
		v.Scene.Preview = map[string]Rect{o.ID: o.Bounds}
	}
	return o.Bounds
}

func (v *View) ContinueText(ctx context.Context, text string, caret int) error {
	binding, ok := v.Resolve("text.tab")
	if !ok || v.Editing == "" {
		return nil
	}
	runes := []rune(text)
	caret = min(max(0, caret), len(runes))
	before, after := string(runes[:caret]), string(runes[caret:])
	if strings.TrimSpace(after) == "" {
		before, after = text, ""
	}
	a := binding.Action
	a.Args = maps.Clone(a.Args)
	if a.Args == nil {
		a.Args = p.Args{}
	}
	a.Args["before"], a.Args["after"] = before, after
	return v.Execute(ctx, "keyboard", a)
}

func (v *View) ApplyText(tx *g.Tx, text string) error {
	o, ok := tx.Get(v.Editing)
	if !ok || !v.Catalog.Types.Can(o, Editable) {
		return fmt.Errorf("对象已失效")
	}
	d, _ := v.Catalog.Types.Resolve(o.Type)
	if d.TextKey == "" {
		return fmt.Errorf("类型缺少文字属性")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if o.Properties.String(d.TextKey) == text {
		return nil
	}
	if o.Properties.String(d.TextKey) != v.editOriginal {
		return fmt.Errorf("文字已在其他视图修改，请复制当前输入后按 Esc 重新编辑")
	}
	o.Properties.Set(d.TextKey, text)
	if d.Measure != nil {
		o.Bounds = d.Measure(o)
	}
	tx.Put(o)
	return nil
}

func (v *View) CommitText(text string) error {
	if v.Editing == "" {
		return nil
	}
	if v.ReadOnly {
		return fmt.Errorf("当前文档为只读")
	}
	err := v.Doc.Apply(v.Scene.Revision(), true, func(tx *g.Tx) error { return v.ApplyText(tx, text) })
	if err == nil {
		v.Editing = ""
		v.Scene.Preview = nil
		v.Update()
	}
	return err
}
