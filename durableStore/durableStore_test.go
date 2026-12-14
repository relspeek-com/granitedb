package durableStore_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DanielSvub/stream"

	"github.com/relspeek-com/granitedb/durableStore"
	"github.com/relspeek-com/granitedb/durableStore/WAL"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

var _ store.PersistentStore = (*durableStore.DurableStore)(nil)
var _ store.IDWriteStoreGuard = (*recordingStore)(nil)

type recordingStore struct {
	nodeLabels map[query.Label]query.ValueType
	edgeLabels map[query.Label]struct{}

	addNodesCalls    [][]store.NodeInput
	addEdgesCalls    [][]store.EdgeInput
	addNodeIDsCalls  [][]store.NodeID
	addEdgeIDsCalls  [][]store.EdgeID
	deleteNodesCalls [][]store.NodeID
	deleteEdgesCalls [][]store.EdgeID

	failAddNodes            error
	failAddEdges            error
	failRegisterNodeLabel   error
	failRegisterEdgeLabel   error
	failUnregisterNodeLabel error
	failUnregisterEdgeLabel error
	failCommit              error
	failAddNodesAfter       int
	addNodesAttempts        int
	commitCalls             int
}

func newRecordingStore() *recordingStore {
	return &recordingStore{
		nodeLabels: make(map[query.Label]query.ValueType),
		edgeLabels: make(map[query.Label]struct{}),
	}
}

func (s *recordingStore) Schema() (query.Schema, error) {
	schema := query.NewSchema()
	for label, valueType := range s.nodeLabels {
		schema.NodeLabels[label] = valueType
	}
	for label := range s.edgeLabels {
		schema.EdgeLabels[label] = struct{}{}
	}
	return schema, nil
}

func (s *recordingStore) AllNodes() (stream.Producer[store.Node], error) {
	return nil, nil
}
func (s *recordingStore) AllEdges() (stream.Producer[store.Edge], error) {
	return nil, nil
}
func (s *recordingStore) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	return nil, nil
}
func (s *recordingStore) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	return store.Node{}, false, nil
}
func (s *recordingStore) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	return nil, nil
}
func (s *recordingStore) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	return nil, nil
}
func (s *recordingStore) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	return store.Edge{}, false, nil
}
func (s *recordingStore) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	return nil, nil
}
func (s *recordingStore) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	return nil, nil
}

func (s *recordingStore) RegisterNodeLabel(label query.Label, valueType query.ValueType) error {
	if s.failRegisterNodeLabel != nil {
		return s.failRegisterNodeLabel
	}
	s.nodeLabels[label] = valueType
	return nil
}

func (s *recordingStore) RegisterEdgeLabel(label query.Label) error {
	if s.failRegisterEdgeLabel != nil {
		return s.failRegisterEdgeLabel
	}
	s.edgeLabels[label] = struct{}{}
	return nil
}

func (s *recordingStore) UnregisterNodeLabel(label query.Label) error {
	if s.failUnregisterNodeLabel != nil {
		return s.failUnregisterNodeLabel
	}
	delete(s.nodeLabels, label)
	return nil
}

func (s *recordingStore) UnregisterEdgeLabel(label query.Label) error {
	if s.failUnregisterEdgeLabel != nil {
		return s.failUnregisterEdgeLabel
	}
	delete(s.edgeLabels, label)
	return nil
}

func (s *recordingStore) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	delete(s.nodeLabels, label)
	return store.SchemaMutationResult{NodeLabelsRemoved: 1}, nil
}

func (s *recordingStore) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	delete(s.edgeLabels, label)
	return store.SchemaMutationResult{EdgeLabelsRemoved: 1}, nil
}

func (s *recordingStore) AddNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	s.addNodesAttempts++
	copied := append([]store.NodeInput(nil), nodes...)
	s.addNodesCalls = append(s.addNodesCalls, copied)

	if s.failAddNodes != nil {
		return nil, 0, s.failAddNodes
	}
	if s.failAddNodesAfter > 0 && s.addNodesAttempts > s.failAddNodesAfter {
		return nil, 0, errors.New("add nodes failure")
	}

	ids := make([]store.NodeID, len(nodes))
	for i := range nodes {
		ids[i] = store.NodeID(i + 1)
	}
	return ids, uint64(len(nodes)), nil
}

func (s *recordingStore) PatchNodes(patches ...store.NodePatch) (uint64, error) {
	return uint64(len(patches)), nil
}

func (s *recordingStore) AddEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	copied := append([]store.EdgeInput(nil), edges...)
	s.addEdgesCalls = append(s.addEdgesCalls, copied)

	if s.failAddEdges != nil {
		return nil, 0, s.failAddEdges
	}

	ids := make([]store.EdgeID, len(edges))
	for i := range edges {
		ids[i] = store.EdgeID(i + 1)
	}
	return ids, uint64(len(edges)), nil
}

func (s *recordingStore) DetachDeleteNodes(nodeIds ...store.NodeID) (uint64, uint64, error) {
	return uint64(len(nodeIds)), 0, nil
}

func (s *recordingStore) AddNodesWithIDs(ids []store.NodeID, nodes ...store.NodeInput) error {
	s.addNodeIDsCalls = append(s.addNodeIDsCalls, append([]store.NodeID(nil), ids...))
	_, _, err := s.AddNodes(nodes...)
	return err
}

func (s *recordingStore) AddEdgesWithIDs(ids []store.EdgeID, edges ...store.EdgeInput) error {
	s.addEdgeIDsCalls = append(s.addEdgeIDsCalls, append([]store.EdgeID(nil), ids...))
	_, _, err := s.AddEdges(edges...)
	return err
}

func (s *recordingStore) DeleteNodes(ids ...store.NodeID) (uint64, error) {
	s.deleteNodesCalls = append(s.deleteNodesCalls, append([]store.NodeID(nil), ids...))
	return uint64(len(ids)), nil
}

func (s *recordingStore) DeleteEdges(ids ...store.EdgeID) (uint64, error) {
	s.deleteEdgesCalls = append(s.deleteEdgesCalls, append([]store.EdgeID(nil), ids...))
	return uint64(len(ids)), nil
}

func (s *recordingStore) Commit() error {
	s.commitCalls++
	if s.failCommit != nil {
		return s.failCommit
	}
	return nil
}

func (s *recordingStore) Rollback() error { return nil }

func (s *recordingStore) Consolidate() error { return nil }

func (s *recordingStore) Read() (store.ReadStoreGuard, error) { return s, nil }

func (s *recordingStore) Write() (store.WriteStoreGuard, error) { return s, nil }

func (s *recordingStore) Close() error { return nil }

func writeAction(t *testing.T, wal *WAL.WAL, action WAL.Action) {
	t.Helper()

	if err := wal.Append(action); err != nil {
		t.Fatalf("wal.Append: %v", err)
	}
}

func appendRawLine(t *testing.T, path string, line string) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatalf("OpenFile(%q): %v", path, err)
	}
	defer f.Close()

	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatalf("WriteString: %v", err)
	}
}

func readWALHeader(t *testing.T, path string) WAL.WALHeader {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}

	headerLine, _, ok := strings.Cut(string(data), "\n")
	if !ok {
		t.Fatal("expected WAL header line")
	}

	var header WAL.WALHeader
	if err := json.Unmarshal([]byte(headerLine), &header); err != nil {
		t.Fatalf("unmarshal WAL header: %v", err)
	}
	return header
}

func addNodes(t *testing.T, ds *durableStore.DurableStore, nodes ...store.NodeInput) ([]store.NodeID, uint64) {
	t.Helper()

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	ids, count, err := writer.AddNodes(nodes...)
	if err != nil {
		_ = writer.Commit()
		t.Fatalf("AddNodes: %v", err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return ids, count
}

func addEdges(t *testing.T, ds *durableStore.DurableStore, edges ...store.EdgeInput) ([]store.EdgeID, uint64) {
	t.Helper()

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	ids, count, err := writer.AddEdges(edges...)
	if err != nil {
		_ = writer.Commit()
		t.Fatalf("AddEdges: %v", err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return ids, count
}

func deleteNodes(t *testing.T, ds *durableStore.DurableStore, ids ...store.NodeID) uint64 {
	t.Helper()

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	count, err := writer.DeleteNodes(ids...)
	if err != nil {
		_ = writer.Commit()
		t.Fatalf("DeleteNodes: %v", err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return count
}

func TestNewReplaysExistingWALAndClearsIt(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{42},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)},
		},
	})
	writeAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{57},
		Edges: []WAL.EdgeInput{
			{Label: "KNOWS", From: 42, To: 42},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.addNodesCalls); got != 1 {
		t.Fatalf("AddNodes replay count = %d, want 1", got)
	}
	if got := len(inner.addEdgesCalls); got != 1 {
		t.Fatalf("AddEdges replay count = %d, want 1", got)
	}
	if len(inner.addNodeIDsCalls) != 1 || len(inner.addNodeIDsCalls[0]) != 1 || inner.addNodeIDsCalls[0][0] != 42 {
		t.Fatalf("node IDs supplied to storage = %v, want [[42]]", inner.addNodeIDsCalls)
	}
	if len(inner.addEdgeIDsCalls) != 1 || len(inner.addEdgeIDsCalls[0]) != 1 || inner.addEdgeIDsCalls[0][0] != 57 {
		t.Fatalf("edge IDs supplied to storage = %v, want [[57]]", inner.addEdgeIDsCalls)
	}

	records, err := ds.WAL.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("replayed WAL should be cleared, got %d record(s)", len(records))
	}
}

func TestNewReplaysCommittedWALTransaction(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.addNodesCalls); got != 1 {
		t.Fatalf("AddNodes replay count = %d, want 1", got)
	}
	if got := query.ToQueryValue(inner.addNodesCalls[0][0].Value).(string); got != "alice" {
		t.Fatalf("replayed node value = %q, want %q", got, "alice")
	}
}

func TestNewReplaysCommittedTransactionWhenBeginIsCheckpointed(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)},
		},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{2},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"bob"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Checkpoint(2); err != nil {
		t.Fatalf("Checkpoint: %v", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.addNodesCalls); got != 2 {
		t.Fatalf("AddNodes replay count = %d, want 2", got)
	}
}

func TestNewIgnoresIncompleteTransactionBeforeCommittedTransaction(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"ignored"`)},
		},
	})
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"kept"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 5, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.addNodesCalls); got != 1 {
		t.Fatalf("AddNodes replay count = %d, want 1", got)
	}
	if got := query.ToQueryValue(inner.addNodesCalls[0][0].Value).(string); got != "kept" {
		t.Fatalf("replayed node value = %q, want kept", got)
	}
}

func TestNewCheckpointsEachRecoveredTransactionAfterApply(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"first"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionCommitTransaction},
	})
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 5, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{2},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"second"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 6, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	inner.failAddNodesAfter = 1
	_, err = durableStore.New(inner, walDir)
	if err == nil {
		t.Fatal("expected durableStore.New to fail on second transaction")
	}

	header := readWALHeader(t, walPath)
	if header.CheckpointLSN != 3 {
		t.Fatalf("CheckpointLSN = %d, want 3", header.CheckpointLSN)
	}
}

func TestAddNodesAppendsWALAndAppliesStore(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	ids, count := addNodes(t, ds, store.NodeInput{
		Label: "Person",
		Value: query.Val("alice"),
	})
	if count != 1 {
		t.Fatalf("inserted count = %d, want 1", count)
	}
	if len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("ids = %#v, want [1]", ids)
	}
	if got := len(inner.addNodesCalls); got != 1 {
		t.Fatalf("AddNodes call count = %d, want 1", got)
	}
	if got := inner.addNodesCalls[0][0].Label; got != "Person" {
		t.Fatalf("AddNodes label = %q, want %q", got, "Person")
	}
	if got := query.ToQueryValue(inner.addNodesCalls[0][0].Value).(string); got != "alice" {
		t.Fatalf("AddNodes value = %q, want %q", got, "alice")
	}

	data, err := os.ReadFile(filepath.Join(walDir, durableStore.WALFileName))
	if err != nil {
		t.Fatalf("ReadFile WAL: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "\"type\":\"BEGIN_TRANSACTION\"") {
		t.Fatalf("WAL contents do not include BEGIN_TRANSACTION record: %s", text)
	}
	if !strings.Contains(text, "\"type\":\"ADD_NODES\"") {
		t.Fatalf("WAL contents do not include ADD_NODES record: %s", text)
	}
	if !strings.Contains(text, "\"type\":\"COMMIT_TRANSACTION\"") {
		t.Fatalf("WAL contents do not include COMMIT_TRANSACTION record: %s", text)
	}
	if !strings.Contains(text, "\"alice\"") {
		t.Fatalf("WAL contents do not include node value: %s", text)
	}
}

func TestAddEdgesAppendsWALAndAppliesStore(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	ids, count := addEdges(t, ds, store.EdgeInput{
		Label: "KNOWS",
		From:  1,
		To:    2,
	})
	if count != 1 {
		t.Fatalf("inserted count = %d, want 1", count)
	}
	if len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("ids = %#v, want [1]", ids)
	}
	if got := len(inner.addEdgesCalls); got != 1 {
		t.Fatalf("AddEdges call count = %d, want 1", got)
	}
	if got := inner.addEdgesCalls[0][0].Label; got != "KNOWS" {
		t.Fatalf("AddEdges label = %q, want %q", got, "KNOWS")
	}
	if got := inner.addEdgesCalls[0][0].From; got != 1 {
		t.Fatalf("AddEdges from = %d, want 1", got)
	}
	if got := inner.addEdgesCalls[0][0].To; got != 2 {
		t.Fatalf("AddEdges to = %d, want 2", got)
	}

	data, err := os.ReadFile(filepath.Join(walDir, durableStore.WALFileName))
	if err != nil {
		t.Fatalf("ReadFile WAL: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "\"type\":\"ADD_EDGES\"") {
		t.Fatalf("WAL contents do not include ADD_EDGES record: %s", text)
	}
	if !strings.Contains(text, "\"KNOWS\"") {
		t.Fatalf("WAL contents do not include edge label: %s", text)
	}
}

func TestDeleteNodesAppendsWALAndAppliesStore(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	count := deleteNodes(t, ds, 1, 2, 999)
	if count != 3 {
		t.Fatalf("deleted count = %d, want 3", count)
	}
	if got := len(inner.deleteNodesCalls); got != 1 {
		t.Fatalf("DeleteNodes call count = %d, want 1", got)
	}
	if len(inner.deleteNodesCalls[0]) != 3 {
		t.Fatalf("DeleteNodes payload length = %d, want 3", len(inner.deleteNodesCalls[0]))
	}

	data, err := os.ReadFile(filepath.Join(walDir, durableStore.WALFileName))
	if err != nil {
		t.Fatalf("ReadFile WAL: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "\"type\":\"DELETE_NODES\"") {
		t.Fatalf("WAL contents do not include DELETE_NODES record: %s", text)
	}
}

func TestNewReplaysDeleteActionsAfterCrash(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)}},
	})
	writeAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges:        []WAL.EdgeInput{{Label: "KNOWS", From: 1, To: 1}},
	})
	writeAction(t, wal, &WAL.DeleteNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionDeleteNodes},
		NodeIDs:      []store.NodeID{1},
	})
	writeAction(t, wal, &WAL.DeleteEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 5, Type: WAL.ActionDeleteEdges},
		EdgeIDs:      []store.EdgeID{1},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 6, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.deleteNodesCalls); got != 1 {
		t.Fatalf("DeleteNodes replay count = %d, want 1", got)
	}
	if got := len(inner.deleteEdgesCalls); got != 1 {
		t.Fatalf("DeleteEdges replay count = %d, want 1", got)
	}
}

func TestSchemaActionsAppendWALAndApplyStore(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := writer.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel: %v", err)
	}
	if err := writer.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel: %v", err)
	}
	if err := writer.UnregisterNodeLabel("Person"); err != nil {
		t.Fatalf("UnregisterNodeLabel: %v", err)
	}
	if err := writer.UnregisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("UnregisterEdgeLabel: %v", err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	schema, err := inner.Schema()
	if err != nil {
		t.Fatalf("inner.Schema: %v", err)
	}
	if len(schema.NodeLabels) != 0 {
		t.Fatalf("node labels = %#v, want empty", schema.NodeLabels)
	}
	if len(schema.EdgeLabels) != 0 {
		t.Fatalf("edge labels = %#v, want empty", schema.EdgeLabels)
	}

	data, err := os.ReadFile(filepath.Join(walDir, durableStore.WALFileName))
	if err != nil {
		t.Fatalf("ReadFile WAL: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"\"type\":\"REGISTER_NODE_LABEL\"",
		"\"type\":\"REGISTER_EDGE_LABEL\"",
		"\"type\":\"UNREGISTER_NODE_LABEL\"",
		"\"type\":\"UNREGISTER_EDGE_LABEL\"",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("WAL contents do not include %s: %s", want, text)
		}
	}
}

func TestAddNodesFailedTransactionIsNotCommitted(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()
	inner.failAddNodes = errors.New("boom")

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	_, _, err = writer.AddNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	_ = writer.Commit()
	if err == nil {
		t.Fatal("expected AddNodes to fail")
	}

	records, err := ds.WAL.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("failed insert should leave only BEGIN_TRANSACTION, got %d records", len(records))
	}
	if records[0].Type != WAL.ActionBeginTransaction {
		t.Fatalf("record[0].Type = %q, want begin transaction", records[0].Type)
	}

	replayed := newRecordingStore()
	_, err = durableStore.New(replayed, walDir)
	if err != nil {
		t.Fatalf("durableStore.New replay failed transaction: %v", err)
	}
	if got := len(replayed.addNodesCalls); got != 0 {
		t.Fatalf("uncommitted AddNodes replay count = %d, want 0", got)
	}
}

func TestAddNodesRejectsNilValueWithoutWritingWAL(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	_, _, err = writer.AddNodes(store.NodeInput{Label: "Person", Value: nil})
	_ = writer.Commit()
	if err == nil {
		t.Fatal("expected AddNodes to reject nil value")
	}

	records, err := ds.WAL.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected nil-value write to leave only BEGIN_TRANSACTION, got %d record(s)", len(records))
	}
	if records[0].Type != WAL.ActionBeginTransaction {
		t.Fatalf("record[0].Type = %q, want begin transaction", records[0].Type)
	}
	if got := len(inner.addNodesCalls); got != 0 {
		t.Fatalf("AddNodes call count = %d, want 0", got)
	}
}

func TestAddNodesFailsWhenWALIsClosed(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}
	if err := ds.WAL.Close(); err != nil {
		t.Fatalf("WAL.Close: %v", err)
	}

	_, err = ds.Write()
	if err == nil {
		t.Fatal("expected Write to fail when WAL is closed")
	}
	if got := len(inner.addNodesCalls); got != 0 {
		t.Fatalf("AddNodes call count = %d, want 0", got)
	}
}

func TestRegisterNodeLabelFailedTransactionIsNotCommitted(t *testing.T) {
	walDir := t.TempDir()
	inner := newRecordingStore()
	inner.failRegisterNodeLabel = errors.New("schema boom")

	ds, err := durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	writer, err := ds.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	err = writer.RegisterNodeLabel("Person", query.TypeString)
	_ = writer.Commit()
	if err == nil {
		t.Fatal("expected RegisterNodeLabel to fail")
	}

	records, err := ds.WAL.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("failed transaction WAL record count = %d, want 2", len(records))
	}
	if records[0].Type != WAL.ActionBeginTransaction {
		t.Fatalf("record[0].Type = %q, want begin transaction", records[0].Type)
	}
	if records[1].Type != WAL.ActionRegisterNodeLabel {
		t.Fatalf("record[1].Type = %q, want register node label", records[1].Type)
	}

	replayed := newRecordingStore()
	_, err = durableStore.New(replayed, walDir)
	if err != nil {
		t.Fatalf("durableStore.New replay failed transaction: %v", err)
	}
	if _, ok := replayed.nodeLabels["Person"]; ok {
		t.Fatal("uncommitted node label was replayed")
	}
}

func TestNewIgnoresIncompleteNodeWriteAfterCrash(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)}},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := len(inner.addNodesCalls); got != 0 {
		t.Fatalf("AddNodes replay count = %d, want 0", got)
	}
}

func TestNewIgnoresIncompleteSchemaWriteAfterCrash(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.RegisterNodeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionRegisterNodeLabel},
		Label:        "Person",
		ValueType:    query.TypeString,
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if _, ok := inner.nodeLabels["Person"]; ok {
		t.Fatal("incomplete node label transaction was replayed")
	}
}

func TestNewReplaysSchemaAndData(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.RegisterNodeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionRegisterNodeLabel},
		Label:        "Person",
		ValueType:    query.TypeString,
	})
	writeAction(t, wal, &WAL.RegisterEdgeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionRegisterEdgeLabel},
		Label:        "KNOWS",
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)},
		},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 5, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatalf("durableStore.New: %v", err)
	}

	if got := inner.nodeLabels["Person"]; got != query.TypeString {
		t.Fatalf("replayed node label type = %v, want %v", got, query.TypeString)
	}
	if _, ok := inner.edgeLabels["KNOWS"]; !ok {
		t.Fatal("expected replayed edge label to exist")
	}
	if got := len(inner.addNodesCalls); got != 1 {
		t.Fatalf("AddNodes replay count = %d, want 1", got)
	}
	if got := query.ToQueryValue(inner.addNodesCalls[0][0].Value).(string); got != "alice" {
		t.Fatalf("replayed node value = %q, want %q", got, "alice")
	}
}

func TestNewReplaysLaterOperationsAfterEarlierFailures(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.BeginTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionBeginTransaction},
	})
	writeAction(t, wal, &WAL.RegisterNodeLabelAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionRegisterNodeLabel},
		Label:        "Person",
		ValueType:    query.TypeString,
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"Alice"`)}},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 4, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{2},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"Bob Dylan"`)}},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 5, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{3},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"Charli xcx"`)}},
	})
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 6, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{4},
		Nodes:        []WAL.NodeInput{{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"David Bowie"`)}},
	})
	writeAction(t, wal, &WAL.CommitTransactionAction{
		ActionHeader: WAL.ActionHeader{LSN: 7, Type: WAL.ActionCommitTransaction},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	inner := newRecordingStore()
	_, err = durableStore.New(inner, walDir)
	if err != nil {
		t.Fatal("durableStore.New: expected to succeed even if some WAL records fail to apply")
	}

	if got := len(inner.addNodesCalls); got != 4 {
		t.Fatalf("AddNodes replay count = %d, want 4", got)
	}
}

func TestNewFailsOnMalformedWALRecord(t *testing.T) {
	walDir := t.TempDir()
	walPath := filepath.Join(walDir, durableStore.WALFileName)

	wal, err := WAL.New(walPath)
	if err != nil {
		t.Fatalf("WAL.New: %v", err)
	}
	writeAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", ValueType: query.TypeString, Value: json.RawMessage(`"alice"`)},
		},
	})
	appendRawLine(t, walPath, `{"lsn":2,"type":"ADD_NODES","nodes":[`)
	writeAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 3, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges: []WAL.EdgeInput{
			{Label: "KNOWS", From: 1, To: 2},
		},
	})
	if err := wal.Close(); err != nil {
		t.Fatalf("wal.Close: %v", err)
	}

	_, err = durableStore.New(newRecordingStore(), walDir)
	if err == nil {
		t.Fatal("expected New to fail on malformed WAL record")
	}
}
