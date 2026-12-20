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

type keyRow struct {
	id                  string
	source              p.ID
	index               int
	binding             p.Binding
	title, icon, origin string
}

type keyDraft struct {
	row                          keyRow
	command, sequence, condition *ui.Signal[string]
	hold                         *ui.Signal[bool]
	args                         p.Args
	dirty                        bool
}
type keyEditor struct {
	w                       *Window
	opt                     *Options
	commands                choices
	selected, query, filter *ui.Signal[string]
	revision                *ui.Signal[int]
	draft                   *ui.Signal[*keyDraft]
	split                   *ui.Signal[float32]
}

func (w *Window) newKeyEditor(opt *Options) *keyEditor {
	if opt.DisabledKeys == nil {
		opt.DisabledKeys = map[p.ID]bool{}
	}
	commands := titles(w.Editor.Commands.IDs(), func(id p.ID) string { cmd, _ := w.Editor.Commands.Get(id); return cmd.Title })
	ed := &keyEditor{w: w, opt: opt, commands: commands, selected: ui.NewSignal(""), query: ui.NewSignal(""), filter: ui.NewSignal("全部"), revision: ui.NewSignal(0), split: ui.NewSignal(float32(57))}
	ed.draft = ui.NewSignal(ed.form(keyRow{index: -1}))
	return ed
}
func (ed *keyEditor) form(row keyRow) *keyDraft {
	b := row.binding
	return &keyDraft{row: row, command: ui.NewSignal(ed.commands.label(b.Command)), sequence: ui.NewSignal(b.Key), condition: ui.NewSignal(b.Condition), hold: ui.NewSignal(b.Continuous), args: maps.Clone(b.Args)}
}
func (ed *keyEditor) rows() []keyRow {
	var rows []keyRow
	used := map[p.ID]bool{}
	replaced := map[p.ID]bool{}
	push := func(row keyRow) {
		id := row.binding.Command
		cmd, _ := ed.w.Editor.Commands.Get(id)
		row.title, row.icon = ed.commands.label(id), cmd.Icon
		if row.binding.Disabled {
			row.origin = "已禁用"
		}
		rows = append(rows, row)
		used[id] = true
	}
	for i, b := range ed.opt.Keys {
		push(keyRow{id: fmt.Sprintf("custom-%d", i), index: i, source: b.Replaces, binding: b, origin: "自定义"})
		if b.Replaces != "" {
			replaced[b.Replaces] = true
		}
	}
	for _, id := range ed.w.Editor.Bindings.IDs() {
		if replaced[id] {
			continue
		}
		b, _ := ed.w.Editor.Bindings.Get(id)
		b.Disabled = ed.opt.DisabledKeys[id]
		origin := "默认"
		if id.Owner() != "prg" {
			origin = "扩展"
		}
		push(keyRow{id: string(id), index: -1, source: id, binding: b, origin: origin})
	}
	for _, name := range ed.commands.labels {
		id := ed.commands.ids[name]
		if used[id] {
			continue
		}
		cmd, _ := ed.w.Editor.Commands.Get(id)
		b := p.Binding{Action: p.Action{Command: id, Args: initialArgs(cmd)}, Continuous: cmd.Run == nil && cmd.Hold != nil}
		push(keyRow{id: "unbound-" + string(id), index: -1, binding: b, origin: "未绑定"})
	}
	return rows
}

func keySequence(seq string) string {
	keys := strings.Fields(seq)
	for i, key := range keys {
		keys[i] = p.NormalizeKey(key)
	}
	return strings.Join(keys, " ")
}
func (ed *keyEditor) finish() error {
	draft := ed.draft.Peek()
	if !draft.dirty {
		return nil
	}
	row := draft.row
	b := row.binding
	b.Key = strings.TrimSpace(draft.sequence.Peek())
	b.Command = ed.commands.ids[draft.command.Peek()]
	b.Args = maps.Clone(draft.args)
	b.Continuous = draft.hold.Peek()
	b.Condition = draft.condition.Peek()
	b.Disabled = false
	b.Replaces = row.source
	cmd, ok := ed.w.Editor.Commands.Get(b.Command)
	if !ok {
		return fmt.Errorf("请选择要绑定的命令")
	}
	if b.Key == "" {
		return fmt.Errorf("请为「%s」输入按键，或取消编辑", cmd.Title)
	}
	if err := validateBinding(ed.w.Editor.Commands.Get, b); err != nil {
		return err
	}
	if row.source != "" {
		ed.opt.DisabledKeys[row.source] = true
	}
	if row.index < 0 {
		row.index = len(ed.opt.Keys)
		ed.opt.Keys = append(ed.opt.Keys, b)
	} else {
		ed.opt.Keys[row.index] = b
	}
	draft.dirty = false
	draft.row.index = row.index
	draft.row.binding = b
	draft.row.id = fmt.Sprintf("custom-%d", row.index)
	ed.revision.Update(func(i int) int { return i + 1 })
	return nil
}
func validateBinding(lookup func(p.ID) (p.Command, bool), b p.Binding) error {
	if _, err := p.NewKeys([]p.Binding{b}, 0); err != nil {
		return err
	}
	if b.Disabled {
		return nil
	}
	cmd, ok := lookup(b.Command)
	if !ok {
		return nil
	}
	if b.Continuous && cmd.Hold == nil {
		return fmt.Errorf("「%s」需要单次触发", cmd.Title)
	}
	if !b.Continuous && cmd.Run == nil && len(cmd.Macro) == 0 {
		return fmt.Errorf("「%s」需要按住触发", cmd.Title)
	}
	if cmd.Validate != nil {
		return cmd.Validate(b.Args)
	}
	return nil
}
func (ed *keyEditor) reset() {
	ed.draft.Set(ed.form(keyRow{index: -1}))
	ed.selected.Set("")
	ed.revision.Update(func(i int) int { return i + 1 })
}
func (ed *keyEditor) change(row keyRow, restore bool) {
	if row.index >= 0 {
		ed.opt.Keys = slices.Delete(ed.opt.Keys, row.index, row.index+1)
	}
	if row.source != "" {
		if restore {
			delete(ed.opt.DisabledKeys, row.source)
		} else {
			ed.opt.DisabledKeys[row.source] = true
		}
	}
	ed.reset()
}

func (ed *keyEditor) show() {
	ui.SplitPercent(ed.split, ed.list, func() {
		ui.DynamicOn(ed.draft.Get, ed.fields)
	}).Reset(57).Limits(ui.SplitLimits{FirstMin: 300, SecondMin: 274}).Style(s.Width(s.Fill), s.Height(s.Fill))
}
func (ed *keyEditor) list() {
	rows := ui.NewMemoFunc(func() []keyRow {
		ed.revision.Get()
		query := strings.ToLower(strings.TrimSpace(ed.query.Get()))
		filter := ed.filter.Get()
		return slices.DeleteFunc(ed.rows(), func(row keyRow) bool {
			b := row.binding
			if filter != "全部" && row.origin != filter {
				return true
			}
			return !strings.Contains(strings.ToLower(row.title+" "+string(b.Command)+" "+b.Key+" "+keySequence(b.Key)), query)
		})
	}, nil)
	ui.Column().Style(s.Height(s.Fill), s.MinHeight(0), s.Padding(14, 16), s.Gap(11)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.SearchField(ed.query).Label("搜索快捷键").Placeholder("搜索命令或按键").Style(s.Grow(1), s.MinWidth(0))
			ui.Select(ed.filter, []string{"全部", "默认", "自定义", "未绑定", "已禁用", "扩展"}).Label("快捷键来源").Style(s.Width(96))
			m.Button("新增绑定", "plus", true, func() {
				if err := ed.finish(); err != nil {
					ed.w.report(err)
					return
				}
				ed.reset()
			}).Style(s.Width(32), s.Padding(4))
		})
		ui.Divider()
		list := ui.List(rows, func(row keyRow) string { return row.id }, func(row keyRow, r ui.ListRow) {
			key := strings.ToUpper(strings.ReplaceAll(keySequence(row.binding.Key), " ", " → "))
			r.Element().Tooltip(string(row.binding.Command))
			ui.Row().Style(s.Height(s.Fill), s.Align(s.Center), s.Padding(6, 9), s.Gap(9)).Children(func() {
				ui.Icon(m.Icon(row.icon))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Overflow(s.Clip)).Children(func() {
					ui.Text(row.title).Style(s.NoWrap(true), s.FontSize(13))
					muted(row.origin).Style(s.FontSize(11))
				})
				if row.binding.Continuous {
					muted("按住")
				}
				if key != "" {
					ui.Text(key).Style(s.FontSize(12), s.NoWrap(true))
				}
			})
		}).Select(ed.selected).RowHeight(48).RowLabel(func(row keyRow) string { return row.title })
		list.Label("编辑快捷键").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		onChange(ed.query, func(string) { list.ScrollTo(0, s.Start) })
		onChange(ed.filter, func(string) { list.ScrollTo(0, s.Start) })
		onChange(ed.selected, func(id string) {
			if id == "" || id == ed.draft.Peek().row.id {
				return
			}
			if err := ed.finish(); err != nil {
				ed.selected.Set(ed.draft.Peek().row.id)
				ed.w.report(err)
				return
			}
			for _, row := range ed.rows() {
				if row.id == id {
					ed.draft.Set(ed.form(row))
					return
				}
			}
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { muted("没有匹配的快捷键") })
		if ed.w.Current != nil && len(ed.w.Current.Stage().View.Keys.Trace) > 0 {
			ui.Collapsible("查看最近一次按键匹配", ui.NewSignal(false), func() { muted(strings.Join(ed.w.Current.Stage().View.Keys.Trace, " · ")) })
		}
	})
}

func shortcutRecorder(target *ui.Signal[string], title string) {
	recorded := ui.NewSignal(ui.KeyShortcut{})
	rec := ui.ShortcutRecorder(recorded).Placeholder("录制组合键").Label(title)
	rec.OnChange(func() {
		shortcut := recorded.Peek()
		target.Set(p.NormalizeKey(shortcut.Accelerator()))
	})
}

// ShortcutRecorder takes a single accelerator. The canvas also accepts
// sequences of ordinary keys, with a release between two identical steps.
func sequenceRecorder(target *ui.Signal[string], single bool) {
	active := ui.NewSignal(false)
	name := "录制序列"
	if single {
		name = "录制单键"
	}
	var steps []string
	var previous string
	var held ui.Key
	rec := ui.Toggle(active, "").Label(name).Style(s.Gap(5), s.MinWidth(0))
	rec.Children(func() {
		ui.Icon(m.Icon("keyboard"))
		ui.Text(func() string {
			if active.Get() {
				return "结束录制"
			}
			return name
		}).Style(s.NoWrap(true))
	})
	onChange(active, func(on bool) {
		if on {
			previous = target.Peek()
			steps = nil
			held = ui.KeyUnknown
			rec.Focus()
		}
	})
	rec.OnFocus(func(focused bool) {
		if !focused {
			active.Set(false)
		}
	}).OnKey(func(ev ui.KeyEvent) bool {
		if !active.Peek() {
			return false
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			target.Set(previous)
			active.Set(false)
			return true
		}
		if ev.Repeat || ev.Key == held || ev.Key == ui.KeyUnknown {
			return true
		}
		if ev.Key == ui.KeyEnter && ev.Mods == 0 && len(steps) > 0 {
			active.Set(false)
			return true
		}
		if key := p.NormalizeKey(keyName(ev)); key != "" {
			held = ev.Key
			steps = append(steps, key)
			target.Set(strings.Join(steps, " "))
			if single {
				active.Set(false)
			}
		}
		return true
	}).OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Key == held {
			held = ui.KeyUnknown
		}
		return active.Peek()
	})
}

func (ed *keyEditor) fields(draft *keyDraft) {
	row := draft.row
	ui.ScrollView().Style(s.Height(s.Fill), s.MinHeight(0), s.Gap(13), s.Padding(14, 18)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			title := "新增快捷键"
			if row.id != "" {
				title = "编辑快捷键"
			}
			paneTitle("keyboard", title)
			ui.Spacer()
			m.Button("取消编辑", "close", true, ed.reset)
		})
		labeled("commands", "执行命令", func() {
			ui.Combobox(draft.command, ed.commands.labels).Placeholder("选择命令").Label("绑定命令").Style(s.Width(s.Fill))
		})
		onChange(draft.command, func(name string) {
			cmd, _ := ed.w.Editor.Commands.Get(ed.commands.ids[name])
			draft.dirty = true
			draft.args = initialArgs(cmd)
			draft.hold.Set(cmd.Hold != nil && cmd.Run == nil)
		})
		labeled("keyboard", "按键或连续按键", func() {
			ui.TextInput(draft.sequence).Placeholder("ctrl+k ctrl+c").Label("绑定按键").Style(s.Width(s.Fill))
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				shortcutRecorder(draft.sequence, "录制快捷键")
				sequenceRecorder(draft.sequence, false)
			})
		})
		onChange(draft.sequence, func(string) { draft.dirty = true })
		ui.Text(func() string {
			if len(strings.Fields(draft.sequence.Get())) > 1 {
				return strings.ToUpper(strings.ReplaceAll(keySequence(draft.sequence.Get()), " ", " → "))
			}
			return "组合键用 + 连接，连续按键用空格分隔。录制序列时按 Enter 结束。"
		}).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		ui.Text(func() string {
			seq := keySequence(draft.sequence.Get())
			hold := draft.hold.Get()
			ed.revision.Get()
			if seq == "" {
				return ""
			}
			if _, err := p.NewKeys([]p.Binding{{Key: draft.sequence.Get(), Continuous: hold}}, 0); err != nil {
				return err.Error()
			}
			for _, b := range ed.w.keys(*ed.opt) {
				if b.Exclusive && keySequence(b.Key) == strings.Fields(seq)[0] {
					def, _ := ed.w.Menus.Definition(p.ID(b.Args["menu"]), ed.opt.Menus)
					return "与饼盘「" + def.Title + "」共用触发键，可在饼盘页调整。"
				}
			}
			var conflicts []string
			for _, other := range ed.rows() {
				b := other.binding
				if other.id == draft.row.id || b.Disabled || b.Continuous != hold || keySequence(b.Key) != seq || b.Group != "" && b.Group == draft.row.binding.Group {
					continue
				}
				conflicts = append(conflicts, other.title)
			}
			if len(conflicts) == 0 {
				return ""
			}
			return "相同按键 · " + strings.Join(conflicts, "、") + "。条件同时满足时，自定义绑定优先。"
		}).Style(s.TextColor(s.Palette.Warning), s.FontSize(12))
		field("clock", "按住持续执行", func() { ui.Switch(draft.hold, "").Label("持续绑定") })
		onChange(draft.hold, func(bool) { draft.dirty = true })
		conditionField("生效条件", "生效", draft.condition)
		onChange(draft.condition, func(string) { draft.dirty = true })
		ui.DynamicOn(draft.command.Get, func(name string) {
			if cmd, ok := ed.w.Editor.Commands.Get(ed.commands.ids[name]); ok {
				commandFields(cmd, draft.args, func(args p.Args) { draft.args = args; draft.dirty = true })
			}
		})
		ui.Divider()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			m.Button("保存绑定", "check", false, func() {
				if err := ed.finish(); err != nil {
					ed.w.report(err)
					return
				}
				if draft.row.index >= 0 {
					ed.selected.Set(draft.row.id)
					ed.draft.Set(ed.form(draft.row))
				}
			}).Disabled(func() bool { return draft.command.Get() == "" || draft.sequence.Get() == "" })
			if row.source != "" {
				if !row.binding.Disabled {
					m.Button("禁用绑定", "hidden", true, func() { ed.change(row, false) })
				}
				m.Button("恢复默认绑定", "reset", true, func() { ed.change(row, true) })
			} else if row.index >= 0 {
				m.Button("移除绑定", "trash", true, func() { ed.change(row, false) })
			}
		})
	})
}
