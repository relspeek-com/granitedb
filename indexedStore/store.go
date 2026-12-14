package indexedStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"math"
	"path/filepath"
	"sync"

	"github.com/DanielSvub/stream"
	collection "github.com/relspeek-com/granitedb-indexes"
)

type Label = uint16

type IndexedStore struct {
	mu sync.RWMutex
	// persistant metadata labelSchemas
	nodeLabels  collection.Collection
	edgeLabels  collection.Collection
	nodeIdTypes collection.Collection
	counters    collection.Collection

	edges      collection.Collection
	nodesStr   collection.Collection
	nodesInt   collection.Collection
	nodesFloat collection.Collection
	nodesBool  collection.Collection
}

type NodeRecord struct {
	Id    store.NodeID
	Label query.Label
	Value query.Value
}

type EdgeRecord struct {
	Id    store.EdgeID
	Label query.Label
	From  store.NodeID
	To    store.NodeID
}

func New(workDir string) (*IndexedStore, error) {
	edgesConf := collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         "Edge",
			FieldsNaming: []string{"id", "fromId", "toId", "label"},
			Fields: []collection.FielderConf{
				collection.FieldConf[store.EdgeID]{},
				collection.FieldConf[store.NodeID]{},
				collection.FieldConf[store.NodeID]{},
				collection.FieldConf[Label]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[store.EdgeID]{Name: "id"},
					collection.FullmatchIndexConf[Label]{Name: "label"},
					collection.FullmatchIndexConf[store.NodeID]{Name: "fromId"},
					collection.FullmatchIndexConf[store.NodeID]{Name: "toId"},
					collection.CompositeIndexConf{Fields: []string{"fromId", "toId", "label"}},
				},
			},
		},
		CommitFile: filepath.Join(workDir, "Edge.bin"),
	}

	nodesString := newNodeCollection[string](workDir, "NodeString")
	nodesInt := newNodeCollection[int64](workDir, "NodeInt64")
	nodesFloat := newNodeCollection[float64](workDir, "NodeFloat64")
	nodesBool := newNodeCollection[bool](workDir, "NodeBool")
	nodeLabels := newNodeLabelSchemaCollection(workDir)
	edgeLabels := newEdgeLabelSchemaCollection(workDir)
	nodeIdTypes := newNodeIdTypesCollection(workDir)
	counters := newCountersCollection(workDir)

	edges := collection.NewRamCollection(edgesConf)
	if edges == nil {
		return nil, fmt.Errorf("failed to initialize edge collection")
	}

	store := &IndexedStore{
		nodesStr:    nodesString,
		nodesInt:    nodesInt,
		nodesFloat:  nodesFloat,
		nodesBool:   nodesBool,
		nodeLabels:  nodeLabels,
		edgeLabels:  edgeLabels,
		nodeIdTypes: nodeIdTypes,
		counters:    counters,
		edges:       edges,
	}
	for _, name := range []query.Label{"lastNodeId", "lastNodeLabel", "lastEdgeLabel", "lastEdgeId"} {
		if err := store.ensureCounter(name); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *IndexedStore) AllNodes() (stream.Producer[store.Node], error) {
	cols := s.nodeCollections()
	types := []query.ValueType{query.TypeString, query.TypeInt64, query.TypeFloat64, query.TypeBool}
	producers := make([]stream.Producer[NodeRecord], 0, len(cols))

	for i, col := range cols {
		all, err := col.Filter(collection.FilterArgument{
			Limit:     collection.NO_LIMIT,
			QueryConf: new(collection.QueryConf),
		})
		if err != nil {
			return nil, err
		}

		switch types[i] {
		case query.TypeString:
			producers = append(producers, confToNodesStream[string](s, all))
		case query.TypeInt64:
			producers = append(producers, confToNodesStream[int64](s, all))
		case query.TypeFloat64:
			producers = append(producers, confToNodesStream[float64](s, all))
		case query.TypeBool:
			producers = append(producers, confToNodesStream[bool](s, all))
		default:
			return nil, fmt.Errorf("unsupported type: %v", types[i])
		}
	}

	out := stream.NewChanneledInput[store.Node](1)

	go func() {
		defer out.Close()

		for _, records := range producers {
			if err := records.ForEach(func(nr NodeRecord) error {
				_, err := out.Write(storeNodeFromRecord(nr))
				return err
			}); err != nil {
				return
			}
		}
	}()

	return out, nil
}
func (s *IndexedStore) AllEdges() (stream.Producer[store.Edge], error) {
	all, err := s.edges.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})

	if err != nil {
		return nil, err
	}

	return s.edgeRecordStreamToStoreEdges(confToEdgesStream(s, all)), nil
}

func (s *IndexedStore) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	labelSpec, ok, err := s.nodeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}
	col, err := s.nodeCollectionForLabel(label)
	if err != nil {
		return nil, err
	}

	recs, err := col.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     labelSpec.labelKey,
			MatchType: collection.FullmatchIndexConf[Label]{},
		},
	})
	if err != nil {
		return nil, err
	}

	switch labelSpec.valueType {
	case query.TypeString:
		return nodeRecordStreamToStoreNodes(confToNodesStream[string](s, recs)), nil
	case query.TypeInt64:
		return nodeRecordStreamToStoreNodes(confToNodesStream[int64](s, recs)), nil
	case query.TypeFloat64:
		return nodeRecordStreamToStoreNodes(confToNodesStream[float64](s, recs)), nil
	case query.TypeBool:
		return nodeRecordStreamToStoreNodes(confToNodesStream[bool](s, recs)), nil
	default:
		panic(fmt.Sprintf("unsupported label type: %v", labelSpec.valueType))
	}
}

func (s *IndexedStore) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	edgeLabelSpec, ok, err := s.edgeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	recs, err := s.edges.Filter(
		collection.FilterArgument{
			Limit: collection.NO_LIMIT,
			QueryConf: collection.QueryAtomConf{
				Name:      "label",
				Value:     edgeLabelSpec.labelKey,
				MatchType: collection.FullmatchIndexConf[Label]{},
			},
		})

	return s.edgeRecordStreamToStoreEdges(confToEdgesStream(s, recs)), err
}

func (s *IndexedStore) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	labelSpec, ok, err := s.nodeLabelSpec(label)
	if err != nil {
		return store.Node{}, false, err
	}
	if !ok {
		return store.Node{}, false, nil
	}

	return s.lookupNodeWithSpecLocked(store.NodeInput{Label: label, Value: value}, labelSpec)
}

func (s *IndexedStore) lookupNodeWithSpecLocked(node store.NodeInput, labelSpec nodeLabelSpec) (store.Node, bool, error) {
	value := node.Value
	col, err := s.nodeCollectionForValue(value)
	if err != nil {
		return store.Node{}, false, err
	}
	var recs stream.Producer[collection.RecordConf]
	switch value.Type() {
	case query.TypeString:
		v := query.ToQueryValue(value).(string)
		recs, err = col.Filter(nodeFilterArgumentForNode(labelSpec.labelKey, v, 2))
	case query.TypeInt64:
		v := query.ToQueryValue(value).(int64)
		recs, err = col.Filter(nodeFilterArgumentForNode(labelSpec.labelKey, v, 2))
	case query.TypeFloat64:
		v := query.ToQueryValue(value).(float64)
		// Preserve numeric equality: NaN never matches, even with identical bits.
		if math.IsNaN(v) {
			return store.Node{}, false, nil
		}
		recs, err = col.Filter(nodeFilterArgumentForNode(labelSpec.labelKey, v, 2))
	case query.TypeBool:
		v := query.ToQueryValue(value).(bool)
		recs, err = col.Filter(nodeFilterArgumentForNode(labelSpec.labelKey, v, 2))
	default:
		panic(fmt.Sprintf("unsupported type: %v", value.Type()))
	}
	if err != nil {
		return store.Node{}, false, err
	}
	rec, err := recs.Collect()
	if err != nil {
		return store.Node{}, false, err
	}
	if len(rec) > 1 {
		return store.Node{}, false, fmt.Errorf("more than one node found with unique label value combination")
	}
	if len(rec) == 1 {
		var node NodeRecord
		switch value.Type() {
		case query.TypeString:
			node, err = nodeRecordFromConf[string](s, rec[0])
		case query.TypeInt64:
			node, err = nodeRecordFromConf[int64](s, rec[0])
		case query.TypeFloat64:
			node, err = nodeRecordFromConf[float64](s, rec[0])
		case query.TypeBool:
			node, err = nodeRecordFromConf[bool](s, rec[0])
		default:
			panic(fmt.Sprintf("unsupported type: %v", value.Type()))
		}
		return storeNodeFromRecord(node), true, err
	}

	return store.Node{}, false, err
}

func (s *IndexedStore) MatchNodeById(id store.NodeID) (NodeRecord, bool, error) {
	node, ok, err := s.nodeRecordByIDLocked(id)
	return node, ok, err
}

func (s *IndexedStore) nodeRecordByIDLocked(id store.NodeID) (NodeRecord, bool, error) {
	rec, err := nodeConfFromCollectionsByID(s.nodeCollections(), id)
	if err != nil {
		return NodeRecord{}, false, err
	}
	idType, ok, err := s.idTypeForID(id)
	if err != nil {
		return NodeRecord{}, false, err
	}
	if !ok {
		return NodeRecord{}, false, fmt.Errorf("node id %d has no type information", id)
	}
	var node NodeRecord
	switch idType.valueType {
	case query.TypeString:
		node, err = nodeRecordFromConf[string](s, rec)
	case query.TypeInt64:
		node, err = nodeRecordFromConf[int64](s, rec)
	case query.TypeFloat64:
		node, err = nodeRecordFromConf[float64](s, rec)
	case query.TypeBool:
		node, err = nodeRecordFromConf[bool](s, rec)
	default:
		panic(fmt.Sprintf("unsupported type: %v", idType.valueType))
	}
	if err != nil {
		return NodeRecord{}, false, err
	}
	return node, true, nil
}

func storeNodeFromRecord(node NodeRecord) store.Node {
	return store.Node{ID: node.Id, Label: node.Label, Value: node.Value}
}

func nodeRecordStreamToStoreNodes(nodes stream.Producer[NodeRecord]) stream.Producer[store.Node] {
	records := stream.NewTransformer(func(node NodeRecord) store.Node {
		return storeNodeFromRecord(node)
	})
	nodes.Pipe(records)
	return records
}

func (s *IndexedStore) storeEdgeFromRecordLocked(edge EdgeRecord) (store.Edge, error) {
	from, ok, err := s.nodeRecordByIDLocked(edge.From)
	if err != nil {
		return store.Edge{}, err
	}
	if !ok {
		return store.Edge{}, fmt.Errorf("edge from node %d not found", edge.From)
	}
	to, ok, err := s.nodeRecordByIDLocked(edge.To)
	if err != nil {
		return store.Edge{}, err
	}
	if !ok {
		return store.Edge{}, fmt.Errorf("edge to node %d not found", edge.To)
	}
	return store.Edge{
		ID:    edge.Id,
		From:  storeNodeFromRecord(from),
		Label: edge.Label,
		To:    storeNodeFromRecord(to),
	}, nil
}

func (s *IndexedStore) edgeRecordStreamToStoreEdges(edges stream.Producer[EdgeRecord]) stream.Producer[store.Edge] {
	records := stream.NewTransformer(func(edge EdgeRecord) store.Edge {
		stored, _ := s.storeEdgeFromRecordLocked(edge)
		return stored
	})
	edges.Pipe(records)
	return records
}

func (s *IndexedStore) LookupEdge(label query.Label, fromNode store.NodeID, toNode store.NodeID) (store.Edge, bool, error) {
	input := store.EdgeInput{Label: label, From: fromNode, To: toNode}
	edgeLabelSpec, ok, err := s.edgeLabelSpec(label)
	if err != nil {
		return store.Edge{}, false, err
	}
	if !ok {
		return store.Edge{}, false, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}

	return s.lookupEdgeWithSpecLocked(input, edgeLabelSpec)
}

func (s *IndexedStore) lookupEdgeWithSpecLocked(edge store.EdgeInput, edgeLabelSpec edgeLabelSpec) (store.Edge, bool, error) {
	stream, err := s.edges.Filter(edgeFilterArgumentForEdge(edge.From, edge.To, edgeLabelSpec.labelKey, 2))
	if err != nil {
		return store.Edge{}, false, err
	}
	recs, err := stream.Collect()
	if err != nil {
		return store.Edge{}, false, err
	}
	if len(recs) > 1 { // unreachable state
		return store.Edge{}, false, fmt.Errorf("this should be unreachable state of the database, duplicate edges found")
	}
	if len(recs) == 1 {
		edge, err := edgeRecordFromConf(s, recs[0])
		if err != nil {
			return store.Edge{}, false, err
		}
		stored, err := s.storeEdgeFromRecordLocked(edge)
		return stored, true, err
	}
	return store.Edge{}, false, err
}

func (s *IndexedStore) MatchEdgeById(id store.EdgeID) (EdgeRecord, bool, error) {
	return s.edgeRecordByIDLocked(id)
}

func (s *IndexedStore) detachDeleteNodes(nodeIds ...store.NodeID) (uint64, uint64, error) {
	if len(nodeIds) == 0 {
		return 0, 0, nil
	}

	idSet := make(map[store.NodeID]struct{}, len(nodeIds))
	for _, id := range nodeIds {
		idSet[id] = struct{}{}
	}

	edgeOrs := make([]collection.QueryConf, 0, len(nodeIds)*2)
	for _, id := range nodeIds {
		edgeOrs = append(edgeOrs,
			collection.QueryAtomConf{
				Name:      "fromId",
				Value:     id,
				MatchType: collection.FullmatchIndexConf[store.NodeID]{},
			},
			collection.QueryAtomConf{
				Name:      "toId",
				Value:     id,
				MatchType: collection.FullmatchIndexConf[store.NodeID]{},
			},
		)
	}

	edgeStream, err := s.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryOrConf{
			QueryContextConf: collection.QueryContextConf{Context: edgeOrs},
		},
	})
	if err != nil {
		return 0, 0, err
	}
	edgeRecs, err := edgeStream.Collect()
	if err != nil {
		return 0, 0, err
	}
	deleted := uint64(0)
	deletedEdges := uint64(len(edgeRecs))
	for _, rec := range edgeRecs {
		edge, _ := edgeRecordFromConf(s, rec)
		if err := s.edges.DeleteRecord(collection.RecordConf{Id: collection.CId(edge.Id)}); err != nil {
			return deleted, deletedEdges, err
		}
	}

	for id := range idSet {
		col, err := s.nodeCollectionForId(id)
		if err != nil {
			return deleted, deletedEdges, err
		}
		rec, _, err := nodeConfFromCollectionByID(col, id)
		if err != nil {
			return deleted, deletedEdges, err
		}
		if err := col.DeleteRecord(rec); err != nil {
			return deleted, deletedEdges, err
		}
	}
	return deleted, deletedEdges, nil
}

func (s *IndexedStore) deleteNodes(nodeIds ...store.NodeID) (uint64, error) {
	if len(nodeIds) == 0 {
		return 0, nil
	}
	deleted := uint64(0)
	for _, id := range nodeIds {
		col, err := s.nodeCollectionForId(id)
		if err != nil {
			continue
		}
		rec, found, err := nodeConfFromCollectionByID(col, id)
		if err != nil || !found {
			continue
		}

		if err := col.DeleteRecord(rec); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

func (s *IndexedStore) deleteEdges(edgeIds ...store.EdgeID) (uint64, error) {
	if len(edgeIds) == 0 {
		return 0, nil
	}

	deleted := uint64(0)
	for _, id := range edgeIds {
		records, err := s.edges.Filter(collection.FilterArgument{
			Limit: collection.NO_LIMIT,
			QueryConf: collection.QueryAtomConf{
				Name:      "id",
				Value:     id,
				MatchType: collection.FullmatchIndexConf[store.EdgeID]{},
			},
		})
		if err != nil {
			return deleted, err
		}
		// Drain the producer before deleting. The dependency's DeleteByFilter
		// polls an unsynchronized Closed flag and can also miss buffered rows.
		matches, err := records.Collect()
		if err != nil {
			return deleted, err
		}
		for _, rec := range matches {
			if err := s.edges.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
				return deleted, err
			}
			deleted++
		}
	}
	return deleted, nil
}

func (s *IndexedStore) Neighbours(node NodeRecord) (map[EdgeRecord]NodeRecord, error) {
	out := make(map[EdgeRecord]NodeRecord)

	outStream, err := s.ExpandOutAll(node)
	if err != nil {
		return nil, err
	}
	outEdges, err := outStream.Collect()
	if err != nil {
		return nil, err
	}

	for _, edge := range outEdges {
		neighbor, ok, err := s.MatchNodeById(edge.To)
		if err != nil {
			return nil, err
		}
		if ok {
			out[edge] = neighbor
		}
	}
	return out, nil
}

func (s *IndexedStore) ExpandOutAll(node NodeRecord) (stream.Producer[EdgeRecord], error) {
	return s.expandOutAllByID(node.Id)
}

func (s *IndexedStore) expandOutAllByID(node store.NodeID) (stream.Producer[EdgeRecord], error) {
	erc, err := s.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "fromId",
			Value:     node,
			MatchType: collection.FullmatchIndexConf[store.NodeID]{},
		},
	})

	return confToEdgesStream(s, erc), err
}

func (s *IndexedStore) ExpandOut(label query.Label, node store.NodeID) (stream.Producer[store.Edge], error) {
	edgeLabelSpec, ok, err := s.edgeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}
	labelKey := edgeLabelSpec.labelKey

	edges, err := s.expandOutAllByID(node)
	if err != nil {
		return nil, err
	}

	filter := stream.NewFilter(func(edge EdgeRecord) bool {
		// Look up the label for this edge (this requires reading from collections without the lock)
		// For now, we'll need to retrieve the edge label spec separately
		edgeSpec, ok, err := s.edgeLabelSpec(edge.Label)
		if err != nil || !ok {
			return false
		}
		return edgeSpec.labelKey == labelKey
	})
	edges.Pipe(filter)

	return s.edgeRecordStreamToStoreEdges(filter), nil
}

func (s *IndexedStore) ExpandInAll(node NodeRecord) (stream.Producer[EdgeRecord], error) {
	return s.expandInAllByID(node.Id)
}

func (s *IndexedStore) expandInAllByID(node store.NodeID) (stream.Producer[EdgeRecord], error) {
	erc, err := s.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "toId",
			Value:     node,
			MatchType: collection.FullmatchIndexConf[store.NodeID]{},
		},
	})

	return confToEdgesStream(s, erc), err
}

func (s *IndexedStore) ExpandIn(label query.Label, node store.NodeID) (stream.Producer[store.Edge], error) {
	edgeLabelSpec, ok, err := s.edgeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownEdgeLabel, label)
	}
	labelKey := edgeLabelSpec.labelKey

	edges, err := s.expandInAllByID(node)
	if err != nil {
		return nil, err
	}

	filter := stream.NewFilter(func(edge EdgeRecord) bool {
		// Look up the label for this edge (this requires reading from collections without the lock)
		// For now, we'll need to retrieve the edge label spec separately
		edgeSpec, ok, err := s.edgeLabelSpec(edge.Label)
		if err != nil || !ok {
			return false
		}
		return edgeSpec.labelKey == labelKey
	})
	edges.Pipe(filter)

	return s.edgeRecordStreamToStoreEdges(filter), nil
}

func (s *IndexedStore) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	labelSpec, ok, err := s.nodeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}
	if value.Type() != labelSpec.valueType {
		return nil, fmt.Errorf("%w: node label %q expects %v, got %v", store.ErrNodeValueTypeMismatch, label, labelSpec.valueType, value.Type())
	}

	nodes, err := s.ScanNodes(label)
	if err != nil {
		return nil, err
	}

	filtered := stream.NewFilter(func(node store.Node) bool {
		match, err := query.MatchesValueComparison(node.Value, comparison, value)
		if err != nil {
			return false
		}
		return match
	})

	nodes.Pipe(filtered)
	return filtered, nil
}

func (s *IndexedStore) DepthFirstSearch(start NodeRecord, visit func(*NodeRecord) error, stop func(*NodeRecord) bool) error {
	visited := make(map[store.NodeID]struct{}) // map with dummy data because of O(1) lookup

	var dfs func(NodeRecord) (bool, error)
	dfs = func(node NodeRecord) (bool, error) {
		if _, ok := visited[node.Id]; ok {
			return false, nil
		}
		visited[node.Id] = struct{}{}

		if visit != nil {
			if err := visit(&node); err != nil {
				return false, err
			}
		}
		if stop != nil && stop(&node) {
			return true, nil
		}

		neighbors, err := s.Neighbours(node)
		if err != nil {
			return false, err
		}
		for _, next := range neighbors {
			if halted, err := dfs(next); err != nil || halted {
				return halted, err
			}
		}
		return false, nil
	}

	_, err := dfs(start)
	return err
}

func (s *IndexedStore) BreadthFirstSearch(start NodeRecord, visit func(*NodeRecord) error, stop func(*NodeRecord) bool) error {
	visited := make(map[store.NodeID]struct{}) // map with dummy data because of O(1) lookup
	queue := make([]NodeRecord, 0, 8)
	queue = append(queue, start)

	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]

		if _, ok := visited[node.Id]; ok {
			continue
		}
		visited[node.Id] = struct{}{}

		if visit != nil {
			if err := visit(&node); err != nil {
				return err
			}
		}
		if stop != nil && stop(&node) {
			return nil
		}

		neighbors, err := s.Neighbours(node)
		if err != nil {
			return err
		}
		for _, next := range neighbors {
			if _, ok := visited[next.Id]; ok {
				continue
			}
			queue = append(queue, next)
		}
	}
	return nil
}
