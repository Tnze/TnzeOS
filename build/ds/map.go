package ds

import (
	"cmp"
	"iter"

	"github.com/google/btree"
)

type KeyValue[K, V any] struct {
	Key   K
	Value V
}

func compare[K cmp.Ordered, V any](a, b *KeyValue[K, V]) bool {
	return cmp.Compare(a.Key, b.Key) < 0
}

type BTreeMap[K cmp.Ordered, V any] struct {
	inner *btree.BTreeG[*KeyValue[K, V]]
}

func NewBTreeMap[K cmp.Ordered, V any]() *BTreeMap[K, V] {
	return &BTreeMap[K, V]{
		inner: btree.NewG(6, compare[K, V]),
	}
}

func (b *BTreeMap[K, V]) AscendAll() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		b.inner.Ascend(func(item *KeyValue[K, V]) bool {
			return yield(item.Key, item.Value)
		})
	}
}

func (b *BTreeMap[K, V]) AscendKeys() iter.Seq[K] {
	return func(yield func(K) bool) {
		b.inner.Ascend(func(item *KeyValue[K, V]) bool {
			return yield(item.Key)
		})
	}
}

func (b *BTreeMap[K, V]) AscendValues() iter.Seq[V] {
	return func(yield func(V) bool) {
		b.inner.Ascend(func(item *KeyValue[K, V]) bool {
			return yield(item.Value)
		})
	}
}

func (b *BTreeMap[K, V]) DescendAll() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		b.inner.Descend(func(item *KeyValue[K, V]) bool {
			return yield(item.Key, item.Value)
		})
	}
}

func (b *BTreeMap[K, V]) DescendKeys() iter.Seq[K] {
	return func(yield func(K) bool) {
		b.inner.Descend(func(item *KeyValue[K, V]) bool {
			return yield(item.Key)
		})
	}
}

func (b *BTreeMap[K, V]) DescendValues() iter.Seq[V] {
	return func(yield func(V) bool) {
		b.inner.Descend(func(item *KeyValue[K, V]) bool {
			return yield(item.Value)
		})
	}
}

func (b *BTreeMap[K, V]) Get(key K) (value V, ok bool) {
	var entry *KeyValue[K, V]
	entry, ok = b.inner.Get(&KeyValue[K, V]{Key: key})
	if ok {
		value = entry.Value
	}
	return
}

func (b *BTreeMap[K, V]) Put(key K, value V) (old V, replaced bool) {
	var entry *KeyValue[K, V]
	entry, replaced = b.inner.ReplaceOrInsert(&KeyValue[K, V]{Key: key, Value: value})
	if replaced {
		old = entry.Value
	}
	return
}

func (b *BTreeMap[K, V]) Len() int {
	return b.inner.Len()
}
