package durableStore

import (
	"errors"
	"fmt"
	"github.com/relspeek-com/granitedb/durableStore/WAL"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"sync"

	"github.com/DanielSvub/stream"
)

type DurableWriteGuard struct {
	store  *DurableStore
	inner  store.WriteStoreGuard
	once   sync.Once
	closed bool
	err    error
}

func newDurableWriteGuard(ds *DurableStore) (*DurableWriteGuard, error) {
	inner, err := ds.Store.Write()
	if err != nil {
		return nil, err
	}
	g := &DurableWriteGuard{store: ds, inner: inner}
	if err := g.append(&WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionBeginTransaction},
	}); err != nil {
		return nil, errors.Join(err, g.rollbackInner())
	}
	return g, nil
}

func (g *DurableWriteGuard) ensureOpen() error {
	if g.closed {
		return fmt.Errorf("write guard is closed")
	}
	if g.err != nil {
		return g.err
	}
	return nil
}

func (g *DurableWriteGuard) Schema() (query.Schema, error) {
	if err := g.ensureOpen(); err != nil {
		return query.Schema{}, err
	}
	return g.inner.Schema()
}

func (g *DurableWriteGuard) AllNodes() (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.AllNodes()
}

func (g *DurableWriteGuard) AllEdges() (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.AllEdges()
}

func (g *DurableWriteGuard) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.ScanNodes(label)
}

func (g *DurableWriteGuard) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Node{}, false, err
	}
	return g.inner.LookupNode(label, value)
}

func (g *DurableWriteGuard) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.RangeNodes(label, comparison, value)
}

func (g *DurableWriteGuard) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.ScanEdges(label)
}

func (g *DurableWriteGuard) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Edge{}, false, err
	}
	return g.inner.LookupEdge(label, from, to)
}

func (g *DurableWriteGuard) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.ExpandOut(label, from)
}

func (g *DurableWriteGuard) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	return g.inner.ExpandIn(label, to)
}

func (g *DurableWriteGuard) RegisterNodeLabel(label query.Label, valueType query.ValueType) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	action := &WAL.RegisterNodeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionRegisterNodeLabel},
		Label:        label,
		ValueType:    valueType,
	}
	if err := g.append(action); err != nil {
		return err
	}
	if err := g.inner.RegisterNodeLabel(label, valueType); err != nil {
		g.err = err
		return err
	}
	return nil
}

func (g *DurableWriteGuard) RegisterEdgeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	action := &WAL.RegisterEdgeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionRegisterEdgeLabel},
		Label:        label,
	}
	if err := g.append(action); err != nil {
		return err
	}
	if err := g.inner.RegisterEdgeLabel(label); err != nil {
		g.err = err
		return err
	}
	return nil
}

func (g *DurableWriteGuard) UnregisterNodeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	action := &WAL.UnregisterNodeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionUnregisterNodeLabel},
		Label:        label,
	}
	if err := g.append(action); err != nil {
		return err
	}
	if err := g.inner.UnregisterNodeLabel(label); err != nil {
		g.err = err
		return err
	}
	return nil
}

func (g *DurableWriteGuard) UnregisterEdgeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	action := &WAL.UnregisterEdgeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionUnregisterEdgeLabel},
		Label:        label,
	}
	if err := g.append(action); err != nil {
		return err
	}
	if err := g.inner.UnregisterEdgeLabel(label); err != nil {
		g.err = err
		return err
	}
	return nil
}

func (g *DurableWriteGuard) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	if err := g.ensureOpen(); err != nil {
		return store.SchemaMutationResult{}, err
	}
	action := &WAL.UnregisterNodeLabelCascadeAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionUnregisterNodeLabelCascade},
		Label:        label,
	}
	if err := g.append(action); err != nil {
		return store.SchemaMutationResult{}, err
	}
	result, err := g.inner.UnregisterNodeLabelCascade(label)
	if err != nil {
		g.err = err
		return store.SchemaMutationResult{}, err
	}
	return result, nil
}

func (g *DurableWriteGuard) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	if err := g.ensureOpen(); err != nil {
		return store.SchemaMutationResult{}, err
	}
	action := &WAL.UnregisterEdgeLabelCascadeAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionUnregisterEdgeLabelCascade},
		Label:        label,
	}
	if err := g.append(action); err != nil {
		return store.SchemaMutationResult{}, err
	}
	result, err := g.inner.UnregisterEdgeLabelCascade(label)
	if err != nil {
		g.err = err
		return store.SchemaMutationResult{}, err
	}
	return result, nil
}

func (g *DurableWriteGuard) AddNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return nil, 0, err
	}
	walNodes, err := encodeWALNodeInputs(nodes)
	if err != nil {
		g.err = err
		return nil, 0, err
	}
	// The inner guard stages inserts in memory. Capture the assigned IDs before
	// logging; Commit persists the WAL commit marker before the staged data.
	ids, count, err := g.inner.AddNodes(nodes...)
	if err != nil {
		g.err = err
		return nil, 0, err
	}
	if len(ids) != len(nodes) {
		g.err = fmt.Errorf("add nodes returned %d IDs for %d inputs", len(ids), len(nodes))
		return nil, 0, g.err
	}
	action := &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionAddNodes},
		Nodes:        walNodes,
		NodeIDs:      ids,
	}
	if err := g.append(action); err != nil {
		return nil, 0, err
	}
	return ids, count, nil
}

func (g *DurableWriteGuard) PatchNodes(patches ...store.NodePatch) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	walPatches, err := encodeWALNodePatches(patches)
	if err != nil {
		g.err = err
		return 0, err
	}
	action := &WAL.PatchNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionPatchNodes},
		Patches:      walPatches,
	}
	if err := g.append(action); err != nil {
		return 0, err
	}
	count, err := g.inner.PatchNodes(patches...)
	if err != nil {
		g.err = err
		return 0, err
	}
	return count, nil
}

func (g *DurableWriteGuard) AddEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return nil, 0, err
	}
	walEdges, err := encodeWALEdgeInputs(edges)
	if err != nil {
		g.err = err
		return nil, 0, err
	}
	ids, count, err := g.inner.AddEdges(edges...)
	if err != nil {
		g.err = err
		return nil, 0, err
	}
	if len(ids) != len(edges) {
		g.err = fmt.Errorf("add edges returned %d IDs for %d inputs", len(ids), len(edges))
		return nil, 0, g.err
	}
	action := &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionAddEdges},
		Edges:        walEdges,
		EdgeIDs:      ids,
	}
	if err := g.append(action); err != nil {
		return nil, 0, err
	}
	return ids, count, nil
}

func (g *DurableWriteGuard) DetachDeleteNodes(ids ...store.NodeID) (uint64, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, 0, err
	}
	action := &WAL.DetachDeleteNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionDetachDeleteNodes},
		NodeIDs:      ids,
	}
	if err := g.append(action); err != nil {
		return 0, 0, err
	}
	nodesDeleted, edgesDeleted, err := g.inner.DetachDeleteNodes(ids...)
	if err != nil {
		g.err = err
		return 0, 0, err
	}
	return nodesDeleted, edgesDeleted, nil
}

func (g *DurableWriteGuard) DeleteNodes(ids ...store.NodeID) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	action := &WAL.DeleteNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionDeleteNodes},
		NodeIDs:      ids,
	}
	if err := g.append(action); err != nil {
		return 0, err
	}
	count, err := g.inner.DeleteNodes(ids...)
	if err != nil {
		g.err = err
		return 0, err
	}
	return count, nil
}

func (g *DurableWriteGuard) DeleteEdges(ids ...store.EdgeID) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	action := &WAL.DeleteEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: g.store.lastLSN, Type: WAL.ActionDeleteEdges},
		EdgeIDs:      ids,
	}
	if err := g.append(action); err != nil {
		return 0, err
	}
	count, err := g.inner.DeleteEdges(ids...)
	if err != nil {
		g.err = err
		return 0, err
	}
	return count, nil
}

func (g *DurableWriteGuard) Commit() error {
	var err error
	g.once.Do(func() {
		defer g.store.mu.Unlock()
		g.closed = true
		if g.err != nil {
			err = errors.Join(g.err, g.rollbackInner())
			return
		}
		commitLSN := g.store.lastLSN
		if appendErr := g.store.WAL.CommitTransaction(commitLSN); appendErr != nil {
			err = errors.Join(appendErr, g.rollbackInner())
			return
		}
		g.store.lastLSN++
		err = g.inner.Commit()
		if err != nil {
			return
		}
		err = g.store.WAL.Checkpoint(commitLSN)
	})
	return err
}

func (g *DurableWriteGuard) Rollback() error {
	var err error
	g.once.Do(func() {
		defer g.store.mu.Unlock()
		g.closed = true
		err = g.rollbackInner()
	})
	return err
}

func (g *DurableWriteGuard) rollbackInner() error {
	return g.inner.Rollback()
}

func (g *DurableWriteGuard) append(action WAL.Action) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if err := g.store.WAL.Append(action); err != nil {
		g.err = err
		return err
	}
	g.store.lastLSN++
	return nil
}
