package indexedStore

import (
	"fmt"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	collection "github.com/relspeek-com/granitedb-indexes"
)

type nodeLabelSpec struct {
	label     query.Label
	labelKey  Label
	valueType query.ValueType
}

type edgeLabelSpec struct {
	label    query.Label
	labelKey Label
}

type idType struct {
	id        store.NodeID
	valueType query.ValueType
}

func (s *IndexedStore) registerNodeLabel(label query.Label, valueType query.ValueType) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Load the current lastNodeLabel counter
	lastNodeLabel, err := s.loadCounter("lastNodeLabel")
	if err != nil {
		return err
	}

	// Create and persist the spec
	spec := nodeLabelSpec{label: label, labelKey: Label(lastNodeLabel), valueType: valueType}
	if err := s.putNodeLabelSpec(spec); err != nil {
		return err
	}

	// Increment and save the counter
	return s.putCounter("lastNodeLabel", lastNodeLabel+1)
}

func (s *IndexedStore) registerEdgeLabel(label query.Label) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Load the current lastEdgeLabel counter
	lastEdgeLabel, err := s.loadCounter("lastEdgeLabel")
	if err != nil {
		return err
	}

	// Create and persist the spec
	spec := edgeLabelSpec{label: label, labelKey: Label(lastEdgeLabel)}
	if err := s.putEdgeLabelSpec(spec); err != nil {
		return err
	}

	// Increment and save the counter
	return s.putCounter("lastEdgeLabel", lastEdgeLabel+1)
}

func (s *IndexedStore) valueTypeOf(label query.Label) (query.ValueType, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	spec, ok, err := s.nodeLabelSpec(label)
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 0, false, nil
	}
	return spec.valueType, true, nil
}

func (s *IndexedStore) labelTypes() (map[query.Label]query.ValueType, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	labelTypes := make(map[query.Label]query.ValueType)
	records, err := s.nodeLabels.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return nil, err
	}
	recs, err := records.Collect()
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		spec, err := nodeLabelSpecFromRecord(rec)
		if err != nil {
			return nil, err
		}
		labelTypes[spec.label] = spec.valueType
	}
	return labelTypes, nil
}

func (s *IndexedStore) nodeUintToLabel(label Label) (query.Label, bool, error) {
	records, err := s.nodeLabels.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return "", false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return "", false, err
	}
	for _, rec := range recs {
		spec, err := nodeLabelSpecFromRecord(rec)
		if err != nil {
			return "", false, err
		}
		if spec.labelKey == label {
			return spec.label, true, nil
		}
	}
	return "", false, nil
}

func (s *IndexedStore) edgeUintToLabel(label Label) (query.Label, bool, error) {
	records, err := s.edgeLabels.Filter(collection.FilterArgument{
		Limit:     collection.NO_LIMIT,
		QueryConf: new(collection.QueryConf),
	})
	if err != nil {
		return "", false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return "", false, err
	}
	for _, rec := range recs {
		spec, err := edgeLabelSpecFromRecord(rec)
		if err != nil {
			return "", false, err
		}
		if spec.labelKey == label {
			return spec.label, true, nil
		}
	}
	return "", false, nil
}

func encodeValueType(valueType query.ValueType) uint8 {
	return uint8(valueType)
}

func decodeValueType(valueType uint8) query.ValueType {
	return query.ValueType(valueType)
}

func nodeLabelSpecFromValues(label query.Label, labelKey Label, valueType query.ValueType) nodeLabelSpec {
	return nodeLabelSpec{label: label, labelKey: labelKey, valueType: valueType}
}

func nodeLabelSpecToRecord(spec nodeLabelSpec) collection.RecordConf {
	return collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[string]{Value: string(spec.label)},
			collection.FieldConf[Label]{Value: spec.labelKey},
			collection.FieldConf[uint8]{Value: encodeValueType(spec.valueType)},
		},
	}
}

func nodeLabelSpecFromRecord(rec collection.RecordConf) (nodeLabelSpec, error) {
	labelField, ok := rec.Cols[0].(collection.FieldConf[string])
	if !ok {
		return nodeLabelSpec{}, fmt.Errorf("invalid node schema label column type")
	}
	labelKeyField, ok := rec.Cols[1].(collection.FieldConf[Label])
	if !ok {
		return nodeLabelSpec{}, fmt.Errorf("invalid node schema key column type")
	}
	valueTypeField, ok := rec.Cols[2].(collection.FieldConf[uint8])
	if !ok {
		return nodeLabelSpec{}, fmt.Errorf("invalid node schema value type column type")
	}
	return nodeLabelSpec{
		label:     query.Label(labelField.Value),
		labelKey:  labelKeyField.Value,
		valueType: decodeValueType(valueTypeField.Value),
	}, nil
}

func edgeLabelSpecFromValues(label query.Label, labelKey Label) edgeLabelSpec {
	return edgeLabelSpec{label: label, labelKey: labelKey}
}

func edgeLabelSpecToRecord(spec edgeLabelSpec) collection.RecordConf {
	return collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[string]{Value: string(spec.label)},
			collection.FieldConf[Label]{Value: spec.labelKey},
		},
	}
}

func edgeLabelSpecFromRecord(rec collection.RecordConf) (edgeLabelSpec, error) {
	labelField, ok := rec.Cols[0].(collection.FieldConf[string])
	if !ok {
		return edgeLabelSpec{}, fmt.Errorf("invalid edge schema label column type")
	}
	labelKeyField, ok := rec.Cols[1].(collection.FieldConf[Label])
	if !ok {
		return edgeLabelSpec{}, fmt.Errorf("invalid edge schema key column type")
	}
	return edgeLabelSpec{
		label:    query.Label(labelField.Value),
		labelKey: labelKeyField.Value,
	}, nil
}

func idTypeFromValues(id store.NodeID, valueType query.ValueType) idType {
	return idType{id: id, valueType: valueType}
}

func idTypeToRecord(spec idType) collection.RecordConf {
	return collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[store.NodeID]{Value: spec.id},
			collection.FieldConf[uint8]{Value: encodeValueType(spec.valueType)},
		},
	}
}

func idTypeFromRecord(rec collection.RecordConf) (idType, error) {
	idField, ok := rec.Cols[0].(collection.FieldConf[store.NodeID])
	if !ok {
		return idType{}, fmt.Errorf("invalid id type node column type")
	}
	valueTypeField, ok := rec.Cols[1].(collection.FieldConf[uint8])
	if !ok {
		return idType{}, fmt.Errorf("invalid id type value column type")
	}
	return idType{
		id:        idField.Value,
		valueType: decodeValueType(valueTypeField.Value),
	}, nil
}

func counterToRecord(name query.Label, value store.NodeID) collection.RecordConf {
	return collection.RecordConf{
		Cols: []collection.FielderConf{
			collection.FieldConf[string]{Value: string(name)},
			collection.FieldConf[store.NodeID]{Value: value},
		},
	}
}

func counterFromRecord(rec collection.RecordConf) (query.Label, store.NodeID, error) {
	nameField, ok := rec.Cols[0].(collection.FieldConf[string])
	if !ok {
		return "", 0, fmt.Errorf("invalid counter name column type")
	}
	valueField, ok := rec.Cols[1].(collection.FieldConf[store.NodeID])
	if !ok {
		return "", 0, fmt.Errorf("invalid counter value column type")
	}
	return query.Label(nameField.Value), valueField.Value, nil
}

func (s *IndexedStore) nodeLabelSpec(label query.Label) (nodeLabelSpec, bool, error) {
	records, err := s.nodeLabels.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     string(label),
			MatchType: collection.FullmatchIndexConf[string]{},
		},
	})
	if err != nil {
		return nodeLabelSpec{}, false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return nodeLabelSpec{}, false, err
	}
	if len(recs) == 0 {
		return nodeLabelSpec{}, false, nil
	}
	if len(recs) > 1 {
		return nodeLabelSpec{}, false, fmt.Errorf("node label %q stored more than once", label)
	}
	spec, err := nodeLabelSpecFromRecord(recs[0])
	if err != nil {
		return nodeLabelSpec{}, false, err
	}
	return spec, true, nil
}

func (s *IndexedStore) edgeLabelSpec(label query.Label) (edgeLabelSpec, bool, error) {
	records, err := s.edgeLabels.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "label",
			Value:     string(label),
			MatchType: collection.FullmatchIndexConf[string]{},
		},
	})
	if err != nil {
		return edgeLabelSpec{}, false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return edgeLabelSpec{}, false, err
	}
	if len(recs) == 0 {
		return edgeLabelSpec{}, false, nil
	}
	spec, err := edgeLabelSpecFromRecord(recs[0])
	if err != nil {
		return edgeLabelSpec{}, false, err
	}
	return spec, true, nil
}

func (s *IndexedStore) idTypeForID(id store.NodeID) (idType, bool, error) {
	records, err := s.nodeIdTypes.Filter(collection.FilterArgument{
		Limit: 1,
		QueryConf: collection.QueryAtomConf{
			Name:      "nodeId",
			Value:     id,
			MatchType: collection.FullmatchIndexConf[store.NodeID]{},
		},
	})
	if err != nil {
		return idType{}, false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return idType{}, false, err
	}
	if len(recs) == 0 {
		return idType{}, false, nil
	}
	spec, err := idTypeFromRecord(recs[0])
	if err != nil {
		return idType{}, false, err
	}
	return spec, true, nil
}

func (s *IndexedStore) counterValue(name query.Label) (store.NodeID, bool, error) {
	records, err := s.counters.Filter(collection.FilterArgument{
		Limit: collection.NO_LIMIT,
		QueryConf: collection.QueryAtomConf{
			Name:      "name",
			Value:     string(name),
			MatchType: collection.FullmatchIndexConf[string]{},
		},
	})
	if err != nil {
		return 0, false, err
	}
	recs, err := records.Collect()
	if err != nil {
		return 0, false, err
	}
	if len(recs) == 0 {
		return 0, false, nil
	}
	if len(recs) > 1 {
		return 0, false, fmt.Errorf("counter %q stored more than once", name)
	}
	_, value, err := counterFromRecord(recs[0])
	if err != nil {
		return 0, false, err
	}
	return value, true, nil
}

func (s *IndexedStore) putNodeLabelSpec(spec nodeLabelSpec) error {
	_, err := s.nodeLabels.AddRecord(nodeLabelSpecToRecord(spec))
	return err
}

func (s *IndexedStore) putEdgeLabelSpec(spec edgeLabelSpec) error {
	_, err := s.edgeLabels.AddRecord(edgeLabelSpecToRecord(spec))
	return err
}

func (s *IndexedStore) putIdType(spec idType) error {
	_, err := s.nodeIdTypes.AddRecord(idTypeToRecord(spec))
	return err
}

func (s *IndexedStore) replaceIDTypeLocked(id store.NodeID, valueType query.ValueType) error {
	records, err := s.nodeIdTypes.Filter(collection.FilterArgument{
		Limit: 1,
		QueryConf: collection.QueryAtomConf{
			Name:      "nodeId",
			Value:     id,
			MatchType: collection.FullmatchIndexConf[store.NodeID]{},
		},
	})
	if err != nil {
		return err
	}
	matched, err := records.Collect()
	if err != nil {
		return err
	}
	if len(matched) != 1 {
		return fmt.Errorf("node id %d has no type information", id)
	}
	if err := s.nodeIdTypes.DeleteRecord(matched[0]); err != nil {
		return err
	}
	return s.putIdType(idTypeFromValues(id, valueType))
}

func (s *IndexedStore) putCounter(name query.Label, value store.NodeID) error {
	records, err := s.counters.Filter(collection.FilterArgument{
		Limit: 1,
		QueryConf: collection.QueryAtomConf{
			Name:      "name",
			Value:     string(name),
			MatchType: collection.FullmatchIndexConf[string]{},
		},
	})
	if err != nil {
		return err
	}
	recs, err := records.Collect()
	if err != nil {
		return err
	}
	rec := counterToRecord(name, value)
	if len(recs) == 0 {
		_, err = s.counters.AddRecord(rec)
		return err
	}
	rec.Id = recs[0].Id
	return s.counters.EditRecord(rec)
}

func (s *IndexedStore) ensureCounter(name query.Label) error {
	_, ok, err := s.counterValue(name)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	_, err = s.counters.AddRecord(counterToRecord(name, 0))
	return err
}

func (s *IndexedStore) loadCounter(name query.Label) (store.NodeID, error) {
	value, ok, err := s.counterValue(name)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("counter %q not initialized", name)
	}
	return value, nil
}
