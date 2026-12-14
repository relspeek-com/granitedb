package execution

import (
	"errors"
	"fmt"

	"github.com/DanielSvub/stream"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// mappedBindingRows lazily maps input bindings. It retains only the current
// binding, so mapping does not materialize the complete input relation.
type mappedBindingRows struct {
	stream.DefaultProducer[Binding]

	source stream.Producer[Binding]
	mapRow func(Binding) (Binding, error)
	closed bool
}

func newMappedBindingRows(source stream.Producer[Binding], mapRow func(Binding) (Binding, error)) *mappedBindingRows {
	rows := &mappedBindingRows{source: source, mapRow: mapRow}
	rows.DefaultProducer = *stream.NewDefaultProducer[Binding](rows)
	return rows
}

func (rows *mappedBindingRows) Get() (Binding, bool, error) {
	if rows.closed {
		return Binding{}, false, nil
	}
	row, found, err := rows.source.Get()
	if err != nil || !found {
		rows.closed = true
		return Binding{}, found, err
	}
	mapped, err := rows.mapRow(row)
	if err != nil {
		rows.closed = true
		return Binding{}, false, err
	}
	return mapped, true, nil
}

func (rows *mappedBindingRows) Close() {
	rows.closed = true
}

func (rows *mappedBindingRows) Closed() bool {
	return rows.closed
}

func materializeMappedBinding(storage store.ReadStore, row Binding, assignments []query.MapAssignment, labels map[query.Label]query.ValueType) (Binding, error) {
	refs := newSyntheticRefs()
	mapped := emptyBinding()
	for _, assignment := range assignments {
		value, err := evaluateExpr(assignment.Expression, row)
		if err != nil {
			return Binding{}, err
		}
		switch entity := value.(type) {
		case graph.Node:
			if err := checkMappedNode(entity, labels); err != nil {
				return Binding{}, err
			}
			mapped.Nodes[assignment.Name] = refs.node(entity)
		case graph.Edge:
			if err := checkMappedNode(entity.From, labels); err != nil {
				return Binding{}, err
			}
			if err := checkMappedNode(entity.To, labels); err != nil {
				return Binding{}, err
			}
			mapped.Edges[assignment.Name] = refs.edge(entity)
		case graph.Path:
			ref := PathRef{}
			for _, edge := range entity {
				if err := checkMappedNode(edge.From, labels); err != nil {
					return Binding{}, err
				}
				if err := checkMappedNode(edge.To, labels); err != nil {
					return Binding{}, err
				}
				ref.Edges = append(ref.Edges, refs.edge(edge))
			}
			mapped.Paths[assignment.Name] = ref
		default:
			return Binding{}, fmt.Errorf("granitedb: map expression returned %T", value)
		}
	}
	return resolveMappedRefs(storage, mapped)
}

// mappedRefResolver gives all equal graph values in one mapped binding the
// same execution ref. Existing storage entities retain their physical IDs;
// values absent from storage stay virtual.
type mappedRefResolver struct {
	storage store.ReadStore
	refs    *syntheticRefs
	nodes   map[graph.Node]NodeRef
	edges   map[graph.Edge]EdgeRef
}

func newMappedRefResolver(storage store.ReadStore) *mappedRefResolver {
	return &mappedRefResolver{
		storage: storage,
		refs:    newSyntheticRefs(),
		nodes:   make(map[graph.Node]NodeRef),
		edges:   make(map[graph.Edge]EdgeRef),
	}
}

func resolveMappedRefs(storage store.ReadStore, binding Binding) (Binding, error) {
	resolver := newMappedRefResolver(storage)
	resolved := cloneBinding(binding)
	for name, node := range resolved.Nodes {
		ref, err := resolver.node(graphNodeFromRef(node))
		if err != nil {
			return Binding{}, err
		}
		resolved.Nodes[name] = ref
	}
	for name, edge := range resolved.Edges {
		ref, err := resolver.edge(graphEdgeFromRef(edge))
		if err != nil {
			return Binding{}, err
		}
		resolved.Edges[name] = ref
	}
	for name, path := range resolved.Paths {
		for i, edge := range path.Edges {
			ref, err := resolver.edge(graphEdgeFromRef(edge))
			if err != nil {
				return Binding{}, err
			}
			path.Edges[i] = ref
		}
		resolved.Paths[name] = path
	}
	return resolved, nil
}

func (resolver *mappedRefResolver) node(node graph.Node) (NodeRef, error) {
	if ref, exists := resolver.nodes[node]; exists {
		return ref, nil
	}
	stored, found, err := resolver.storage.LookupNode(node.Label, node.Value)
	if err != nil {
		if !errors.Is(err, store.ErrUnknownNodeLabel) && !errors.Is(err, store.ErrNodeValueTypeMismatch) {
			return NodeRef{}, err
		}
		found = false
	}
	if found {
		ref := nodeRefFromStore(stored)
		resolver.nodes[node] = ref
		return ref, nil
	}
	ref := resolver.refs.node(node)
	resolver.nodes[node] = ref
	return ref, nil
}

func (resolver *mappedRefResolver) edge(edge graph.Edge) (EdgeRef, error) {
	if ref, exists := resolver.edges[edge]; exists {
		return ref, nil
	}
	from, err := resolver.node(edge.From)
	if err != nil {
		return EdgeRef{}, err
	}
	to, err := resolver.node(edge.To)
	if err != nil {
		return EdgeRef{}, err
	}

	ref := EdgeRef{ID: resolver.refs.edgeID(edge), From: from, Label: edge.Label, To: to}
	fromID, fromPhysical := PhysicalNodeID(from)
	toID, toPhysical := PhysicalNodeID(to)
	if fromPhysical && toPhysical {
		stored, found, err := resolver.storage.LookupEdge(edge.Label, fromID, toID)
		if err != nil {
			if !errors.Is(err, store.ErrUnknownEdgeLabel) {
				return EdgeRef{}, err
			}
			found = false
		}
		if found {
			ref.ID = EdgeRefID{Kind: PhysicalRefID, ID: uint64(stored.ID)}
		}
	}
	resolver.edges[edge] = ref
	return ref, nil
}
