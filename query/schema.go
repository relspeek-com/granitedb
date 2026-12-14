package query

// Schema describes the graph labels known to a store.
type Schema struct {
	NodeLabels map[Label]ValueType
	EdgeLabels map[Label]struct{}
}

// NewSchema creates an empty graph schema.
func NewSchema() Schema {
	return Schema{
		NodeLabels: make(map[Label]ValueType),
		EdgeLabels: make(map[Label]struct{}),
	}
}

// Clone returns a deep copy of the schema maps.
func (s Schema) Clone() Schema {
	cloned := NewSchema()
	for label, valueType := range s.NodeLabels {
		cloned.NodeLabels[label] = valueType
	}
	for label := range s.EdgeLabels {
		cloned.EdgeLabels[label] = struct{}{}
	}
	return cloned
}

// NodeValueType returns the registered value type for a node label.
func (s Schema) NodeValueType(label Label) (ValueType, bool) {
	valueType, ok := s.NodeLabels[label]
	return valueType, ok
}

// HasEdgeLabel reports whether an edge label is registered.
func (s Schema) HasEdgeLabel(label Label) bool {
	_, ok := s.EdgeLabels[label]
	return ok
}

// RegisterNodeLabel returns a schema copy with the node label registered.
func (s Schema) RegisterNodeLabel(label Label, valueType ValueType) Schema {
	cloned := s.Clone()
	cloned.NodeLabels[label] = valueType
	return cloned
}

// RegisterEdgeLabel returns a schema copy with the edge label registered.
func (s Schema) RegisterEdgeLabel(label Label) Schema {
	cloned := s.Clone()
	cloned.EdgeLabels[label] = struct{}{}
	return cloned
}
