package workbench

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

// The initial value is a projection of a default or a saved override. Only
// actual changes should turn a default into a user override.
func onChange[T comparable](signal *ui.Signal[T], set func(T)) {
	old := signal.Peek()
	ui.Watch(signal.Get, func(value, _ T) {
		if value != old {
			old = value
			set(value)
		}
	})
}

func optionTitle(key string) string {
	titles := map[string]string{
		"solid": "实线", "dashed": "虚线", "double": "双线", "none": "无", "default": "默认", "hollow-triangle": "空心三角", "filled-triangle": "实心三角", "hollow-diamond": "空心菱形", "filled-diamond": "实心菱形",
		"start": "仅起点", "end": "仅终点", "both": "两端", "line": "直线", "curve": "对称曲线", "arc": "圆弧", "orthogonal": "直角折线", "spline": "样条曲线",
		"auto": "自动", "up": "上方", "down": "下方", "left": "左侧", "right": "右侧",
	}
	if title, ok := titles[key]; ok {
		return title
	}
	return key
}

func initialArgs(cmd p.Command) p.Args {
	var args p.Args
	for _, arg := range cmd.Arguments {
		if arg.Default != "" {
			if args == nil {
				args = p.Args{}
			}
			args[arg.Key] = arg.Default
		}
	}
	return args
}

func muted(value string) ui.Element {
	return ui.Text(value).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
}
func labeled(icon, title string, content func()) {
	ui.Column().Style(s.Gap(5), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.FontSize(13)).Children(func() { ui.Icon(m.Icon(icon)); ui.Text(title) })
		content()
	})
}

type argumentRequest struct {
	stage    *Stage
	in       p.Invocation
	action   p.Action
	cmd      p.Command
	revision uint64
}

func (w *Window) argumentDialog(q *argumentRequest, panel ui.Element) {
	panel.Label(q.cmd.Title).Style(s.Width(440), s.Gap(12), panelMotion)
	heading(q.cmd.Icon, q.cmd.Title)
	args := p.Args{}
	for _, arg := range q.cmd.Arguments {
		args[arg.Key] = arg.Default
		if len(q.in.Selection) == 1 {
			if o, ok := q.stage.View.Doc.Get(q.in.Selection[0]); ok && o.Properties[arg.Key] != nil {
				if str := o.Properties.String(arg.Key); str != "" {
					args[arg.Key] = str
				} else if len(arg.Options) > 0 && slices.Contains(arg.Options, string(o.Properties[arg.Key])) {
					args[arg.Key] = string(o.Properties[arg.Key])
				}
			}
		}
	}
	declaredFields(q.cmd, args, func(updated p.Args) { args = updated })
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		m.Button("取消", "close", false, func() { w.arguments.Set(nil) })
		m.Primary("应用", "check", func() {
			if w.Current == nil || w.Current.Stage() != q.stage || q.stage.View.Doc.Revision() != q.revision {
				w.arguments.Set(nil)
				w.report(fmt.Errorf("工程已改变，请重新执行命令"))
				return
			}
			q.action.Args = args
			w.arguments.Set(nil)
			w.dispatch(q.stage, q.in, q.action)
		})
	})
}

func declaredFields(cmd p.Command, args p.Args, commit func(p.Args)) map[string]bool {
	declared := map[string]bool{}
	for _, arg := range cmd.Arguments {
		declared[arg.Key] = true
		value := ui.NewSignal(args[arg.Key])
		onChange(value, func(v string) { args[arg.Key] = v; commit(maps.Clone(args)) })
		icon := "settings-2"
		if arg.Color {
			icon = "palette"
		}
		labeled(icon, arg.Label, func() {
			switch {
			case arg.Color:
				colorField(arg.Label, value)
			case arg.Multiline:
				ui.TextArea(value).Lines(4, 10).Label(arg.Label).Style(s.Width(s.Fill))
			case len(arg.Options) > 0:
				ui.SelectNamed(value, arg.Options, optionTitle).Label(arg.Label).Style(s.Width(s.Fill))
			default:
				ui.TextInput(value).Label(arg.Label).Style(s.Width(s.Fill))
			}
		})
	}
	return declared
}

func commandFields(cmd p.Command, original p.Args, commit func(p.Args)) {
	args := p.Args{}
	maps.Copy(args, original)
	declared := declaredFields(cmd, args, commit)
	var extras []string
	for key := range args {
		if !declared[key] {
			extras = append(extras, key)
		}
	}
	slices.Sort(extras)
	keys := ui.NewSignalFunc(extras, slices.Equal[[]string])
	ui.Collapsible("其他命令参数", ui.NewSignal(len(extras) > 0), func() {
		ui.Column().Style(s.Gap(8), s.Padding(6, 0)).Children(func() {
			ui.For(keys, func(k string) string { return k }, func(k string) {
				value := ui.NewSignal(args[k])
				onChange(value, func(v string) { args[k] = v; commit(maps.Clone(args)) })
				labeled("hash", k, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.TextInput(value).Label("参数 "+k).Style(s.Grow(1), s.MinWidth(0))
						m.Button("删除参数 "+k, "trash", true, func() {
							delete(args, k)
							keys.Set(slices.DeleteFunc(slices.Clone(keys.Peek()), func(v string) bool { return v == k }))
							commit(maps.Clone(args))
						})
					})
				})
			})
			key := ui.NewSignal("")
			add := func() {
				name := strings.TrimSpace(key.Peek())
				if name == "" || declared[name] || slices.Contains(keys.Peek(), name) {
					return
				}
				args[name] = ""
				keys.Set(append(slices.Clone(keys.Peek()), name))
				key.Set("")
				commit(maps.Clone(args))
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.TextInput(key).Placeholder("参数名").OnSubmit(add).Label("新参数名").Style(s.Grow(1), s.MinWidth(0))
				m.Button("添加参数", "plus", true, add)
			})
		})
	})
}

func conditionField(title, purpose string, signal *ui.Signal[string]) {
	options := []struct{ name, expr string }{
		{"始终" + purpose, ""},
		{"画布空白", "prg:selection.count == 0"},
		{"有选区", "prg:selection.count > 0"},
		{"选中一个对象", "prg:selection.count == 1"},
		{"选中多个对象", "prg:selection.count > 1"},
		{"选中连线", "prg:selection.edges > 0"},
		{"文档可编辑", "!prg:document.read-only"},
		{"只读文档", "prg:document.read-only"},
	}
	label := func(expr string) string {
		for _, opt := range options {
			if expr == opt.expr {
				return opt.name
			}
		}
		return "自定义条件"
	}
	values := []string{}
	for _, opt := range options {
		values = append(values, opt.expr)
	}
	labeled("filter", title, func() {
		ui.SelectNamed(signal, values, label).Label(title).Style(s.Width(s.Fill))
		ui.Collapsible("条件表达式", ui.NewSignal(!slices.Contains(values, signal.Peek())), func() {
			ui.TextInput(signal).Placeholder("prg:selection.count > 0").Label(title + "表达式").Style(s.Width(s.Fill))
		})
	})
}
