// Package memstore provides an in-memory implementation of [store.RWStore]
// for use in tests and interactive exploration.
//
// All methods are safe for concurrent use.
package memstore

import (
	"fmt"
	"sync"

	"github.com/DanielSvub/stream"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// Compile-time check: *Store satisfies store.RWStore.
var _ store.RWStore = (*Store)(nil)

// nodeKey is the deduplication key for nodes.
// query.Value is used as a map key; this is safe because all concrete implementors
// (Lit[string], Lit[int64], Lit[float64], Lit[bool]) are comparable structs.
type nodeKey struct {
	Label query.Label
	Value query.Value
}

// edgeKey is the deduplication key for edges.
type edgeKey struct {
	From  store.NodeID
	Label query.Label
	To    store.NodeID
}

// Store is a thread-safe, in-memory implementation of store.RWStore.
// Use [New] to map one. The zero value is not usable.
type Store struct {
	mu sync.RWMutex

	nextNodeID store.NodeID
	nodes      map[store.NodeID]store.NodeInput
	nodeIndex  map[nodeKey]store.NodeID
	nodeLabels map[query.Label]query.ValueType

	nextEdgeID store.EdgeID
	edges      map[store.EdgeID]store.EdgeInput
	edgeIndex  map[edgeKey]store.EdgeID
	edgeLabels map[query.Label]struct{}
}

// New returns a new, empty Store ready for use.
func New() *Store {
	return &Store{
		nextNodeID: 1,
		nodes:      make(map[store.NodeID]store.NodeInput),
		nodeIndex:  make(map[nodeKey]store.NodeID),
		nodeLabels: make(map[query.Label]query.ValueType),
		nextEdgeID: 1,
		edges:      make(map[store.EdgeID]store.EdgeInput),
		edgeIndex:  make(map[edgeKey]store.EdgeID),
		edgeLabels: make(map[query.Label]struct{}),
	}
}

func (s *Store) addNodeLocked(label query.Label, value query.Value) (store.NodeID, bool) {
	k := nodeKey{Label: label, Value: value}
	if id, ok := s.nodeIndex[k]; ok {
		return id, false
	}

	id := s.nextNodeID
	s.nextNodeID++
	s.nodes[id] = store.NodeInput{Label: label, Value: value}
	s.nodeIndex[k] = id
	return id, true
}

func (s *Store) addEdgeLocked(from, to store.NodeID, label query.Label) (store.EdgeID, bool, error) {
	if _, ok := s.nodes[from]; !ok {
		return 0, false, fmt.Errorf("memstore: node %d (from) does not exist", from)
	}
	if _, ok := s.nodes[to]; !ok {
		return 0, false, fmt.Errorf("memstore: node %d (to) does not exist", to)
	}

	k := edgeKey{From: from, Label: label, To: to}
	if id, ok := s.edgeIndex[k]; ok {
		return id, false, nil
	}

	id := s.nextEdgeID
	s.nextEdgeID++
	s.edges[id] = store.EdgeInput{From: from, Label: label, To: to}
	s.edgeIndex[k] = id
	return id, true, nil
}

func (s *Store) deleteNodeLocked(id store.NodeID, node store.NodeInput) {
	delete(s.nodes, id)
	delete(s.nodeIndex, nodeKey{Label: node.Label, Value: node.Value})
}

func (s *Store) deleteEdgeLocked(id store.EdgeID, edge store.EdgeInput) {
	delete(s.edges, id)
	delete(s.edgeIndex, edgeKey{From: edge.From, Label: edge.Label, To: edge.To})
}

func (s *Store) requireNodeLabelLocked(label query.Label) (query.ValueType, error) {
	valueType, ok := s.nodeLabels[label]
	if !ok {
		return 0, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}
	return valueType, nil
}

func (s *Store) requireNodeValueTypeLocked(label query.Label, value query.Value) error {
	valueType, err := s.requireNodeLabelLocked(label)
	if err != nil {
		return err
	}
	if value.Type() != valueType {
		return fmt.Errorf("%w: node label %q expects %v, got %v", store.ErrNodeValueTypeMismatch, label, valueType, value.Type())
	}
	return nil
}

func (s *Store) requireEdgeLabelLocked(label query.Label) error {
	if _, ok := s.edgeLabels[label]; !ok {
		return fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}
	return nil
}

func (s *Store) requireEdgeInputLocked(edge store.EdgeInput) error {
	if err := s.requireEdgeLabelLocked(edge.Label); err != nil {
		return err
	}
	if _, ok := s.nodes[edge.From]; !ok {
		return fmt.Errorf("memstore: node %d (from) does not exist", edge.From)
	}
	if _, ok := s.nodes[edge.To]; !ok {
		return fmt.Errorf("memstore: node %d (to) does not exist", edge.To)
	}
	return nil
}

// AddNodes stores nodes identified by (label, value).
// Returns one ID per input, preserving order and deduplicating by label+value.
func (s *Store) AddNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	ids := make([]store.NodeID, 0, len(nodes))
	count := uint64(0)
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, node := range nodes {
		if err := s.requireNodeValueTypeLocked(node.Label, node.Value); err != nil {
			return nil, 0, err
		}
	}

	for _, node := range nodes {
		id, ok := s.addNodeLocked(node.Label, node.Value)
		ids = append(ids, id)
		if ok {
			count++
		}
	}
	return ids, count, nil
}

func (s *Store) PatchNodes(patches ...store.NodePatch) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resolved := make(map[store.NodeID]store.NodeInput, len(patches))
	for _, patch := range patches {
		if _, duplicate := resolved[patch.ID]; duplicate {
			return 0, fmt.Errorf("memstore: duplicate node patch for %d", patch.ID)
		}
		node, ok := s.nodes[patch.ID]
		if !ok {
			return 0, fmt.Errorf("memstore: node %d does not exist", patch.ID)
		}
		if patch.Label != "" {
			node.Label = patch.Label
		}
		if patch.Value != nil {
			node.Value = patch.Value
		}
		if err := s.requireNodeValueTypeLocked(node.Label, node.Value); err != nil {
			return 0, err
		}
		resolved[patch.ID] = node
	}

	identities := make(map[nodeKey]store.NodeID, len(s.nodes))
	for id, node := range s.nodes {
		if patched, ok := resolved[id]; ok {
			node = patched
		}
		key := nodeKey{Label: node.Label, Value: node.Value}
		if existing, duplicate := identities[key]; duplicate && existing != id {
			return 0, fmt.Errorf("memstore: node patch creates duplicate node (%q, %v)", node.Label, query.ToQueryValue(node.Value))
		}
		identities[key] = id
	}

	var changed uint64
	for id, node := range resolved {
		if s.nodes[id] == node {
			continue
		}
		delete(s.nodeIndex, nodeKey{Label: s.nodes[id].Label, Value: s.nodes[id].Value})
	}
	for id, node := range resolved {
		if s.nodes[id] == node {
			continue
		}
		s.nodes[id] = node
		s.nodeIndex[nodeKey{Label: node.Label, Value: node.Value}] = id
		changed++
	}
	return changed, nil
}

// AddEdges stores directed edges.
// Returns one ID per input, preserving order.
func (s *Store) AddEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	ids := make([]store.EdgeID, 0, len(edges))
	count := uint64(0)
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, edge := range edges {
		if err := s.requireEdgeInputLocked(edge); err != nil {
			return nil, 0, err
		}
	}

	for _, edge := range edges {
		id, ok, err := s.addEdgeLocked(edge.From, edge.To, edge.Label)
		if err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
		if ok {
			count++
		}
	}
	return ids, count, nil
}

// AddNode stores a single node.
func (s *Store) AddNode(label query.Label, value query.Value) (store.NodeID, error) {
	ids, _, err := s.AddNodes(store.NodeInput{Label: label, Value: value})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// AddEdge stores a single edge.
func (s *Store) AddEdge(from, to store.NodeID, label query.Label) (store.EdgeID, error) {
	ids, _, err := s.AddEdges(store.EdgeInput{From: from, To: to, Label: label})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// AllNodes returns every node currently stored.
func (s *Store) AllNodes() (stream.Producer[store.Node], error) {
	out := stream.NewChanneledInput[store.Node](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, rec := range s.nodes {
			if _, err := out.Write(storedNode(id, rec)); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}
		}
	}()
	return out, nil
}

// AllEdges returns every edge currently stored.
func (s *Store) AllEdges() (stream.Producer[store.Edge], error) {
	out := stream.NewChanneledInput[store.Edge](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, rec := range s.edges {
			edge, ok := s.storedEdgeLocked(id, rec)
			if !ok {
				continue
			}
			if _, err := out.Write(edge); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}
		}
	}()
	return out, nil
}

// ScanNodes returns every node with the given label.
func (s *Store) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	s.mu.RLock()
	if _, err := s.requireNodeLabelLocked(label); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	s.mu.RUnlock()

	out := stream.NewChanneledInput[store.Node](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, rec := range s.nodes {
			if rec.Label != label {
				continue
			}
			if _, err := out.Write(storedNode(id, rec)); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}
		}
	}()
	return out, nil
}

// LookupNode returns the exact node identified by (label, value), if it exists.
func (s *Store) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.requireNodeValueTypeLocked(label, value); err != nil {
		return store.Node{}, false, err
	}

	id, ok := s.nodeIndex[nodeKey{Label: label, Value: value}]
	if !ok {
		return store.Node{}, false, nil
	}
	rec, ok := s.nodes[id]
	if !ok {
		return store.Node{}, false, nil
	}
	return storedNode(id, rec), true, nil
}

// RangeNodes returns every node with the given label satisfying comparison to value.
func (s *Store) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	s.mu.RLock()
	if err := s.requireNodeValueTypeLocked(label, value); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	s.mu.RUnlock()

	out := stream.NewChanneledInput[store.Node](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, rec := range s.nodes {
			if rec.Label != label {
				continue
			}
			match, err := query.MatchesValueComparison(rec.Value, comparison, value)
			if !match || err != nil {
				// MatchValueComparison returns err only if left and right values have mismatched types, we can treat this case same as not matching
				continue
			}
			if _, err = out.Write(storedNode(id, rec)); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}

		}
	}()
	return out, nil
}

// ScanEdges returns every edge with the given label.
func (s *Store) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	s.mu.RLock()
	if err := s.requireEdgeLabelLocked(label); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	s.mu.RUnlock()

	out := stream.NewChanneledInput[store.Edge](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, rec := range s.edges {
			if rec.Label != label {
				continue
			}
			edge, ok := s.storedEdgeLocked(id, rec)
			if !ok {
				continue
			}
			if _, err := out.Write(edge); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}
		}
	}()
	return out, nil
}

// LookupEdge returns the exact edge identified by (label, from, to), if it exists.
func (s *Store) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.requireEdgeLabelLocked(label); err != nil {
		return store.Edge{}, false, err
	}

	edgeID, ok := s.edgeIndex[edgeKey{From: from, Label: label, To: to}]
	if !ok {
		return store.Edge{}, false, nil
	}
	rec, ok := s.edges[edgeID]
	if !ok {
		return store.Edge{}, false, nil
	}
	edge, ok := s.storedEdgeLocked(edgeID, rec)
	if !ok {
		return store.Edge{}, false, nil
	}
	return edge, true, nil
}

// ExpandOut returns all outgoing edges with the given label from the bound node.
func (s *Store) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	s.mu.RLock()
	if err := s.requireEdgeLabelLocked(label); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	s.mu.RUnlock()

	out := stream.NewChanneledInput[store.Edge](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		if _, ok := s.nodes[from]; !ok {
			return
		}

		for id, rec := range s.edges {
			if rec.Label != label || rec.From != from {
				continue
			}
			edge, ok := s.storedEdgeLocked(id, rec)
			if !ok {
				continue
			}
			if _, err := out.Write(edge); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}

		}
	}()
	return out, nil
}

// ExpandIn returns all incoming edges with the given label to the bound node.
func (s *Store) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	s.mu.RLock()
	if err := s.requireEdgeLabelLocked(label); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	s.mu.RUnlock()

	out := stream.NewChanneledInput[store.Edge](1)
	go func() {
		defer out.Close()
		s.mu.RLock()
		defer s.mu.RUnlock()

		if _, ok := s.nodes[to]; !ok {
			return
		}
		for id, rec := range s.edges {
			if rec.Label != label || rec.To != to {
				continue
			}
			edge, ok := s.storedEdgeLocked(id, rec)
			if !ok {
				continue
			}
			if _, err := out.Write(edge); err != nil {
				// Write returns error only if stream (out) is closed by caller so we can return here and end the goroutine
				return
			}
		}
	}()
	return out, nil
}

func storedNode(id store.NodeID, rec store.NodeInput) store.Node {
	return store.Node{ID: id, Label: rec.Label, Value: rec.Value}
}

func (s *Store) storedEdgeLocked(id store.EdgeID, rec store.EdgeInput) (store.Edge, bool) {
	fromNode, ok := s.nodes[rec.From]
	if !ok {
		return store.Edge{}, false
	}
	toNode, ok := s.nodes[rec.To]
	if !ok {
		return store.Edge{}, false
	}
	return store.Edge{
		ID:    id,
		From:  storedNode(rec.From, fromNode),
		Label: rec.Label,
		To:    storedNode(rec.To, toNode),
	}, true
}

func (s *Store) DetachDeleteNodes(ids ...store.NodeID) (uint64, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	toDelete := make([]store.Edge, 0)

	for _, id := range ids {
		_, ok := s.nodes[id]
		if !ok {
			continue
		}
		for edgeID, edge := range s.edges {
			if edge.From == id || edge.To == id {
				edgeRecord, ok := s.storedEdgeLocked(edgeID, edge)
				if !ok {
					continue
				}
				toDelete = append(toDelete, edgeRecord)
			}
		}
	}

	edgeCount := uint64(len(toDelete))
	for _, edge := range toDelete {
		s.deleteEdgeLocked(edge.ID, s.edges[edge.ID])
	}

	count := uint64(0)
	for _, id := range ids {
		node, ok := s.nodes[id]
		if !ok {
			continue
		}
		s.deleteNodeLocked(id, node)
		count++
	}
	return count, edgeCount, nil
}

func (s *Store) DeleteNodes(ids ...store.NodeID) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, id := range ids {
		_, ok := s.nodes[id]
		if !ok {
			continue
		}
		for edgeID, edge := range s.edges {
			if edge.From == id || edge.To == id {
				edgeRecord, ok := s.storedEdgeLocked(edgeID, edge)
				if !ok {
					continue
				}
				return 0, fmt.Errorf("memstore: cannot delete node %d; edge %d exists from %d to %d with label %q", id, edgeRecord.ID, edgeRecord.From.ID, edgeRecord.To.ID, edgeRecord.Label)
			}
		}
	}

	count := uint64(0)
	for _, id := range ids {
		node, ok := s.nodes[id]
		if !ok {
			continue
		}
		s.deleteNodeLocked(id, node)
		count++
	}
	return count, nil
}

func (s *Store) DeleteEdges(ids ...store.EdgeID) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := uint64(0)
	for _, id := range ids {
		edge, ok := s.edges[id]
		if !ok {
			continue
		}
		s.deleteEdgeLocked(id, edge)
		count++
	}
	return count, nil
}
