package objects_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphif/project-graph/builtin/objects"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func shortcutScene(t *testing.T) (*e.View, []string, func(string)) {
	t.Helper()
	v := newView(t)
	v.KeyboardOnly = true
	var ids []string
	for i, label := range []string{"甲😀", "乙", "丙"} {
		if err := v.Press(t.Context(), g.Point{X: float64(300*i + 100), Y: float64(120 + i*40)}, 0, 2, false); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, v.Editing)
		if err := v.CommitText(label); err != nil {
			t.Fatal(err)
		}
	}
	v.Select(ids...)
	return v, ids, func(seq string) {
		t.Helper()
		for _, key := range strings.Fields(seq) {
			for _, down := range []bool{true, false} {
				if err := v.Key(t.Context(), key, down, time.Now()); err != nil {
					t.Fatalf("%s: %v", seq, err)
				}
			}
		}
	}
}

func TestMasterNavigationAndConnections(t *testing.T) {
	v, ids, key := shortcutScene(t)
	key("- - r i g h t")
	if v.Doc.Len() != 5 {
		t.Fatal(v.Doc.Len())
	}
	v.Select(ids[0])
	key("mod+w")
	if !slices.Equal(v.Selected(), ids[1:2]) {
		t.Fatal(v.Selected())
	}
	key("e mod+w")
	edge := v.Selected()[0]
	if v.Scene.Get(edge).Object.Type != objects.Line {
		t.Fatal(v.Selected())
	}
	key("e t a")
	if v.Scene.Get(edge).Object.Type != objects.Arc {
		t.Fatal("arc")
	}
	key("mod+shift+w")
	key("shift+right")
	if !v.Selection[ids[1]] || !v.Selection[ids[2]] {
		t.Fatal(v.Selected())
	}
	v.Select(ids...)
	revision := v.Doc.Revision()
	key("- - a l l")
	key("- - a l l")
	if v.Doc.Len() != 9 || v.Doc.Revision() != revision+1 {
		t.Fatal(v.Doc.Len(), v.Doc.Revision())
	}
	key("mod+z")
	if v.Doc.Len() != 5 {
		t.Fatal("batch undo")
	}
	v.Select(ids[0])
	key("a a")
	key("tab")
	if v.Editing == "" || v.Scene.Get(v.Editing).Bounds[0] >= v.Scene.Get(ids[0]).Bounds[0] {
		t.Fatal("left child", v.Editing, v.Direction)
	}
}

func TestMasterGraftAndDetach(t *testing.T) {
	v, ids, key := shortcutScene(t)
	v.Select(ids[0], ids[2])
	key("- - r i g h t")
	v.Select(ids[1])
	key("q e")
	if v.Doc.Len() != 5 || len(v.Doc.Related(ids[1])) != 2 {
		t.Fatal(v.Doc.Snapshot())
	}
	key("q r")
	if v.Doc.Len() != 4 || len(v.Doc.Related(ids[1])) != 0 {
		t.Fatal(v.Doc.Snapshot())
	}
	v.Select(ids[0])
	key("mod+w")
	if !v.Selection[ids[2]] {
		t.Fatal(v.Selected())
	}
	key("mod+z")
	if len(v.Doc.Related(ids[1])) != 2 {
		t.Fatal("detach undo")
	}
}

func TestMasterTextAndLayout(t *testing.T) {
	v, ids, key := shortcutScene(t)
	key("7 9 8")
	key("4 5 6")
	a, b := v.Scene.Get(ids[0]).Bounds, v.Scene.Get(ids[1]).Bounds
	if a[2] != b[2] || a[0]+a[2] != b[0] {
		t.Fatal(a, b)
	}
	key("; r e d")
	key("alt+shift+home")
	if color := v.Scene.Get(ids[0]).Object.Properties.String("color"); color != "#9aef44" {
		t.Fatal(color)
	}
	v.Select(ids[0])
	key("mod+delete")
	if v.Doc.Len() != 4 || v.Scene.Get(ids[0]).Object.Properties.String("text") != "甲" {
		t.Fatal(v.Doc.Snapshot())
	}
	key("mod+z")
	v.Select(ids...)
	key("- - r i g h t")
	v.Select(ids[:2]...)
	key("r u a")
	if v.Doc.Len() != 3 || v.Scene.Get(ids[0]).Object.Properties.String("text") != "甲😀\n乙" {
		t.Fatal(v.Doc.Snapshot())
	}
	key("k e i")
	if v.Doc.Len() != 5 || len(v.Selected()) != 2 {
		t.Fatal(v.Doc.Snapshot())
	}
	v.ReadOnly = true
	revision := v.Doc.Revision()
	key("r u a")
	key("mod+alt+right")
	if v.Doc.Revision() != revision {
		t.Fatal("changed read-only graph")
	}
}

func TestMasterCameraAndHeldKeys(t *testing.T) {
	v, _, key := shortcutScene(t)
	center := g.Point{X: 41, Y: 23}
	v.Camera.Set(center, 1.5)
	key("f")
	v.Advance(time.Now().Add(time.Second))
	key("shift+f")
	if v.Camera.Center != center || v.Camera.Zoom() != 1.5 {
		t.Fatal(v.Camera)
	}
	for _, button := range []string{"a", "d", "w", "["} {
		if err := v.Key(t.Context(), button, true, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if v.PanVelocity.X != 0 || v.PanVelocity.Y == 0 || v.ZoomVelocity == 0 {
		t.Fatal(v.PanVelocity, v.ZoomVelocity)
	}
	v.Cancel()
	if v.PanVelocity != (g.Point{}) || v.ZoomVelocity != 0 {
		t.Fatal("held keys after cancel")
	}
	if err := v.Execute(t.Context(), "palette", p.Action{Command: "prg:camera.move-right"}); err != nil || v.Camera.Center.X <= center.X {
		t.Fatal(err, v.Camera)
	}
}
