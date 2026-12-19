package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	d "github.com/graphif/project-graph/internal/platform/documents"
	r "github.com/graphif/project-graph/internal/platform/resources"
	render "github.com/graphif/project-graph/internal/render"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type vault struct {
	writable bool
	data     map[string][]byte
	writes   int
}

func (v *vault) Identity(u r.URI) (string, error) { return strings.ToLower(u.Path()), nil }
func (v *vault) Name(u r.URI) string              { return "Test " + u.Path() }
func (v *vault) Capabilities(ctx context.Context, u r.URI) (r.Caps, error) {
	return r.Caps{r.Write: v.writable, r.Read: true}, ctx.Err()
}
func (v *vault) Open(ctx context.Context, u r.URI) (io.ReadCloser, r.Info, error) {
	k, _ := v.Identity(u)
	data, ok := v.data[k]
	if !ok {
		return nil, r.Info{}, r.ErrMissing
	}
	return io.NopCloser(bytes.NewReader(data)), r.Info{Version: "1"}, nil
}
func (v *vault) Write(ctx context.Context, u r.URI, data io.Reader, opts r.Options) (r.Info, error) {
	k, _ := v.Identity(u)
	raw, err := io.ReadAll(data)
	if err != nil {
		return r.Info{}, err
	}
	v.data[k] = raw
	v.writes++
	return r.Info{Version: "1"}, nil
}

type codec struct{}
type failedCodec struct{ codec }

func (failedCodec) Encode(context.Context, g.Snapshot, io.Writer) error {
	return errors.New("encoding failed")
}

func (codec) Encode(ctx context.Context, s g.Snapshot, out io.Writer) error {
	return json.NewEncoder(out).Encode(s)
}
func (codec) Decode(ctx context.Context, raw []byte) (g.Snapshot, error) {
	var s g.Snapshot
	err := json.Unmarshal(raw, &s)
	return s, err
}

type capture struct{ items []render.Item }

func (a *capture) Draw(it render.Item) {
	it.Path = slices.Clone(it.Path)
	a.items = append(a.items, it)
}
func (*capture) Cluster(g.Point, int) {}
func TestReplacement(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ns := "demo" + g.NewID()
	key := func(part string) p.ID { return p.ID(ns + ":" + part) }
	addr := func(name string) base.URI { u, err := base.NewURI(ns, "server", "/"+name); check(err); return u }
	c := &e.Catalog{Types: new(g.Types)}
	fs := new(r.Service)
	docs := &d.Service{Types: c.Types, Resources: fs, Default: key("fmt")}
	space := &w.Workspace{Editor: c, Documents: docs, Menus: &m.Catalog{Commands: &c.Commands}, Draft: addr}
	if space.New(ctx) == nil || space.Current != nil {
		t.Fatal("empty service wrote somewhere")
	}
	storage := &vault{writable: true, data: map[string][]byte{}}
	unmount, err := fs.Register(ns, key("storage"), r.Registration{Scheme: ns, Aliases: []string{ns + "alias"}, Provider: storage})
	check(err)
	defer unmount()
	_, err = docs.Formats.Register(ns, docs.Default, d.Codec{Format: codec{}, Name: "test"})
	check(err)
	defs := []g.Type{{ID: key("shape"), Version: 1, Renderer: key("main"), Caps: map[p.ID]bool{e.Selectable: true, e.Movable: true, e.Resizable: true, e.Editable: true, e.Connectable: true}, TextKey: "title", Allows: func(o g.Object, cap g.ID) bool { return cap != e.Movable || !o.Properties.Flag("locked") }, Measure: func(o g.Object) g.Rect { return g.Rect{o.Bounds[0], o.Bounds[1], 40, 40} }, Hit: func(o g.Object, p g.Point) bool { return o.Bounds.Center().Sub(p).Length() <= 20 }, Port: func(o g.Object, p g.Point, out bool) (g.Point, bool) {
		q := o.Bounds.Center()
		q.Y -= 20
		return q, true
	}}, {ID: key("child"), Parent: key("shape"), Version: 1, Renderer: key("special")}, {ID: key("wire"), Version: 1, Renderer: key("main")}}
	free, err := c.Types.Register(ns, defs...)
	check(err)
	_, err = c.Render.Renderers.Register(ns, key("main"), func(o g.Object, level render.Detail) render.Shape { return render.Shape{Color: "A"} })
	check(err)
	drop, err := c.Render.Renderers.Register(ns, key("special"), func(o g.Object, level render.Detail) render.Shape { return render.Shape{Color: "B"} })
	check(err)
	_, err = c.Render.Policies.Register(ns, key("lod"), render.Policy{Evaluate: func(o g.Object, m render.Metrics) render.Detail { return render.Title }})
	check(err)
	_, err = c.Render.Routers.Register(ns, key("route"), func(o g.Object, a, b g.Point, detail render.Detail, out []g.Point) []g.Point {
		return append(out, a, g.Point{X: 50, Y: -120}, b)
	})
	check(err)
	_, err = c.Render.RegisterPass(ns, key("pass"), render.Pass{Draw: func(f *render.Frame) { f.Objects(false, nil); f.Objects(true, nil) }})
	check(err)
	c.Defaults = render.Config{Router: key("route"), Policy: key("lod")}
	check(space.New(ctx))
	tab := space.Current
	h := tab.Handle
	v := tab.Stage().View
	alias := h.Binding().URI.WithScheme(ns + "alias").WithFragment("focus")
	other, err := docs.Open(ctx, alias)
	check(err)
	if other != h {
		t.Fatal("alias identity")
	}
	check(other.Close(false))
	var ids []string
	_, err = c.Commands.Register(ns, key("add"), p.Command{Title: "shape", Transactional: true, Run: func(_ context.Context, in p.Invocation, a p.Args) error {
		target := e.From(in)
		o, err := c.Types.Create(key("child"), g.Point{X: float64(len(ids)) * 110})
		if err != nil {
			return err
		}
		o.Properties.Set("title", "新形状")
		if err = o.Properties.Put("locked", len(ids) == 1); err != nil {
			return err
		}
		ids = append(ids, o.ID)
		return target.Tx.Insert(o)
	}})
	check(err)
	action := p.Action{Command: key("add")}
	check(v.Execute(ctx, "palette", action, action))
	if h.Document.Len() != 2 || !h.Document.History(false) || h.Document.Len() != 0 || !h.Document.History(true) {
		t.Fatal("batch history")
	}
	v.Update()
	check(v.Press(ctx, g.Point{X: 1, Y: 1}, 0, 1, false))
	if len(v.Selection) != 0 {
		t.Fatal("rectangle leaked into hit")
	}
	v.Cancel()
	check(v.Press(ctx, g.Point{X: 20, Y: 20}, 0, 1, false))
	v.Move(g.Point{X: 30, Y: 40})
	v.Cancel()
	if v.Scene.Bounds(ids[0])[0] != 0 {
		t.Fatal("canceled drag")
	}
	v.Select(ids...)
	check(v.Press(ctx, g.Point{X: 20, Y: 20}, 0, 1, false))
	_, err = v.Release(ctx, g.Point{X: 30, Y: 40})
	check(err)
	if v.Scene.Bounds(ids[0])[0] != 10 || v.Scene.Bounds(ids[1])[0] != 110 {
		t.Fatal("instance capabilities")
	}
	check(v.BeginEdit(ids[0]))
	check(v.CommitText("替换成功"))
	check(h.Document.Edit(func(tx *g.Tx) error {
		edge, err := c.Types.Create(key("wire"), g.Point{})
		if err != nil {
			return err
		}
		edge.Ends = ids
		return tx.Insert(edge)
	}))
	sink := new(capture)
	f := render.Frame{Scene: &v.Scene, Area: g.Rect{-50, -170, 350, 350}, Scale: 1, Canvas: sink}
	v.Pipeline.Draw(&f)
	if len(sink.items) != 3 || sink.items[0].Shape.Color != "B" || sink.items[0].Level != render.Title || len(sink.items[2].Path) != 3 || sink.items[2].Path[0].Y != 20 {
		t.Fatal(sink.items)
	}
	drop()
	sink.items = nil
	v.Pipeline.Draw(&f)
	if sink.items[0].Shape.Color != "A" {
		t.Fatal("parent fallback")
	}
	check(h.Save(ctx))
	storage.writable = false
	if !errors.Is(h.Save(ctx), r.ErrReadOnly) {
		t.Fatal("late write")
	}
	storage.writable = true
	format := key("exchange")
	stopFormat, err := docs.Formats.Register(ns, format, d.Codec{Name: "Exchange", Extension: "demo", Format: codec{}})
	check(err)
	_, err = docs.Formats.Register(ns, key("failed"), d.Codec{Name: "Failed", Extension: "failed", Format: failedCodec{}})
	check(err)
	check(h.Document.Edit(func(tx *g.Tx) error { return tx.SetFile("assets/demo", []byte("attachment")) }))
	original := h.Binding()
	if h.Export(ctx, addr("wrong.failed"), key("failed"), false) == nil || h.Binding() != original || !h.Document.Dirty() {
		t.Fatal("failed export changed document")
	}
	copyURI := addr("snapshot.DEMO")
	check(h.Export(ctx, copyURI, docs.FormatFor(copyURI), false))
	copyDoc, err := docs.Open(ctx, copyURI)
	check(err)
	if copyDoc.Binding().Format != format || string(copyDoc.Document.File("assets/demo")) != "attachment" || h.Binding() != original || !h.Document.Dirty() {
		t.Fatal("export changed source or missed format")
	}
	check(copyDoc.Close(false))
	stopFormat()
	if docs.FormatFor(copyURI) != docs.Default {
		t.Fatal("format still active")
	}
	check(h.SaveAs(ctx, addr("copy"), docs.Default, false))
	free()
	check(h.Save(ctx))
	check(space.Close(tab, false))
	h, err = docs.Open(ctx, addr("COPY"))
	check(err)
	if h.Document.Len() != 3 {
		t.Fatal("unknown data")
	}
	check(h.Save(ctx))
	free, err = c.Types.Register(ns, defs...)
	check(err)
	defer free()
	o, ok := h.Document.Get(ids[0])
	if !ok || !c.Types.Can(o, e.Movable) || o.Properties.String("title") != "替换成功" || storage.writes != 5 {
		t.Fatal(o, storage.writes)
	}
	check(h.Close(false))
}

type stream struct {
	received []g.ChangeSet
	incoming chan g.ChangeSet
	closed   bool
	flush    int
}

func (*stream) Snapshot(ctx context.Context) (g.Snapshot, error) { return g.Snapshot{ID: "test"}, nil }
func (*stream) Capabilities(context.Context) (r.Caps, error) {
	return r.Caps{r.Write: true, r.Read: true}, nil
}
func (s *stream) Changes() <-chan g.ChangeSet { return s.incoming }
func (s *stream) Submit(ctx context.Context, cs g.ChangeSet) error {
	s.received = append(s.received, cs)
	return ctx.Err()
}
func (s *stream) Flush(ctx context.Context) error {
	s.flush++
	if s.flush == 1 {
		return fmt.Errorf("disconnected")
	}
	return ctx.Err()
}
func (s *stream) Close() error { s.closed = true; return nil }
func TestSessionChanges(t *testing.T) {
	ctx := t.Context()
	types := new(g.Types)
	_, err := types.Register("x", g.Type{ID: "x:obj", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	provider := &stream{incoming: make(chan g.ChangeSet, 1)}
	svc := d.Service{Types: types, Resources: new(r.Service)}
	_, err = svc.Providers.Register("x", "x:stream", d.Provider{Scheme: "external", Identity: func(u base.URI) (string, string, error) { return u.Path(), "Live", nil }, Open: func(context.Context, base.URI) (d.Session, error) { return provider, nil }})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := base.ParseURI("external:test")
	h, err := svc.Open(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	obj, _ := types.Create("x:obj", g.Point{})
	if err := h.Document.Edit(func(tx *g.Tx) error { return tx.Insert(obj) }); err != nil {
		t.Fatal(err)
	}
	if h.Save(ctx) == nil || !h.Document.Dirty() {
		t.Fatal("unconfirmed save")
	}
	if err := h.Save(ctx); err != nil {
		t.Fatal(err)
	}
	next := obj.Clone()
	next.Properties.Set("value", "remote")
	provider.incoming <- g.ChangeSet{Document: "test", Revision: 2, Changes: []g.Change{{Before: obj, After: next}}}
	if err := h.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.Save(ctx); err != nil {
		t.Fatal(err)
	}
	if len(provider.received) != 1 || h.Document.Dirty() {
		t.Fatal("echo")
	}
	if err := h.Close(false); err != nil || !provider.closed {
		t.Fatal(err)
	}
}
