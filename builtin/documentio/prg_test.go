package documentio_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/graphif/project-graph/builtin/documentio"
	"github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	g "github.com/graphif/project-graph/internal/graph"
	d "github.com/graphif/project-graph/internal/platform/documents"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

func TestRoundTrip(t *testing.T) {
	codec := documentio.PRG{}
	snap := g.Snapshot{ID: "s", Created: time.Now().UTC(), Manifest: g.Props{"other": []byte(`{"future":5}`)}, Files: map[string][]byte{"assets/图片.png": {1, 2, 3}, "extensions/demo.json": []byte(`{"data":92}`)}, Objects: []g.Object{{ID: "a", Type: "new:item", Version: 99, Bounds: g.Rect{40, 2, 100, 50}, Properties: g.Props{"title": []byte(`"中文"`)}, Extra: g.Props{"future": []byte(`[3,4]`)}}, {ID: "e", Type: "new:edge", Version: 2, Ends: []string{"a", "b"}}, {ID: "b", Type: "new:b", Version: 1}}}
	var buf bytes.Buffer
	for i := 0; i < 2; i++ {
		buf.Reset()
		if err := codec.Encode(t.Context(), snap, &buf); err != nil {
			t.Fatal(err)
		}
		archive, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range archive.File {
			if (f.Method == zip.Store) != (f.Name == "assets/图片.png") {
				t.Fatal(f.Name)
			}
		}
		decoded, err := codec.Decode(t.Context(), buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		doc, err := g.Load(new(g.Types), decoded)
		if err != nil {
			t.Fatal(err)
		}
		snap = doc.Snapshot()
		if snap.Objects[1].ID != "e" || string(snap.Objects[0].Extra["future"]) != "[3,4]" || string(snap.Manifest["other"]) != `{"future":5}` || !bytes.Equal(snap.Files["assets/图片.png"], []byte{1, 2, 3}) {
			t.Fatal(snap)
		}
	}
	if _, err := codec.Decode(t.Context(), buf.Bytes()[:40]); err == nil {
		t.Fatal("truncated")
	}
}

type blocked struct {
	filesystem.Memory
	start, finish chan struct{}
	once          sync.Once
}

func (b *blocked) Write(ctx context.Context, u r.URI, in io.Reader, opts r.Options) (r.Info, error) {
	b.once.Do(func() { close(b.start); <-b.finish })
	return b.Memory.Write(ctx, u, in, opts)
}
func TestSaveAndRecovery(t *testing.T) {
	ctx := t.Context()
	fs := new(r.Service)
	tmp := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	stop, err := filesystem.Register(fs, filepath.Join(tmp, "drafts"))
	check(err)
	defer stop()
	m := &blocked{start: make(chan struct{}), finish: make(chan struct{})}
	_, err = fs.Register("ext", "ext:mem", r.Registration{Scheme: "tmp", Aliases: []string{"alias"}, Provider: m})
	check(err)
	types := new(g.Types)
	_, err = types.Register("x", g.Type{ID: "x:item", Version: 1})
	check(err)
	svc := d.Service{Resources: fs, Types: types, Default: "ext:zip"}
	_, err = svc.Formats.Register("ext", svc.Default, d.Codec{Format: documentio.PRG{}})
	check(err)
	addr, _ := base.ParseURI("tmp:///test")
	h, err := svc.Create(ctx, addr)
	check(err)
	edit := func() {
		o, err := types.Create("x:item", g.Point{})
		check(err)
		check(h.Document.Edit(func(tx *g.Tx) error { return tx.Insert(o) }))
	}
	edit()
	done := make(chan error, 1)
	go func() { done <- h.Save(ctx) }()
	<-m.start
	edit()
	close(m.finish)
	check(<-done)
	if !h.Document.Dirty() {
		t.Fatal("late edit lost")
	}
	check(h.Save(ctx))
	if h.Document.Dirty() {
		t.Fatal("watermark")
	}
	alias, _ := base.ParseURI("alias:///test#node=2")
	h2, err := svc.Open(ctx, alias)
	check(err)
	if h != h2 {
		t.Fatal("alias")
	}
	check(h2.Close(false))
	edit()
	draft, _ := base.ParseURI("draft:///recovery.prg")
	check(h.Recovery(ctx, draft))
	if !h.Document.Dirty() || h.Binding().URI != addr {
		t.Fatal("recovery rebound")
	}
	recovered, err := svc.Open(ctx, draft)
	check(err)
	if recovered.Document.Len() != 3 || recovered.Document.Snapshot().Manifest.String("source") != addr.String() {
		t.Fatal("recovery")
	}
	check(recovered.Close(false))
	m.ReadOnly = true
	if !errors.Is(h.Save(ctx), r.ErrReadOnly) {
		t.Fatal("write permission")
	}
	local, err := filesystem.URI(filepath.Join(tmp, "试验 图.prg"))
	check(err)
	check(h.SaveAs(ctx, local, svc.Default, false))
	check(h.Close(false))
	h, err = svc.Open(ctx, local)
	check(err)
	if h.Document.Len() != 3 {
		t.Fatal("local round trip")
	}
	edit()
	_, err = fs.Write(ctx, local, bytes.NewBufferString("other"), r.Options{})
	check(err)
	if !errors.Is(h.Save(ctx), r.ErrConflict) || !h.Document.Dirty() {
		t.Fatal("conflict")
	}
	src, _, err := fs.Open(ctx, local)
	check(err)
	defer src.Close()
	data, err := io.ReadAll(src)
	check(err)
	if string(data) != "other" {
		t.Fatal("overwrote external change")
	}
	if !errors.Is(h.Close(false), d.ErrDirty) {
		t.Fatal("lost dirty document")
	}
	check(h.Close(true))
}
