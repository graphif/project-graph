package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type settingsTester struct {
	*ui.Tester
	t   *testing.T
	win *w.Window
	dir string
}

func settingsWindow(t *testing.T, dir string) *settingsTester {
	t.Helper()
	app, err := newDesktop(dir)
	if err != nil {
		t.Fatal(err)
	}
	win, release, err := app.window()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	tt := ui.NewTester(win.Show, 1180, 780)
	tt.SetReduceMotion(true)
	t.Cleanup(tt.Close)
	t.Cleanup(func() {
		if writes := tt.OwnedWrites(); len(writes) != 0 {
			t.Error(writes)
		}
	})
	return &settingsTester{tt, t, win, dir}
}
func (s *settingsTester) click(names ...string) {
	s.t.Helper()
	for _, name := range names {
		if err := s.Click(name); err != nil {
			s.t.Fatal(name, err)
		}
		s.Advance(time.Second)
	}
}
func (s *settingsTester) input(name, value string) {
	s.t.Helper()
	s.click(name)
	s.Key(ui.Cmd, ui.KeyA)
	s.Type(value)
	s.Advance(time.Second)
}
func (s *settingsTester) number(name, value string) {
	s.t.Helper()
	s.ClickAt(s.point(ui.RoleTextField, name))
	s.Key(ui.Cmd, ui.KeyA)
	s.Type(value)
	s.Advance(time.Second)
}
func (s *settingsTester) point(role ui.AccessRole, title string) ui.Point {
	s.t.Helper()
	r, ok := s.AccessByRole(role, title)
	if !ok || r.Bounds.H == 0 {
		s.t.Fatalf("找不到 %s %v, %v", title, r, s.Texts())
	}
	return r.Bounds.Center()
}
func (s *settingsTester) menu(id p.ID) []m.Item {
	s.t.Helper()
	v := s.win.Current.Stage().View
	list, err := s.win.Menus.Resolve(s.t.Context(), id, v.Invocation("menu"), s.win.Options.Menus)
	if err != nil {
		s.t.Fatal(err)
	}
	return list
}

func TestCommandDragToNestedMenu(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "菜单栏", "新建顶层菜单")
	s.input("菜单标题", "我的菜单")
	s.click("添加子菜单")
	s.input("菜单标题", "常用图形")
	s.input("搜索菜单命令", "创建节点")
	s.Drag(s.point(ui.RoleListItem, "创建节点"), s.point(ui.RoleTreeItem, "常用图形"))
	s.Advance(time.Second)
	s.input("菜单标题", "插入卡片")
	s.input("初始文字", "一张卡片")
	s.click("选择图标")
	s.ClickAt(s.point(ui.RoleListItem, "file"))
	s.Advance(time.Second)
	s.click("应用设置")
	verify := func(s *settingsTester) {
		t.Helper()
		bar := s.menu(s.win.Setup.Bar)
		root := bar[len(bar)-1]
		if root.Title != "我的菜单" || len(root.Children) != 1 || root.Children[0].Title != "常用图形" || len(root.Children[0].Children) != 1 {
			t.Fatalf("树结构错误 %+v · %v", root, s.Texts())
		}
		cmd := root.Children[0].Children[0]
		if cmd.Title != "插入卡片" || cmd.Command != "prg:object.create" || cmd.Args["text"] != "一张卡片" || cmd.Icon != "file" {
			t.Fatalf("命令参数错误 %+v", cmd)
		}
	}
	verify(s)
	s.click("我的菜单")
	if err := s.Hover("常用图形"); err != nil {
		t.Fatal(err)
	}
	s.Advance(time.Second)
	s.click("插入卡片")
	v := s.win.Current.Stage().View
	if v.Doc.Len() != 1 || len(v.Selected()) != 1 {
		t.Fatal(v.Doc.Len(), s.Texts())
	}
	card, _ := v.Doc.Get(v.Selected()[0])
	if card.Properties.String("text") != "一张卡片" {
		t.Fatal(card.Properties)
	}
	again := settingsWindow(t, s.dir)
	verify(again)
	again.click("设置", "菜单栏", "全部折叠")
	again.ClickAt(again.point(ui.RoleTreeItem, "我的菜单"))
	again.click("隐藏「我的菜单」", "应用设置")
	if slices.Contains(again.Texts(), "我的菜单") {
		t.Fatal("hidden menu still present")
	}
	again.click("设置", "菜单栏", "全部折叠", "显示「我的菜单」", "应用设置")
	verify(again)
}

func TestMenuTreeDragMoveAndRestore(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "菜单栏")
	s.input("搜索菜单命令", "创建节点")
	point := s.point(ui.RoleTreeItem, "从本地打开")
	point.Y -= 11
	s.Drag(s.point(ui.RoleListItem, "创建节点"), point)
	s.Advance(time.Second)
	s.input("菜单标题", "快捷新建")
	s.click("上移", "全部折叠")
	top := s.point(ui.RoleTreeItem, "文件")
	top.Y -= 12
	s.Drag(s.point(ui.RoleTreeItem, "编辑"), top)
	s.Advance(time.Second)
	s.click("应用设置")
	bar := s.menu(s.win.Setup.Bar)
	if len(bar) != 4 || bar[0].Title != "编辑" || bar[1].Title != "文件" || bar[1].Children[0].Title != "快捷新建" {
		t.Fatalf("移动后的首项 %+v", bar[0])
	}
	s.click("设置", "菜单栏", "全部折叠")
	s.ClickAt(s.point(ui.RoleTreeItem, "文件"))
	s.Key(0, ui.KeyRight)
	s.Advance(time.Second)
	s.Drag(s.point(ui.RoleTreeItem, "快捷新建"), s.point(ui.RoleTreeItem, "编辑"))
	s.Advance(time.Second)
	s.click("上移", "应用设置")
	bar = s.menu(s.win.Setup.Bar)
	edited := bar[0].Children
	if len(bar) != 4 || edited[len(edited)-2].Title != "快捷新建" {
		t.Fatalf("跨层移动错误 %+v", edited)
	}
	s.click("设置", "菜单栏", "重置当前菜单", "确认重置", "应用设置")
	bar = s.menu(s.win.Setup.Bar)
	if bar[0].Title != "文件" {
		t.Fatal("未恢复顶层菜单顺序")
	}
	for _, menu := range bar {
		for _, item := range menu.Children {
			if item.Title == "快捷新建" {
				t.Fatal("reset failed")
			}
		}
	}
}

func TestMenuArgumentsAndContext(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "右键菜单")
	s.input("搜索菜单命令", "设置颜色")
	for _, choice := range []struct{ name, hex string }{{"青色标注", "#22b4aa"}, {"红色标注", "#ff5533"}} {
		insert := s.point(ui.RoleTreeItem, "剪贴板与历史")
		insert.Y -= 13
		s.Drag(s.point(ui.RoleListItem, "设置颜色"), insert)
		s.Advance(time.Second)
		s.input("菜单标题", choice.name)
		s.input("填充颜色色值", choice.hex)
	}
	s.click("应用设置")
	stage := s.win.Current.Stage()
	pos := stage.Canvas.Bounds().Center()
	s.ClickAt(pos)
	s.ClickCount(pos, 2)
	s.Type("颜色")
	s.Key(0, ui.KeyEnter)
	v := stage.View
	if len(v.Selected()) != 1 {
		t.Fatal(v.Doc.Len(), s.Texts())
	}
	nodeID := v.Selected()[0]
	for _, choice := range []struct{ name, hex string }{{"青色标注", "#22b4aa"}, {"红色标注", "#ff5533"}} {
		s.RightClickAt(pos)
		s.Advance(time.Second)
		s.click(choice.name)
		node, _ := v.Doc.Get(nodeID)
		if got := node.Properties.String("color"); got != choice.hex {
			t.Error(got, choice.name, s.Texts())
		}
	}
	s.click("设置", "右键菜单")
	s.ClickAt(s.point(ui.RoleTreeItem, "红色标注"))
	s.click("移除入口", "应用设置")
	popup := s.menu(s.win.Setup.Popup)
	if popup[0].Title != "青色标注" || popup[0].Args["color"] != "#22b4aa" {
		t.Fatal(popup[0])
	}
}

func TestGroupMenuEditing(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "右键菜单", "添加命令组")
	s.input("菜单标题", "常用工具")
	s.click("布局方式", "网格图标")
	s.number("网格列数", "2")
	for _, name := range []string{"创建节点", "新建工程"} {
		s.input("搜索菜单命令", name)
		s.Drag(s.point(ui.RoleListItem, name), s.point(ui.RoleTreeItem, "常用工具"))
		s.Advance(time.Second)
		s.input("菜单标题", "快捷"+name)
	}
	s.click("应用设置")
	again := settingsWindow(t, s.dir)
	items := again.menu(again.win.Setup.Popup)
	group := items[len(items)-1]
	if group.Title != "常用工具" || group.Layout != "grid" || group.Columns != 2 || len(group.Children) != 2 {
		t.Fatal(group)
	}
	stage := again.win.Current.Stage()
	at := stage.Canvas.Bounds().Center()
	again.RightClickAt(at)
	again.Advance(time.Second)
	left, right := again.point(ui.RoleMenuItem, "快捷创建节点"), again.point(ui.RoleMenuItem, "快捷新建工程")
	if left.X >= right.X || left.Y != right.Y {
		t.Fatal("网格没有并排显示", left, right)
	}
	again.ClickAt(left)
	if stage.View.Doc.Len() != 1 {
		t.Fatal(again.Texts())
	}
}

func TestKeyboardContextAndPalette(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	stage := s.win.Current.Stage()
	center := stage.Canvas.Bounds().Center()
	s.ClickAt(center)
	s.ClickCount(center, 2)
	s.Type("标记")
	s.Key(0, ui.KeyEnter)
	v := stage.View
	id := v.Selected()[0]
	s.Key(ui.Shift, ui.KeyF10)
	s.Advance(time.Second)
	s.ClickAt(s.point(ui.RoleMenuItem, "蓝色"))
	node, _ := v.Doc.Get(id)
	if node.Properties.String("color") != "#89b4fa" || s.HasExactText("对象属性") {
		t.Fatal(node.Properties, s.Texts())
	}
	s.Key(0, ui.KeyContextMenu)
	s.Advance(time.Second)
	s.Key(0, ui.KeyDown)
	s.Key(0, ui.KeyDown)
	s.Key(0, ui.KeyRight)
	s.Key(0, ui.KeyEnter)
	node, _ = v.Doc.Get(id)
	if node.Properties.String("color") != "#fab387" {
		t.Fatal("方向键没有选中第二种颜色", node.Properties, s.Texts())
	}
	s.Key(ui.Cmd, ui.KeyZ)
	node, _ = v.Doc.Get(id)
	if node.Properties.String("color") != "#89b4fa" {
		t.Fatal("颜色未独立撤销", node.Properties)
	}
	s.RightClickAt(center)
	s.Advance(time.Second)
	if err := s.Hover("图形"); err != nil {
		t.Fatal(err)
	}
	s.Advance(time.Second)
	if !s.HasExactText("切换自动宽度") {
		t.Fatal(s.Texts())
	}
	s.Key(0, ui.KeyEscape)
	s.Key(0, ui.KeyEscape)
	if s.HasExactText("对象属性") || len(v.Selected()) != 1 {
		t.Fatal(s.Texts())
	}
}

func TestCreatePieFromSettings(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "饼盘", "新建饼盘")
	s.input("饼盘名称", "笔记快捷操作")
	s.input("饼盘触发键", "r")
	s.input("搜索菜单命令", "创建节点")
	slot, ok := s.Find("3 · 空槽")
	if !ok {
		t.Fatal(s.Texts())
	}
	s.Drag(s.point(ui.RoleListItem, "创建节点"), slot.Center())
	s.Advance(time.Second)
	s.input("菜单标题", "新建笔记")
	s.input("初始文字", "笔记")
	s.click("应用设置")
	again := settingsWindow(t, s.dir)
	stage := again.win.Current.Stage()
	center := stage.Canvas.Bounds().Center()
	again.ClickAt(center)
	again.KeyPress(0, ui.KeyR)
	again.Advance(time.Second)
	if !again.HasExactText("新建笔记") {
		t.Fatal(again.Texts(), again.win.Options.Menus)
	}
	again.MoveTo(ui.Point{X: center.X + 120, Y: center.Y})
	again.KeyRelease(0, ui.KeyQ)
	if stage.View.Doc.Len() != 0 {
		t.Fatal("wrong release")
	}
	again.KeyRelease(0, ui.KeyR)
	if stage.View.Doc.Len() != 1 {
		t.Fatal("release did not create node", again.Texts())
	}
	node, _ := stage.View.Doc.Get(stage.View.Selected()[0])
	if node.Properties.String("text") != "笔记" {
		t.Fatal(node.Properties)
	}
}

func TestKeyEditorChangesOnlySelectedBinding(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "快捷键")
	s.input("搜索快捷键", "新建工程")
	s.ClickAt(s.point(ui.RoleListItem, "新建工程"))
	s.click("录制快捷键")
	s.Key(ui.Alt, ui.KeyJ)
	s.click("应用设置")
	again := settingsWindow(t, s.dir)
	stage := again.win.Current.Stage()
	again.ClickAt(stage.Canvas.Bounds().Center())
	again.Key(ui.Cmd, ui.KeyN)
	if len(again.win.Tabs) != 1 {
		t.Fatal("original key still active", again.win.Options.Keys)
	}
	again.Key(ui.Alt, ui.KeyJ)
	if len(again.win.Tabs) != 2 {
		t.Fatal("new key inactive", again.win.Options.Keys, again.Texts())
	}
	again.click("设置", "快捷键")
	again.input("搜索快捷键", "alt+j")
	again.ClickAt(again.point(ui.RoleListItem, "新建工程"))
	again.click("恢复默认绑定", "应用设置")
	again.ClickAt(again.win.Current.Stage().Canvas.Bounds().Center())
	again.Key(ui.Cmd, ui.KeyN)
	if len(again.win.Tabs) != 3 {
		t.Fatal("default binding not restored")
	}
}

func TestRecordSequenceAndBackquote(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "快捷键")
	s.input("搜索快捷键", "新建工程")
	s.ClickAt(s.point(ui.RoleListItem, "新建工程"))
	s.click("录制序列")
	s.KeyPress(0, ui.KeyT)
	s.KeyRepeat(0, ui.KeyT)
	s.KeyRelease(0, ui.KeyT)
	s.Key(0, ui.KeyT)
	s.Key(0, ui.KeyT)
	s.Key(0, ui.KeyEnter)
	if !s.HasExactText("T → T → T") {
		t.Fatal(s.Texts())
	}
	s.click("应用设置")
	again := settingsWindow(t, s.dir)
	st := again.win.Current.Stage()
	at := st.Canvas.Bounds().Center()
	again.ClickAt(at)
	again.KeyPress(0, ui.KeyBackquote)
	again.ClickCount(at, 2)
	again.KeyRelease(0, ui.KeyBackquote)
	if len(st.View.Selected()) != 1 {
		t.Fatal(again.Texts())
	}
	o, _ := st.View.Doc.Get(st.View.Selected()[0])
	if o.Type != "prg:node.point" || st.View.Editing != "" {
		t.Fatal(o.Type, again.Texts())
	}
	for range 3 {
		again.Key(0, ui.KeyT)
	}
	if len(again.win.Tabs) != 2 {
		t.Fatal(again.win.Options.Keys)
	}
}

func TestCanvasSettingsAndPresetValidation(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	s.click("设置", "背景与网格", "点阵背景", "创建", "文本节点")
	s.number("字号", "48")
	s.click("取消")
	if !s.win.Current.Stage().Grid || len(s.win.Options.PresetDefaults) != 0 {
		t.Fatal("取消后修改生效")
	}
	s.click("设置", "背景与网格", "点阵背景", "缩放与平移")
	s.number("每格缩放比例（%）", "36")
	s.click("文字编辑", "按 Tab", "插入制表符", "创建", "文本节点")
	s.number("字号", "44")
	s.input("颜色色值", "#123")
	s.click("应用设置")
	if !s.HasExactText("操作提示") || !s.win.Current.Stage().Grid || len(s.win.Options.PresetDefaults) != 0 {
		t.Fatal("非法参数覆盖了旧配置", s.Texts())
	}
	s.click("关闭")
	s.input("颜色色值", "#123456")
	s.click("应用设置")
	for _, client := range []*settingsTester{s, settingsWindow(t, s.dir)} {
		stage := client.win.Current.Stage()
		v := stage.View
		if stage.Grid || math.Abs(v.Camera.Step-1.36) > 1e-9 || !v.Behavior.TabIndent {
			t.Fatal("工作台未应用设置", stage.Grid, v.Camera.Step, v.Behavior)
		}
		at := stage.Canvas.Bounds().Center()
		client.ClickAt(at)
		client.ClickCount(at, 2)
		client.Type("输入")
		client.Key(0, ui.KeyTab)
		client.Type("文字")
		client.Key(0, ui.KeyEnter)
		if v.Doc.Len() != 1 || len(v.Selected()) != 1 {
			t.Fatal(v.Doc.Len(), client.Texts())
		}
		node, _ := v.Doc.Get(v.Selected()[0])
		if node.Properties.String("text") != "输入\t文字" || node.Properties.Number("fontSize", 0) != 44 || node.Properties.String("color") != "#123456" {
			t.Fatal(node.Properties)
		}
	}
}

func TestEditShortcutsAndGroupSettings(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	stage := s.win.Current.Stage()
	at := stage.Canvas.Bounds().Center()
	s.ClickCount(at, 2)
	s.Type("保留文字")
	s.Key(0, ui.KeyEscape)
	v := stage.View
	id := v.Selected()[0]
	if node, _ := v.Doc.Get(id); node.Properties.String("text") != "保留文字" || v.Editing != "" {
		t.Fatal("Esc 没有保留文字并结束编辑", node, v.Editing)
	}
	s.click("设置", "文字编辑", "换行按键", "Enter", "应用设置")
	if !s.HasExactText("操作提示") || v.Behavior.LineBreakKey != "" {
		t.Fatal("换行和提交键冲突", s.Texts())
	}
	s.click("关闭", "提交按键", "Alt+Enter", "文本节点按 Esc", "取消输入", "分组", "缩小后的分组标题", "左上方标签", "显示大标题时隐藏组内对象", "应用设置")
	again := settingsWindow(t, s.dir)
	stage = again.win.Current.Stage()
	v = stage.View
	if !stage.Style.HideGroupContents || stage.Style.GroupTitles != "top" || !v.Behavior.EscapeCancels {
		t.Fatal(stage.Style, v.Behavior)
	}
	at = stage.Canvas.Bounds().Center()
	again.ClickCount(at, 2)
	again.Type("甲")
	again.Key(0, ui.KeyEnter)
	again.Type("乙")
	again.Key(ui.Alt, ui.KeyEnter)
	id = v.Selected()[0]
	if node, _ := v.Doc.Get(id); node.Properties.String("text") != "甲\n乙" || v.Editing != "" {
		t.Fatal("自定义按键没有生效", node, v.Behavior)
	}
	again.ClickCount(at, 2)
	again.Type("放弃")
	again.Key(0, ui.KeyEscape)
	if node, _ := v.Doc.Get(id); node.Properties.String("text") != "甲\n乙" || v.Editing != "" {
		t.Fatal("取消输入失败", node, v.Editing)
	}
}

func TestContextStyleAndPortGrids(t *testing.T) {
	s := settingsWindow(t, t.TempDir())
	stage := s.win.Current.Stage()
	v := stage.View
	center := stage.Canvas.Bounds().Center()
	a, b := center, center
	a.X -= 210
	b.X += 210
	b.Y += 80
	var nodes []string
	for _, at := range []ui.Point{a, b} {
		s.ClickCount(at, 2)
		s.Type("节点")
		s.Key(0, ui.KeyEnter)
		nodes = append(nodes, v.Selected()[0])
	}
	s.PressButton(a, 1, 1)
	s.MoveTo(b)
	s.ReleaseButton(b, 1)
	all := v.Doc.Snapshot().Objects
	if len(all) != 3 {
		t.Fatal(all)
	}
	edge := all[2].ID
	popup := func(ids ...string) {
		t.Helper()
		v.Select(ids...)
		stage.Refresh(nil)
		stage.Canvas.Focus()
		s.Key(ui.Shift, ui.KeyF10)
		s.Advance(time.Second)
	}
	property := func(id, key string) string { node, _ := v.Doc.Get(id); return node.Properties.String(key) }
	popup(edge)
	up := s.point(ui.RoleMenuItem, "起点向上")
	left := s.point(ui.RoleMenuItem, "起点向左")
	right := s.point(ui.RoleMenuItem, "起点向右")
	target := s.point(ui.RoleMenuItem, "终点向上")
	if left.X >= up.X || right.X <= up.X || up.Y >= left.Y || left.Y != right.Y || target.X <= right.X || target.Y != up.Y {
		t.Fatal("端点网格", up, left, right, target)
	}
	s.ClickAt(up)
	s.Advance(time.Second)
	if property(edge, "sourcePort") != "up" {
		t.Fatal("起点位置未变", s.Texts())
	}
	for _, key := range []ui.Key{ui.KeyE, ui.KeyT, ui.Key2} {
		s.Key(0, key)
	}
	if property(edge, "targetPort") != "down" || property(edge, "sourcePort") != "up" {
		t.Fatal("E T 2 未单独修改终点", v.Keys.Trace)
	}
	for _, choice := range []struct{ group, option, field, value string }{
		{"线条类型", "双实线", "lineType", "double"},
		{"箭头类型", "实心三角", "arrowType", "filled-triangle"},
	} {
		popup(edge, nodes[0])
		if err := s.Hover(choice.group); err != nil {
			t.Fatal(err, s.Texts())
		}
		s.Advance(time.Second)
		s.click(choice.option)
		if property(edge, choice.field) != choice.value || property(nodes[0], choice.field) != "" {
			t.Fatal(choice, s.Texts())
		}
	}
	popup(nodes...)
	s.ClickAt(s.point(ui.RoleMenuItem, "顶对齐"))
	if v.Scene.Bounds(nodes[0])[1] != v.Scene.Bounds(nodes[1])[1] {
		t.Fatal("未对齐")
	}
	s.Key(ui.Cmd, ui.KeyZ)
	if v.Scene.Bounds(nodes[0])[1] == v.Scene.Bounds(nodes[1])[1] {
		t.Fatal("未撤销对齐")
	}
	for _, want := range []float64{45, 64} {
		popup(nodes[1])
		s.ClickAt(s.point(ui.RoleMenuItem, "放大字体"))
		n, _ := v.Doc.Get(nodes[1])
		if n.Properties.Number("fontSize", 0) != want || n.Bounds.Center().X != all[1].Bounds.Center().X {
			t.Fatal(n, want)
		}
	}
	popup(nodes[0], edge)
	if err := s.Hover("文本节点边框样式"); err != nil {
		t.Fatal(err)
	}
	s.Advance(time.Second)
	s.click("虚线")
	if property(nodes[0], "borderStyle") != "dashed" || property(edge, "borderStyle") != "" {
		t.Fatal("混选边框样式")
	}
}
