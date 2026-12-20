package workbench

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type inspection struct {
	stage                    *Stage
	in                       p.Invocation
	command                  p.ID
	object                   g.Object
	def                      g.Type
	revision, editors, types uint64
}

func (w *Window) Inspect(command p.ID) error {
	if w.Current == nil {
		return fmt.Errorf("请先打开文档")
	}
	st := w.Current.Stage()
	v := st.View
	in := v.Invocation("properties")
	if len(in.Selection) != 1 {
		return fmt.Errorf("请选择一个对象")
	}
	o, ok := v.Doc.Get(in.Selection[0])
	if !ok {
		return fmt.Errorf("对象已移除")
	}
	def, ok := w.Editor.Types.Resolve(o.Type)
	if !ok || def.Version != o.Version {
		return fmt.Errorf("请加载提供 %s v%d 的扩展", o.Type, o.Version)
	}
	w.inspector.Set(&inspection{stage: st, in: in, object: o, command: command, def: def, revision: v.Doc.Revision(), editors: w.Editor.PropertyEditors.Version(), types: w.Editor.Types.Version()})
	return nil
}
func numberField(label string, value *ui.Signal[string], limits e.NumberRange) {
	original := value.Peek()
	initial, err := strconv.ParseFloat(original, 64)
	if err != nil || initial < limits.Min || initial > limits.Max {
		initial = limits.Default
	}
	amount := ui.NewSignal(initial)
	ui.NumberInput(amount, limits.Min, limits.Max, limits.Step).Label(label)
	ui.Watch(amount.Get, func(n, _ float64) {
		if n == initial {
			value.Set(original)
			return
		}
		value.Set(strconv.FormatFloat(n, 'f', -1, 64))
	})
}

func colorField(label string, value *ui.Signal[string]) {
	tint := ui.NewSignal(color(value.Peek(), s.Transparent))
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.ColorWell(tint).Label(label)
		ui.TextInput(value).Label(label+"色值").Placeholder("跟随主题").Style(s.Width(140), s.MinWidth(0))
	})
	ui.Watch(value.Get, func(raw, _ string) {
		if raw == "" {
			tint.Set(s.Transparent)
		} else if c, err := s.ParseHex(raw); err == nil {
			tint.Set(c)
		}
	})
	ui.Watch(tint.Get, func(c, _ s.Color) {
		if color(value.Peek(), s.Transparent) == c {
			return
		}
		hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		if c.A < 255 {
			hex += fmt.Sprintf("%02x", c.A)
		}
		value.Set(hex)
	})
}

func tokenField(label string, value *ui.Signal[string]) {
	initial := value.Peek()
	var old []string
	if raw := value.Peek(); raw != "" && json.Unmarshal([]byte(raw), &old) != nil {
		ui.TextInput(value).Label(label).Style(s.Width(282))
		return
	}
	tokens := ui.NewSignalFunc(old, slices.Equal[[]string])
	ui.TokenField(tokens, []string(nil)).Label(label).Placeholder("输入后按回车").Style(s.Width(282))
	ui.WatchFunc(tokens.Get, func(items, _ []string) {
		if slices.Equal(items, old) {
			value.Set(initial)
			return
		}
		if len(items) == 0 {
			value.Set("[]")
			return
		}
		raw, _ := json.Marshal(items)
		value.Set(string(raw))
	}, slices.Equal[[]string])
}

func (w *Window) propertyDialog(q *inspection, panel ui.Element) {
	panel.Label("对象属性").Style(s.Width(502), s.Height(s.Percent(92)), s.MaxHeight(590), panelMotion)
	title := q.def.Title
	if title == "" {
		title = string(q.object.Type)
	}
	heading("pencil", title+"属性")
	editable := !q.stage.View.ReadOnly && w.Editor.Types.Can(q.object, e.Styleable)
	var inputs []func() (p.Args, error)
	editors := map[string]e.PropertyEditor{}
	for _, id := range w.Editor.PropertyEditors.IDs() {
		spec, _ := w.Editor.PropertyEditors.Get(id)
		editors[spec.Field] = spec
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Padding(6, 14)).Children(func() {
		ui.Form(func() {
			for _, key := range slices.Sorted(maps.Keys(q.def.Schema)) {
				spec := editors[key]
				if spec.Hidden {
					continue
				}
				if spec.Label == "" {
					spec.Label = key
				}
				kind := q.def.Schema[key]
				old := string(q.object.Properties[key])
				if kind == "string" {
					old = q.object.Properties.String(key)
				}
				value := ui.NewSignal(old)
				readonly := !editable || spec.ReadOnly
				ui.Field(spec.Label, func() {
					switch {
					case kind == "boolean":
						checked := ui.NewSignal(old == "true")
						ui.Switch(checked, "").Label(spec.Label).Disabled(readonly)
						ui.Watch(checked.Get, func(v, _ bool) {
							if old == "" && !v {
								value.Set("")
								return
							}
							value.Set(strconv.FormatBool(v))
						})
					case readonly:
						ui.TextInput(value).ReadOnly(true).Label(spec.Label).Style(s.Width(282))
					case spec.Color:
						colorField(spec.Label, value)
					case spec.Tokens:
						tokenField(spec.Label, value)
					case spec.Number != nil:
						numberField(spec.Label, value, *spec.Number)
					case len(spec.Options) > 0:
						ui.SelectNamed(value, spec.Options, optionTitle).Label(spec.Label)
					case spec.Multiline:
						ui.TextArea(value).Lines(2, 5).Label(spec.Label).Style(s.Width(282), s.MinHeight(62))
					default:
						ui.TextInput(value).Label(spec.Label).Style(s.Width(282))
					}
				})
				if readonly {
					continue
				}
				inputs = append(inputs, func() (p.Args, error) {
					val := value.Peek()
					if val == old {
						return nil, nil
					}
					args := p.Args{"key": key}
					if val == "" && kind != "string" {
						args["remove"] = "true"
						return args, nil
					}
					if spec.Validate != nil {
						if err := spec.Validate(val); err != nil {
							return nil, fmt.Errorf("%s · %w", spec.Label, err)
						}
					}
					if kind == "string" {
						args["value"] = val
					} else if !json.Valid([]byte(val)) {
						return nil, fmt.Errorf("%s 格式无效", spec.Label)
					} else {
						args["json"] = val
					}
					return args, nil
				})
			}
		})
	})
	ui.Divider()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		if !editable {
			ui.PrimaryButton("关闭").OnClick(func() { w.inspector.Set(nil) })
			return
		}
		m.Button("取消", "close", false, func() { w.inspector.Set(nil) })
		m.Primary("应用属性", "check", func() {
			if w.Current == nil || w.Current.Stage() != q.stage || q.stage.View.Doc.Revision() != q.revision || q.editors != w.Editor.PropertyEditors.Version() || q.types != w.Editor.Types.Version() {
				w.report(fmt.Errorf("对象或扩展已改变，请重新打开属性"))
				return
			}
			var actions []p.Action
			for _, get := range inputs {
				args, err := get()
				if err != nil {
					w.report(err)
					return
				}
				if args != nil {
					actions = append(actions, p.Action{Command: q.command, Args: args})
				}
			}
			if err := q.stage.View.Run(context.Background(), q.in, actions...); err != nil {
				w.report(err)
				return
			}
			w.inspector.Set(nil)
			q.stage.Refresh(nil)
		})
	})
}
