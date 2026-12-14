package durableStore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/relspeek-com/granitedb/durableStore/WAL"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"path/filepath"
	"sync"
)

const (
	// DefaultWALFileName is the default name of the WAL file.
	WALFileName = "gdb.wal"
)

type DurableStore struct {
	mu      sync.RWMutex
	Store   store.PersistentStore
	WAL     *WAL.WAL
	lastLSN uint64
}

type walTransaction struct {
	records []WAL.Record
	endLSN  uint64
}

// New opens a WAL and recovers committed transactions. The underlying store
// must keep writes volatile until Commit and provide store.IDWriteStoreGuard
// to recover inserts with their original node and edge IDs.
func New(store store.PersistentStore, walPath string) (*DurableStore, error) {
	walFile := filepath.Join(walPath, WALFileName)
	wal, err := WAL.New(walFile)
	if err != nil {
		return nil, err
	}
	ds := &DurableStore{Store: store, WAL: wal, mu: sync.RWMutex{}}
	if err := ds.replayWAL(); err != nil {
		_ = wal.Close()
		return nil, err
	}
	err = ds.WAL.Clear()
	if err != nil {
		_ = wal.Close()
		return nil, err
	}
	ds.lastLSN = 1

	return ds, nil
}

func (d *DurableStore) Read() (store.ReadStoreGuard, error) {
	d.mu.RLock()
	pending, err := d.hasUncheckpointedCommits()
	if err != nil {
		d.mu.RUnlock()
		return nil, err
	}
	if !pending {
		return d.readWithUnlock(d.mu.RUnlock)
	}
	d.mu.RUnlock()

	d.mu.Lock()
	if err := d.replayUncheckpointedCommitsLocked(); err != nil {
		d.mu.Unlock()
		return nil, err
	}
	return d.readWithUnlock(d.mu.Unlock)
}

func (d *DurableStore) Write() (store.WriteStoreGuard, error) {
	d.mu.Lock()
	if err := d.replayUncheckpointedCommitsLocked(); err != nil {
		d.mu.Unlock()
		return nil, err
	}
	writer, err := newDurableWriteGuard(d)
	if err != nil {
		d.mu.Unlock()
		return nil, err
	}
	return writer, nil
}

func (d *DurableStore) readWithUnlock(unlock func()) (store.ReadStoreGuard, error) {
	inner, err := d.Store.Read()
	if err != nil {
		unlock()
		return nil, err
	}
	return &DurableReadGuard{inner: inner, unlock: unlock, closed: false}, nil
}

func (d *DurableStore) replayUncheckpointedCommitsLocked() error {
	pending, err := d.hasUncheckpointedCommits()
	if err != nil || !pending {
		return err
	}
	return d.replayWAL()
}

func (d *DurableStore) hasUncheckpointedCommits() (bool, error) {
	records, err := d.WAL.ReadAllAfterCheckpoint()
	if err != nil {
		return false, err
	}
	for _, record := range records {
		if record.Type == WAL.ActionCommitTransaction {
			return true, nil
		}
	}
	return false, nil
}

func (d *DurableStore) replayWAL() error {
	records, err := d.WAL.ReadAll()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return nil
	}
	transactions, err := committedWALTransactions(records, d.WAL.CheckpointLSN())
	if err != nil {
		return err
	}
	if len(transactions) == 0 {
		return nil
	}

	for _, tx := range transactions {
		writer, err := d.Store.Write()
		if err != nil {
			return err
		}
		for _, record := range tx.records {
			if err := d.replayRecord(writer, record); err != nil {
				return errors.Join(err, rollbackWriteGuard(writer))
			}
		}
		if err := writer.Commit(); err != nil {
			return err
		}
		if err := d.WAL.Checkpoint(tx.endLSN); err != nil {
			return err
		}
	}
	return nil
}

func committedWALTransactions(records []WAL.Record, checkpointLSN uint64) ([]walTransaction, error) {
	var out []walTransaction
	var tx []WAL.Record
	inTx := false

	for _, record := range records {
		switch record.Type {
		case WAL.ActionBeginTransaction:
			inTx = true
			tx = tx[:0]
		case WAL.ActionCommitTransaction:
			if !inTx {
				return nil, fmt.Errorf("wal transaction commit without begin at lsn %d", record.LSN)
			}
			if record.LSN > checkpointLSN {
				txRecords := make([]WAL.Record, len(tx))
				copy(txRecords, tx)
				out = append(out, walTransaction{records: txRecords, endLSN: record.LSN})
			}
			inTx = false
			tx = tx[:0]
		default:
			if inTx {
				tx = append(tx, record)
				continue
			}
		}
	}

	return out, nil
}

func rollbackWriteGuard(writer store.WriteStoreGuard) error {
	return writer.Rollback()
}

func (d *DurableStore) replayRecord(writer store.WriteStoreGuard, record WAL.Record) error {
	switch record.Type {
	case WAL.ActionAddNodes:
		var action WAL.AddNodesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal add nodes action lsn %d: %w", record.LSN, err)
		}
		nodes, err := decodeWALNodeInputs(action.Nodes)
		if err != nil {
			return fmt.Errorf("decode add nodes action lsn %d: %w", record.LSN, err)
		}
		if len(action.NodeIDs) != len(nodes) {
			return fmt.Errorf("replay add nodes lsn %d: ID count does not match inputs", record.LSN)
		}
		inserter, ok := writer.(store.IDWriteStoreGuard)
		if !ok {
			return fmt.Errorf("replay add nodes lsn %d: store does not support restoring IDs", record.LSN)
		}
		if err := inserter.AddNodesWithIDs(action.NodeIDs, nodes...); err != nil {
			return fmt.Errorf("replay add nodes lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionPatchNodes:
		var action WAL.PatchNodesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal patch nodes action lsn %d: %w", record.LSN, err)
		}
		patches, err := decodeWALNodePatches(action.Patches)
		if err != nil {
			return fmt.Errorf("decode patch nodes action lsn %d: %w", record.LSN, err)
		}
		if _, err := writer.PatchNodes(patches...); err != nil {
			return fmt.Errorf("replay patch nodes lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionAddEdges:
		var action WAL.AddEdgesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal add edges action lsn %d: %w", record.LSN, err)
		}
		edges, err := decodeWALEdgeInputs(action.Edges)
		if err != nil {
			return err
		}
		if len(action.EdgeIDs) != len(edges) {
			return fmt.Errorf("replay add edges lsn %d: ID count does not match inputs", record.LSN)
		}
		inserter, ok := writer.(store.IDWriteStoreGuard)
		if !ok {
			return fmt.Errorf("replay add edges lsn %d: store does not support restoring IDs", record.LSN)
		}
		if err := inserter.AddEdgesWithIDs(action.EdgeIDs, edges...); err != nil {
			return fmt.Errorf("replay add edges lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionRegisterNodeLabel:
		var action WAL.RegisterNodeLabelAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal register node label action lsn %d: %w", record.LSN, err)
		}
		if err := writer.RegisterNodeLabel(action.Label, action.ValueType); err != nil {
			return fmt.Errorf("replay register node label lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionRegisterEdgeLabel:
		var action WAL.RegisterEdgeLabelAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal register edge label action lsn %d: %w", record.LSN, err)
		}
		if err := writer.RegisterEdgeLabel(action.Label); err != nil {
			return fmt.Errorf("replay register edge label lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionUnregisterNodeLabel:
		var action WAL.UnregisterNodeLabelAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal unregister node label action lsn %d: %w", record.LSN, err)
		}
		if err := writer.UnregisterNodeLabel(action.Label); err != nil {
			return fmt.Errorf("replay unregister node label lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionUnregisterEdgeLabel:
		var action WAL.UnregisterEdgeLabelAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal unregister edge label action lsn %d: %w", record.LSN, err)
		}
		if err := writer.UnregisterEdgeLabel(action.Label); err != nil {
			return fmt.Errorf("replay unregister edge label lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionUnregisterNodeLabelCascade:
		var action WAL.UnregisterNodeLabelCascadeAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal unregister node label cascade action lsn %d: %w", record.LSN, err)
		}
		if _, err := writer.UnregisterNodeLabelCascade(action.Label); err != nil {
			return fmt.Errorf("replay unregister node label cascade lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionUnregisterEdgeLabelCascade:
		var action WAL.UnregisterEdgeLabelCascadeAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal unregister edge label cascade action lsn %d: %w", record.LSN, err)
		}
		if _, err := writer.UnregisterEdgeLabelCascade(action.Label); err != nil {
			return fmt.Errorf("replay unregister edge label cascade lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionDeleteNodes:
		var action WAL.DeleteNodesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal delete nodes action lsn %d: %w", record.LSN, err)
		}
		if _, err := writer.DeleteNodes(action.NodeIDs...); err != nil {
			return fmt.Errorf("replay delete nodes lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionDetachDeleteNodes:
		var action WAL.DetachDeleteNodesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal detach delete nodes action lsn %d: %w", record.LSN, err)
		}
		if _, _, err := writer.DetachDeleteNodes(action.NodeIDs...); err != nil {
			return fmt.Errorf("replay detach delete nodes lsn %d: %w", record.LSN, err)
		}
		return nil

	case WAL.ActionDeleteEdges:
		var action WAL.DeleteEdgesAction
		if err := json.Unmarshal(record.Raw, &action); err != nil {
			return fmt.Errorf("unmarshal delete edges action lsn %d: %w", record.LSN, err)
		}
		if _, err := writer.DeleteEdges(action.EdgeIDs...); err != nil {
			return fmt.Errorf("replay delete edges lsn %d: %w", record.LSN, err)
		}
		return nil

	default:
		return fmt.Errorf("unsupported wal action type %q at lsn %d", record.Type, record.LSN)
	}
}

func decodeWALNodeInputs(nodes []WAL.NodeInput) ([]store.NodeInput, error) {
	out := make([]store.NodeInput, 0, len(nodes))
	for _, node := range nodes {
		value, err := decodeWALValue(node.ValueType, node.Value)
		if err != nil {
			return nil, fmt.Errorf("label %q: %w", node.Label, err)
		}
		out = append(out, store.NodeInput{
			Label: node.Label,
			Value: value,
		})
	}
	return out, nil
}

func encodeWALNodePatches(patches []store.NodePatch) ([]WAL.NodePatch, error) {
	out := make([]WAL.NodePatch, 0, len(patches))
	for _, patch := range patches {
		encoded := WAL.NodePatch{ID: patch.ID, Label: patch.Label}
		if patch.Value != nil {
			raw, err := encodeWALValue(patch.Value)
			if err != nil {
				return nil, err
			}
			encoded.HasValue = true
			encoded.ValueType = patch.Value.Type()
			encoded.Value = raw
		}
		out = append(out, encoded)
	}
	return out, nil
}

func decodeWALNodePatches(patches []WAL.NodePatch) ([]store.NodePatch, error) {
	out := make([]store.NodePatch, 0, len(patches))
	for _, patch := range patches {
		decoded := store.NodePatch{ID: patch.ID, Label: patch.Label}
		if patch.HasValue {
			value, err := decodeWALValue(patch.ValueType, patch.Value)
			if err != nil {
				return nil, err
			}
			decoded.Value = value
		}
		out = append(out, decoded)
	}
	return out, nil
}

func encodeWALNodeInputs(nodes []store.NodeInput) ([]WAL.NodeInput, error) {
	out := make([]WAL.NodeInput, 0, len(nodes))
	for _, node := range nodes {
		rawValue, err := encodeWALValue(node.Value)
		if err != nil {
			return nil, fmt.Errorf("label %q: %w", node.Label, err)
		}
		out = append(out, WAL.NodeInput{
			Label:     node.Label,
			ValueType: node.Value.Type(),
			Value:     rawValue,
		})
	}
	return out, nil
}

func decodeWALEdgeInputs(edges []WAL.EdgeInput) ([]store.EdgeInput, error) {
	out := make([]store.EdgeInput, 0, len(edges))
	for _, edge := range edges {
		out = append(out, store.EdgeInput{
			From:  edge.From,
			To:    edge.To,
			Label: edge.Label,
		})
	}
	return out, nil
}

func encodeWALEdgeInputs(edges []store.EdgeInput) ([]WAL.EdgeInput, error) {
	out := make([]WAL.EdgeInput, 0, len(edges))
	for _, edge := range edges {
		out = append(out, WAL.EdgeInput{
			Label: edge.Label,
			From:  edge.From,
			To:    edge.To,
		})
	}
	return out, nil
}

func encodeWALValue(value query.Value) (json.RawMessage, error) {
	if value == nil {
		return nil, fmt.Errorf("nil value")
	}

	encoded := query.ToQueryValue(value)
	raw, err := json.Marshal(encoded)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func decodeWALValue(valueType query.ValueType, raw json.RawMessage) (query.Value, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty value")
	}

	switch valueType {
	case query.TypeString:
		var v string
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&v); err != nil {
			return nil, err
		}
		return query.Val(v), nil
	case query.TypeInt64:
		var v int64
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&v); err != nil {
			return nil, err
		}
		return query.Val(v), nil
	case query.TypeFloat64:
		var v float64
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&v); err != nil {
			return nil, err
		}
		return query.Val(v), nil
	case query.TypeBool:
		var v bool
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&v); err != nil {
			return nil, err
		}
		return query.Val(v), nil
	default:
		return nil, fmt.Errorf("unsupported value type %d", valueType)
	}
}

func (d *DurableStore) Commit() error {
	return nil
}

func (d *DurableStore) Consolidate() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	err := d.WAL.ClearBeforeCheckpoint()
	if err != nil {
		return err
	}
	return d.Store.Consolidate()
}
