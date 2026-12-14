package indexedStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"math"

	collection "github.com/relspeek-com/granitedb-indexes"
)

var _ store.IDWriteStoreGuard = (*WriteGuard)(nil)

// AddNodesWithIDs stages inserts with caller-supplied identities. Identical
// inserts are idempotent, while distinct IDs can temporarily share a value.
func (g *WriteGuard) AddNodesWithIDs(ids []store.NodeID, nodes ...store.NodeInput) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if len(ids) != len(nodes) {
		return fmt.Errorf("node ID count does not match inputs")
	}
	staged := make([]store.Node, 0, len(nodes))
	seen := make(map[store.NodeID]store.Node)
	nextID := g.buffer.lastNodeId
	for i, input := range nodes {
		id := ids[i]
		if id == math.MaxUint64 {
			return fmt.Errorf("node ID %d exhausts the allocator", id)
		}
		if input.Value == nil {
			return fmt.Errorf("nil node value")
		}
		if _, err := g.nodeLabelSpec(input); err != nil {
			return err
		}
		node := store.Node{ID: id, Label: input.Label, Value: input.Value}
		previous, found := seen[id]
		bufferedNode, buffered := g.buffer.nodeByID(id)
		if !found {
			previous, found = bufferedNode, buffered
		}
		if !found {
			stored, ok, err := g.store.nodeRecordFromDataByID(id)
			if err != nil {
				return err
			}
			previous, found = storeNodeFromRecord(stored), ok
		}
		if found && !sameNode(previous, node) {
			return fmt.Errorf("node ID %d has a conflicting payload", id)
		}
		if _, duplicate := seen[id]; !duplicate && !buffered {
			staged = append(staged, node)
		}
		seen[id] = node
		nextID = max(nextID, id+1)
	}
	if len(staged) > 0 {
		g.buffer.actions = append(g.buffer.actions, addNodesAction{nodes: staged})
	}
	g.buffer.lastNodeId = nextID
	return nil
}

func (g *WriteGuard) AddEdgesWithIDs(ids []store.EdgeID, edges ...store.EdgeInput) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if len(ids) != len(edges) {
		return fmt.Errorf("edge ID count does not match inputs")
	}
	staged := make([]store.Edge, 0, len(edges))
	seen := make(map[store.EdgeID]store.Edge)
	nextID := g.buffer.lastEdgeId
	for i, input := range edges {
		id := ids[i]
		if id == math.MaxUint64 {
			return fmt.Errorf("edge ID %d exhausts the allocator", id)
		}
		if _, ok, err := g.edgeLabelSpec(input.Label); err != nil {
			return err
		} else if !ok {
			return fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, input.Label)
		}
		from, err := g.nodeByID(input.From, "from")
		if err != nil {
			return err
		}
		to, err := g.nodeByID(input.To, "to")
		if err != nil {
			return err
		}
		edge := store.Edge{ID: id, Label: input.Label, From: from, To: to}
		previous, found := seen[id]
		bufferedEdge, buffered := g.buffer.edgeByID(id)
		if !found {
			previous, found = bufferedEdge, buffered
		}
		if !found {
			stored, ok, err := g.store.edgeRecordByIDLocked(id)
			if err != nil {
				return err
			}
			previous = store.Edge{ID: stored.Id, Label: stored.Label, From: store.Node{ID: stored.From}, To: store.Node{ID: stored.To}}
			found = ok
		}
		if found && !sameEdge(previous, edge) {
			return fmt.Errorf("edge ID %d has a conflicting payload", id)
		}
		if _, duplicate := seen[id]; !duplicate && !buffered {
			staged = append(staged, edge)
		}
		seen[id] = edge
		nextID = max(nextID, id+1)
	}
	if len(staged) > 0 {
		g.buffer.actions = append(g.buffer.actions, addEdgesAction{edges: staged})
	}
	g.buffer.lastEdgeId = nextID
	return nil
}

func sameNode(a, b store.Node) bool {
	return a.ID == b.ID && a.Label == b.Label && valuesEqual(a.Value, b.Value)
}

func sameEdge(a, b store.Edge) bool {
	return a.ID == b.ID && a.Label == b.Label && a.From.ID == b.From.ID && a.To.ID == b.To.ID
}

// Read the row itself: node data and its type metadata can have been persisted
// separately when a previous commit was interrupted.
func (s *IndexedStore) nodeRecordFromDataByID(id store.NodeID) (NodeRecord, bool, error) {
	for i, col := range s.nodeCollections() {
		rec, found, err := nodeConfFromCollectionByID(col, id)
		if err != nil {
			return NodeRecord{}, false, err
		}
		if !found {
			continue
		}
		var node NodeRecord
		switch i {
		case 0:
			node, err = nodeRecordFromConf[string](s, rec)
		case 1:
			node, err = nodeRecordFromConf[int64](s, rec)
		case 2:
			node, err = nodeRecordFromConf[float64](s, rec)
		case 3:
			node, err = nodeRecordFromConf[bool](s, rec)
		}
		return node, true, err
	}
	return NodeRecord{}, false, nil
}

func (s *IndexedStore) insertNodeWithID(node store.Node) error {
	stored, found, err := s.nodeRecordFromDataByID(node.ID)
	if err != nil {
		return err
	}
	if found && !sameNode(storeNodeFromRecord(stored), node) {
		return fmt.Errorf("node ID %d has a conflicting payload", node.ID)
	}
	metadata, known, err := s.idTypeForID(node.ID)
	if err != nil {
		return err
	}
	if known && metadata.valueType != node.Value.Type() {
		return fmt.Errorf("node ID %d has conflicting type metadata", node.ID)
	}
	if !known {
		if err := s.putIdType(idTypeFromValues(node.ID, node.Value.Type())); err != nil {
			return err
		}
	}
	if found {
		return nil
	}
	spec, ok, err := s.nodeLabelSpec(node.Label)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, node.Label)
	}
	col, err := s.nodeCollectionForValue(node.Value)
	if err != nil {
		return err
	}
	rec := collection.RecordConf{Cols: []collection.FielderConf{
		collection.FieldConf[store.NodeID]{Value: node.ID},
		collection.FieldConf[Label]{Value: spec.labelKey},
	}}
	switch value := query.ToQueryValue(node.Value).(type) {
	case string:
		rec.Cols = append(rec.Cols, collection.FieldConf[string]{Value: value})
	case int64:
		rec.Cols = append(rec.Cols, collection.FieldConf[int64]{Value: value})
	case float64:
		rec.Cols = append(rec.Cols, collection.FieldConf[float64]{Value: value})
	case bool:
		rec.Cols = append(rec.Cols, collection.FieldConf[bool]{Value: value})
	}
	_, err = col.AddRecord(rec)
	return err
}

func (s *IndexedStore) insertEdgeWithID(edge store.Edge) error {
	stored, found, err := s.edgeRecordByIDLocked(edge.ID)
	if err != nil {
		return err
	}
	if found {
		if stored.Label != edge.Label || stored.From != edge.From.ID || stored.To != edge.To.ID {
			return fmt.Errorf("edge ID %d has a conflicting payload", edge.ID)
		}
		return nil
	}
	spec, ok, err := s.edgeLabelSpec(edge.Label)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, edge.Label)
	}
	_, err = s.edges.AddRecord(collection.RecordConf{Cols: []collection.FielderConf{
		collection.FieldConf[store.EdgeID]{Value: edge.ID},
		collection.FieldConf[store.NodeID]{Value: edge.From.ID},
		collection.FieldConf[store.NodeID]{Value: edge.To.ID},
		collection.FieldConf[Label]{Value: spec.labelKey},
	}})
	return err
}
