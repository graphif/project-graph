package graph

import (
	"cmp"
	"slices"
)

// Spatial retains object order in its leaves so overlapping hits follow paint order.
type Spatial struct {
	root   *box
	leaves map[string]*box
}

type box struct {
	bounds              Rect
	left, right, parent *box
	height              int
	item                *Entry
}
type Entry struct {
	Object Object
	Bounds Rect
	Order  int
}

func (s *Spatial) Bounds() Rect {
	if s.root == nil {
		return Rect{}
	}
	return s.root.bounds
}
func (s *Spatial) Len() int { return len(s.leaves) }
func (s *Spatial) Get(id string) *Entry {
	if b := s.leaves[id]; b != nil {
		return b.item
	}
	return nil
}
func (b *box) refresh() {
	b.bounds = b.left.bounds.Union(b.right.bounds)
	b.height = 1 + max(b.left.height, b.right.height)
}
func (s *Spatial) replace(old, next *box) {
	next.parent = old.parent
	if old.parent == nil {
		s.root = next
	} else if old.parent.left == old {
		old.parent.left = next
	} else {
		old.parent.right = next
	}
}
func (s *Spatial) balance(b *box) {
	for b != nil {
		if b.left.height > b.right.height+1 || b.right.height > b.left.height+1 {
			// Sibling order has no spatial meaning. Promote the tall child and move its shorter branch down.
			if b.left.height > b.right.height {
				b.left, b.right = b.right, b.left
			}
			taller := b.right
			if taller.left.height > taller.right.height {
				taller.left, taller.right = taller.right, taller.left
			}
			s.replace(b, taller)
			b.right = taller.left
			b.right.parent = b
			taller.left = b
			b.parent = taller
		}
		b.refresh()
		b = b.parent
	}
}
func (s *Spatial) Delete(id string) {
	b := s.leaves[id]
	if b == nil {
		return
	}
	delete(s.leaves, id)
	p := b.parent
	if p == nil {
		s.root = nil
		return
	}
	other := p.left
	if other == b {
		other = p.right
	}
	s.replace(p, other)
	s.balance(other.parent)
}
func (s *Spatial) Set(item *Entry) {
	id := item.Object.ID
	if s.leaves == nil {
		s.leaves = map[string]*box{}
	}
	if old := s.leaves[id]; old != nil {
		if old.bounds == item.Bounds {
			old.item = item
			return
		}
		s.Delete(id)
	}
	leaf := &box{bounds: item.Bounds, item: item}
	s.leaves[id] = leaf
	if s.root == nil {
		s.root = leaf
		return
	}
	cost := func(b *box) float64 { u := b.bounds.Union(item.Bounds); return u[2] + u[3] - b.bounds[2] - b.bounds[3] }
	node := s.root
	for node.item == nil {
		if cost(node.left) < cost(node.right) {
			node = node.left
		} else {
			node = node.right
		}
	}
	parent := &box{left: node, right: leaf}
	s.replace(node, parent)
	node.parent = parent
	leaf.parent = parent
	s.balance(parent)
}
func (b *box) collect(area Rect, out []*Entry) []*Entry {
	if b == nil || !b.bounds.Intersects(area) {
		return out
	}
	if b.item != nil {
		return append(out, b.item)
	}
	out = b.left.collect(area, out)
	return b.right.collect(area, out)
}
func (s *Spatial) Query(area Rect, out []*Entry) []*Entry {
	start := len(out)
	out = s.root.collect(area, out)
	slices.SortFunc(out[start:], func(a, b *Entry) int { return cmp.Compare(a.Order, b.Order) })
	return out
}
