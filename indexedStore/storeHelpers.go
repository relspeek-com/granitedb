package indexedStore

import (
	"fmt"
	"path/filepath"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	"github.com/DanielSvub/stream"
	collection "github.com/relspeek-com/granitedb-indexes"
)

func nodeRecordFromConf[T query.Supported](s *IndexedStore, rec collection.RecordConf) (NodeRecord, error) {
	idField, ok := rec.Cols[0].(collection.FieldConf[store.NodeID])
	if !ok {
		return NodeRecord{}, fmt.Errorf("invalid node id column type")
	}
	labelField, ok := rec.Cols[1].(collection.FieldConf[Label])
	if !ok {
		return NodeRecord{}, fmt.Errorf("invalid node label column type")
	}
	valueField, ok := rec.Cols[2].(collection.FieldConf[T])
	if !ok {
		return NodeRecord{}, fmt.Errorf("invalid node value column type")
	}
	label, ok, err := s.nodeUintToLabel(labelField.Value)
	if !ok {
		return NodeRecord{}, fmt.Errorf("node label id %d is not registered", labelField.Value)
	}
	if err != nil {
		return NodeRecord{}, err
	}

	return NodeRecord{
		Id:    idField.Value,
		Label: label,
		Value: query.Val(valueField.Value),
	}, nil
}

func nodeConf[T query.Supported](schemaName string, commitFile string) collection.RamCollectionConf {
	return collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         schemaName,
			FieldsNaming: []string{"id", "label", "value"},
			Fields: []collection.FielderConf{
				collection.FieldConf[store.NodeID]{},
				collection.FieldConf[Label]{},
				collection.FieldConf[T]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[store.NodeID]{Name: "id"},
					collection.FullmatchIndexConf[Label]{Name: "label"},
					collection.CompositeIndexConf{Fields: []string{"label", "value"}},
				},
			},
		},
		CommitFile: commitFile,
	}
}

func confToNodesStream[T query.Supported](s *IndexedStore, rcs stream.Producer[collection.RecordConf]) stream.Producer[NodeRecord] {
	records := stream.NewTransformer(func(fieldConf collection.RecordConf) NodeRecord {
		c, _ := nodeRecordFromConf[T](s, fieldConf)
		// error means the conf did not have right types, that is impossible in this store
		return c
	})
	rcs.Pipe(records)

	return records
}

func confToEdgesStream(s *IndexedStore, rcs stream.Producer[collection.RecordConf]) stream.Producer[EdgeRecord] {
	records := stream.NewTransformer(func(fieldConf collection.RecordConf) EdgeRecord {
		c, _ := edgeRecordFromConf(s, fieldConf)
		// error means the conf did not have right types, that is impossible in this store
		return c

	})
	rcs.Pipe(records)

	return records
}

func newNodeCollection[T query.Supported](workDir, schemaName string) collection.Collection {
	return collection.NewRamCollection(nodeConf[T](schemaName, filepath.Join(workDir, fmt.Sprintf("%s.bin", schemaName))))
}

func newNodeLabelSchemaCollection(workDir string) collection.Collection {
	return collection.NewRamCollection(collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         "NodeLabelSchema",
			FieldsNaming: []string{"label", "value", "valueType"},
			Fields: []collection.FielderConf{
				collection.FieldConf[query.Label]{},
				collection.FieldConf[Label]{},
				collection.FieldConf[uint8]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[query.Label]{Name: "label"},
					collection.FullmatchIndexConf[Label]{Name: "value"},
					collection.FullmatchIndexConf[uint8]{Name: "valueType"},
				},
			},
		},
		CommitFile: filepath.Join(workDir, "NodeLabelSchema.bin"),
	})
}

func newEdgeLabelSchemaCollection(workDir string) collection.Collection {
	return collection.NewRamCollection(collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         "EdgeLabelSchema",
			FieldsNaming: []string{"label", "value"},
			Fields: []collection.FielderConf{
				collection.FieldConf[query.Label]{},
				collection.FieldConf[Label]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[query.Label]{Name: "label"},
					collection.FullmatchIndexConf[Label]{Name: "value"},
				},
			},
		},
		CommitFile: filepath.Join(workDir, "EdgeLabelSchema.bin"),
	})
}

func newNodeIdTypesCollection(workDir string) collection.Collection {
	return collection.NewRamCollection(collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         "NodeIdTypes",
			FieldsNaming: []string{"nodeId", "valueType"},
			Fields: []collection.FielderConf{
				collection.FieldConf[store.NodeID]{},
				collection.FieldConf[uint8]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[store.NodeID]{Name: "nodeId"},
				},
			},
		},
		CommitFile: filepath.Join(workDir, "NodeIdTypes.bin"),
	})
}

func newCountersCollection(workDir string) collection.Collection {
	return collection.NewRamCollection(collection.RamCollectionConf{
		SchemaConf: collection.SchemaConf{
			Name:         "Counters",
			FieldsNaming: []string{"name", "value"},
			Fields: []collection.FielderConf{
				collection.FieldConf[string]{},
				collection.FieldConf[uint64]{},
			},
			Indexes: [][]collection.IndexerConf{
				{
					collection.FullmatchIndexConf[string]{Name: "name"},
				},
			},
		},
		CommitFile: filepath.Join(workDir, "Counters.bin"),
	})
}

func (s *IndexedStore) nodeCollections() []collection.Collection {
	return []collection.Collection{s.nodesStr, s.nodesInt, s.nodesFloat, s.nodesBool}
}

func (s *IndexedStore) nodeCollectionForValue(value query.Value) (collection.Collection, error) {
	switch value.(type) {
	case query.Lit[string]:
		return s.nodesStr, nil
	case query.Lit[int64]:
		return s.nodesInt, nil
	case query.Lit[float64]:
		return s.nodesFloat, nil
	case query.Lit[bool]:
		return s.nodesBool, nil
	default:
		return nil, fmt.Errorf("unsupported node value type %T", value)
	}
}

func (s *IndexedStore) nodeCollectionForLabel(label query.Label) (collection.Collection, error) {
	spec, ok, err := s.nodeLabelSpec(label)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", store.ErrUnknownNodeLabel, label)
	}
	labelType := spec.valueType
	switch labelType {
	case query.TypeString:
		return s.nodesStr, nil
	case query.TypeInt64:
		return s.nodesInt, nil
	case query.TypeFloat64:
		return s.nodesFloat, nil
	case query.TypeBool:
		return s.nodesBool, nil
	default:
		return nil, fmt.Errorf("unsupported type of label %T", labelType)
	}
}

func (s *IndexedStore) nodeCollectionForId(id store.NodeID) (collection.Collection, error) {
	spec, ok, err := s.idTypeForID(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("id %d not registered", id)
	}
	idType := spec.valueType
	switch idType {
	case query.TypeString:
		return s.nodesStr, nil
	case query.TypeInt64:
		return s.nodesInt, nil
	case query.TypeFloat64:
		return s.nodesFloat, nil
	case query.TypeBool:
		return s.nodesBool, nil
	default:
		return nil, fmt.Errorf("unsupported type of id %T", idType)
	}
}

func nodeFilterArgumentForNode[T query.Supported](label Label, value T, limit int) collection.FilterArgument {
	return collection.FilterArgument{
		Limit: limit,
		QueryConf: collection.QueryAndConf{
			QueryContextConf: collection.QueryContextConf{
				Context: []collection.QueryConf{
					collection.QueryAtomConf{
						Name: "label", Value: label, MatchType: collection.FullmatchIndexConf[Label]{},
					},
					collection.QueryAtomConf{
						Name: "value", Value: value, MatchType: collection.FullmatchIndexConf[T]{},
					},
				},
			},
		},
	}
}

func edgeFilterArgumentForEdge(from, to store.NodeID, label Label, limit int) collection.FilterArgument {
	return collection.FilterArgument{
		Limit: limit,
		QueryConf: collection.QueryAndConf{
			QueryContextConf: collection.QueryContextConf{
				Context: []collection.QueryConf{
					collection.QueryAtomConf{
						Name: "fromId", Value: from, MatchType: collection.FullmatchIndexConf[store.NodeID]{},
					},
					collection.QueryAtomConf{
						Name: "toId", Value: to, MatchType: collection.FullmatchIndexConf[store.NodeID]{},
					},
					collection.QueryAtomConf{
						Name: "label", Value: label, MatchType: collection.FullmatchIndexConf[Label]{},
					},
				},
			},
		},
	}
}

func nodeFilterByIDArgument(id store.NodeID) collection.FilterArgument {
	return collection.FilterArgument{
		Limit: 1,
		QueryConf: collection.QueryAndConf{
			QueryContextConf: collection.QueryContextConf{
				Context: []collection.QueryConf{
					collection.QueryAtomConf{
						Name:      "id",
						Value:     id,
						MatchType: collection.FullmatchIndexConf[store.NodeID]{},
					},
				},
			},
		},
	}
}

func nodeConfFromCollectionByID(col collection.Collection, id store.NodeID) (collection.RecordConf, bool, error) {
	stream, err := col.Filter(nodeFilterByIDArgument(id))
	if err != nil {
		return collection.RecordConf{}, false, err
	}
	recs, err := stream.Collect()
	if err != nil {
		return collection.RecordConf{}, false, err
	}
	if len(recs) == 0 {
		return collection.RecordConf{}, false, nil
	}
	return recs[0], true, nil
}

func nodeConfFromCollectionsByID(cols []collection.Collection, id store.NodeID) (collection.RecordConf, error) {
	for _, col := range cols {
		rec, ok, err := nodeConfFromCollectionByID(col, id)
		if err != nil {
			return collection.RecordConf{}, err
		}
		if ok {
			return rec, nil
		}
	}
	return collection.RecordConf{}, fmt.Errorf("node not found")
}

func edgeRecordFromConf(s *IndexedStore, rec collection.RecordConf) (EdgeRecord, error) {
	idField, ok := rec.Cols[0].(collection.FieldConf[store.EdgeID])
	if !ok {
		return EdgeRecord{}, fmt.Errorf("invalid edge id column type")
	}
	fromField, ok := rec.Cols[1].(collection.FieldConf[store.NodeID])
	if !ok {
		return EdgeRecord{}, fmt.Errorf("invalid edge from column type")
	}
	toField, ok := rec.Cols[2].(collection.FieldConf[store.NodeID])
	if !ok {
		return EdgeRecord{}, fmt.Errorf("invalid edge to column type")
	}
	labelField, ok := rec.Cols[3].(collection.FieldConf[Label])
	if !ok {
		return EdgeRecord{}, fmt.Errorf("invalid edge label column type")
	}
	label, ok, err := s.edgeUintToLabel(labelField.Value)
	if !ok {
		return EdgeRecord{}, fmt.Errorf("edge label id %d is not registered", labelField.Value)
	}
	return EdgeRecord{
		Id:    idField.Value,
		Label: label,
		From:  fromField.Value,
		To:    toField.Value,
	}, err
}

func (s *IndexedStore) edgeRecordByIDLocked(id store.EdgeID) (EdgeRecord, bool, error) {
	stream, err := s.edges.Filter(collection.FilterArgument{
		Limit: 1,
		QueryConf: collection.QueryAtomConf{
			Name:      "id",
			Value:     id,
			MatchType: collection.FullmatchIndexConf[store.EdgeID]{},
		},
	})
	if err != nil {
		return EdgeRecord{}, false, err
	}
	recs, err := stream.Collect()
	if err != nil {
		return EdgeRecord{}, false, err
	}
	if len(recs) > 0 {
		edge, err := edgeRecordFromConf(s, recs[0])
		if err != nil {
			return EdgeRecord{}, false, err
		}
		return edge, true, nil
	}

	// Collection record IDs are separate from graph edge IDs. Falling back to
	// MatchId can return an unrelated edge after deletes or explicit-ID replay.
	return EdgeRecord{}, false, nil
}
