package indexedStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"math"

	"strings"
	"sync"

	stream "github.com/DanielSvub/stream"
	collection "github.com/relspeek-com/granitedb-indexes"
)

type WriteGuard struct {
	store  *IndexedStore
	buffer Buffer
	once   sync.Once
	closed bool
}

func newWriteGuard(store *IndexedStore) *WriteGuard {
	lastNodeId, _, _ := store.counterValue("lastNodeId")
	lastEdgeId, _, _ := store.counterValue("lastEdgeId")
	lastNodeLabel, _, _ := store.counterValue("lastNodeLabel")
	lastEdgeLabel, _, _ := store.counterValue("lastEdgeLabel")
	return &WriteGuard{
		store:  store,
		buffer: newBuffer(lastNodeId, lastEdgeId, Label(lastNodeLabel), Label(lastEdgeLabel)),
	}
}

func (g *WriteGuard) ensureOpen() error {
	if g.closed {
		return fmt.Errorf("write guard is closed")
	}
	return nil
}

func (g *WriteGuard) Consolidate() error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	return g.store.Consolidate()
}

func (g *WriteGuard) Schema() (query.Schema, error) {
	if err := g.ensureOpen(); err != nil {
		return query.Schema{}, err
	}
	schema, err := g.store.Schema()
	if err != nil {
		return query.Schema{}, err
	}
	for _, action := range g.buffer.actions {
		switch a := action.(type) {
		case registerNodeLabelAction:
			schema.NodeLabels[a.label.label] = a.label.valueType
		case registerEdgeLabelAction:
			schema.EdgeLabels[a.label.label] = struct{}{}
		case unregisterNodeLabelAction:
			delete(schema.NodeLabels, a.label)
		case unregisterEdgeLabelAction:
			delete(schema.EdgeLabels, a.label)
		}
	}
	return schema, nil
}

func (g *WriteGuard) AllNodes() (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	storeNodes, err := g.store.AllNodes()
	if err != nil {
		return nil, err
	}
	nodes, err := storeNodes.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Node, 0, len(nodes)+len(g.buffer.nodes()))
	for _, node := range nodes {
		_, buffered := g.buffer.nodeByID(node.ID)
		patched, visible := g.buffer.patchedNode(node.ID, node)
		if visible && !buffered {
			output = append(output, patched)
		}
	}
	output = append(output, g.buffer.nodes()...)

	return nodesProducer(output), nil
}

func (g *WriteGuard) AllEdges() (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	storeEdges, err := g.store.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT, QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return nil, err
	}
	edges, err := storeEdges.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Edge, 0, len(edges)+len(g.buffer.edges()))
	for _, rec := range edges {
		edgeRecord, err := edgeRecordFromConf(g.store, rec)
		if err != nil {
			return nil, err
		}
		edge := store.Edge{ID: edgeRecord.Id, Label: edgeRecord.Label,
			From: store.Node{ID: edgeRecord.From}, To: store.Node{ID: edgeRecord.To}}
		_, buffered := g.buffer.edgeByID(edge.ID)
		if edgeVisibleInBuffer(g.buffer, edge) && !buffered {
			patched, err := g.patchEdgeEndpoints(edge)
			if err != nil {
				return nil, err
			}
			output = append(output, patched)
		}
	}
	for _, edge := range g.buffer.edges() {
		if edgeVisibleInBuffer(g.buffer, edge) {
			patched, err := g.patchEdgeEndpoints(edge)
			if err != nil {
				return nil, err
			}
			output = append(output, patched)
		}
	}

	return edgesProducer(output), nil
}

func (g *WriteGuard) patchEdgeEndpoints(edge store.Edge) (store.Edge, error) {
	from, err := g.nodeByID(edge.From.ID, "from")
	if err != nil {
		return store.Edge{}, err
	}
	to, err := g.nodeByID(edge.To.ID, "to")
	if err != nil {
		return store.Edge{}, err
	}
	edge.From = from
	edge.To = to
	return edge, nil
}

func nodesProducer(nodes []store.Node) stream.Producer[store.Node] {
	out := stream.NewChanneledInput[store.Node](1)
	go func() {
		defer out.Close()
		for _, node := range nodes {
			out.Write(node)
		}
	}()
	return out
}

func edgesProducer(edges []store.Edge) stream.Producer[store.Edge] {
	out := stream.NewChanneledInput[store.Edge](1)
	go func() {
		defer out.Close()
		for _, edge := range edges {
			out.Write(edge)
		}
	}()
	return out
}

func edgeVisibleInBuffer(buffer Buffer, edge store.Edge) bool {
	return !buffer.edgeDeleted(edge.ID) &&
		!buffer.nodeDeleted(edge.From.ID) &&
		!buffer.nodeDeleted(edge.To.ID)
}

func (g *WriteGuard) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	if _, ok, err := g.nodeLabelType(label); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}

	nodesStream, err := g.AllNodes()
	if err != nil {
		return nil, err
	}
	nodes, err := nodesStream.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Node, 0)
	for _, node := range nodes {
		if node.Label == label {
			output = append(output, node)
		}
	}
	return nodesProducer(output), nil
}

func (g *WriteGuard) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Node{}, false, err
	}
	labelSpec, err := g.nodeLabelSpec(store.NodeInput{Label: label, Value: value})
	if err != nil {
		return store.Node{}, false, err
	}

	node, found, err := g.store.lookupNodeWithSpecLocked(store.NodeInput{Label: label, Value: value}, labelSpec)
	if err != nil {
		return store.Node{}, false, err
	}
	node, visible, known := g.buffer.nodeStateByLabelValue(label, value, node, found)
	if known && visible {
		return node, true, nil
	}

	return store.Node{}, false, nil
}

func (g *WriteGuard) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	if _, err := g.nodeLabelSpec(store.NodeInput{Label: label, Value: value}); err != nil {
		return nil, err
	}

	nodesStream, err := g.AllNodes()
	if err != nil {
		return nil, err
	}
	nodes, err := nodesStream.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Node, 0)
	for _, node := range nodes {
		if node.Label != label {
			continue
		}
		match, err := query.MatchesValueComparison(node.Value, comparison, value)
		if err != nil {
			return nil, err
		}
		if match {
			output = append(output, node)
		}
	}
	return nodesProducer(output), nil
}

func (g *WriteGuard) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	edgesStream, err := g.AllEdges()
	if err != nil {
		return nil, err
	}
	edges, err := edgesStream.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Edge, 0)
	for _, edge := range edges {
		if edge.Label == label {
			output = append(output, edge)
		}
	}
	return edgesProducer(output), nil
}

func (g *WriteGuard) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	if err := g.ensureOpen(); err != nil {
		return store.Edge{}, false, err
	}
	labelSpec, ok, err := g.edgeLabelSpec(label)
	if err != nil {
		return store.Edge{}, false, err
	}
	if !ok {
		return store.Edge{}, false, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	edge, ok, err := g.store.lookupEdgeWithSpecLocked(store.EdgeInput{Label: label, From: from, To: to}, labelSpec)
	if err != nil {
		return store.Edge{}, false, err
	}
	edge, visible, known := g.buffer.edgeStateByKey(label, from, to, edge, ok)
	if known && visible && edgeVisibleInBuffer(g.buffer, edge) {
		patched, err := g.patchEdgeEndpoints(edge)
		if err != nil {
			return store.Edge{}, false, err
		}
		return patched, true, nil
	}

	return store.Edge{}, false, nil
}

func (g *WriteGuard) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	edgesStream, err := g.AllEdges()
	if err != nil {
		return nil, err
	}
	edges, err := edgesStream.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Edge, 0)
	for _, edge := range edges {
		if edge.Label == label && edge.From.ID == from {
			output = append(output, edge)
		}
	}
	return edgesProducer(output), nil
}

func (g *WriteGuard) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	if err := g.ensureOpen(); err != nil {
		return nil, err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	edgesStream, err := g.AllEdges()
	if err != nil {
		return nil, err
	}
	edges, err := edgesStream.Collect()
	if err != nil {
		return nil, err
	}

	output := make([]store.Edge, 0)
	for _, edge := range edges {
		if edge.Label == label && edge.To.ID == to {
			output = append(output, edge)
		}
	}
	return edgesProducer(output), nil
}

func (g *WriteGuard) nodeLabelType(label query.Label) (query.ValueType, bool, error) {
	schema, err := g.Schema()
	if err != nil {
		return 0, false, err
	}
	valueType, ok := schema.NodeLabels[label]
	return valueType, ok, nil
}

func (g *WriteGuard) visibleNodes() ([]store.Node, error) {
	nodes, err := g.AllNodes()
	if err != nil {
		return nil, err
	}
	return nodes.Collect()
}

func (g *WriteGuard) visibleEdges() ([]store.Edge, error) {
	edges, err := g.AllEdges()
	if err != nil {
		return nil, err
	}
	return edges.Collect()
}

func (g *WriteGuard) AddNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return nil, 0, err
	}
	for _, node := range nodes {
		if _, err := g.nodeLabelSpec(node); err != nil {
			return nil, 0, err
		}
	}

	newNodes := make([]store.Node, 0, len(nodes))
	batchNodes := make(map[bufferNodeKey]store.Node, len(nodes))
	ids := make([]store.NodeID, 0, len(nodes))
	nextID := g.buffer.lastNodeId
	for _, node := range nodes {
		stored, found, err := g.LookupNode(node.Label, node.Value)
		if err != nil {
			return nil, 0, err
		}
		if found {
			ids = append(ids, stored.ID)
			continue
		}

		buffered, exists := batchNodes[bufferNodeKey{node.Label, node.Value}]
		if exists {
			ids = append(ids, buffered.ID)
			continue
		}

		if nextID == math.MaxUint64 {
			return nil, 0, fmt.Errorf("node ID allocator exhausted")
		}
		added := store.Node{ID: nextID, Value: node.Value, Label: node.Label}
		newNodes = append(newNodes, added)
		batchNodes[bufferNodeKey{node.Label, node.Value}] = added
		ids = append(ids, nextID)
		nextID++
	}

	if len(newNodes) > 0 {
		g.buffer.actions = append(g.buffer.actions, addNodesAction{nodes: newNodes})
	}
	g.buffer.lastNodeId = nextID
	return ids, uint64(len(newNodes)), nil
}

func (g *WriteGuard) PatchNodes(patches ...store.NodePatch) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	if len(patches) == 0 {
		return 0, nil
	}

	resolved := make([]store.Node, 0, len(patches))
	seen := make(map[store.NodeID]struct{}, len(patches))
	for _, patch := range patches {
		if _, duplicate := seen[patch.ID]; duplicate {
			return 0, fmt.Errorf("duplicate node patch for %d", patch.ID)
		}
		seen[patch.ID] = struct{}{}

		current, err := g.nodeByID(patch.ID, "patched")
		if err != nil {
			return 0, err
		}
		if patch.Label != "" {
			current.Label = patch.Label
		}
		if patch.Value != nil {
			current.Value = patch.Value
		}
		if _, err := g.nodeLabelSpec(store.NodeInput{Label: current.Label, Value: current.Value}); err != nil {
			return 0, err
		}
		resolved = append(resolved, current)
	}

	nodes, err := g.visibleNodes()
	if err != nil {
		return 0, err
	}
	updated := make(map[store.NodeID]store.Node, len(resolved))
	for _, node := range resolved {
		updated[node.ID] = node
	}
	identities := make(map[struct {
		label query.Label
		value query.Value
	}]store.NodeID, len(nodes))
	for _, node := range nodes {
		if replacement, ok := updated[node.ID]; ok {
			node = replacement
		}
		key := struct {
			label query.Label
			value query.Value
		}{node.Label, node.Value}
		if existing, duplicate := identities[key]; duplicate && existing != node.ID {
			return 0, fmt.Errorf("node patch creates duplicate node (%q, %v)", node.Label, query.ToQueryValue(node.Value))
		}
		identities[key] = node.ID
	}

	changed := make([]store.Node, 0, len(resolved))
	for _, node := range resolved {
		current, err := g.nodeByID(node.ID, "patched")
		if err != nil {
			return 0, err
		}
		if current.Label != node.Label || !valuesEqual(current.Value, node.Value) {
			changed = append(changed, node)
		}
	}
	if len(changed) > 0 {
		g.buffer.actions = append(g.buffer.actions, patchNodesAction{nodes: changed})
	}
	return uint64(len(changed)), nil
}

func (g *WriteGuard) AddEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return nil, 0, err
	}
	labelSpecs := make([]edgeLabelSpec, len(edges))
	for i, edge := range edges {
		labelSpec, ok, err := g.edgeLabelSpec(edge.Label)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, edge.Label)
		}
		labelSpecs[i] = labelSpec
	}

	newEdges := make([]store.Edge, 0, len(edges))
	batchEdges := make(map[bufferEdgeKey]store.Edge, len(edges))
	ids := make([]store.EdgeID, 0, len(edges))
	nextID := g.buffer.lastEdgeId
	for i, edge := range edges {
		from, err := g.nodeByID(edge.From, "from")
		if err != nil {
			return nil, 0, err
		}
		to, err := g.nodeByID(edge.To, "to")
		if err != nil {
			return nil, 0, err
		}

		stored, ok, err := g.store.lookupEdgeWithSpecLocked(edge, labelSpecs[i])
		if err != nil {
			return nil, 0, err
		}

		buffered, visible, known := g.buffer.edgeStateByKey(edge.Label, edge.From, edge.To, stored, ok)
		if known && visible {
			ids = append(ids, buffered.ID)
			continue
		}

		buffered, exists := batchEdges[bufferEdgeKey{edge.Label, edge.From, edge.To}]
		if exists {
			ids = append(ids, buffered.ID)
			continue
		}

		if nextID == math.MaxUint64 {
			return nil, 0, fmt.Errorf("edge ID allocator exhausted")
		}
		added := store.Edge{ID: nextID, From: from, To: to, Label: edge.Label}
		newEdges = append(newEdges, added)
		batchEdges[bufferEdgeKey{edge.Label, edge.From, edge.To}] = added
		ids = append(ids, nextID)
		nextID++
	}

	if len(newEdges) > 0 {
		g.buffer.actions = append(g.buffer.actions, addEdgesAction{edges: newEdges})
	}
	g.buffer.lastEdgeId = nextID
	return ids, uint64(len(newEdges)), nil
}

func (g *WriteGuard) nodeLabelSpec(node store.NodeInput) (nodeLabelSpec, error) {
	valueType, ok, err := g.nodeLabelType(node.Label)
	if err != nil {
		return nodeLabelSpec{}, err
	}
	if !ok {
		return nodeLabelSpec{}, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, node.Label)
	}
	if node.Value.Type() != valueType {
		return nodeLabelSpec{}, fmt.Errorf("%w: node label %q expects %v, got %v", store.ErrNodeValueTypeMismatch, node.Label, valueType, node.Value.Type())
	}
	for _, buffered := range g.buffer.allNodeLabels() {
		if buffered.label == node.Label {
			return buffered, nil
		}
	}
	spec, ok, err := g.store.nodeLabelSpec(node.Label)
	if err != nil {
		return nodeLabelSpec{}, err
	}
	if !ok {
		return nodeLabelSpec{}, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, node.Label)
	}
	return spec, nil
}

func (g *WriteGuard) edgeLabelSpec(label query.Label) (edgeLabelSpec, bool, error) {
	schema, err := g.Schema()
	if err != nil {
		return edgeLabelSpec{}, false, err
	}
	if _, ok := schema.EdgeLabels[label]; !ok {
		return edgeLabelSpec{}, false, nil
	}
	for _, buffered := range g.buffer.allEdgeLabels() {
		if buffered.label == label {
			return buffered, true, nil
		}
	}
	return g.store.edgeLabelSpec(label)
}

func (g *WriteGuard) nodeByID(id store.NodeID, endpoint string) (store.Node, error) {
	if g.buffer.nodeDeleted(id) {
		return store.Node{}, fmt.Errorf("%s node %d not found", endpoint, id)
	}

	if node, ok := g.buffer.nodeByID(id); ok {
		return node, nil
	}

	nodeRecord, ok, err := g.store.nodeRecordByIDLocked(id)
	if err != nil {
		return store.Node{}, err
	}
	if ok {
		node, visible := g.buffer.patchedNode(id, storeNodeFromRecord(nodeRecord))
		if visible {
			return node, nil
		}
	}

	return store.Node{}, fmt.Errorf("%s node %d not found", endpoint, id)
}

func (g *WriteGuard) DeleteNodes(ids ...store.NodeID) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	toDelete := make([]store.NodeID, 0, len(ids))
	seen := make(map[store.NodeID]struct{}, len(ids))

	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}

		exists, err := g.nodeExists(id)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}

		hasIncident, err := g.hasIncidentEdges(id)
		if err != nil {
			return 0, err
		}
		if hasIncident {
			return 0, fmt.Errorf("cannot delete node %d: it has incident edges", id)
		}

		toDelete = append(toDelete, id)
	}

	if len(toDelete) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteNodesAction{ids: toDelete})
	}
	return uint64(len(toDelete)), nil
}

func (g *WriteGuard) DetachDeleteNodes(ids ...store.NodeID) (uint64, uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, 0, err
	}
	if len(ids) == 0 {
		return 0, 0, nil
	}

	requested := make(map[store.NodeID]struct{}, len(ids))
	for _, id := range ids {
		requested[id] = struct{}{}
	}

	nodes, err := g.visibleNodes()
	if err != nil {
		return 0, 0, err
	}
	nodeIDs := make(map[store.NodeID]struct{}, len(requested))
	for _, node := range nodes {
		if _, ok := requested[node.ID]; ok {
			nodeIDs[node.ID] = struct{}{}
		}
	}

	if len(nodeIDs) == 0 {
		return 0, 0, nil
	}

	edges, err := g.visibleEdges()
	if err != nil {
		return 0, 0, err
	}
	edgeIDs := make([]store.EdgeID, 0)
	for _, edge := range edges {
		if _, ok := nodeIDs[edge.From.ID]; ok {
			edgeIDs = append(edgeIDs, edge.ID)
			continue
		}
		if _, ok := nodeIDs[edge.To.ID]; ok {
			edgeIDs = append(edgeIDs, edge.ID)
		}
	}

	deleteNodeIDs := make([]store.NodeID, 0, len(nodeIDs))
	for id := range nodeIDs {
		deleteNodeIDs = append(deleteNodeIDs, id)
	}
	if len(edgeIDs) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteEdgesAction{ids: edgeIDs})
	}
	if len(deleteNodeIDs) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteNodesAction{ids: deleteNodeIDs})
	}

	return uint64(len(deleteNodeIDs)), uint64(len(edgeIDs)), nil
}

func (g *WriteGuard) DeleteEdges(ids ...store.EdgeID) (uint64, error) {
	if err := g.ensureOpen(); err != nil {
		return 0, err
	}
	toDelete := make([]store.EdgeID, 0, len(ids))
	seen := make(map[store.EdgeID]struct{}, len(ids))

	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}

		exists, err := g.edgeExists(id)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}

		toDelete = append(toDelete, id)
	}

	if len(toDelete) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteEdgesAction{ids: toDelete})
	}
	return uint64(len(toDelete)), nil
}

func (g *WriteGuard) nodeExists(id store.NodeID) (bool, error) {
	if g.buffer.nodeDeleted(id) {
		return false, nil
	}
	if _, ok := g.buffer.nodeByID(id); ok {
		return true, nil
	}
	_, ok, err := g.store.nodeRecordByIDLocked(id)
	if err != nil && strings.Contains(err.Error(), "node not found") {
		return false, nil
	}
	return ok, err
}

func (g *WriteGuard) edgeExists(id store.EdgeID) (bool, error) {
	if g.buffer.edgeDeleted(id) {
		return false, nil
	}
	if _, ok := g.buffer.edgeByID(id); ok {
		return true, nil
	}
	_, ok, err := g.store.edgeRecordByIDLocked(id)
	return ok, err
}

func (g *WriteGuard) hasIncidentEdges(nodeID store.NodeID) (bool, error) {
	for _, edge := range g.buffer.incidentEdges(nodeID) {
		if !g.buffer.edgeDeleted(edge.ID) {
			return true, nil
		}
	}

	records, err := g.store.incidentEdgeRecordsLocked(map[store.NodeID]struct{}{
		nodeID: {},
	})
	if err != nil {
		return false, err
	}
	for _, rec := range records {
		edge, err := edgeRecordFromConf(g.store, rec)
		if err != nil {
			return false, err
		}
		if !g.buffer.edgeDeleted(edge.Id) {
			return true, nil
		}
	}
	return false, nil
}

func (g *WriteGuard) RegisterNodeLabel(label query.Label, valType query.ValueType) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if spec, ok, err := g.store.nodeLabelSpec(label); err != nil {
		return err
	} else if ok {
		if spec.valueType != valType {
			return fmt.Errorf("%w: label %q already has type %v, got %v", store.ErrNodeLabelTypeConflict, label, spec.valueType, valType)
		}
		return nil
	}
	for _, spec := range g.buffer.allNodeLabels() {
		if spec.label != label {
			continue
		}
		if spec.valueType != valType {
			return fmt.Errorf("%w: label %q already has type %v, got %v", store.ErrNodeLabelTypeConflict, label, spec.valueType, valType)
		}
		return nil
	}

	id := g.buffer.lastNodeLabel
	g.buffer.actions = append(g.buffer.actions,
		registerNodeLabelAction{label: nodeLabelSpec{label: label, labelKey: id, valueType: valType}})

	g.buffer.lastNodeLabel++
	return nil
}

func (g *WriteGuard) RegisterEdgeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return err
	} else if ok {
		return nil
	}

	id := g.buffer.lastEdgeLabel
	g.buffer.actions = append(g.buffer.actions,
		registerEdgeLabelAction{label: edgeLabelSpec{label: label, labelKey: id}})

	g.buffer.lastEdgeLabel++
	return nil
}

func (g *WriteGuard) UnregisterNodeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if _, ok, err := g.nodeLabelType(label); err != nil {
		return err
	} else if !ok {
		return nil
	}

	nodes, err := g.visibleNodes()
	if err != nil {
		return err
	}
	for _, node := range nodes {
		if node.Label == label {
			return fmt.Errorf("%w: node label %q", store.ErrLabelInUse, label)
		}
	}

	g.buffer.actions = append(g.buffer.actions, unregisterNodeLabelAction{label: label})
	return nil
}

func (g *WriteGuard) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	if err := g.ensureOpen(); err != nil {
		return store.SchemaMutationResult{}, err
	}
	if _, ok, err := g.nodeLabelType(label); err != nil {
		return store.SchemaMutationResult{}, err
	} else if !ok {
		return store.SchemaMutationResult{}, nil
	}

	nodes, err := g.visibleNodes()
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	nodeIDs := make(map[store.NodeID]struct{})
	for _, node := range nodes {
		if node.Label == label {
			nodeIDs[node.ID] = struct{}{}
		}
	}

	edges, err := g.visibleEdges()
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	edgeIDs := make([]store.EdgeID, 0)
	for _, edge := range edges {
		if _, ok := nodeIDs[edge.From.ID]; ok {
			edgeIDs = append(edgeIDs, edge.ID)
			continue
		}
		if _, ok := nodeIDs[edge.To.ID]; ok {
			edgeIDs = append(edgeIDs, edge.ID)
		}
	}

	deleteNodeIDs := make([]store.NodeID, 0, len(nodeIDs))
	for id := range nodeIDs {
		deleteNodeIDs = append(deleteNodeIDs, id)
	}
	if len(edgeIDs) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteEdgesAction{ids: edgeIDs})
	}
	if len(deleteNodeIDs) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteNodesAction{ids: deleteNodeIDs})
	}
	g.buffer.actions = append(g.buffer.actions, unregisterNodeLabelAction{label: label})

	return store.SchemaMutationResult{
		NodesDeleted:      uint64(len(deleteNodeIDs)),
		EdgesDeleted:      uint64(len(edgeIDs)),
		NodeLabelsRemoved: 1,
	}, nil
}

func (g *WriteGuard) UnregisterEdgeLabel(label query.Label) error {
	if err := g.ensureOpen(); err != nil {
		return err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return err
	} else if !ok {
		return nil
	}

	edges, err := g.visibleEdges()
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge.Label == label {
			return fmt.Errorf("%w: edge label %q", store.ErrLabelInUse, label)
		}
	}

	g.buffer.actions = append(g.buffer.actions, unregisterEdgeLabelAction{label: label})
	return nil
}

func (g *WriteGuard) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	if err := g.ensureOpen(); err != nil {
		return store.SchemaMutationResult{}, err
	}
	if _, ok, err := g.edgeLabelSpec(label); err != nil {
		return store.SchemaMutationResult{}, err
	} else if !ok {
		return store.SchemaMutationResult{}, nil
	}

	edges, err := g.visibleEdges()
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	edgeIDs := make([]store.EdgeID, 0)
	for _, edge := range edges {
		if edge.Label == label {
			edgeIDs = append(edgeIDs, edge.ID)
		}
	}
	if len(edgeIDs) > 0 {
		g.buffer.actions = append(g.buffer.actions, deleteEdgesAction{ids: edgeIDs})
	}
	g.buffer.actions = append(g.buffer.actions, unregisterEdgeLabelAction{label: label})
	return store.SchemaMutationResult{
		EdgesDeleted:      uint64(len(edgeIDs)),
		EdgeLabelsRemoved: 1,
	}, nil
}

func (g *WriteGuard) Commit() error {
	var err error
	g.once.Do(func() {
		err = g.commit()
	})
	return err
}

func (g *WriteGuard) Rollback() error {
	g.once.Do(func() {
		g.closed = true
		g.buffer.actions = nil
		g.buffer.index = nil
		g.store.mu.Unlock()
	})
	return nil
}

func (g *WriteGuard) commit() error {
	g.closed = true
	defer g.store.mu.Unlock()

	for _, action := range g.buffer.actions {
		switch a := action.(type) {
		case registerNodeLabelAction:
			if err := g.commitRegisterNodeLabel(a.label); err != nil {
				return err
			}
		case registerEdgeLabelAction:
			if err := g.commitRegisterEdgeLabel(a.label); err != nil {
				return err
			}
		case unregisterNodeLabelAction:
			if err := g.store.unregisterNodeLabel(a.label); err != nil {
				return err
			}
		case unregisterEdgeLabelAction:
			if err := g.store.unregisterEdgeLabel(a.label); err != nil {
				return err
			}
		case addNodesAction:
			for _, node := range a.nodes {
				if err := g.store.insertNodeWithID(node); err != nil {
					return err
				}
			}
		case patchNodesAction:
			if err := g.store.patchNodesLocked(a.nodes); err != nil {
				return err
			}
		case addEdgesAction:
			for _, edge := range a.edges {
				if err := g.store.insertEdgeWithID(edge); err != nil {
					return err
				}
			}
		case deleteNodesAction:
			if _, err := g.store.deleteNodes(a.ids...); err != nil {
				return err
			}
		case deleteEdgesAction:
			if _, err := g.store.deleteEdges(a.ids...); err != nil {
				return err
			}
		}
	}

	if err := g.store.putCounter("lastNodeId", g.buffer.lastNodeId); err != nil {
		return err
	}
	if err := g.store.putCounter("lastEdgeId", g.buffer.lastEdgeId); err != nil {
		return err
	}
	if err := g.store.putCounter("lastNodeLabel", store.NodeID(g.buffer.lastNodeLabel)); err != nil {
		return err
	}
	if err := g.store.putCounter("lastEdgeLabel", store.NodeID(g.buffer.lastEdgeLabel)); err != nil {
		return err
	}

	g.buffer.actions = nil
	g.buffer.index = nil
	return g.store.commit()
}

func (g *WriteGuard) commitRegisterNodeLabel(spec nodeLabelSpec) error {
	if err := g.store.putNodeLabelSpec(spec); err != nil {
		return err
	}
	return g.store.putCounter("lastNodeLabel", store.NodeID(spec.labelKey)+1)
}

func (g *WriteGuard) commitRegisterEdgeLabel(spec edgeLabelSpec) error {
	if err := g.store.putEdgeLabelSpec(spec); err != nil {
		return err
	}
	return g.store.putCounter("lastEdgeLabel", store.NodeID(spec.labelKey)+1)
}
