package indexedStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"sync"

	"github.com/DanielSvub/stream"
)

type ReadGuard struct {
	store  *IndexedStore
	once   sync.Once
	closed bool
}

func newReadGuard(store *IndexedStore) *ReadGuard {
	return &ReadGuard{store: store}
}

func (g *ReadGuard) ensureOpen() error {
	if g.closed {
		return fmt.Errorf("read guard is closed")
	}
	return nil
}

func (g *ReadGuard) Schema() (query.Schema, error) {
	if err := g.ensureOpen(); err != nil {
		return query.Schema{}, err
	}
	return g.store.Schema()
}

func (g *ReadGuard) AllNodes() (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.AllNodes()
}

func (g *ReadGuard) AllEdges() (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.AllEdges()
}

func (g *ReadGuard) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.ScanNodes(label)
}

func (g *ReadGuard) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Node{}, false, err
	}
	return g.store.LookupNode(label, value)
}

func (g *ReadGuard) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.RangeNodes(label, comparison, value)
}

func (g *ReadGuard) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.ScanEdges(label)
}

func (g *ReadGuard) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Edge{}, false, err
	}
	return g.store.LookupEdge(label, from, to)
}

func (g *ReadGuard) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.ExpandOut(label, from)
}

func (g *ReadGuard) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.store.ExpandIn(label, to)
}

func (g *ReadGuard) Close() error {
	if g == nil || g.store == nil {
		return nil
	}

	g.once.Do(func() {
		g.closed = true
		g.store.mu.RUnlock()
	})
	return nil
}
