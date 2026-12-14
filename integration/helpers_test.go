package integration_test

import (
	"github.com/DanielSvub/stream"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"reflect"
	"sync"
	"testing"
)

type countingStore struct {
	mu              sync.Mutex
	backend         store.RWStore
	callCount       int
	allNodesCalls   int
	allEdgesCalls   int
	scanNodesCalls  int
	lookupNodeCalls int
	rangeNodesCalls int
	scanEdgesCalls  int
	lookupEdgeCalls int
	expandOutCalls  int
	expandInCalls   int
}

func newCountingStore() *countingStore {
	return &countingStore{backend: memstore.New()}
}

func (s *countingStore) Read() (store.ReadStoreGuard, error)   { return s, nil }
func (s *countingStore) Write() (store.WriteStoreGuard, error) { return s, nil }
func (*countingStore) Consolidate() error                      { return nil }
func (*countingStore) Close() error                            { return nil }
func (*countingStore) Commit() error                           { return nil }
func (*countingStore) Rollback() error                         { return nil }

func (s *countingStore) resetCallCount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount = 0
	s.allNodesCalls = 0
	s.allEdgesCalls = 0
	s.scanNodesCalls = 0
	s.lookupNodeCalls = 0
	s.rangeNodesCalls = 0
	s.scanEdgesCalls = 0
	s.lookupEdgeCalls = 0
	s.expandOutCalls = 0
	s.expandInCalls = 0
}

func (s *countingStore) AddNodes(nodes ...store.NodeInput) ([]store.NodeID, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.AddNodes(nodes...)
}

func (s *countingStore) PatchNodes(patches ...store.NodePatch) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.PatchNodes(patches...)
}

func (s *countingStore) RegisterNodeLabel(label query.Label, valueType query.ValueType) error {
	return s.backend.RegisterNodeLabel(label, valueType)
}

func (s *countingStore) RegisterEdgeLabel(label query.Label) error {
	return s.backend.RegisterEdgeLabel(label)
}

func (s *countingStore) UnregisterNodeLabel(label query.Label) error {
	return s.backend.UnregisterNodeLabel(label)
}

func (s *countingStore) UnregisterEdgeLabel(label query.Label) error {
	return s.backend.UnregisterEdgeLabel(label)
}

func (s *countingStore) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	return s.backend.UnregisterNodeLabelCascade(label)
}

func (s *countingStore) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	return s.backend.UnregisterEdgeLabelCascade(label)
}

func (s *countingStore) AddEdges(edges ...store.EdgeInput) ([]store.EdgeID, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.AddEdges(edges...)
}

func (s *countingStore) DeleteNodes(nodeIds ...store.NodeID) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.DeleteNodes(nodeIds...)
}

func (s *countingStore) DetachDeleteNodes(nodeIds ...store.NodeID) (uint64, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.DetachDeleteNodes(nodeIds...)
}

func (s *countingStore) DeleteEdges(edgeIds ...store.EdgeID) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return s.backend.DeleteEdges(edgeIds...)
}

func (s *countingStore) Schema() (query.Schema, error) {
	return s.backend.Schema()
}

func (s *countingStore) AllNodes() (stream.Producer[store.Node], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.allNodesCalls++
	return s.backend.AllNodes()
}

func (s *countingStore) AllEdges() (stream.Producer[store.Edge], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.allEdgesCalls++
	return s.backend.AllEdges()
}

func (s *countingStore) ScanNodes(label query.Label) (stream.Producer[store.Node], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.scanNodesCalls++
	return s.backend.ScanNodes(label)
}

func (s *countingStore) LookupNode(label query.Label, value query.Value) (store.Node, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lookupNodeCalls++
	return s.backend.LookupNode(label, value)
}

func (s *countingStore) RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[store.Node], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.rangeNodesCalls++
	return s.backend.RangeNodes(label, comparison, value)
}

func (s *countingStore) ScanEdges(label query.Label) (stream.Producer[store.Edge], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.scanEdgesCalls++
	return s.backend.ScanEdges(label)
}

func (s *countingStore) LookupEdge(label query.Label, from, to store.NodeID) (store.Edge, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lookupEdgeCalls++
	return s.backend.LookupEdge(label, from, to)
}

func (s *countingStore) ExpandOut(label query.Label, from store.NodeID) (stream.Producer[store.Edge], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.expandOutCalls++
	return s.backend.ExpandOut(label, from)
}

func (s *countingStore) ExpandIn(label query.Label, to store.NodeID) (stream.Producer[store.Edge], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.expandInCalls++
	return s.backend.ExpandIn(label, to)
}

func personNode(name string) store.NodeInput {
	return store.NodeInput{Label: query.Label("Person"), Value: query.Val(name)}
}

func ageNode(age int64) store.NodeInput {
	return store.NodeInput{Label: query.Label("Age"), Value: query.Val(age)}
}

func knowsEdge(from, to store.NodeID) store.EdgeInput {
	return store.EdgeInput{From: from, To: to, Label: query.Label("KNOWS")}
}

func mustAddNodes(t *testing.T, store *countingStore, nodes ...store.NodeInput) []store.NodeID {
	t.Helper()

	for _, node := range nodes {
		if err := store.RegisterNodeLabel(node.Label, node.Value.Type()); err != nil {
			t.Fatalf("expected test setup node label registration to succeed, got %v", err)
		}
	}
	ids, _, err := store.AddNodes(nodes...)
	if err != nil {
		t.Fatalf("expected test setup node insert to succeed, got %v", err)
	}
	return ids
}

func mustAddEdges(t *testing.T, store *countingStore, edges ...store.EdgeInput) []store.EdgeID {
	t.Helper()

	for _, edge := range edges {
		if err := store.RegisterEdgeLabel(edge.Label); err != nil {
			t.Fatalf("expected test setup edge label registration to succeed, got %v", err)
		}
	}
	ids, _, err := store.AddEdges(edges...)
	if err != nil {
		t.Fatalf("expected test setup edge insert to succeed, got %v", err)
	}
	return ids
}

func mustSeedPeopleKnows(t *testing.T, store *countingStore, fromName, toName string) {
	t.Helper()

	ids := mustAddNodes(t, store, personNode(fromName), personNode(toName))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
}

func bindingRows(rows ...graph.Binding) <-chan graph.Binding {
	out := make(chan graph.Binding, len(rows))
	go func() {
		defer close(out)
		for _, row := range rows {
			cloned := make(graph.Binding, len(row))
			for name, value := range row {
				cloned[name] = value
			}
			out <- cloned
		}
	}()
	return out
}

func collectBindingRows(t *testing.T, rows <-chan graph.Binding) []graph.Binding {
	t.Helper()
	if rows == nil {
		return []graph.Binding{}
	}
	collected := make([]graph.Binding, 0)
	for row := range rows {
		collected = append(collected, row)
	}

	return collected
}

func requireRelationEqual(t *testing.T, got, want graph.Relation) {
	t.Helper()

	if !reflect.DeepEqual(got.Pattern, want.Pattern) {
		t.Fatalf("expected pattern %#v, got %#v", want.Pattern, got.Pattern)
	}
	if !reflect.DeepEqual(got.Bindings.Schema, want.Bindings.Schema) {
		t.Fatalf("expected schema %#v, got %#v", want.Bindings.Schema, got.Bindings.Schema)
	}

	gotRows := collectBindingRows(t, got.Bindings.Rows)
	wantRows := collectBindingRows(t, want.Bindings.Rows)
	if !reflect.DeepEqual(gotRows, wantRows) {
		t.Fatalf("expected rows %#v, got %#v", wantRows, gotRows)
	}
}

func requireRelationEqualIgnoreRowOrder(t *testing.T, got, want graph.Relation) {
	t.Helper()

	if !reflect.DeepEqual(got.Pattern, want.Pattern) {
		t.Fatalf("expected pattern %#v, got %#v", want.Pattern, got.Pattern)
	}
	if !reflect.DeepEqual(got.Bindings.Schema, want.Bindings.Schema) {
		t.Fatalf("expected schema %#v, got %#v", want.Bindings.Schema, got.Bindings.Schema)
	}

	gotRows := collectBindingRows(t, got.Bindings.Rows)
	wantRows := collectBindingRows(t, want.Bindings.Rows)
	if len(gotRows) != len(wantRows) {
		t.Fatalf("expected %d rows, got %d; rows=%#v", len(wantRows), len(gotRows), gotRows)
	}

	used := make([]bool, len(gotRows))
	for _, wantRow := range wantRows {
		matched := false
		for i, gotRow := range gotRows {
			if used[i] {
				continue
			}
			if reflect.DeepEqual(gotRow, wantRow) {
				used[i] = true
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("expected row %#v in %#v", wantRow, gotRows)
		}
	}
}
