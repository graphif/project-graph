package presentation

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/transfer"
	"github.com/graphif/project-graph/builtin/objects"
	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

const graphFormat transfer.Format = "application/vnd.project-graph.fragment+json"

func registerClipboard(win *w.Window, group *p.Group) error {
	copyGraph := func(_ context.Context, in p.Invocation, _ p.Args) error {
		fragment, plain, err := objects.Copy(e.From(in).View)
		if err != nil {
			return err
		}
		data, err := json.Marshal(fragment)
		if err != nil {
			return err
		}
		win.Context.Clipboard().SetData(transfer.New(transfer.NewItem(transfer.Bytes(graphFormat, data), transfer.Bytes(transfer.Text, []byte(plain)))))
		return nil
	}
	pasteGraph := func(ctx context.Context, in p.Invocation, _ p.Args) error {
		target := e.From(in)
		v := target.View
		at := v.Camera.World(v.Cursor)
		if target.Plan != nil {
			at = target.Plan.At
		}
		data := win.Context.Clipboard().Data(graphFormat, transfer.Text)
		format, ok := data.Preferred(graphFormat, transfer.Text)
		if !ok {
			return fmt.Errorf("剪贴板中没有图形或文字")
		}
		raw, err := data.Read(format)
		if err != nil {
			return err
		}
		if format == transfer.Text {
			return v.Create(ctx, &e.Plan{At: at, Action: p.Action{Command: "prg:object.create", Args: p.Args{"text": string(raw)}}})
		}
		var part objects.Fragment
		if err := json.Unmarshal(raw, &part); err != nil {
			return err
		}
		return objects.Paste(ctx, v, part, at)
	}
	for _, item := range []struct {
		id  p.ID
		key string
		cmd p.Command
	}{
		{"prg:editor.copy", "mod+c", p.Command{Title: "复制", Icon: "copy", Run: copyGraph, Enabled: func(s *p.Scope) bool { n, _ := s.Lookup("prg:selection.nodes").(int); return n > 0 }}},
		{"prg:editor.paste", "mod+v", p.Command{Title: "粘贴", Icon: "paste", Run: pasteGraph, Enabled: func(s *p.Scope) bool { return s.Lookup("prg:document.read-only") != true }}},
	} {
		release, err := win.Editor.Commands.Register("prg", item.id, item.cmd)
		if err != nil {
			return err
		}
		group.Add(release)
		release, err = win.Editor.Bindings.Register("prg", item.id, p.Binding{Key: item.key, Action: p.Action{Command: item.id}})
		if err != nil {
			return err
		}
		group.Add(release)
	}
	return nil
}
