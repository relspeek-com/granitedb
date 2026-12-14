package execution

import (
	"maps"
	"reflect"
	"sync/atomic"

	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type RefIDKind uint8

const (
	PhysicalRefID RefIDKind = iota
	SyntheticRefID
)

// NodeRefID identifies a runtime node reference inside execution.
type NodeRefID struct {
	Kind RefIDKind
	ID   uint64
}

// EdgeRefID identifies a runtime edge reference inside execution.
type EdgeRefID struct {
	Kind RefIDKind
	ID   uint64
}

// NodeRef is the execution-layer node value. It can carry a physical store ID
// today and a synthetic ID for virtual map/traversal work later.
type NodeRef struct {
	ID    NodeRefID
	Label query.Label
	Value query.Value
}

// EdgeRef is the execution-layer edge value.
type EdgeRef struct {
	ID    EdgeRefID
	From  NodeRef
	Label query.Label
	To    NodeRef
}

// PathRef is the execution-layer path value.
type PathRef struct {
	Edges []EdgeRef
}

// syntheticRefs assigns stable runtime identities to virtual graph values
// while a Map result is materialized. Keeping the lookup tables scoped to one
// result avoids a process-wide identity registry while still making repeated
// occurrences of the same virtual node or edge agree.
type syntheticRefs struct {
	nodes   map[graph.Node]NodeRef
	edgeIDs map[graph.Edge]EdgeRefID
}

var nextSyntheticNodeID atomic.Uint64
var nextSyntheticEdgeID atomic.Uint64

func newSyntheticRefs() *syntheticRefs {
	return &syntheticRefs{
		nodes:   make(map[graph.Node]NodeRef),
		edgeIDs: make(map[graph.Edge]EdgeRefID),
	}
}

func (refs *syntheticRefs) node(node graph.Node) NodeRef {
	if ref, exists := refs.nodes[node]; exists {
		return ref
	}
	ref := NodeRef{
		ID:    NodeRefID{Kind: SyntheticRefID, ID: nextSyntheticNodeID.Add(1)},
		Label: node.Label,
		Value: node.Value,
	}
	refs.nodes[node] = ref
	return ref
}

func (refs *syntheticRefs) edgeID(edge graph.Edge) EdgeRefID {
	if id, exists := refs.edgeIDs[edge]; exists {
		return id
	}
	id := EdgeRefID{Kind: SyntheticRefID, ID: nextSyntheticEdgeID.Add(1)}
	refs.edgeIDs[edge] = id
	return id
}

func (refs *syntheticRefs) edge(edge graph.Edge) EdgeRef {
	return EdgeRef{
		ID:    refs.edgeID(edge),
		From:  refs.node(edge.From),
		Label: edge.Label,
		To:    refs.node(edge.To),
	}
}

func emptyBinding() Binding {
	return Binding{
		Nodes: map[query.Var]NodeRef{},
		Edges: map[query.Var]EdgeRef{},
		Paths: map[query.Var]PathRef{},
	}
}

func cloneBinding(src Binding) Binding {
	cloned := Binding{
		Nodes: make(map[query.Var]NodeRef, len(src.Nodes)),
		Edges: make(map[query.Var]EdgeRef, len(src.Edges)),
		Paths: make(map[query.Var]PathRef, len(src.Paths)),
	}
	maps.Copy(cloned.Nodes, src.Nodes)
	maps.Copy(cloned.Edges, src.Edges)
	for name, ref := range src.Paths {
		cloned.Paths[name] = clonePathRef(ref)
	}
	return cloned
}

func nodeRefFromStore(node store.Node) NodeRef {
	return NodeRef{
		ID:    NodeRefID{Kind: PhysicalRefID, ID: uint64(node.ID)},
		Label: node.Label,
		Value: node.Value,
	}
}

func edgeRefFromStore(edge store.Edge) EdgeRef {
	return EdgeRef{
		ID:    EdgeRefID{Kind: PhysicalRefID, ID: uint64(edge.ID)},
		From:  nodeRefFromStore(edge.From),
		Label: edge.Label,
		To:    nodeRefFromStore(edge.To),
	}
}

// PhysicalNodeID returns the store node ID when ref points at a physical node.
func PhysicalNodeID(ref NodeRef) (store.NodeID, bool) {
	if ref.ID.Kind != PhysicalRefID {
		return 0, false
	}
	return store.NodeID(ref.ID.ID), true
}

// PhysicalEdgeID returns the store edge ID when ref points at a physical edge.
func PhysicalEdgeID(ref EdgeRef) (store.EdgeID, bool) {
	if ref.ID.Kind != PhysicalRefID {
		return 0, false
	}
	return store.EdgeID(ref.ID.ID), true
}

func graphNodeFromRef(node NodeRef) graph.Node {
	return graph.Node{Label: node.Label, Value: node.Value}
}

func graphEdgeFromRef(edge EdgeRef) graph.Edge {
	return graph.Edge{
		From:  graphNodeFromRef(edge.From),
		Label: edge.Label,
		To:    graphNodeFromRef(edge.To),
	}
}

func graphPathFromRef(path PathRef) graph.Path {
	edges := make(graph.Path, 0, len(path.Edges))
	for _, edge := range path.Edges {
		edges = append(edges, graphEdgeFromRef(edge))
	}
	return edges
}

func (r Binding) valueForVar(name query.Var) (any, bool) {
	node, ok := r.Nodes[name]
	if ok {
		return graphNodeFromRef(node), true
	}
	edge, ok := r.Edges[name]
	if ok {
		return graphEdgeFromRef(edge), true
	}
	path, ok := r.Paths[name]
	if ok {
		return graphPathFromRef(path), true
	}
	return nil, false
}

// GraphBinding projects runtime refs into public binding values.
func (binding Binding) GraphBinding() graph.Binding {
	out := make(graph.Binding, len(binding.Nodes)+len(binding.Edges)+len(binding.Paths))
	for name, node := range binding.Nodes {
		out[name] = graphNodeFromRef(node)
	}
	for name, edge := range binding.Edges {
		out[name] = graphEdgeFromRef(edge)
	}
	for name, path := range binding.Paths {
		out[name] = graphPathFromRef(path)
	}
	return out
}

func mergeRows(left, right Binding) (Binding, bool) {
	merged := cloneBinding(left)
	for name, ref := range right.Nodes {
		if _, ok := merged.Edges[name]; ok {
			return Binding{}, false
		}
		if _, ok := merged.Paths[name]; ok {
			return Binding{}, false
		}
		existing, ok := merged.Nodes[name]
		if ok {
			if !compatibleNodeRefs(existing, ref) {
				return Binding{}, false
			}
			merged.Nodes[name] = preferPhysicalNodeRef(existing, ref)
			continue
		}
		merged.Nodes[name] = ref
	}
	for name, ref := range right.Edges {
		if _, ok := merged.Nodes[name]; ok {
			return Binding{}, false
		}
		if _, ok := merged.Paths[name]; ok {
			return Binding{}, false
		}
		existing, ok := merged.Edges[name]
		if ok {
			if !compatibleEdgeRefs(existing, ref) {
				return Binding{}, false
			}
			merged.Edges[name] = preferPhysicalEdgeRef(existing, ref)
			continue
		}
		merged.Edges[name] = ref
	}
	for name, ref := range right.Paths {
		if _, ok := merged.Nodes[name]; ok {
			return Binding{}, false
		}
		if _, ok := merged.Edges[name]; ok {
			return Binding{}, false
		}
		existing, ok := merged.Paths[name]
		if ok {
			if !compatiblePathRefs(existing, ref) {
				return Binding{}, false
			}
			continue
		}
		merged.Paths[name] = clonePathRef(ref)
	}
	return merged, true
}

func compatibleNodeRefs(left, right NodeRef) bool {
	return left.Label == right.Label && reflect.DeepEqual(left.Value, right.Value)
}

func compatibleEdgeRefs(left, right EdgeRef) bool {
	return left.Label == right.Label &&
		compatibleNodeRefs(left.From, right.From) &&
		compatibleNodeRefs(left.To, right.To)
}

func compatiblePathRefs(left, right PathRef) bool {
	if len(left.Edges) != len(right.Edges) {
		return false
	}
	for i := range left.Edges {
		if !compatibleEdgeRefs(left.Edges[i], right.Edges[i]) {
			return false
		}
	}
	return true
}

func clonePathRef(src PathRef) PathRef {
	if len(src.Edges) == 0 {
		return PathRef{}
	}
	return PathRef{Edges: append([]EdgeRef(nil), src.Edges...)}
}

func preferPhysicalNodeRef(left, right NodeRef) NodeRef {
	if left.ID.Kind == PhysicalRefID {
		return left
	}
	return right
}

func preferPhysicalEdgeRef(left, right EdgeRef) EdgeRef {
	if left.ID.Kind == PhysicalRefID {
		return left
	}
	return right
}
