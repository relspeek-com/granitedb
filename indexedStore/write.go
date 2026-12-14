package indexedStore

import (
	"fmt"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	collection "github.com/relspeek-com/granitedb-indexes"
)

func addNode[T query.Supported](s *IndexedStore, col collection.Collection, label Label, value T) (store.NodeID, bool, error) {
	id, ok, err := s.counterValue("lastNodeId")
	if err != nil {
		return 0, false, err
	}

	if !ok {
		return 0, false, fmt.Errorf("reading counter failed")
	}

	if err := s.putCounter("lastNodeId", id+1); err != nil {
		return 0, false, err
	}
	if err := s.putIdType(idTypeFromValues(id, query.Lit[T]{}.Type())); err != nil {
		return 0, false, err
	}

	_, err = col.AddRecord(collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: id},
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[T]{Value: value},
		},
	})
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

func (s *IndexedStore) addNodeLocked(node store.NodeInput) (store.NodeID, bool, error) {
	labelSpec, ok, err := s.nodeLabelSpec(node.Label)
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 0, false, fmt.Errorf("node label spec %q not found", node.Label)
	}
	return s.addNodeWithSpecLocked(node, labelSpec)
}

func (s *IndexedStore) addNodeWithSpecLocked(node store.NodeInput, labelSpec nodeLabelSpec) (store.NodeID, bool, error) {
	col, err := s.nodeCollectionForValue(node.Value)
	if err != nil {
		return 0, false, err
	}

	switch node.Value.Type() {
	case query.TypeString:
		v := query.ToQueryValue(node.Value).(string)
		return addNode(s, col, labelSpec.labelKey, v)
	case query.TypeInt64:
		v := query.ToQueryValue(node.Value).(int64)
		return addNode(s, col, labelSpec.labelKey, v)
	case query.TypeFloat64:
		v := query.ToQueryValue(node.Value).(float64)
		return addNode(s, col, labelSpec.labelKey, v)
	case query.TypeBool:
		v := query.ToQueryValue(node.Value).(bool)
		return addNode(s, col, labelSpec.labelKey, v)
	default:
		panic(fmt.Sprintf("unsupported query.Value type: %T", node.Value))
	}
}

type storedNodePatch struct {
	node          store.Node
	labelSpec     nodeLabelSpec
	oldCollection collection.Collection
	oldRecord     collection.RecordConf
	newCollection collection.Collection
}

func (s *IndexedStore) patchNodesLocked(nodes []store.Node) error {
	patches := make([]storedNodePatch, 0, len(nodes))
	for _, node := range nodes {
		labelSpec, ok, err := s.nodeLabelSpec(node.Label)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("node label spec %q not found", node.Label)
		}
		if node.Value.Type() != labelSpec.valueType {
			return fmt.Errorf("%w: node label %q expects %v, got %v", store.ErrNodeValueTypeMismatch, node.Label, labelSpec.valueType, node.Value.Type())
		}

		oldCollection, err := s.nodeCollectionForId(node.ID)
		if err != nil {
			return err
		}
		oldRecord, found, err := nodeConfFromCollectionByID(oldCollection, node.ID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("node %d not found", node.ID)
		}
		newCollection, err := s.nodeCollectionForValue(node.Value)
		if err != nil {
			return err
		}
		patches = append(patches, storedNodePatch{
			node:          node,
			labelSpec:     labelSpec,
			oldCollection: oldCollection,
			oldRecord:     oldRecord,
			newCollection: newCollection,
		})
	}

	for _, patch := range patches {
		if err := patch.oldCollection.DeleteRecord(patch.oldRecord); err != nil {
			return err
		}
	}
	for _, patch := range patches {
		if patch.oldCollection != patch.newCollection {
			if err := s.replaceIDTypeLocked(patch.node.ID, patch.node.Value.Type()); err != nil {
				return err
			}
		}
	}
	for _, patch := range patches {
		if err := s.addNodeWithIDLocked(patch.newCollection, patch.node.ID, patch.labelSpec.labelKey, patch.node.Value); err != nil {
			return err
		}
	}
	return nil
}

func (s *IndexedStore) addNodeWithIDLocked(col collection.Collection, id store.NodeID, label Label, value query.Value) error {
	var record collection.RecordConf
	switch value.Type() {
	case query.TypeString:
		record = collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: id},
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[string]{Value: query.ToQueryValue(value).(string)},
		}}
	case query.TypeInt64:
		record = collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: id},
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[int64]{Value: query.ToQueryValue(value).(int64)},
		}}
	case query.TypeFloat64:
		record = collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: id},
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[float64]{Value: query.ToQueryValue(value).(float64)},
		}}
	case query.TypeBool:
		record = collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: id},
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[bool]{Value: query.ToQueryValue(value).(bool)},
		}}
	default:
		return fmt.Errorf("unsupported query.Value type: %T", value)
	}
	_, err := col.AddRecord(record)
	return err
}

func (s *IndexedStore) addNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	out := make([]store.NodeID, 0, len(nodes))
	s.mu.Lock()
	defer s.mu.Unlock()

	var inserted uint64
	for _, node := range nodes {
		id, didInsert, err := s.addNodeLocked(node)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, id)
		if didInsert {
			inserted++
		}
	}
	return out, inserted, nil
}

func (s *IndexedStore) addEdgeLocked(edge store.EdgeInput) (store.EdgeID, bool, error) {
	edgeLabelSpec, ok, err := s.edgeLabelSpec(edge.Label)
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 0, false, fmt.Errorf("edge label spec %q not found", edge.Label)
	}
	return s.addEdgeWithSpecLocked(edge, edgeLabelSpec)
}

func (s *IndexedStore) addEdgeWithSpecLocked(edge store.EdgeInput, spec edgeLabelSpec) (store.EdgeID, bool, error) {
	id, ok, err := s.counterValue("lastEdgeId")
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 0, false, fmt.Errorf("reading counter failed")
	}
	if err := s.putCounter("lastEdgeId", id+1); err != nil {
		return 0, false, err
	}

	_, err = s.edges.AddRecord(collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[store.EdgeID]{Value: store.EdgeID(id)},
			collection.FieldConf[store.NodeID]{Value: edge.From},
			collection.FieldConf[store.NodeID]{Value: edge.To},
			collection.FieldConf[Label]{Value: spec.labelKey},
		},
	})
	if err != nil {
		return 0, false, err
	}
	return store.EdgeID(id), true, nil
}

func (s *IndexedStore) addEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	out := make([]store.EdgeID, 0, len(edges))

	s.mu.Lock()
	defer s.mu.Unlock()

	var inserted uint64
	for _, edge := range edges {
		id, didInsert, err := s.addEdgeLocked(edge)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, id)
		if didInsert {
			inserted++
		}
	}
	return out, inserted, nil
}
