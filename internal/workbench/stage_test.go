package workbench_test

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

func TestNativePrefixDeadline(t *testing.T) {
	c := new(e.Catalog)
	stop, err := objects.Register(c)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	create := p.Action{Command: "prg:object.create", Args: p.Args{"text": "短序列"}}
	if err := v.Bind([]p.Binding{{Key: "x", Action: create}, {Key: "x y", Action: create}}, 500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	stage := w.NewStage(v, func(err error) { t.Error(err) })
	tt := ui.NewTester(stage.Show, 640, 480)
	defer tt.Close()
	tt.ClickAt(ui.Point{X: 200, Y: 100})
	tt.Key(0, ui.KeyX)
	tt.Advance(200 * time.Millisecond)
	if v.Doc.Len() != 0 || len(v.Keys.Pending) == 0 {
		t.Fatal("short sequence executed too soon")
	}
	tt.Advance(500 * time.Millisecond)
	if v.Doc.Len() != 1 || len(v.Keys.Pending) != 0 {
		t.Fatal("short sequence missed deadline")
	}
	tt.Key(0, ui.KeyX)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if v.Doc.Len() != 1 {
		t.Fatal("stale timer fired after Escape")
	}
}

func TestWheelAfterIdle(t *testing.T) {
	c := new(e.Catalog)
	stop, err := objects.Register(c)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	stop, err = presentation.Register(c)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	stage := w.NewStage(v, func(err error) { t.Error(err) })
	tt := ui.NewTester(stage.Show, 900, 600)
	defer tt.Close()
	anchor := g.Point{X: 175, Y: 120}
	for _, dy := range []float32{-1, 1} {
		tt.Advance(5 * time.Second)
		world := v.Camera.World(anchor)
		start := v.Camera.Zoom()
		tt.Wheel(ui.Point{X: 175, Y: 120}, 0, dy, false, 0)
		if !v.Camera.Moving() {
			t.Fatal("wheel skipped animation", v.Camera.Zoom())
		}
		tt.Advance(40 * time.Millisecond)
		middle := v.Camera.Zoom()
		if !v.Camera.Moving() || middle == start {
			t.Fatal("no intermediate frame", middle, start)
		}
		tt.Advance(time.Second)
		end := v.Camera.Zoom()
		if v.Camera.Moving() || (middle-start)*(end-middle) <= 0 || v.Camera.Screen(world).Sub(anchor).Length() > 1e-4 {
			t.Fatal(start, middle, end, v.Camera.Screen(world))
		}
	}
}

func TestNativeRightDragPath(t *testing.T) {
	c := new(e.Catalog)
	for _, register := range []func(*e.Catalog) (p.Release, error){objects.Register, presentation.Register} {
		stop, err := register(c)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(stop)
	}
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	stage := w.NewStage(v, func(err error) { t.Error(err) })
	tt := ui.NewTester(stage.Show, 900, 600)
	defer tt.Close()
	a, b := ui.Point{X: 230, Y: 260}, ui.Point{X: 640, Y: 260}
	for _, pos := range []ui.Point{a, b} {
		tt.ClickCount(pos, 2)
		tt.Type("节点")
		tt.Key(0, ui.KeyEnter)
	}
	tt.PressButton(a, 1, 1)
	tt.MoveTo(ui.Point{X: a.X, Y: 100})
	tt.MoveTo(ui.Point{X: b.X, Y: 100})
	tt.MoveTo(b)
	plan, err := v.Preview()
	if err != nil || plan == nil || plan.Anchors.String("sourcePort") != "up" || plan.Anchors.String("targetPort") != "up" {
		t.Fatal("preview", plan, err)
	}
	tt.ReleaseButton(b, 1)
	all := v.Doc.Snapshot().Objects
	if len(all) != 3 || all[2].Properties.String("targetPort") != "up" || all[2].Properties.String("sourcePort") != "up" {
		t.Fatal("right drag", all)
	}
}

func TestNativeStage(t *testing.T) {
	c := new(e.Catalog)
	unload, err := objects.Register(c)
	if err != nil {
		t.Fatal(err)
	}
	defer unload()
	stop, err := presentation.Register(c)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	if err := v.Bind(nil, time.Second); err != nil {
		t.Fatal(err)
	}
	stage := w.NewStage(v, func(err error) { t.Error(err) })
	tt := ui.NewTester(stage.Show, 900, 600)
	defer tt.Close()
	tt.SetScale(1.25)
	a := ui.Point{X: 240, Y: 190}
	tt.ClickCount(a, 2)
	if !tt.Focused("编辑对象文字") {
		t.Fatalf("input focus: %q %v %v", v.Editing, stage.Canvas.Bounds(), tt.Texts())
	}
	tt.Compose("zhong", 5)
	if v.Text() != "" {
		t.Fatal("preedit reached model")
	}
	caret, ok := tt.TextCaret()
	box := stage.Input.Bounds()
	if !ok || caret.X < box.X || caret.Y < box.Y || caret.Y > box.Y+box.H {
		t.Fatal(caret, box)
	}
	tt.Type("中文图谱")
	tt.Key(0, ui.KeyEnter)
	if v.Doc.Len() != 1 || v.Doc.Snapshot().Objects[0].Properties.String("text") != "中文图谱" || !stage.Canvas.Focused() {
		t.Fatal("commit", v.Doc.Snapshot(), stage.Canvas.Focused())
	}
	for range 3 {
		tt.KeyPress(0, ui.KeyT)
		tt.KeyRelease(0, ui.KeyT)
	}
	if v.Doc.Snapshot().Objects[0].Properties.Number("width", 0) == 0 {
		t.Fatal("TTT", ui.KeyT, v.Keys.Trace)
	}
	b := ui.Point{X: 750, Y: 425}
	tt.PressButton(a, 1, 1)
	tt.MoveTo(b)
	tt.ReleaseButton(b, 1)
	if v.Doc.Len() != 3 || !tt.Focused("编辑对象文字") {
		t.Fatal("right drag", v.Doc.Len(), v.Editing)
	}
	tt.Type("方向")
	tt.ClickAt(a)
	if v.Doc.Snapshot().Objects[1].Properties.String("text") != "方向" {
		t.Fatal("blur commit")
	}
	tt.ClickCount(a, 2)
	tt.Type("主题🌱新分支")
	stage.Input.SetTextSelection(3, 3)
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	items := v.Doc.Snapshot().Objects
	if len(items) != 5 || items[0].Properties.String("text") != "主题🌱" || items[3].Properties.String("text") != "新分支" || items[4].Ends[0] != items[0].ID || items[4].Ends[1] != items[3].ID || v.Editing != items[3].ID || !tt.Focused("编辑对象文字") {
		t.Fatal("tab", v.Editing, items)
	}
	tt.Type("一")
	if stage.Text.Peek() != "新分支一" {
		t.Fatal("continuing edit", stage.Text.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if !v.Doc.History(false) || v.Doc.Len() != 3 || v.Doc.Snapshot().Objects[0].Properties.String("text") != "中文图谱" {
		t.Fatal("split should undo in one step")
	}
}
