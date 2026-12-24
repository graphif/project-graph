package extension_test

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/extension"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	"github.com/graphif/project-graph/sdk"
	"github.com/graphif/project-graph/sdk/mindmap"
)

func TestManifestBindingIDs(t *testing.T) {
	b := sdk.Binding{Command: "sample:tool.move", Key: "mod+, ."}
	id := extension.BindingID(b)
	if id != "sample:key.tool.move.key-mod-comma.key-period" || id.Validate() != nil {
		t.Fatal(id)
	}
	b.When = "prg:editor.focus"
	if other := extension.BindingID(b); other == id || other.Validate() != nil {
		t.Fatal(other)
	}
	b.ID = "sample:key.move-canvas"
	if extension.BindingID(b) != p.ID(b.ID) {
		t.Fatal("explicit ID ignored")
	}
}

func TestRuntimeLimits(t *testing.T) {
	const header = "0061736d0100000001070160027f7f017e030201000503010001071302066d656d6f72790200066c61796f75740000"
	module := func(raw string) *extension.Runtime {
		b, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		rt := extension.NewRuntime(b)
		t.Cleanup(rt.Close)
		return rt
	}
	loop := module(header + "0a0b01090003400c000b42000b")
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	if _, err := loop.Invoke(ctx, "layout", nil); err == nil || ctx.Err() == nil {
		t.Fatal("timeout missing", err, ctx.Err())
	}
	loop.Close()
	if _, err := loop.Invoke(t.Context(), "layout", nil); err == nil {
		t.Fatal("closed module")
	}
	oversized := module(strings.Replace(header, "0503010001", "050401008102", 1) + "0a0601040042000b")
	if _, err := oversized.Invoke(t.Context(), "layout", nil); err == nil {
		t.Fatal("memory limit")
	}
	badRange := module(header + "0a06010400427f0b")
	if _, err := badRange.Invoke(t.Context(), "layout", nil); err == nil {
		t.Fatal("return length")
	}
	if _, err := badRange.Invoke(t.Context(), "layout", make([]byte, (4<<20)+1)); err == nil {
		t.Fatal("input limit")
	}
}

func TestExtensionCreationPresets(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := new(e.Catalog)
	stop, err := objects.Register(c)
	check(err)
	defer stop()
	host := extension.Host{Catalog: c}
	unload, err := host.Install(mindmap.Files)
	check(err)
	defer unload()
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	v.Rules = []e.Binding{
		{Gesture: "primary.double.empty", Action: p.Action{Command: "prg:object.create", Args: p.Args{"preset": "mindmap:create.topic"}}},
		{Gesture: "secondary.drag.empty", Action: p.Action{Command: "prg:relation.create", Args: p.Args{"preset": "mindmap:create.branch", "targetPreset": "mindmap:create.topic"}}},
	}
	ctx := t.Context()
	a, b := g.Point{X: 120, Y: 120}, g.Point{X: 540, Y: 300}
	check(v.Press(ctx, a, 0, 2, false))
	check(v.CommitText("根"))
	root, _ := v.Doc.Get(v.Selected()[0])
	check(v.Press(ctx, v.Camera.Screen(root.Bounds.Center()), 1, 1, false))
	_, err = v.Release(ctx, b)
	check(err)
	check(v.CommitText("分支"))
	items := v.Doc.Snapshot().Objects
	if len(items) != 3 || items[0].Type != "mindmap:topic" || items[1].Type != "mindmap:topic" || items[2].Type != "mindmap:branch" || items[2].Properties.String("arrow") != "none" {
		t.Fatal(items)
	}
	check(v.Press(ctx, v.Camera.Screen(items[1].Bounds.Center()), 1, 1, false))
	v.Move(g.Point{X: 900, Y: 500})
	unload()
	_, err = v.Release(ctx, g.Point{X: 900, Y: 500})
	if err == nil || v.Doc.Len() != 3 {
		t.Fatal("stale gesture", err)
	}
}

func TestPositionBatch(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := new(e.Catalog)
	stop, err := objects.Register(c)
	check(err)
	defer stop()
	host := extension.Host{Catalog: c}
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	first, _, err := v.Instantiate("prg:create.text", g.Point{}, "")
	check(err)
	second, _, err := v.Instantiate("prg:create.text", g.Point{Y: 300}, "")
	check(err)
	check(v.Doc.Apply(v.Doc.Revision(), true, func(tx *g.Tx) error {
		if err := tx.Insert(first); err != nil {
			return err
		}
		return tx.Insert(second)
	}))
	v.Update()
	apply := func(positions string) error {
		data := []byte(`{"type":"prg:layout.positions","version":1,"payload":{"positions":{` + positions + `}}}`)
		// The module returns the length of its data segment at address zero.
		code, err := hex.DecodeString("0061736d0100000001070160027f7f017e030201000503010001071302066d656d6f72790200066c61796f75740000")
		check(err)
		n := uint64(len(data))
		if n < 128 || n >= 8192 {
			t.Fatal("expected two-byte signed LEB128")
		}
		code = binary.AppendUvarint(append(code, 10, 7, 1, 5, 0, 0x42), n)
		segment := binary.AppendUvarint([]byte{1, 0, 0x41, 0, 0x0b}, n)
		code = binary.AppendUvarint(append(code, 0x0b, 11), uint64(len(segment))+n)
		code = append(append(code, segment...), data...)
		files := fstest.MapFS{
			"manifest.json": {Data: []byte(`{"id":"batch","version":"1.0.0","engine":"^1.0.0","entry":"batch.wasm","permissions":["graph.layout"],"contributes":{"commands":[{"id":"batch:layout","export":"layout"}]}}`)},
			"batch.wasm":    {Data: code},
		}
		unload, err := host.Install(files)
		check(err)
		defer unload()
		return v.Execute(t.Context(), "palette", p.Action{Command: "batch:layout"})
	}
	before := v.Doc.Revision()
	for _, bad := range []string{`"missing":[12,30]`, fmt.Sprintf(`%q:[12,null]`, second.ID), fmt.Sprintf(`%q:[12,20,30]`, second.ID)} {
		if err := apply(fmt.Sprintf(`%q:[50,90],%s`, first.ID, bad)); err == nil || v.Doc.Revision() != before || v.Animation != nil {
			t.Fatal("partial commit", err)
		}
	}
	check(apply(fmt.Sprintf(`%q:[50,90],%q:[120,140]`, first.ID, second.ID)))
	if v.Doc.Revision() != before+1 || v.Scene.Bounds(first.ID)[0] != 50 || v.Scene.Bounds(second.ID)[1] != 140 {
		t.Fatal("wrong positions")
	}
	check(v.Execute(t.Context(), "keyboard", p.Action{Command: "prg:editor.undo"}))
	if v.Scene.Bounds(first.ID) != first.Bounds || v.Scene.Bounds(second.ID) != second.Bounds {
		t.Fatal("partial undo")
	}
}

func TestExample(t *testing.T) {
	c := new(e.Catalog)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	stop, err := objects.Register(c)
	check(err)
	defer stop()
	stop, err = presentation.Register(c)
	check(err)
	defer stop()
	v := e.New(c, g.New(c.Types))
	defer v.Close()
	host := extension.Host{Catalog: c, Changed: func() { check(v.Bind(nil, time.Second)) }}
	unload, err := host.Install(mindmap.Files)
	check(err)
	if _, err := host.Install(mindmap.Files); err == nil {
		t.Fatal("duplicate extension")
	}
	v.Cursor = g.Point{X: 340, Y: 150}
	ctx := t.Context()
	check(v.Execute(ctx, "palette", p.Action{Command: "mindmap:create.topic"}))
	check(v.CommitText("主题"))
	id := v.Selected()[0]
	if !c.Types.IsA("mindmap:topic", objects.Text) || len(host.Panels.IDs()) != 1 {
		t.Fatal("contributions")
	}
	before := v.Doc.Revision()
	check(v.Key(ctx, "mod+alt+l", true, time.Now()))
	check(v.Key(ctx, "l", false, time.Now()))
	if v.Doc.Revision() != before+1 || v.Animation == nil {
		t.Fatal("layout", v.Keys.Trace)
	}
	v.Cancel()
	check(v.Execute(ctx, "keyboard", p.Action{Command: "prg:editor.undo"}))
	unload()
	unload()
	node, _ := v.Doc.Get(id)
	if c.Types.Can(node, e.Movable) || len(host.Panels.IDs()) != 0 || node.Properties.String("text") != "主题" {
		t.Fatal("unload")
	}
	unload, err = host.Install(mindmap.Files)
	check(err)
	defer unload()
	if !c.Types.Can(node, e.Movable) {
		t.Fatal("reinstall")
	}
}
