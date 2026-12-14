package WAL_test

import (
	"encoding/json"
	"github.com/relspeek-com/granitedb/durableStore/WAL"
	"github.com/relspeek-com/granitedb/store"
	"os"
	"path/filepath"
	"testing"
)

func newTestWAL(t *testing.T) (*WAL.WAL, string) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "wal.log")

	wal, err := WAL.New(path)
	if err != nil {
		t.Fatalf("New(%q): %v", path, err)
	}
	return wal, path
}

func mustAppendAction(t *testing.T, wal *WAL.WAL, action WAL.Action) {
	t.Helper()

	if err := wal.Append(action); err != nil {
		t.Fatalf("Append: %v", err)
	}
}

func readHeaderFromFile(t *testing.T, path string) WAL.WALHeader {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}

	var header WAL.WALHeader
	firstLine, _, ok := bytesCut(data, '\n')
	if !ok {
		t.Fatal("expected header line")
	}
	if err := json.Unmarshal(firstLine, &header); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	return header
}

func bytesCut(b []byte, sep byte) ([]byte, []byte, bool) {
	for i, c := range b {
		if c == sep {
			return b[:i], b[i+1:], true
		}
	}
	return b, nil, false
}

func TestNewCreatesHeader(t *testing.T) {
	wal, path := newTestWAL(t)
	defer wal.Close()

	header := readHeaderFromFile(t, path)
	if header.Magic != "GRANITEWAL" {
		t.Fatalf("Magic = %q, want %q", header.Magic, "GRANITEWAL")
	}
	if header.Version != 1 {
		t.Fatalf("Version = %d, want 1", header.Version)
	}
	if header.CheckpointLSN != 0 {
		t.Fatalf("CheckpointLSN = %d, want 0", header.CheckpointLSN)
	}
	if header.Encoding != "json" {
		t.Fatalf("Encoding = %q, want %q", header.Encoding, "json")
	}
}

func TestAppendAndReadAllAfterCheckpoint(t *testing.T) {
	wal, _ := newTestWAL(t)
	defer wal.Close()

	mustAppendAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{
				Label: "Person",
				Value: json.RawMessage(`"alice"`),
			},
		},
	})
	mustAppendAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges: []WAL.EdgeInput{
			{
				Label: "KNOWS",
				From:  1,
				To:    2,
			},
		},
	})

	records, err := wal.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("len(records) = %d, want 2", len(records))
	}
	if records[0].LSN != 1 || records[0].Type != WAL.ActionAddNodes {
		t.Fatalf("record[0] = %#v, want lsn 1 add nodes", records[0])
	}
	if records[1].LSN != 2 || records[1].Type != WAL.ActionAddEdges {
		t.Fatalf("record[1] = %#v, want lsn 2 add edges", records[1])
	}
}

func TestCheckpointFiltersReplayedRecords(t *testing.T) {
	wal, path := newTestWAL(t)
	defer wal.Close()

	mustAppendAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", Value: json.RawMessage(`"alice"`)},
		},
	})
	mustAppendAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges: []WAL.EdgeInput{
			{Label: "KNOWS", From: 1, To: 2},
		},
	})

	if err := wal.Checkpoint(1); err != nil {
		t.Fatalf("Checkpoint(1): %v", err)
	}

	header := readHeaderFromFile(t, path)
	if header.CheckpointLSN != 1 {
		t.Fatalf("CheckpointLSN = %d, want 1", header.CheckpointLSN)
	}

	records, err := wal.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(records))
	}
	if records[0].LSN != 2 || records[0].Type != WAL.ActionAddEdges {
		t.Fatalf("record[0] = %#v, want lsn 2 add edges", records[0])
	}
}

func TestRemoveLastRecordRemovesOnlyTheLastEntry(t *testing.T) {
	wal, path := newTestWAL(t)
	defer wal.Close()

	mustAppendAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes:        []WAL.NodeInput{{Label: "Person", Value: json.RawMessage(`"alice"`)}},
	})
	mustAppendAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges:        []WAL.EdgeInput{{Label: "KNOWS", From: 1, To: 2}},
	})

	if err := wal.RemoveLastRecord(); err != nil {
		t.Fatalf("RemoveLastRecord: %v", err)
	}

	records, err := wal.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(records))
	}
	if records[0].LSN != 1 || records[0].Type != WAL.ActionAddNodes {
		t.Fatalf("record[0] = %#v, want lsn 1 add nodes", records[0])
	}

	header := readHeaderFromFile(t, path)
	if header.CheckpointLSN != 0 {
		t.Fatalf("CheckpointLSN = %d, want 0", header.CheckpointLSN)
	}
}

func TestClearResetsWalToHeaderOnly(t *testing.T) {
	wal, path := newTestWAL(t)
	defer wal.Close()

	mustAppendAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", Value: json.RawMessage(`"alice"`)},
		},
	})
	if err := wal.Checkpoint(1); err != nil {
		t.Fatalf("Checkpoint(1): %v", err)
	}

	if err := wal.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	header := readHeaderFromFile(t, path)
	if header.CheckpointLSN != 0 {
		t.Fatalf("CheckpointLSN = %d, want 0", header.CheckpointLSN)
	}

	records, err := wal.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("len(records) = %d, want 0", len(records))
	}
}

func TestClearBeforeCheckpointKeepsLaterRecords(t *testing.T) {
	wal, path := newTestWAL(t)
	defer wal.Close()

	mustAppendAction(t, wal, &WAL.AddNodesAction{
		ActionHeader: WAL.ActionHeader{LSN: 1, Type: WAL.ActionAddNodes},
		NodeIDs:      []store.NodeID{1},
		Nodes: []WAL.NodeInput{
			{Label: "Person", Value: json.RawMessage(`"alice"`)},
		},
	})
	mustAppendAction(t, wal, &WAL.AddEdgesAction{
		ActionHeader: WAL.ActionHeader{LSN: 2, Type: WAL.ActionAddEdges},
		EdgeIDs:      []store.EdgeID{1},
		Edges: []WAL.EdgeInput{
			{Label: "KNOWS", From: 1, To: 2},
		},
	})
	if err := wal.Checkpoint(1); err != nil {
		t.Fatalf("Checkpoint(1): %v", err)
	}

	if err := wal.ClearBeforeCheckpoint(); err != nil {
		t.Fatalf("ClearBeforeCheckpoint: %v", err)
	}

	header := readHeaderFromFile(t, path)
	if header.CheckpointLSN != 1 {
		t.Fatalf("CheckpointLSN = %d, want 1", header.CheckpointLSN)
	}

	records, err := wal.ReadAllAfterCheckpoint()
	if err != nil {
		t.Fatalf("ReadAllAfterCheckpoint: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(records))
	}
	if records[0].LSN != 2 || records[0].Type != WAL.ActionAddEdges {
		t.Fatalf("record[0] = %#v, want lsn 2 add edges", records[0])
	}
}
