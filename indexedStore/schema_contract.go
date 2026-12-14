package indexedStore

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	collection "github.com/relspeek-com/granitedb-indexes"
)

func (s *IndexedStore) Schema() (query.Schema, error) {
	schema := query.NewSchema()
	nodeRecords, err := s.nodeLabels.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return query.Schema{}, err
	}
	nodeRecs, err := nodeRecords.Collect()
	if err != nil {
		return query.Schema{}, err
	}
	for _, rec := range nodeRecs {
		spec, err := nodeLabelSpecFromRecord(rec)
		if err != nil {
			return query.Schema{}, err
		}
		schema.NodeLabels[spec.label] = spec.valueType
	}

	edgeRecords, err := s.edgeLabels.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return query.Schema{}, err
	}
	edgeRecs, err := edgeRecords.Collect()
	if err != nil {
		return query.Schema{}, err
	}
	for _, rec := range edgeRecs {
		spec, err := edgeLabelSpecFromRecord(rec)
		if err != nil {
			return query.Schema{}, err
		}
		schema.EdgeLabels[spec.label] = struct{}{}
	}
	return schema, nil
}

func (s *IndexedStore) unregisterNodeLabel(label query.Label) error {
	_, rec, ok, err := s.nodeLabelSpecRecord(label)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return s.nodeLabels.DeleteRecord(collection.RecordConf{Id: rec.Id})
}

func (s *IndexedStore) unregisterEdgeLabel(label query.Label) error {
	_, rec, ok, err := s.edgeLabelSpecRecord(label)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return s.edgeLabels.DeleteRecord(collection.RecordConf{Id: rec.Id})
}

func (s *IndexedStore) unregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	spec, rec, ok, err := s.nodeLabelSpecRecord(label)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	if !ok {
		return store.SchemaMutationResult{}, nil
	}

	nodeRecs, err := s.nodeRecordsForLabelLocked(spec)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	nodeIDs := make(map[store.NodeID]struct{}, len(nodeRecs))
	for _, rec := range nodeRecs {
		idField, ok := rec.Cols[0].(collection.FieldConf[store.NodeID])
		if !ok {
			return store.SchemaMutationResult{}, fmt.Errorf("invalid node id column type")
		}
		nodeIDs[idField.Value] = struct{}{}
	}

	result := store.SchemaMutationResult{NodeLabelsRemoved: 1}
	edgeRecs, err := s.incidentEdgeRecordsLocked(nodeIDs)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	for _, rec := range edgeRecs {
		if err := s.edges.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
			return store.SchemaMutationResult{}, err
		}
		result.EdgesDeleted++
	}
	col, err := s.nodeCollectionForLabel(label)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	for _, rec := range nodeRecs {
		if err := col.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
			return store.SchemaMutationResult{}, err
		}
		idField := rec.Cols[0].(collection.FieldConf[store.NodeID])
		if err := s.deleteIdTypeLocked(idField.Value); err != nil {
			return store.SchemaMutationResult{}, err
		}
		result.NodesDeleted++
	}
	if err := s.nodeLabels.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
		return store.SchemaMutationResult{}, err
	}
	return result, nil
}

func (s *IndexedStore) unregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	spec, rec, ok, err := s.edgeLabelSpecRecord(label)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	if !ok {
		return store.SchemaMutationResult{}, nil
	}

	edgeRecs, err := s.edgeRecordsForLabelLocked(spec)
	if err != nil {
		return store.SchemaMutationResult{}, err
	}
	result := store.SchemaMutationResult{EdgeLabelsRemoved: 1}
	for _, rec := range edgeRecs {
		if err := s.edges.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
			return store.SchemaMutationResult{}, err
		}
		result.EdgesDeleted++
	}
	if err := s.edgeLabels.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
		return store.SchemaMutationResult{}, err
	}
	return result, nil
}

func (s *IndexedStore) nodeLabelSpecRecord(label query.Label) (nodeLabelSpec, collection.RecordConf, bool, error) {
	rec, ok, err := s.labelSpecRecord(s.nodeLabels, label, "node")
	if err != nil {
		return nodeLabelSpec{}, collection.RecordConf{}, false, err
	}
	if !ok {
		return nodeLabelSpec{}, collection.RecordConf{}, false, nil
	}
	spec, err := nodeLabelSpecFromRecord(rec)
	if err != nil {
		return nodeLabelSpec{}, collection.RecordConf{}, false, err
	}
	return spec, rec, true, nil
}

func (s *IndexedStore) edgeLabelSpecRecord(label query.Label) (edgeLabelSpec, collection.RecordConf, bool, error) {
	rec, ok, err := s.labelSpecRecord(s.edgeLabels, label, "edge")
	if err != nil {
		return edgeLabelSpec{}, collection.RecordConf{}, false, err
	}
	if !ok {
		return edgeLabelSpec{}, collection.RecordConf{}, false, nil
	}
	spec, err := edgeLabelSpecFromRecord(rec)
	if err != nil {
		return edgeLabelSpec{}, collection.RecordConf{}, false, err
	}
	return spec, rec, true, nil
}

func (s *IndexedStore) labelSpecRecord(labels collection.Collection, label query.Label, kind string) (collection.RecordConf, bool, error) {
	records, err := labels.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     string(label),
			MatchType: collection.FullmatchIndexConf[string]{},
		},
	})
	if err != nil {
		return collection.RecordConf{}, false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return collection.RecordConf{}, false, err
	}
	if len(recs) == 0 {
		return collection.RecordConf{}, false, nil
	}
	if len(recs) > 1 {
		return collection.RecordConf{}, false, fmt.Errorf("%s label %q stored more than once", kind, label)
	}
	return recs[0], true, nil
}

func (s *IndexedStore) nodeRecordsForLabelLocked(spec nodeLabelSpec) ([]collection.RecordConf, error) {
	col, err := s.nodeCollectionForLabel(spec.label)
	if err != nil {
		return nil, err
	}
	records, err := col.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     spec.labelKey,
			MatchType: collection.FullmatchIndexConf[Label]{},
		},
	})
	if err != nil {
		return nil, err
	}
	return records.Collect()
}

func (s *IndexedStore) nodeLabelInUseLocked(spec nodeLabelSpec) (bool, error) {
	records, err := s.nodeRecordsForLabelLocked(spec)
	if err != nil {
		return false, err
	}
	return len(records) > 0, nil
}

func (s *IndexedStore) edgeRecordsForLabelLocked(spec edgeLabelSpec) ([]collection.RecordConf, error) {
	records, err := s.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     spec.labelKey,
			MatchType: collection.FullmatchIndexConf[Label]{},
		},
	})
	if err != nil {
		return nil, err
	}
	return records.Collect()
}

func (s *IndexedStore) edgeLabelInUseLocked(spec edgeLabelSpec) (bool, error) {
	records, err := s.edgeRecordsForLabelLocked(spec)
	if err != nil {
		return false, err
	}
	return len(records) > 0, nil
}

func (s *IndexedStore) incidentEdgeRecordsLocked(nodeIDs map[store.NodeID]struct{}) ([]collection.RecordConf, error) {
	if len(nodeIDs) == 0 {
		return nil, nil
	}
	edgeOrs := make([]collection.QueryConf, 0, len(nodeIDs)*2)
	for id := range nodeIDs {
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
	records, err := s.edges.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryOrConf{
			QueryContextConf: collection.QueryContextConf{Context: edgeOrs},
		},
	})
	if err != nil {
		return nil, err
	}
	recs, err := records.Collect()
	if err != nil {
		return nil, err
	}
	seen := make(map[collection.CId]struct{}, len(recs))
	out := make([]collection.RecordConf, 0, len(recs))
	for _, rec := range recs {
		if _, ok := seen[rec.Id]; ok {
			continue
		}
		seen[rec.Id] = struct{}{}
		out = append(out, rec)
	}
	return out, nil
}

func (s *IndexedStore) deleteIdTypeLocked(id store.NodeID) error {
	records, err := s.nodeIdTypes.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "nodeId",
			Value:     id,
			MatchType: collection.FullmatchIndexConf[store.NodeID]{},
		},
	})
	if err != nil {
		return err
	}
	recs, err := records.Collect()
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := s.nodeIdTypes.DeleteRecord(collection.RecordConf{Id: rec.Id}); err != nil {
			return err
		}
	}
	return nil
}
