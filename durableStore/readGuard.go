package durableStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"sync"

	"github.com/DanielSvub/stream"
)

type DurableReadGuard struct {
	inner  store.ReadStoreGuard
	unlock func()
	once   sync.Once
	closed bool
}

func (g *DurableReadGuard) Schema() (query.Schema, error) {
	if g.closed {
		return query.Schema{}, fmt.Errorf("write guard is closed")
	}
	return g.inner.Schema()
}

func (g *DurableReadGuard) AllNodes() (stream.Producer[store.Node], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.AllNodes()
}

func (g *DurableReadGuard) AllEdges() (stream.Producer[store.Edge], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.AllEdges()
}

func (g *DurableReadGuard) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.ScanNodes(label)
}

func (g *DurableReadGuard) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	if g.closed {
		return store.Node{}, false, fmt.Errorf("write guard is closed")
	}
	return g.inner.LookupNode(label, value)
}

func (g *DurableReadGuard) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.RangeNodes(label, comparison, value)
}

func (g *DurableReadGuard) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.ScanEdges(label)
}

func (g *DurableReadGuard) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	if g.closed {
		return store.Edge{}, false, fmt.Errorf("write guard is closed")
	}
	return g.inner.LookupEdge(label, from, to)
}

func (g *DurableReadGuard) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.ExpandOut(label, from)
}

func (g *DurableReadGuard) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	if g.closed {
		return nil, fmt.Errorf("write guard is closed")
	}
	return g.inner.ExpandIn(label, to)
}

func (g *DurableReadGuard) Close() error {
	if g == nil || g.closed {
		return nil
	}

	var err error
	g.once.Do(func() {
		if g.inner != nil {
			err = g.inner.Close()
		}
		if g.unlock != nil {
			g.unlock()
		}
	})
	g.closed = true
	return err
}
