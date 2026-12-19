package graph_test

import (
	"testing"

	g "github.com/graphif/project-graph/internal/graph"
)

func TestObjectAndAttachmentShareHistory(t *testing.T) {
	var types g.Types
	if _, err := types.Register("ext", g.Type{ID: "ext:photo", Version: 1}); err != nil {
		t.Fatal(err)
	}
	d := g.New(&types)
	peer, err := g.Load(&types, d.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	const name = "assets/photo.png"
	o, _ := types.Create("ext:photo", g.Point{})
	o.Properties.Set("asset", name)
	data := []byte("pixels")
	if err := d.Edit(func(tx *g.Tx) error { tx.Put(o); return tx.SetFile(name, data) }); err != nil {
		t.Fatal(err)
	}
	data[0] = 'x'
	if string(d.File(name)) != "pixels" || !d.History(false) || d.Len() != 0 || d.File(name) != nil || !d.History(true) {
		t.Fatal("undo or file ownership")
	}
	if err := d.Edit(func(tx *g.Tx) error { o.Parent = o.ID; tx.Put(o); return tx.SetFile(name, nil) }); err == nil || string(d.File(name)) != "pixels" || d.Revision() != 3 {
		t.Fatal("atomic rollback")
	}
	sets, ok := d.Since(0)
	if !ok || len(sets) != 3 {
		t.Fatal("journal")
	}
	for _, cs := range sets {
		if err := peer.Receive(cs); err != nil {
			t.Fatal(err)
		}
	}
	sets[2].Files[0].After[0] = 'x'
	if peer.Len() != 1 || string(peer.File(name)) != "pixels" || string(d.File(name)) != "pixels" {
		t.Fatal("journal aliases document")
	}
	if err := peer.Edit(func(tx *g.Tx) error { return tx.SetFile("../name", data) }); err == nil {
		t.Fatal("invalid path")
	}
}

func TestTransaction(t *testing.T) {
	var types g.Types
	if _, err := types.Register("ext", g.Type{ID: "ext:a", Parent: "ext:b", Version: 1}, g.Type{ID: "ext:b", Parent: "ext:a", Version: 1}); err == nil {
		t.Fatal("cycle")
	}
	free, err := types.Register("ext", g.Type{ID: "ext:child", Parent: "ext:base", Version: 1}, g.Type{ID: "ext:base", Version: 1, Caps: map[g.ID]bool{"ext:move": true}, Schema: map[string]string{"title": "string"}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := types.Create("ext:child", g.Point{})
	if err != nil || !types.IsA(a.Type, "ext:base") || !types.Can(a, "ext:move") {
		t.Fatal(err)
	}
	b := a.Clone()
	b.ID = "b"
	a.Properties.Set("title", "中文")
	d := g.New(&types)
	ch, close := d.Subscribe()
	defer close()
	if err := d.Edit(func(tx *g.Tx) error { tx.Put(a); tx.Put(b); return nil }); err != nil {
		t.Fatal(err)
	}
	if <-ch != 1 || len(d.Snapshot().Objects) != 2 {
		t.Fatal("batch")
	}
	b.Ends = []string{a.ID, "absent"}
	if d.Edit(func(tx *g.Tx) error { tx.Delete(a.ID); tx.Put(b); return nil }) == nil || d.Revision() != 1 || len(d.Snapshot().Objects) != 2 {
		t.Fatal("rollback")
	}
	s := d.Snapshot()
	s.Objects[0].Properties.Set("title", "altered")
	free()
	if !d.History(false) || len(d.Snapshot().Objects) != 0 || !d.History(true) || d.Snapshot().Objects[0].Properties.String("title") != "中文" {
		t.Fatal("replay")
	}
	d.MarkSaved(s.Revision)
	if !d.Dirty() {
		t.Fatal("lost newer edits")
	}
}

func TestDependenciesAndJournal(t *testing.T) {
	var types g.Types
	if _, err := types.Register("ext", g.Type{ID: "ext:shape", Version: 1, Caps: map[g.ID]bool{"ext:move": true}, Allows: func(o g.Object, cap g.ID) bool { return !o.Properties.Flag("locked") }}); err != nil {
		t.Fatal(err)
	}
	d := g.New(&types)
	other, err := g.Load(&types, d.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := types.Create("ext:shape", g.Point{})
	b := a.Clone()
	b.ID = "b"
	b.Properties.Put("locked", true)
	edge := a.Clone()
	edge.ID = "e"
	edge.Ends = []string{a.ID, b.ID}
	if !types.Can(a, "ext:move") || types.Can(b, "ext:move") {
		t.Fatal("instance capability")
	}
	if err := d.Edit(func(tx *g.Tx) error { tx.Put(a); tx.Put(b); return tx.Insert(edge) }); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(tx *g.Tx) error { tx.Delete(a.ID); return nil }); err == nil || len(d.Related(a.ID)) != 1 {
		t.Fatal("dangling link")
	}
	if err := d.Edit(func(tx *g.Tx) error { tx.Delete(a.ID); tx.Delete(edge.ID); return nil }); err != nil {
		t.Fatal(err)
	}
	d.History(false)
	sets, valid := d.Since(0)
	if !valid || len(sets) != 3 {
		t.Fatal(sets)
	}
	for _, cs := range sets {
		if err := other.Receive(cs); err != nil {
			t.Fatal(err)
		}
	}
	if other.Len() != 3 || len(other.Related(a.ID)) != 1 || other.Receive(sets[0]) == nil {
		t.Fatal("external replay")
	}
	sets[0].Changes[0].After.Properties.Set("title", "changed")
	if got, _ := d.Get(a.ID); got.Properties.String("title") != "" {
		t.Fatal("shared maps")
	}
}
