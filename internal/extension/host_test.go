package extension_test

import (
	"testing"
	"time"

	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/extension"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	"github.com/graphif/project-graph/sdk/mindmap"
)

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
