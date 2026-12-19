package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func center(b ui.Rect) ui.Point {
	return ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

func TestStressControls(t *testing.T) {
	v := newPreview()
	tt := ui.NewTester(v.view, 760, 480)
	defer tt.Close()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	click("1 千")
	tt.Advance(time.Second)
	if v.graph == nil || v.graph.visibleNodes != 1000 || v.graph.visibleEdges != 2000 || !tt.HasText("帧/秒") {
		t.Fatalf("bad full view %q", tt.Texts())
	}
	click("局部")
	click("100 万")
	tt.Advance(time.Second)
	if len(v.graph.items) != 1_000_000 || v.graph.visibleNodes == 0 || v.graph.visibleNodes >= 1000 || v.graph.visibleEdges <= v.graph.visibleNodes {
		t.Fatalf("bad local view %q", tt.Texts())
	}
	click("暂停")
	tt.Advance(time.Second)
	if tt.FrameRequested() || !tt.HasText("已暂停") {
		t.Fatalf("pause did not settle %q", tt.Texts())
	}
	click("继续")
	if !tt.FrameRequested() {
		t.Fatal("resume failed")
	}
	click("示例")
	tt.Advance(time.Second)
	if v.graph != nil || tt.FrameRequested() {
		t.Fatal("stress graph still active")
	}
	point := center(v.labels[0].box)
	tt.ClickAt(point)
	tt.ClickCount(point, 2)
	if !tt.Focused("节点文字输入框") {
		t.Fatalf("input was not restored: selected=%d bounds=%+v node=%+v input=%+v focus=%v texts=%q", v.selected, v.canvas.Bounds(), v.labels[0].box, v.field.Bounds(), v.field.Focused(), tt.Texts())
	}
}

func TestChineseEdit(t *testing.T) {
	v := newPreview()
	tt := ui.NewTester(v.view, 1120, 720)
	defer tt.Close()
	tt.SetScale(1.25)
	before := v.labels[1]
	tt.ClickCount(center(before.box), 2)
	if !tt.Focused("节点文字输入框") {
		t.Fatal("double click did not focus the native input")
	}
	tt.Compose("zhong", 5)
	if v.labels[1].text != before.text {
		t.Fatalf("preedit reached the canvas: %q", v.labels[1].text)
	}
	caret, ok := tt.TextCaret()
	bounds := v.field.Bounds()
	if !ok || caret.H <= 0 || caret.X < bounds.X || caret.Y < bounds.Y || caret.X+caret.W > bounds.X+bounds.W || caret.Y+caret.H > bounds.Y+bounds.H {
		t.Fatalf("IME caret %+v, active %v, outside input %+v", caret, ok, bounds)
	}
	tt.Type("中文 Graph")
	tt.Key(0, ui.KeyEnter)
	if v.labels[1].text != "中文 Graph" || v.labels[1].box.W <= before.box.W {
		t.Fatalf("committed label %q, width %.2f", v.labels[1].text, v.labels[1].box.W)
	}
	if v.labels[0].text != "项目规划" {
		t.Fatal("editing changed another label")
	}
	tt.ClickCount(center(v.labels[2].box), 2)
	tt.Type("用户调研")
	tt.ClickAt(center(v.labels[0].box))
	if v.labels[2].text != "用户调研" || v.name.Peek() != "项目规划" {
		t.Fatalf("focus change wrote to the wrong label: %q, %q", v.labels[2].text, v.name.Peek())
	}
}

func TestPreview(t *testing.T) {
	v := newPreview()
	tt := ui.NewTester(v.view, 760, 480)
	defer tt.Close()
	p := center(v.labels[1].box)
	end := ui.Point{X: p.X + 32, Y: p.Y - 20}
	tt.Drag(p, end)
	if got := center(v.labels[1].box); math.Abs(float64(got.X-end.X))+math.Abs(float64(got.Y-end.Y)) > 0.1 {
		t.Fatalf("drag ended at %v, want %v", got, end)
	}
	if err := tt.Click("批量折线"); err != nil {
		t.Fatal(err)
	}
	if len(v.points) == 0 {
		t.Fatal("missing polyline after changing the mode")
	}
	if err := tt.Click("复位"); err != nil {
		t.Fatal(err)
	}
	tt.Wheel(p, 0, -1, false, 0)
	tt.Advance(time.Second)
	if got := center(v.labels[1].box); math.Abs(float64(got.X-p.X))+math.Abs(float64(got.Y-p.Y)) > 0.1 || v.zoom.value <= 0 {
		t.Fatalf("anchor %v moved to %v at log zoom %f", p, got, v.zoom.value)
	}
	before := tt.Stats()
	tt.Advance(time.Second)
	if tt.Stats().Frames != before.Frames || tt.FrameRequested() {
		t.Fatal("idle canvas kept drawing")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestZoomRetarget(t *testing.T) {
	start := time.Unix(1, 0)
	var reference [2]float64
	for _, hz := range []int{60, 120, 240} {
		var c camera
		c.aim(120, -80, 3)
		c.advance(start, false)
		for step := 0; step < 2; step++ {
			if step == 1 {
				c.aim(-75, 140, -5)
			}
			x, y := (c.anchorX-c.x)/math.Exp(c.value), (c.anchorY-c.y)/math.Exp(c.value)
			for i := 1; i <= hz/10; i++ {
				now := start.Add(time.Duration(step)*100*time.Millisecond + time.Duration(i)*time.Second/time.Duration(hz))
				c.advance(now, false)
				drift := math.Hypot(c.x+x*math.Exp(c.value)-c.anchorX, c.y+y*math.Exp(c.value)-c.anchorY)
				if drift > 1e-9 {
					t.Fatalf("%d Hz anchor drift %.12f DIP", hz, drift)
				}
			}
			if hz == 60 {
				reference[step] = c.value
			}
			if math.Abs(c.value-reference[step]) > 1e-9 {
				t.Fatalf("%d Hz zoom differs at step %d", hz, step)
			}
		}
		if c.advance(start.Add(2*time.Second), false) || c.value != c.target {
			t.Fatal("zoom failed to settle after pause")
		}
	}
}
