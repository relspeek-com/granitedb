package indexedStore

import (
	"slices"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	"github.com/DanielSvub/stream"
)

type addNodesAction struct {
	nodes []store.Node
}

type addEdgesAction struct {
	edges []store.Edge
}

type patchNodesAction struct {
	nodes []store.Node
}

type registerNodeLabelAction struct {
	label nodeLabelSpec
}

type registerEdgeLabelAction struct {
	label edgeLabelSpec
}

type unregisterNodeLabelAction struct {
	label query.Label
}

type unregisterEdgeLabelAction struct {
	label query.Label
}

type deleteNodesAction struct {
	ids []store.NodeID
}

type deleteEdgesAction struct {
	ids []store.EdgeID
}

func (a addNodesAction) isAction()            {}
func (a addEdgesAction) isAction()            {}
func (a patchNodesAction) isAction()          {}
func (a registerEdgeLabelAction) isAction()   {}
func (a registerNodeLabelAction) isAction()   {}
func (a unregisterEdgeLabelAction) isAction() {}
func (a unregisterNodeLabelAction) isAction() {}
func (a deleteEdgesAction) isAction()         {}
func (a deleteNodesAction) isAction()         {}

type action interface {
	isAction()
}

// Buffer is a temporary storage for actions that are not yet committed to the IndexedStore.
// It allows for batching of operations and provides a way to track changes before they are persisted.
type Buffer struct {
	index   *bufferIndex
	actions []action

	// startId store the ids that were last used by the store in time of buffer creation
	// using this information we can easily decide if delete operation is store/buffer aimed
	startNodeId store.NodeID
	startEdgeId store.EdgeID

	lastNodeId    store.NodeID
	lastEdgeId    store.EdgeID
	lastNodeLabel Label
	lastEdgeLabel Label
}

// bufferIndex accelerates append-only transactions. Transactions containing
// patches or deletions retain the existing ordered action replay for their visibility rules.
type bufferNodeKey struct {
	label query.Label
	value query.Value
}
type bufferEdgeKey struct {
	label    query.Label
	from, to store.NodeID
}
type bufferIndex struct {
	applied  int
	mixed    bool
	nodes    map[store.NodeID]store.Node
	nodeKeys map[bufferNodeKey]store.Node
	edges    map[store.EdgeID]store.Edge
	edgeKeys map[bufferEdgeKey]store.Edge
}

func (b *Buffer) appendIndex() *bufferIndex {
	if b.index == nil || b.index.applied > len(b.actions) {
		b.index = &bufferIndex{
			nodes:    make(map[store.NodeID]store.Node),
			nodeKeys: make(map[bufferNodeKey]store.Node),
			edges:    make(map[store.EdgeID]store.Edge),
			edgeKeys: make(map[bufferEdgeKey]store.Edge),
		}
	}
	idx := b.index
	if idx.mixed {
		return idx
	}
	for idx.applied < len(b.actions) {
		switch a := b.actions[idx.applied].(type) {
		case addNodesAction:
			for _, node := range a.nodes {
				idx.nodes[node.ID] = node
				idx.nodeKeys[bufferNodeKey{node.Label, node.Value}] = node
			}
		case addEdgesAction:
			for _, edge := range a.edges {
				idx.edges[edge.ID] = edge
				idx.edgeKeys[bufferEdgeKey{edge.Label, edge.From.ID, edge.To.ID}] = edge
			}
		case patchNodesAction, deleteNodesAction, deleteEdgesAction:
			idx.mixed = true
		}
		idx.applied++
		if idx.mixed {
			break
		}
	}
	return idx
}

func newBuffer(lastNodeId store.NodeID, lastEdgeId store.EdgeID, lastNodeLabel Label, lastEdgeLabel Label) Buffer {
	return Buffer{
		actions:       make([]action, 0),
		lastNodeId:    lastNodeId,
		lastEdgeId:    lastEdgeId,
		lastNodeLabel: lastNodeLabel,
		lastEdgeLabel: lastEdgeLabel,
		startNodeId:   lastNodeId,
		startEdgeId:   lastEdgeId,
	}
}

func (b *Buffer) getNodes() stream.Producer[store.Node] {
	output := b.nodes()
	out := stream.NewChanneledInput[store.Node](1)

	go func() {
		defer out.Close()
		for _, node := range output {
			out.Write(node)
		}
	}()
	return out
}

func (b *Buffer) nodes() []store.Node {
	output := make([]store.Node, 0)
	for _, action := range b.actions {
		switch a := action.(type) {
		case addNodesAction:
			output = append(output, a.nodes...)
		case patchNodesAction:
			for i, node := range output {
				for _, patched := range a.nodes {
					if patched.ID == node.ID {
						output[i] = patched
					}
				}
			}
		case deleteNodesAction:
			output = slices.DeleteFunc(output, func(n store.Node) bool {
				return slices.Contains(a.ids, n.ID)
			})
		default:
			continue
		}
	}

	return output
}

func (b *Buffer) patchedNode(id store.NodeID, node store.Node) (store.Node, bool) {
	visible := true
	for _, action := range b.actions {
		switch a := action.(type) {
		case addNodesAction:
			for _, added := range a.nodes {
				if added.ID == id {
					node = added
					visible = true
				}
			}
		case patchNodesAction:
			for _, patched := range a.nodes {
				if patched.ID == id {
					node = patched
				}
			}
		case deleteNodesAction:
			if slices.Contains(a.ids, id) {
				visible = false
			}
		}
	}
	return node, visible
}

func (b *Buffer) nodeByID(id store.NodeID) (store.Node, bool) {
	if idx := b.appendIndex(); !idx.mixed {
		node, ok := idx.nodes[id]
		return node, ok
	}

	for _, node := range b.nodes() {
		if node.ID == id {
			return node, true
		}
	}
	return store.Node{}, false
}

func (b *Buffer) nodeStateByLabelValue(label query.Label, value query.Value, stored store.Node, storedFound bool) (store.Node, bool, bool) {
	if idx := b.appendIndex(); !idx.mixed {
		if node, ok := idx.nodeKeys[bufferNodeKey{label, value}]; ok {
			return node, true, true
		}
		return stored, storedFound, storedFound
	}

	node := stored
	known := storedFound
	visible := storedFound

	for _, action := range b.actions {
		switch a := action.(type) {
		case addNodesAction:
			for _, added := range a.nodes {
				if added.Label == label && valuesEqual(added.Value, value) {
					node = added
					known = true
					visible = true
				}
			}
		case patchNodesAction:
			for _, patched := range a.nodes {
				if known && node.ID == patched.ID {
					node = patched
					visible = patched.Label == label && valuesEqual(patched.Value, value)
					continue
				}
				if patched.Label == label && valuesEqual(patched.Value, value) {
					node = patched
					known = true
					visible = true
				}
			}
		case deleteNodesAction:
			if known && slices.Contains(a.ids, node.ID) {
				visible = false
			}
		}
	}

	return node, visible, known
}

func (b *Buffer) getEdges() stream.Producer[store.Edge] {
	output := b.edges()
	out := stream.NewChanneledInput[store.Edge](1)

	go func() {
		defer out.Close()
		for _, edge := range output {
			out.Write(edge)
		}
	}()

	return out
}

func (b *Buffer) edges() []store.Edge {
	output := make([]store.Edge, 0)

	for _, action := range b.actions {
		switch a := action.(type) {
		case addEdgesAction:
			output = append(output, a.edges...)

		case deleteEdgesAction:
			output = slices.DeleteFunc(output, func(e store.Edge) bool {
				return slices.Contains(a.ids, e.ID)
			})

		default:
			continue
		}
	}

	return output
}

func (b *Buffer) edgeStateByKey(label query.Label, from, to store.NodeID, stored store.Edge, storedFound bool) (store.Edge, bool, bool) {
	if idx := b.appendIndex(); !idx.mixed {
		if edge, ok := idx.edgeKeys[bufferEdgeKey{label, from, to}]; ok {
			return edge, true, true
		}
		return stored, storedFound, storedFound
	}

	edge := stored
	known := storedFound
	visible := storedFound

	for _, action := range b.actions {
		switch a := action.(type) {
		case addEdgesAction:
			for _, added := range a.edges {
				if added.Label == label && added.From.ID == from && added.To.ID == to {
					edge = added
					known = true
					visible = true
				}
			}
		case deleteEdgesAction:
			if known && slices.Contains(a.ids, edge.ID) {
				visible = false
			}
		}
	}

	return edge, visible, known
}

func (b *Buffer) edgeByID(id store.EdgeID) (store.Edge, bool) {
	if idx := b.appendIndex(); !idx.mixed {
		edge, ok := idx.edges[id]
		return edge, ok
	}

	for _, edge := range b.edges() {
		if edge.ID == id {
			return edge, true
		}
	}
	return store.Edge{}, false
}

func valuesEqual(left, right query.Value) bool {
	if left.Type() != right.Type() {
		return false
	}
	switch left.Type() {
	case query.TypeString:
		return query.ToQueryValue(left).(string) == query.ToQueryValue(right).(string)
	case query.TypeInt64:
		return query.ToQueryValue(left).(int64) == query.ToQueryValue(right).(int64)
	case query.TypeFloat64:
		return query.ToQueryValue(left).(float64) == query.ToQueryValue(right).(float64)
	case query.TypeBool:
		return query.ToQueryValue(left).(bool) == query.ToQueryValue(right).(bool)
	default:
		return false
	}
}

func (b *Buffer) allNodeLabels() []nodeLabelSpec {
	output := make([]nodeLabelSpec, 0)

	for _, action := range b.actions {
		switch a := action.(type) {
		case registerNodeLabelAction:
			output = append(output, a.label)

		case unregisterNodeLabelAction:
			output = slices.DeleteFunc(output, func(l nodeLabelSpec) bool {
				return l.label == a.label
			})
		}
	}

	return output
}

func (b *Buffer) allEdgeLabels() []edgeLabelSpec {
	output := make([]edgeLabelSpec, 0)

	for _, action := range b.actions {
		switch a := action.(type) {
		case registerEdgeLabelAction:
			output = append(output, a.label)

		case unregisterEdgeLabelAction:
			output = slices.DeleteFunc(output, func(l edgeLabelSpec) bool {
				return l.label == a.label
			})
		}
	}

	return output
}

func (b *Buffer) nodesToDelete() []store.NodeID {
	toDelete := make([]store.NodeID, 0)
	for _, action := range b.actions {
		switch a := action.(type) {
		case deleteNodesAction:
			for _, id := range a.ids {
				if id < b.startNodeId {
					toDelete = append(toDelete, id)
				}
			}
		}
	}
	return toDelete
}

func (b *Buffer) edgesToDelete() []store.EdgeID {
	toDelete := make([]store.EdgeID, 0)
	for _, action := range b.actions {
		switch a := action.(type) {
		case deleteEdgesAction:
			for _, id := range a.ids {
				if id < b.startEdgeId {
					toDelete = append(toDelete, id)
				}
			}
		}
	}
	return toDelete
}

func (b *Buffer) nodeDeleted(id store.NodeID) bool {
	if idx := b.appendIndex(); !idx.mixed {
		return false
	}

	for i := len(b.actions) - 1; i >= 0; i-- {
		switch a := b.actions[i].(type) {
		case deleteNodesAction:
			if slices.Contains(a.ids, id) {
				return true
			}
		case addNodesAction:
			for _, node := range a.nodes {
				if node.ID == id {
					return false
				}
			}
		}
	}
	return false
}

func (b *Buffer) edgeDeleted(id store.EdgeID) bool {
	if idx := b.appendIndex(); !idx.mixed {
		return false
	}

	for i := len(b.actions) - 1; i >= 0; i-- {
		switch a := b.actions[i].(type) {
		case deleteEdgesAction:
			if slices.Contains(a.ids, id) {
				return true
			}
		case addEdgesAction:
			for _, edge := range a.edges {
				if edge.ID == id {
					return false
				}
			}
		}
	}
	return false
}

func (b *Buffer) incidentEdges(nodeID store.NodeID) []store.Edge {
	out := make([]store.Edge, 0)
	for _, edge := range b.edges() {
		if edge.From.ID == nodeID || edge.To.ID == nodeID {
			out = append(out, edge)
		}
	}
	return out
}
