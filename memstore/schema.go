package memstore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// Schema returns a snapshot of the store schema.
func (s *Store) Schema() (query.Schema, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	schema := query.NewSchema()
	for label, valueType := range s.nodeLabels {
		schema.NodeLabels[label] = valueType
	}
	for label := range s.edgeLabels {
		schema.EdgeLabels[label] = struct{}{}
	}
	return schema, nil
}

// RegisterNodeLabel registers a node label and the Value type of its values.
func (s *Store) RegisterNodeLabel(label query.Label, valueType query.ValueType) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.nodeLabels[label]
	if ok {
		if existing == valueType {
			return nil
		}
		return fmt.Errorf("%w: node label %q already has type %v, got %v", store.ErrNodeLabelTypeConflict, label, existing, valueType)
	}
	s.nodeLabels[label] = valueType
	return nil
}

// RegisterEdgeLabel registers an edge label.
func (s *Store) RegisterEdgeLabel(label query.Label) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.edgeLabels[label] = struct{}{}
	return nil
}

// UnregisterNodeLabel removes an unused node label from the schema.
func (s *Store) UnregisterNodeLabel(label query.Label) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.nodeLabels[label]; !ok {
		return fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}
	for _, node := range s.nodes {
		if node.Label == label {
			return fmt.Errorf("%w: node label %q", store.ErrLabelInUse, label)
		}
	}
	delete(s.nodeLabels, label)
	return nil
}

// UnregisterEdgeLabel removes an unused edge label from the schema.
func (s *Store) UnregisterEdgeLabel(label query.Label) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.edgeLabels[label]; !ok {
		return fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}
	for _, edge := range s.edges {
		if edge.Label == label {
			return fmt.Errorf("%w: edge label %q", store.ErrLabelInUse, label)
		}
	}
	delete(s.edgeLabels, label)
	return nil
}

// UnregisterNodeLabelCascade removes a node label and all nodes with that label.
func (s *Store) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.nodeLabels[label]; !ok {
		return store.SchemaMutationResult{}, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}

	nodeIDs := make(map[store.NodeID]struct{})
	for id, node := range s.nodes {
		if node.Label == label {
			nodeIDs[id] = struct{}{}
		}
	}

	result := store.SchemaMutationResult{NodeLabelsRemoved: 1}
	for id, edge := range s.edges {
		_, fromDeleted := nodeIDs[edge.From]
		_, toDeleted := nodeIDs[edge.To]
		if fromDeleted || toDeleted {
			s.deleteEdgeLocked(id, edge)
			result.EdgesDeleted++
		}
	}
	for id := range nodeIDs {
		s.deleteNodeLocked(id, s.nodes[id])
		result.NodesDeleted++
	}
	delete(s.nodeLabels, label)
	return result, nil
}

// UnregisterEdgeLabelCascade removes an edge label and all edges with that label.
func (s *Store) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.edgeLabels[label]; !ok {
		return store.SchemaMutationResult{}, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	result := store.SchemaMutationResult{EdgeLabelsRemoved: 1}
	for id, edge := range s.edges {
		if edge.Label == label {
			s.deleteEdgeLocked(id, edge)
			result.EdgesDeleted++
		}
	}
	delete(s.edgeLabels, label)
	return result, nil
}
