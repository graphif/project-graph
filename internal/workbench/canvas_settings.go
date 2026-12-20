package workbench

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type DetailOptions struct {
	Disabled   bool     `json:"disabled,omitempty"`
	Preserve   *bool    `json:"preserveSelection,omitempty"`
	Hysteresis *float64 `json:"hysteresis,omitempty"`
	Text       *float64 `json:"text,omitempty"`
	Labels     *float64 `json:"labels,omitempty"`
	Images     *float64 `json:"images,omitempty"`
}

func fallback[T any](value *T, initial T) T {
	if value != nil {
		return *value
	}
	return initial
}
func (o DetailOptions) thresholds() (float64, float64, float64) {
	return fallback(o.Text, 5), fallback(o.Labels, 5), fallback(o.Images, 12)
}

type setting struct {
	icon, title, note string
	control           func()
}
type settingsGroup struct {
	title, icon string
	items       []setting
}

func settingsBrowser(groups []settingsGroup) func() {
	selected := ui.NewSignal(groups[0].title)
	query := ui.NewSignal("")
	return func() {
		ui.Row().Style(s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Width(s.Percent(24)), s.MinWidth(180), s.MaxWidth(255), s.Height(s.Fill), s.Gap(12), s.Padding(16, 12)).Children(func() {
				ui.SearchField(query).Label("搜索设置").Placeholder("搜索设置").Style(s.Width(s.Fill), s.MinWidth(0))
				ui.Sidebar(selected, func() {
					for _, group := range groups {
						ui.SidebarItem(group.title, m.Icon(group.icon), group.title)
					}
				}).Label("设置分组").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
				onChange(selected, func(string) { query.Set("") })
			})
			ui.Divider()
			type filter struct{ group, query string }
			ui.DynamicOn(func() filter { return filter{selected.Get(), strings.ToLower(strings.TrimSpace(query.Get()))} }, func(f filter) {
				ui.ScrollView().Style(s.Height(s.Fill), s.MinHeight(0), s.Grow(1), s.MinWidth(0), s.Padding(18, 22, 24, 22), s.Gap(12), ui.Animate(feedback), s.Enter(s.Opacity(0))).Children(func() {
					matched := false
					for _, group := range groups {
						if f.query == "" && f.group != group.title {
							continue
						}
						var visible []setting
						for _, item := range group.items {
							if strings.Contains(strings.ToLower(group.title+" "+item.title+" "+item.note), f.query) {
								visible = append(visible, item)
							}
						}
						if len(visible) == 0 {
							continue
						}
						matched = true
						paneTitle(group.icon, group.title)
						for _, item := range visible {
							ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(5, 0)).Children(func() {
								ui.Icon(m.Icon(item.icon))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
									ui.Text(item.title).Style(s.FontSize(14))
									if item.note != "" {
										muted(item.note)
									}
								})
								item.control()
							})
							ui.Divider()
						}
					}
					if !matched {
						muted("没有匹配的设置")
					}
				})
			})
		})
	}
}

func toggleSetting(icon, title, note string, target *bool, invert bool) setting {
	return setting{icon, title, note, func() {
		current := ui.NewSignal(*target != invert)
		ui.Switch(current, "").Label(title)
		onChange(current, func(v bool) { *target = v != invert })
	}}
}
func numberSetting(icon, title, note string, initial, low, high, step float64, set func(float64)) setting {
	current := ui.NewSignal(initial)
	return setting{icon, title, note, func() {
		ui.NumberInput(current, low, high, step).Label(title).Style(s.Width(142))
		onChange(current, set)
	}}
}
func percentSetting(icon, title, note string, target **float64, initial, low float64) setting {
	return numberSetting(icon, title, note, fallback(*target, initial)*100, low, 100, 1, func(value float64) {
		fraction := value / 100
		*target = &fraction
	})
}
func intSetting(icon, title, note string, target *int, initial, low, high, step int) setting {
	if *target > 0 {
		initial = *target
	}
	return numberSetting(icon, title, note, float64(initial), float64(low), float64(high), float64(step), func(v float64) { *target = int(v) })
}
func pickSetting(icon, title, note string, values []string, initial string, apply func(string)) setting {
	selected := ui.NewSignal(initial)
	return setting{icon, title, note, func() {
		ui.Select(selected, values).Label(title).Style(s.Width(186))
		onChange(selected, apply)
	}}
}
func boolSetting(icon, title, note string, target *bool, no, yes string) setting {
	text := no
	if *target {
		text = yes
	}
	return pickSetting(icon, title, note, []string{no, yes}, text, func(v string) { *target = v == yes })
}

func (w *Window) canvasSettings(opt *Options) func() {
	style, b, detail := &opt.Canvas, &opt.Behavior, &opt.Detail
	themes := titles(w.Themes.IDs(), func(id p.ID) string { theme, _ := w.Themes.Get(id); return theme.Title })
	profiles := titles(w.Profiles.IDs(), func(id p.ID) string { profile, _ := w.Profiles.Get(id); return profile.Title }, "自定义")
	profiles.names[""] = "自定义"
	policies := titles(w.Editor.Render.Policies.IDs(), func(id p.ID) string { item, _ := w.Editor.Render.Policies.Get(id); return item.Title })
	policy := opt.Policy
	if policy == "" {
		policy = w.Editor.Defaults.Policy
	}
	lineBreak, submit := editKeys(*b)
	enterSetting := func(title, note, key string, dest *string) setting {
		current := ui.NewSignal(key)
		return setting{"keyboard", title, note, func() {
			ui.SelectNamed(current, enterKeys, enterLabel).Label(title).Style(s.Width(186))
			onChange(current, func(value string) { *dest = value })
		}}
	}
	groupTitleModes := map[string]string{"cover": "覆盖分组", "top": "左上方标签", "none": "保留原始标题"}
	changed := ui.NewSignal(0)
	refresh := func() { changed.Update(func(i int) int { return i + 1 }) }
	source := func() string {
		changed.Get()
		if w.Current == nil {
			return ""
		}
		resolved, err := w.resolve(w.Current.Stage(), *opt)
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("细节策略 · %s    点阵 · %s    动画 · %s", resolved.PolicySource, resolved.GridSource, resolved.ReducedSource)
	}
	groups := []settingsGroup{
		{"外观与主题", "palette", []setting{
			pickSetting("palette", "界面主题", "同时应用到画布、菜单和设置窗口。", themes.labels, themes.label(p.ID(opt.Theme)), func(v string) { opt.Theme = string(themes.ids[v]) }),
			pickSetting("layers", "配置档", "高性能使用自适应细节并减少动画。演示显示完整细节、隐藏点阵。知识图谱按密度聚合。极简隐藏点阵。", profiles.labels, profiles.label(opt.Profile), func(v string) { opt.Profile = profiles.ids[v]; refresh() }),
			toggleSetting("effect", "减少动画", "立即完成缩放和布局变化，同时减少界面过渡。", &opt.Reduced, false),
			toggleSetting("visible", "隐藏文本节点边框", "仅影响显示，可在创建页更改新节点的边框。", &style.HideTextBorder, false),
			{"info", "生效来源", "配置档、工作区、文档和视图可以覆盖用户选择。", func() { ui.Text(source).Style(s.MaxWidth(200), s.FontSize(12), s.TextColor(s.Palette.TextMuted)) }},
		}},
		{"背景与网格", "grid", []setting{
			toggleSetting("grid", "点阵背景", "沿网格显示参考点，坐标轴上的点会加深。", &opt.Grid, false),
			toggleSetting("line", "水平网格线", "在画布背景上绘制等距横线。", &style.Horizontal, false),
			toggleSetting("grid", "垂直网格线", "与水平线一起开启可显示方格。", &style.Vertical, false),
			toggleSetting("center", "直角坐标系", "显示原点、横纵坐标轴与刻度数值。", &style.Cartesian, false),
			intSetting("ruler", "网格间距", "按画布单位计算。缩小时自动合并过密的刻度。", &style.Spacing, 50, 10, 1000, 5),
			toggleSetting("target", "移动时吸附网格", "拖动对象时将左上角对齐网格，多选时保持相对位置。", &style.Snap, false),
		}},
		{"缩放与平移", "zoom", []setting{
			intSetting("zoom", "每格缩放比例（%）", "向上滚动一格放大的百分比，向下滚动按相同比例缩小。", &style.ZoomPercent, 15, 1, 100, 1),
			intSetting("clock", "缩放响应时间（毫秒）", "单次滚轮缩放达到目标变化量约 95% 的时间。数值越小响应越快。", &style.ZoomResponse, 120, 20, 1000, 10),
			boolSetting("target", "缩放中心", "缩放时固定此位置下的画布内容。", &style.CenterZoom, "鼠标位置", "画布中心"),
			toggleSetting("keyboard", "空格拖动画布", "按住空格和鼠标左键平移视图，也可以使用鼠标中键。", &b.NoSpacePan, true),
		}},
		{"选择与连线", "link", []setting{
			boolSetting("cut", "空白处右键拖动", "切割会沿轨迹移除经过的未锁定对象和连线。", &b.DisableCut, "切割", "平移画布"),
			boolSetting("next", "向右框选", "从左往右拖动鼠标左键。", &b.ContainRight, "接触即选中", "完全包含才选中"),
			boolSetting("back", "向左框选", "从右往左拖动鼠标左键。", &b.IntersectLeft, "完全包含才选中", "接触即选中"),
			toggleSetting("route", "按鼠标轨迹定位端点", "右拖连线时，按离开起点和进入目标的方向固定端点。", &b.FreeEndpoints, true),
			toggleSetting("plus", "拖到空白时定位端点", "新建目标节点时，根据拖动方向设置相对的两端。", &b.FreeNewEndpoints, true),
			toggleSetting("rotate", "拖动连线旋转分支", "拖动普通连线的中段时，围绕起点旋转后续节点。", &b.DisableRotation, true),
			toggleSetting("line", "连接点显示箭头", "连线指向小圆点时也绘制末端箭头。", &style.PointArrows, false),
			toggleSetting("width", "自动调整分组连线宽度", "按两端分组的尺寸计算未指定线宽的连接。", &style.FixedGroupEdges, true),
		}},
		{"文字编辑", "text", []setting{
			boolSetting("mouse", "双击进入编辑", "指定开始编辑时的文字选区。", &b.MouseEditAtEnd, "全选文字", "光标移到末尾"),
			boolSetting("keyboard", "键盘进入编辑", "选中节点后按 Enter 或执行编辑文字命令。", &b.KeyboardSelectAll, "光标移到末尾", "全选文字"),
			enterSetting("换行按键", "将光标处的文字移到下一行。", lineBreak, &b.LineBreakKey),
			enterSetting("提交按键", "保留当前文字并回到画布。请选用与换行不同的按键。", submit, &b.SubmitKey),
			boolSetting("keyboard", "文本节点按 Esc", "退出编辑时如何处理刚输入的文字。", &b.EscapeCancels, "保留输入", "取消输入"),
			boolSetting("tree", "按 Tab", "创建子节点时，光标后的文字移到新节点。", &b.TabIndent, "创建子节点", "插入制表符"),
			toggleSetting("mouse", "滚轮结束编辑", "滚动画布时提交当前文字。关闭后先完成编辑再滚动画布。", &b.KeepEditingOnWheel, true),
			toggleSetting("info", "显示编辑提示", "在文本节点上下方显示编辑状态和当前按键。", &style.HideEditHints, true),
			percentSetting("edit", "编辑轮廓不透明度（%）", "调节编辑中文本节点的内侧描边。", &style.EditOpacity, .5, 0),
			intSetting("width", "手动宽度的默认字数", "切到固定宽度时，按当前字号估算每行可容纳的汉字数。", &b.ManualCharacters, 10, 3, 60, 1),
		}},
		{"分组", "group", []setting{
			boolSetting("group", "分组背景", "使用分组颜色填充的范围。", &style.FillGroups, "仅标题栏", "整个分组"),
			{"type", "缩小后的分组标题", "实线分组进入大标题模式后，点击内部会选中整个分组。", func() {
				mode := style.GroupTitles
				if mode == "" {
					mode = "cover"
				}
				current := ui.NewSignal(mode)
				ui.SelectNamed(current, []string{"cover", "top", "none"}, func(v string) string { return groupTitleModes[v] }).Label("缩小后的分组标题").Style(s.Width(186))
				onChange(current, func(v string) { style.GroupTitles = v })
			}},
			percentSetting("ruler", "分组占比阈值（%）", "分组长边小于画布长边的此比例时，允许显示大标题。", &style.GroupRatio, .15, 0),
			percentSetting("zoom", "大标题缩放上限（%）", "画布缩放比例同时低于或等于此值才显示大标题。", &style.GroupZoom, .45, 1),
			percentSetting("palette", "大标题背景不透明度（%）", "调节覆盖层或左上方标签的背景。", &style.GroupOpacity, .5, 0),
			toggleSetting("hidden", "显示大标题时隐藏组内对象", "隐藏组内节点和内部连线，保留跨组连线。", &style.HideGroupContents, false),
		}},
		{"渲染与 LOD", "gauge", []setting{
			toggleSetting("visible", "启用细节分级（LOD）", "缩小时按策略简化内容。关闭后始终绘制完整细节。", &detail.Disabled, true),
			pickSetting("layers", "LOD 策略", "屏幕尺寸按对象高度分级，自适应会结合可见数量，密度模式将远处节点聚合。", policies.labels, policies.label(policy), func(v string) { opt.Policy = policies.ids[v]; refresh() }),
			{"select", "始终保留选区细节", "选中对象即使缩得很小，也使用完整细节。", func() {
				keep := ui.NewSignal(fallback(detail.Preserve, w.Editor.Defaults.PreserveSelection))
				ui.Switch(keep, "").Label("始终保留选区细节")
				onChange(keep, func(v bool) { detail.Preserve = &v })
			}},
			numberSetting("gauge", "切换迟滞（%）", "在临界比例附近来回缩放时，减少细节反复切换。", fallback(detail.Hysteresis, w.Editor.Defaults.Hysteresis)*100, 0, 50, 1, func(v float64) { v /= 100; detail.Hysteresis = &v }),
			numberSetting("text", "文本最小字号（DIP）", "屏幕上的节点文字小于此值时隐藏。", fallback(detail.Text, 5), 0, 48, 1, func(v float64) { detail.Text = &v }),
			numberSetting("link", "连线标签最小字号（DIP）", "单独控制连线文字的显示。", fallback(detail.Labels, 5), 0, 48, 1, func(v float64) { detail.Labels = &v }),
			numberSetting("image", "图片最小高度（DIP）", "屏幕高度小于此值时省略图像内容。", fallback(detail.Images, 12), 0, 256, 1, func(v float64) { detail.Images = &v }),
		}},
		{"键盘与恢复", "keyboard", []setting{
			toggleSetting("keyboard", "纯键盘模式", "启用键盘树形操作，例如连按两次 W 将分支方向设为向上。", &opt.Keyboard, false),
			numberSetting("clock", "连续按键等待时间（毫秒）", "输入组合序列后等待下一键的最长时间。", float64(opt.Timeout), 0, 60000, 50, func(v float64) { opt.Timeout = int(v) }),
			intSetting("save", "恢复副本间隔（秒）", "定期为有更改的工程写入本地恢复副本，原文件由保存操作更新。", &opt.RecoverySeconds, 20, 5, 1800, 5),
		}},
	}
	for i, name := range []string{"鼠标滚轮", "Shift + 滚轮", "Ctrl + 滚轮", "Alt + 滚轮"} {
		modes := map[string]string{"zoom": "缩放", "move": "上下平移", "moveX": "左右平移", "none": "停用"}
		row := setting{"mouse", name, "右侧开关可反转滚动方向。", func() {
			rule := style.wheel(i)
			mode, reverse := ui.NewSignal(rule.Mode), ui.NewSignal(rule.Reverse)
			ui.SelectNamed(mode, []string{"zoom", "move", "moveX", "none"}, func(v string) string { return modes[v] }).Label(name).Style(s.Width(118))
			ui.Switch(reverse, "").Label(name + "反向").Tooltip("反向滚动")
			onChange(mode, func(v string) { style.Wheels[i].Mode = v })
			onChange(reverse, func(v bool) { style.Wheels[i].Reverse = v })
		}}
		groups[2].items = append(groups[2].items, row)
	}
	return settingsBrowser(groups)
}
