package memstore_test

import (
	"sync"
	"testing"

	"github.com/DanielSvub/stream"

	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

func mustCollect[T any](t *testing.T, producer stream.Producer[T], err error) []T {
	t.Helper()

	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	values, err := producer.Collect()
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	return values
}

func registerTestSchema(t *testing.T, s *memstore.Store) {
	t.Helper()

	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(Person): %v", err)
	}
	if err := s.RegisterNodeLabel("Company", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(Company): %v", err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}
	if err := s.RegisterEdgeLabel("LIKES"); err != nil {
		t.Fatalf("RegisterEdgeLabel(LIKES): %v", err)
	}
}

func TestNew_EmptyStore(t *testing.T) {
	s := memstore.New()
	nodeStream, err := s.AllNodes()
	if err != nil {
		t.Fatalf("AllNodes: %v", err)
	}
	nodes := mustCollect(t, nodeStream, nil)
	if len(nodes) != 0 {
		t.Fatalf("expected 0 nodes, got %d", len(nodes))
	}
	edgeStream, err := s.AllEdges()
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	edges := mustCollect(t, edgeStream, nil)
	if len(edges) != 0 {
		t.Fatalf("expected 0 edges, got %d", len(edges))
	}
}

func TestAddNode_Dedup(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	id1, err := s.AddNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("AddNode #1: %v", err)
	}
	id2, err := s.AddNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("AddNode #2: %v", err)
	}
	if id1 != id2 {
		t.Fatalf("expected same ID on re-insert, got %d and %d", id1, id2)
	}
}

func TestAddNode_DifferentKey(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	idA, _ := s.AddNode("Person", query.Val("alice"))
	idB, _ := s.AddNode("Person", query.Val("bob"))
	idC, _ := s.AddNode("Company", query.Val("alice"))

	if idA == idB {
		t.Error("different values should produce different IDs")
	}
	if idA == idC {
		t.Error("different labels should produce different IDs")
	}
	if idB == idC {
		t.Error("different (label,value) pairs should produce different IDs")
	}
}

func TestAddEdge_HappyPath(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	from, _ := s.AddNode("Person", query.Val("alice"))
	to, _ := s.AddNode("Person", query.Val("bob"))

	id, err := s.AddEdge(from, to, "KNOWS")
	if err != nil {
		t.Fatalf("AddEdge: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero edge ID")
	}
}

func TestAddEdge_MissingEndpoint(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	alice, _ := s.AddNode("Person", query.Val("alice"))

	_, err := s.AddEdge(alice, 9999, "KNOWS")
	if err == nil {
		t.Fatal("expected error for missing to-node")
	}

	_, err = s.AddEdge(9999, alice, "KNOWS")
	if err == nil {
		t.Fatal("expected error for missing from-node")
	}
}

func TestAddEdge_Dedup(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	from, _ := s.AddNode("Person", query.Val("alice"))
	to, _ := s.AddNode("Person", query.Val("bob"))

	id1, err := s.AddEdge(from, to, "KNOWS")
	if err != nil {
		t.Fatalf("AddEdge #1: %v", err)
	}
	id2, err := s.AddEdge(from, to, "KNOWS")
	if err != nil {
		t.Fatalf("AddEdge #2: %v", err)
	}
	if id1 != id2 {
		t.Fatalf("expected same edge ID on re-insert, got %d and %d", id1, id2)
	}
}

func TestNodeReads(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	s.AddNode("Person", query.Val("alice"))
	s.AddNode("Person", query.Val("bob"))
	s.AddNode("Company", query.Val("acme"))

	allStream, err := s.AllNodes()
	if err != nil {
		t.Fatalf("AllNodes: %v", err)
	}
	all := mustCollect(t, allStream, nil)
	if len(all) != 3 {
		t.Fatalf("all nodes: expected 3, got %d", len(all))
	}

	byLabelStream, err := s.ScanNodes("Person")
	if err != nil {
		t.Fatalf("ScanNodes: %v", err)
	}
	byLabel := mustCollect(t, byLabelStream, nil)
	if len(byLabel) != 2 {
		t.Fatalf("scan Person: expected 2, got %d", len(byLabel))
	}

	match, found, err := s.LookupNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("LookupNode: %v", err)
	}
	if !found {
		t.Fatal("expected LookupNode to find Person/alice")
	}
	if match.Label != "Person" || match.Value != query.Val("alice") {
		t.Fatalf("unexpected lookup node: %#v", match)
	}
	_, found, err = s.LookupNode("Company", query.Val("alice"))
	if err != nil {
		t.Fatalf("LookupNode miss: %v", err)
	}
	if found {
		t.Fatal("expected LookupNode miss for Company/alice")
	}
}

func TestEdgeReads(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	alice, _ := s.AddNode("Person", query.Val("alice"))
	bob, _ := s.AddNode("Person", query.Val("bob"))
	carol, _ := s.AddNode("Person", query.Val("carol"))

	s.AddEdge(alice, bob, "KNOWS")
	s.AddEdge(alice, carol, "KNOWS")
	s.AddEdge(bob, carol, "LIKES")

	allStream, err := s.AllEdges()
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	all := mustCollect(t, allStream, nil)
	if len(all) != 3 {
		t.Fatalf("all edges: expected 3, got %d", len(all))
	}

	byLabelStream, err := s.ScanEdges("KNOWS")
	if err != nil {
		t.Fatalf("ScanEdges: %v", err)
	}
	byLabel := mustCollect(t, byLabelStream, nil)
	if len(byLabel) != 2 {
		t.Fatalf("scan KNOWS: expected 2, got %d", len(byLabel))
	}

	lookup, found, err := s.LookupEdge("LIKES", bob, carol)
	if err != nil {
		t.Fatalf("LookupEdge: %v", err)
	}
	if !found {
		t.Fatal("expected LookupEdge to find LIKES bob->carol")
	}
	if lookup.Label != "LIKES" || lookup.From.Value != query.Val("bob") || lookup.To.Value != query.Val("carol") {
		t.Fatalf("unexpected lookup edge: %#v", lookup)
	}

	outgoingStream, err := s.ExpandOut("KNOWS", alice)
	if err != nil {
		t.Fatalf("ExpandOut: %v", err)
	}
	outgoing := mustCollect(t, outgoingStream, nil)
	if len(outgoing) != 2 {
		t.Fatalf("expand out alice: expected 2, got %d", len(outgoing))
	}

	incomingStream, err := s.ExpandIn("KNOWS", carol)
	if err != nil {
		t.Fatalf("ExpandIn: %v", err)
	}
	incoming := mustCollect(t, incomingStream, nil)
	if len(incoming) != 1 {
		t.Fatalf("expand in carol KNOWS: expected 1, got %d", len(incoming))
	}
}

func TestStore_ImplementsGraphStore(t *testing.T) {
	var _ store.RWStore = memstore.New()
}

func TestAddNode_Concurrent(t *testing.T) {
	s := memstore.New()
	registerTestSchema(t, s)
	const goroutines = 50

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := range goroutines {
		go func(i int) {
			defer wg.Done()
			name := query.Val(string(rune('a' + i%26)))
			s.AddNode("Person", name)
		}(i)
	}
	wg.Wait()
}
