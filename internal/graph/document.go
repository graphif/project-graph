package graph

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

func NewID() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

type Snapshot struct {
	ID       string
	Revision uint64
	Created  time.Time
	Objects  []Object
	Files    map[string][]byte
	Manifest Props
}

func (s Snapshot) Clone() Snapshot {
	s.Objects = slices.Clone(s.Objects)
	for i, o := range s.Objects {
		s.Objects[i] = o.Clone()
	}
	s.Files = maps.Clone(s.Files)
	for k, v := range s.Files {
		s.Files[k] = slices.Clone(v)
	}
	s.Manifest = s.Manifest.Clone()
	return s
}

type Change struct{ Before, After Object }

func (c Change) ID() string {
	if c.After.ID != "" {
		return c.After.ID
	}
	return c.Before.ID
}

type ChangeSet struct {
	Document string
	Revision uint64
	Changes  []Change
	Files    []FileChange
	External bool
}

// A nil value represents absence. A non-nil zero-length file is valid.
type FileChange struct {
	Name          string
	Before, After []byte
}
type Document struct {
	mu              sync.RWMutex
	types           *Types
	id              string
	revision, saved uint64
	created         time.Time
	data            map[string]Object
	order           []string
	known           map[string]bool
	dependents      map[string]map[string]bool
	log             []ChangeSet
	files           map[string][]byte
	manifest        Props
	undo, redo      []ChangeSet
	fileRevision    uint64
	subscribers     map[chan uint64]bool
}

func New(t *Types) *Document {
	return &Document{types: t, id: NewID(), created: time.Now().UTC(), data: map[string]Object{}, known: map[string]bool{}, files: map[string][]byte{}, subscribers: map[chan uint64]bool{}, dependents: map[string]map[string]bool{}}
}
func Load(t *Types, s Snapshot) (*Document, error) {
	if s.ID == "" {
		return nil, fmt.Errorf("文档缺少 ID")
	}
	s = s.Clone()
	d := New(t)
	d.id = s.ID
	d.created = s.Created
	d.revision, d.saved = s.Revision, s.Revision
	d.files = s.Files
	d.manifest = s.Manifest
	for _, o := range s.Objects {
		if _, exists := d.data[o.ID]; exists {
			return nil, fmt.Errorf("重复对象 %s", o.ID)
		}
		if def, ok := t.Resolve(o.Type); ok && o.Version < def.Version {
			for o.Version < def.Version {
				upgrade := def.Migrate[o.Version]
				if upgrade == nil {
					return nil, fmt.Errorf("%s 缺少 v%d 迁移", o.Type, o.Version)
				}
				v, id, kind := o.Version, o.ID, o.Type
				if err := upgrade(&o); err != nil {
					return nil, err
				}
				if o.ID != id || o.Type != kind {
					return nil, fmt.Errorf("迁移更改了对象身份 %s", id)
				}
				o.Version = v + 1
			}
		}
		d.known[o.ID] = true
		d.data[o.ID] = o
		d.index(o, true)
		d.order = append(d.order, o.ID)
	}
	if err := d.validate(d.data, false); err != nil {
		return nil, err
	}
	return d, nil
}
func (d *Document) ID() string    { return d.id }
func (d *Document) Types() *Types { return d.types }
func (d *Document) Len() int      { d.mu.RLock(); defer d.mu.RUnlock(); return len(d.data) }
func (d *Document) Related(id string) []string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Sorted(maps.Keys(d.dependents[id]))
}
func (d *Document) File(name string) []byte {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Clone(d.files[name])
}
func (d *Document) Metadata(name string) []byte {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Clone(d.manifest[name])
}
func (d *Document) FileRevision() uint64 {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.fileRevision
}
func (d *Document) index(o Object, add bool) {
	update := func(id string) {
		if id == "" {
			return
		}
		if add {
			if d.dependents[id] == nil {
				d.dependents[id] = map[string]bool{}
			}
			d.dependents[id][o.ID] = true
		} else {
			delete(d.dependents[id], o.ID)
			if len(d.dependents[id]) == 0 {
				delete(d.dependents, id)
			}
		}
	}
	update(o.Parent)
	for _, end := range o.Ends {
		update(end)
	}
}
func (d *Document) Revision() uint64 { d.mu.RLock(); defer d.mu.RUnlock(); return d.revision }
func (d *Document) Dirty() bool      { d.mu.RLock(); defer d.mu.RUnlock(); return d.revision != d.saved }
func (d *Document) MarkSaved(rev uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if rev <= d.revision && rev >= d.saved {
		d.saved = rev
		d.signal()
	}
}
func (d *Document) Get(id string) (Object, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	o, ok := d.data[id]
	return o.Clone(), ok
}
func (d *Document) Snapshot() Snapshot {
	d.mu.RLock()
	defer d.mu.RUnlock()
	s := Snapshot{ID: d.id, Revision: d.revision, Created: d.created, Files: d.files, Manifest: d.manifest, Objects: make([]Object, 0, len(d.data))}
	for _, id := range d.order {
		if o, ok := d.data[id]; ok {
			s.Objects = append(s.Objects, o)
		}
	}
	return s.Clone()
}
func (d *Document) Subscribe() (<-chan uint64, func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := make(chan uint64, 1)
	d.subscribers[c] = true
	return c, sync.OnceFunc(func() { d.mu.Lock(); defer d.mu.Unlock(); delete(d.subscribers, c); close(c) })
}

type Tx struct {
	doc    *Document
	writes map[string]Object
	ids    []string
	files  map[string][]byte
}

func (tx *Tx) SetFile(name string, data []byte) error {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00") {
		return fmt.Errorf("无效附件名 %q", name)
	}
	if tx.files == nil {
		tx.files = map[string][]byte{}
	}
	tx.files[name] = slices.Clone(data)
	return nil
}
func sameFile(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }

func (tx *Tx) Get(id string) (Object, bool) {
	o, ok := tx.writes[id]
	if !ok {
		o, ok = tx.doc.data[id]
	}
	return o.Clone(), ok && o.ID != ""
}
func (tx *Tx) write(id string, o Object) {
	if _, ok := tx.writes[id]; !ok {
		tx.ids = append(tx.ids, id)
	}
	tx.writes[id] = o
}
func (tx *Tx) Put(o Object) { tx.write(o.ID, o.Clone()) }
func (tx *Tx) Insert(o Object) error {
	if _, ok := tx.Get(o.ID); ok || o.ID == "" {
		return fmt.Errorf("空或重复的对象 ID %s", o.ID)
	}
	tx.Put(o)
	return nil
}
func (tx *Tx) Related(id string) []string {
	result := map[string]bool{}
	maps.Copy(result, tx.doc.dependents[id])
	for key, o := range tx.writes {
		if o.Parent == id || slices.Contains(o.Ends, id) {
			result[key] = true
		} else {
			delete(result, key)
		}
	}
	return slices.Sorted(maps.Keys(result))
}
func (tx *Tx) Delete(id string) { tx.write(id, Object{}) }
func (d *Document) validate(changed map[string]Object, strict bool) error {
	for id, o := range changed {
		if id == "" {
			return fmt.Errorf("对象缺少 ID")
		}
		if o.ID == "" {
			if len(d.dependents[id]) != 0 {
				return fmt.Errorf("仍有对象引用 %s", id)
			}
			continue
		}
		if o.Type.Validate() != nil || o.Version < 1 || !o.Bounds.Valid() {
			return fmt.Errorf("对象 %s 记录无效", id)
		}
		d.types.mu.RLock()
		def, known := d.types.resolved[o.Type]
		d.types.mu.RUnlock()
		if !known || def.Version != o.Version {
			if strict {
				return fmt.Errorf("%s v%d 不可用", o.Type, o.Version)
			}
		} else if err := def.validate(o); err != nil {
			return err
		}
		if len(o.Ends) == 1 {
			return fmt.Errorf("%s 端点不足", id)
		}
		if len(o.Ends) == 0 && o.Parent == "" {
			continue
		}
		seen := map[string]bool{id: true}
		for _, end := range o.Ends {
			if _, ok := d.data[end]; !ok || seen[end] {
				return fmt.Errorf("%s 端点 %s 无效", id, end)
			}
			seen[end] = true
		}
		clear(seen)
		for parent := o.Parent; parent != ""; {
			p, ok := d.data[parent]
			if !ok || parent == id {
				return fmt.Errorf("%s 容器无效", id)
			}
			if seen[parent] {
				return fmt.Errorf("%s 容器循环", id)
			}
			seen[parent] = true
			parent = p.Parent
		}
	}
	return nil
}
func (d *Document) Edit(fn func(*Tx) error) error { return d.Apply(0, false, fn) }
func (d *Document) Apply(expected uint64, check bool, fn func(*Tx) error) error {
	return d.apply(expected, check, false, fn)
}
func (d *Document) apply(expected uint64, check, external bool, fn func(*Tx) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if check && d.revision != expected {
		return fmt.Errorf("文档已修改，请重试")
	}
	tx := &Tx{doc: d, writes: map[string]Object{}}
	if err := fn(tx); err != nil {
		return err
	}
	changes := make([]Change, 0, len(tx.ids))
	for _, id := range tx.ids {
		old, next := d.data[id], tx.writes[id]
		if id == "" {
			return fmt.Errorf("空对象 ID")
		}
		if reflect.DeepEqual(old, next) {
			continue
		}
		changes = append(changes, Change{old, next})
	}
	cs := ChangeSet{Document: d.id, Changes: changes, External: external}
	for _, name := range slices.Sorted(maps.Keys(tx.files)) {
		old, next := d.files[name], tx.files[name]
		if !sameFile(old, next) {
			cs.Files = append(cs.Files, FileChange{Name: name, Before: old, After: next})
		}
	}
	if len(changes) == 0 && len(cs.Files) == 0 {
		if external {
			return fmt.Errorf("外部变化集未产生变更")
		}
		return nil
	}
	d.replay(cs, false)
	if err := d.validate(tx.writes, !external); err != nil {
		d.replay(cs, true)
		return err
	}
	for _, c := range changes {
		if id := c.After.ID; id != "" && !d.known[id] {
			d.order = append(d.order, id)
			d.known[id] = true
		}
	}
	if external {
		d.undo = nil
	} else {
		d.undo = append(d.undo, cs)
	}
	if len(d.undo) > 256 {
		d.undo[0] = ChangeSet{}
		d.undo = d.undo[1:]
	}
	d.redo = nil
	d.notify(cs)
	return nil
}
func (d *Document) replay(cs ChangeSet, reverse bool) {
	for _, f := range cs.Files {
		data := f.After
		if reverse {
			data = f.Before
		}
		if data == nil {
			delete(d.files, f.Name)
			continue
		}
		if d.files == nil {
			d.files = map[string][]byte{}
		}
		d.files[f.Name] = data
	}
	for _, c := range cs.Changes {
		src, dst := c.Before, c.After
		if reverse {
			src, dst = dst, src
		}
		d.index(src, false)
		d.index(dst, true)
		if dst.ID == "" {
			delete(d.data, src.ID)
		} else {
			d.data[dst.ID] = dst
		}
	}
}
func (d *Document) notify(cs ChangeSet) {
	d.revision++
	cs.Revision = d.revision
	if len(cs.Files) > 0 {
		d.fileRevision = d.revision
	}
	if len(d.log) >= 64 {
		d.log[0] = ChangeSet{}
		d.log = d.log[1:]
	}
	d.log = append(d.log, cs)
	d.signal()
}
func (d *Document) signal() {
	for c := range d.subscribers {
		select {
		case <-c:
		default:
		}
		c <- d.revision
	}
}
func (d *Document) History(redo bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	from, to := &d.undo, &d.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return false
	}
	i := len(*from) - 1
	cs := (*from)[i]
	(*from)[i] = ChangeSet{}
	*from = (*from)[:i]
	*to = append(*to, cs)
	d.replay(cs, !redo)
	if !redo {
		cs.Changes = slices.Clone(cs.Changes)
		for i, c := range cs.Changes {
			cs.Changes[i].Before, cs.Changes[i].After = c.After, c.Before
		}
		cs.Files = slices.Clone(cs.Files)
		for i, f := range cs.Files {
			cs.Files[i].Before, cs.Files[i].After = f.After, f.Before
		}
	}
	d.notify(cs)
	return true
}
func (d *Document) CanUndo(redo bool) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if redo {
		return len(d.redo) > 0
	}
	return len(d.undo) > 0
}

// A slow reader falls back to a fresh snapshot when the bounded journal has expired.
func (d *Document) Since(revision uint64) ([]ChangeSet, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if revision > d.revision || d.revision-revision > uint64(len(d.log)) {
		return nil, false
	}
	out := slices.Clone(d.log[len(d.log)-int(d.revision-revision):])
	for i, cs := range out {
		out[i].Files = slices.Clone(cs.Files)
		for j, f := range cs.Files {
			out[i].Files[j].Before = slices.Clone(f.Before)
			out[i].Files[j].After = slices.Clone(f.After)
		}
		out[i].Changes = make([]Change, len(cs.Changes))
		for j, c := range cs.Changes {
			out[i].Changes[j] = Change{Before: c.Before.Clone(), After: c.After.Clone()}
		}
	}
	return out, true
}

func (d *Document) Receive(cs ChangeSet) error {
	if cs.Document != d.id || cs.Revision == 0 || len(cs.Changes) == 0 && len(cs.Files) == 0 {
		return fmt.Errorf("无效变化集")
	}
	return d.apply(cs.Revision-1, true, true, func(tx *Tx) error {
		for _, f := range cs.Files {
			if _, duplicate := tx.files[f.Name]; duplicate || !sameFile(d.files[f.Name], f.Before) {
				return fmt.Errorf("附件冲突 %s", f.Name)
			}
			if err := tx.SetFile(f.Name, f.After); err != nil {
				return err
			}
		}
		for _, c := range cs.Changes {
			id := c.ID()
			if id == "" || c.Before.ID != "" && c.Before.ID != id {
				return fmt.Errorf("对象身份不一致")
			}
			if _, duplicate := tx.writes[id]; duplicate {
				return fmt.Errorf("重复变化 %s", id)
			}
			old, exists := tx.Get(id)
			if exists != (c.Before.ID != "") || exists && !reflect.DeepEqual(old, c.Before.Clone()) {
				return fmt.Errorf("源对象已改变 %s", id)
			}
			if c.After.ID == "" {
				tx.Delete(id)
			} else {
				tx.Put(c.After)
			}
		}
		return nil
	})
}
