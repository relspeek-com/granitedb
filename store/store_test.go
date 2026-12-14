package store_test

import (
	"errors"
	"testing"

	"github.com/DanielSvub/stream"

	"github.com/relspeek-com/granitedb/indexedStore"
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

func requireSameNodes(t *testing.T, got, want []store.Node) {
	t.Helper()

	requireSameSet(t, got, want)
}

func requireSameEdges(t *testing.T, got, want []store.Edge) {
	t.Helper()

	requireSameSet(t, got, want)
}

func requireSameSet[T comparable](t *testing.T, got, want []T) {
	t.Helper()

	gotSet := make(map[T]struct{}, len(got))
	wantSet := make(map[T]struct{}, len(want))
	for _, item := range got {
		gotSet[item] = struct{}{}
	}
	for _, item := range want {
		wantSet[item] = struct{}{}
	}

	if len(gotSet) != len(wantSet) {
		t.Fatalf("unexpected result set sizes: got %d want %d", len(gotSet), len(wantSet))
	}
	for item := range gotSet {
		if _, ok := wantSet[item]; !ok {
			t.Fatalf("unexpected item in got: %#v", item)
		}
	}
	for item := range wantSet {
		if _, ok := gotSet[item]; !ok {
			t.Fatalf("missing item from got: %#v", item)
		}
	}
}

func registerTestSchema(t *testing.T, s store.RWStore) {
	t.Helper()

	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(Person): %v", err)
	}
	if err := s.RegisterNodeLabel("Company", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(Company): %v", err)
	}
	if err := s.RegisterNodeLabel("Age", query.TypeInt64); err != nil {
		t.Fatalf("RegisterNodeLabel(Age): %v", err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}
	if err := s.RegisterEdgeLabel("LIKES"); err != nil {
		t.Fatalf("RegisterEdgeLabel(LIKES): %v", err)
	}
}

func testStoreContract(t *testing.T, newStore func() store.RWStore) {
	t.Helper()

	t.Run("schema registration and snapshot", func(t *testing.T) {
		t.Helper()

		s := newStore()
		if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
			t.Fatalf("RegisterNodeLabel(Person): %v", err)
		}
		if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
			t.Fatalf("RegisterNodeLabel(Person idempotent): %v", err)
		}
		if err := s.RegisterNodeLabel("Person", query.TypeInt64); !errors.Is(err, store.ErrNodeLabelTypeConflict) {
			t.Fatalf("expected type conflict, got %v", err)
		}
		if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
			t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
		}
		if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
			t.Fatalf("RegisterEdgeLabel(KNOWS idempotent): %v", err)
		}

		schema, err := s.Schema()
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}
		schema.NodeLabels["Person"] = query.TypeBool
		delete(schema.EdgeLabels, "KNOWS")

		schema, err = s.Schema()
		if err != nil {
			t.Fatalf("Schema after copy mutation: %v", err)
		}
		if got := schema.NodeLabels["Person"]; got != query.TypeString {
			t.Fatalf("expected copied schema mutation not to affect store, got %v", got)
		}
		if _, ok := schema.EdgeLabels["KNOWS"]; !ok {
			t.Fatal("expected edge label to remain registered")
		}
	})

	t.Run("empty-store behavior", func(t *testing.T) {
		t.Helper()

		s := newStore()
		if _, err := s.ScanNodes("Person"); !errors.Is(err, store.ErrUnknownNodeLabel) {
			t.Fatalf("expected unknown node label before registration, got %v", err)
		}
		if _, err := s.ScanEdges("KNOWS"); !errors.Is(err, store.ErrUnknownEdgeLabel) {
			t.Fatalf("expected unknown edge label before registration, got %v", err)
		}
		registerTestSchema(t, s)

		n, err := s.AllNodes()

		nodes := mustCollect(t, n, err)
		if len(nodes) != 0 {
			t.Fatalf("expected 0 nodes, got %d", len(nodes))
		}
		e, err := s.AllEdges()

		edges := mustCollect(t, e, err)
		if len(edges) != 0 {
			t.Fatalf("expected 0 edges, got %d", len(edges))
		}

		n, err = s.ScanNodes("Person")
		scannedNodes := mustCollect(t, n, err)
		if len(scannedNodes) != 0 {
			t.Fatalf("expected empty node scan, got %d", len(scannedNodes))
		}
		e, err = s.ScanEdges("KNOWS")

		scannedEdges := mustCollect(t, e, err)
		if len(scannedEdges) != 0 {
			t.Fatalf("expected empty edge scan, got %d", len(scannedEdges))
		}

		n, err = s.RangeNodes("Age", query.ValueComparisonEq, query.Val(int64(30)))

		ranged := mustCollect(t, n, err)
		if len(ranged) != 0 {
			t.Fatalf("expected empty range query, got %d", len(ranged))
		}

		_, found, err := s.LookupNode("Person", query.Val("alice"))
		if err != nil {
			t.Fatalf("LookupNode(empty): %v", err)
		}
		if found {
			t.Fatal("expected empty-store node lookup to miss")
		}

		_, found, err = s.LookupEdge("KNOWS", 0, 0)
		if err != nil {
			t.Fatalf("LookupEdge(empty): %v", err)
		}
		if found {
			t.Fatal("expected empty-store edge lookup to miss")
		}

		out, err := s.ExpandOut("KNOWS", 0)
		if err != nil {
			t.Fatalf("ExpandOut(empty): %v", err)
		}
		if len(mustCollect(t, out, nil)) != 0 {
			t.Fatal("expected empty expand out")
		}

		in, err := s.ExpandIn("KNOWS", 0)
		if err != nil {
			t.Fatalf("ExpandIn(empty): %v", err)
		}
		if len(mustCollect(t, in, nil)) != 0 {
			t.Fatal("expected empty expand in")
		}
	})

	t.Run("batch writes validate before mutation", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		_, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Unknown", Value: query.Val("bob")},
		)
		if !errors.Is(err, store.ErrUnknownNodeLabel) {
			t.Fatalf("expected unknown node label, got %v", err)
		}
		nodeStream, err := s.AllNodes()
		if err != nil {
			t.Fatalf("AllNodes: %v", err)
		}
		nodes := mustCollect(t, nodeStream, nil)
		if len(nodes) != 0 {
			t.Fatalf("expected failed node batch not to mutate store, got %d nodes", len(nodes))
		}

		ids, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
		)
		if err != nil {
			t.Fatalf("AddNodes setup: %v", err)
		}
		_, _, err = s.AddEdges(
			store.EdgeInput{From: ids[0], To: ids[1], Label: "KNOWS"},
			store.EdgeInput{From: ids[1], To: ids[0], Label: "Unknown"},
		)
		if !errors.Is(err, store.ErrUnknownEdgeLabel) {
			t.Fatalf("expected unknown edge label, got %v", err)
		}
		edgeStream, err := s.AllEdges()
		if err != nil {
			t.Fatalf("AllEdges: %v", err)
		}
		edges := mustCollect(t, edgeStream, nil)
		if len(edges) != 0 {
			t.Fatalf("expected failed edge batch not to mutate store, got %d edges", len(edges))
		}
	})

	t.Run("node insert deduplication", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, count, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
			store.NodeInput{Label: "Company", Value: query.Val("alice")},
		)

		if count != 3 {
			t.Fatalf("count %d should be 3", count)
		}
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}
		if len(ids) != 4 {
			t.Fatalf("expected 4 node IDs, got %d", len(ids))
		}
		if ids[0] != ids[1] {
			t.Fatalf("expected duplicate node insert to reuse ID, got %d and %d", ids[0], ids[1])
		}
		if ids[0] == ids[2] {
			t.Fatalf("expected different node values to use different IDs, got %d", ids[0])
		}
		if ids[0] == ids[3] {
			t.Fatalf("expected different labels to use different IDs, got %d", ids[0])
		}

		alice, found, err := s.LookupNode("Person", query.Val("alice"))
		if err != nil {
			t.Fatalf("LookupNode(alice): %v", err)
		}
		if !found {
			t.Fatal("expected Person/alice lookup to succeed")
		}
		bob, found, err := s.LookupNode("Person", query.Val("bob"))
		if err != nil {
			t.Fatalf("LookupNode(bob): %v", err)
		}
		if !found {
			t.Fatal("expected Person/bob lookup to succeed")
		}
		companyAlice, found, err := s.LookupNode("Company", query.Val("alice"))
		if err != nil {
			t.Fatalf("LookupNode(company alice): %v", err)
		}
		if !found {
			t.Fatal("expected Company/alice lookup to succeed")
		}

		n, err := s.AllNodes()

		nodes := mustCollect(t, n, err)
		requireSameNodes(t, nodes, []store.Node{alice, bob, companyAlice})
	})

	t.Run("node scan, lookup, and range queries", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		_, count, err := s.AddNodes(
			store.NodeInput{Label: "Age", Value: query.Val(int64(18))},
			store.NodeInput{Label: "Age", Value: query.Val(int64(31))},
			store.NodeInput{Label: "Age", Value: query.Val(int64(42))},
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}

		if count != 4 {
			t.Fatalf("count %d should be 4", count)
		}

		alice, found, err := s.LookupNode("Age", query.Val(int64(18)))
		if err != nil {
			t.Fatalf("LookupNode(age 18): %v", err)
		}
		if !found {
			t.Fatal("expected Age/18 lookup to succeed")
		}
		mid, found, err := s.LookupNode("Age", query.Val(int64(31)))
		if err != nil {
			t.Fatalf("LookupNode(age 31): %v", err)
		}
		if !found {
			t.Fatal("expected Age/31 lookup to succeed")
		}
		high, found, err := s.LookupNode("Age", query.Val(int64(42)))
		if err != nil {
			t.Fatalf("LookupNode(age 42): %v", err)
		}
		if !found {
			t.Fatal("expected Age/42 lookup to succeed")
		}

		n, err := s.ScanNodes("Age")

		scanned := mustCollect(t, n, err)
		requireSameNodes(t, scanned, []store.Node{alice, mid, high})

		n, err = s.RangeNodes("Age", query.ValueComparisonLt, query.Val(int64(31)))

		lt := mustCollect(t, n, err)
		requireSameNodes(t, lt, []store.Node{alice})

		n, err = s.RangeNodes("Age", query.ValueComparisonGte, query.Val(int64(31)))
		gte := mustCollect(t, n, err)
		requireSameNodes(t, gte, []store.Node{mid, high})

		_, found, err = s.LookupNode("Age", query.Val(int64(100)))
		if err != nil {
			t.Fatalf("LookupNode(miss): %v", err)
		}
		if found {
			t.Fatal("expected Age/100 lookup to miss")
		}
	})

	t.Run("edge insert deduplication and missing endpoints", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}

		edgeIDs, count, err := s.AddEdges(
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
		)
		if err != nil {
			t.Fatalf("AddEdges: %v", err)
		}
		if len(edgeIDs) != 2 {
			t.Fatalf("expected 2 edge IDs, got %d", len(edgeIDs))
		}
		if count != 1 {
			t.Fatalf("count %d should be 1", count)
		}
		if edgeIDs[0] != edgeIDs[1] {
			t.Fatalf("expected duplicate edge insert to reuse ID, got %d and %d", edgeIDs[0], edgeIDs[1])
		}

		if _, _, err := s.AddEdges(store.EdgeInput{Label: "KNOWS", From: ids[0], To: 1000}); err == nil {
			t.Fatal("expected error when adding edge with missing to-node")
		}
		if _, _, err := s.AddEdges(store.EdgeInput{Label: "KNOWS", From: 1000, To: ids[1]}); err == nil {
			t.Fatal("expected error when adding edge with missing from-node")
		}

		e, err := s.AllEdges()
		edges := mustCollect(t, e, err)
		if len(edges) != 1 {
			t.Fatalf("expected 1 edge after deduplication, got %d", len(edges))
		}
		edge, found, err := s.LookupEdge("KNOWS", ids[0], ids[1])
		if err != nil {
			t.Fatalf("LookupEdge: %v", err)
		}
		if !found {
			t.Fatal("expected KNOWS alice->bob lookup to succeed")
		}
		requireSameEdges(t, edges, []store.Edge{edge})
	})

	t.Run("edge scan, lookup, expand out, and expand in", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, node_count, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
			store.NodeInput{Label: "Person", Value: query.Val("carol")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}
		if node_count != 3 {
			t.Fatalf("count %d should be 3", node_count)
		}

		_, edge_count, err := s.AddEdges(
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[2]},
			store.EdgeInput{Label: "LIKES", From: ids[1], To: ids[2]},
		)
		if err != nil {
			t.Fatalf("AddEdges: %v", err)
		}
		if edge_count != 3 {
			t.Fatalf("count %d should be 3", edge_count)
		}

		alice, found, err := s.LookupNode("Person", query.Val("alice"))
		if err != nil {
			t.Fatalf("LookupNode(alice): %v", err)
		}
		if !found {
			t.Fatal("expected Person/alice lookup to succeed")
		}
		carol, found, err := s.LookupNode("Person", query.Val("carol"))
		if err != nil {
			t.Fatalf("LookupNode(carol): %v", err)
		}
		if !found {
			t.Fatal("expected Person/carol lookup to succeed")
		}

		edgeAB, found, err := s.LookupEdge("KNOWS", ids[0], ids[1])
		if err != nil {
			t.Fatalf("LookupEdge(alice->bob): %v", err)
		}
		if !found {
			t.Fatal("expected KNOWS alice->bob lookup to succeed")
		}
		edgeAC, found, err := s.LookupEdge("KNOWS", ids[0], ids[2])
		if err != nil {
			t.Fatalf("LookupEdge(alice->carol): %v", err)
		}
		if !found {
			t.Fatal("expected KNOWS alice->carol lookup to succeed")
		}

		e, err := s.ScanEdges("KNOWS")
		scanned := mustCollect(t, e, err)
		requireSameEdges(t, scanned, []store.Edge{edgeAB, edgeAC})

		e, err = s.ExpandOut("KNOWS", alice.ID)
		out := mustCollect(t, e, err)
		requireSameEdges(t, out, []store.Edge{edgeAB, edgeAC})

		e, err = s.ExpandIn("KNOWS", carol.ID)
		in := mustCollect(t, e, err)
		requireSameEdges(t, in, []store.Edge{edgeAC})
	})

	t.Run("deletion removes existing data and is a no-op for missing ids", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
			store.NodeInput{Label: "Person", Value: query.Val("carol")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}

		edgeIDs, _, err := s.AddEdges(
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
			store.EdgeInput{Label: "KNOWS", From: ids[1], To: ids[2]},
		)
		if err != nil {
			t.Fatalf("AddEdges: %v", err)
		}

		deletedEdges, err := s.DeleteEdges(edgeIDs[0], 999)
		if err != nil {
			t.Fatalf("DeleteEdges: %v", err)
		}
		if deletedEdges != 1 {
			t.Fatalf("expected 1 deleted edge, got %d", deletedEdges)
		}

		edgeStream, err := s.AllEdges()
		if err != nil {
			t.Fatalf("AllEdges: %v", err)
		}
		edges := mustCollect(t, edgeStream, nil)
		if len(edges) != 1 {
			t.Fatalf("expected 1 edge after DeleteEdges, got %d", len(edges))
		}
		if _, found, err := s.LookupEdge("KNOWS", ids[0], ids[1]); err != nil {
			t.Fatalf("LookupEdge(deleted): %v", err)
		} else if found {
			t.Fatal("expected deleted edge to be absent")
		}

		deletedNodes, err := s.DeleteNodes(ids[0], 999)
		if err != nil {
			t.Fatalf("DeleteNodes: %v", err)
		}
		if deletedNodes != 1 {
			t.Fatalf("expected 1 deleted node, got %d", deletedNodes)
		}

		nodeStream, err := s.AllNodes()
		if err != nil {
			t.Fatalf("AllNodes: %v", err)
		}
		nodes := mustCollect(t, nodeStream, nil)
		if len(nodes) != 2 {
			t.Fatalf("expected 2 nodes after DeleteNodes, got %d", len(nodes))
		}
		if _, found, err := s.LookupNode("Person", query.Val("alice")); err != nil {
			t.Fatalf("LookupNode(alice): %v", err)
		} else if found {
			t.Fatal("expected deleted node to be absent")
		}
		if _, found, err := s.LookupNode("Person", query.Val("bob")); err != nil {
			t.Fatalf("LookupNode(bob): %v", err)
		} else if !found {
			t.Fatal("expected surviving node to remain")
		}

		edgeStream, err = s.AllEdges()
		if err != nil {
			t.Fatalf("AllEdges: %v", err)
		}
		edges = mustCollect(t, edgeStream, nil)
		if len(edges) != 1 {
			t.Fatalf("expected 1 edge after node deletion, got %d", len(edges))
		}
		if _, found, err := s.LookupEdge("KNOWS", ids[1], ids[2]); err != nil {
			t.Fatalf("LookupEdge(remaining): %v", err)
		} else if !found {
			t.Fatal("expected edge incident to surviving nodes to remain")
		}
	})

	t.Run("detach deletion removes nodes and incident edges", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
			store.NodeInput{Label: "Person", Value: query.Val("carol")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}

		_, _, err = s.AddEdges(
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
			store.EdgeInput{Label: "KNOWS", From: ids[1], To: ids[2]},
		)
		if err != nil {
			t.Fatalf("AddEdges: %v", err)
		}

		deletedNodes, deletedEdges, err := s.DetachDeleteNodes(ids[1], 999)
		if err != nil {
			t.Fatalf("DetachDeleteNodes: %v", err)
		}
		if deletedNodes != 1 {
			t.Fatalf("expected 1 deleted node, got %d", deletedNodes)
		}
		if deletedEdges != 2 {
			t.Fatalf("expected 2 deleted edges, got %d", deletedEdges)
		}

		nodeStream, err := s.AllNodes()
		if err != nil {
			t.Fatalf("AllNodes: %v", err)
		}
		nodes := mustCollect(t, nodeStream, nil)
		if len(nodes) != 2 {
			t.Fatalf("expected 2 nodes after DetachDeleteNodes, got %d", len(nodes))
		}
		edgeStream, err := s.AllEdges()
		if err != nil {
			t.Fatalf("AllEdges: %v", err)
		}
		edges := mustCollect(t, edgeStream, nil)
		if len(edges) != 0 {
			t.Fatalf("expected no edges after DetachDeleteNodes, got %d", len(edges))
		}
		if _, found, err := s.LookupNode("Person", query.Val("bob")); err != nil {
			t.Fatalf("LookupNode(bob): %v", err)
		} else if found {
			t.Fatal("expected detached deleted node to be absent")
		}
	})

	t.Run("schema unregister fail-if-used and cascade", func(t *testing.T) {
		t.Helper()

		s := newStore()
		registerTestSchema(t, s)

		ids, _, err := s.AddNodes(
			store.NodeInput{Label: "Person", Value: query.Val("alice")},
			store.NodeInput{Label: "Person", Value: query.Val("bob")},
			store.NodeInput{Label: "Company", Value: query.Val("acme")},
		)
		if err != nil {
			t.Fatalf("AddNodes: %v", err)
		}
		_, _, err = s.AddEdges(
			store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]},
			store.EdgeInput{Label: "LIKES", From: ids[1], To: ids[2]},
		)
		if err != nil {
			t.Fatalf("AddEdges: %v", err)
		}

		if err := s.UnregisterNodeLabel("Person"); !errors.Is(err, store.ErrLabelInUse) {
			t.Fatalf("expected node label in use, got %v", err)
		}
		if err := s.UnregisterEdgeLabel("KNOWS"); !errors.Is(err, store.ErrLabelInUse) {
			t.Fatalf("expected edge label in use, got %v", err)
		}

		result, err := s.UnregisterEdgeLabelCascade("KNOWS")
		if err != nil {
			t.Fatalf("UnregisterEdgeLabelCascade: %v", err)
		}
		if result.EdgesDeleted != 1 || result.EdgeLabelsRemoved != 1 {
			t.Fatalf("unexpected edge cascade result: %#v", result)
		}
		if _, err := s.ScanEdges("KNOWS"); !errors.Is(err, store.ErrUnknownEdgeLabel) {
			t.Fatalf("expected removed edge label to be unknown, got %v", err)
		}

		result, err = s.UnregisterNodeLabelCascade("Person")
		if err != nil {
			t.Fatalf("UnregisterNodeLabelCascade: %v", err)
		}
		if result.NodesDeleted != 2 || result.EdgesDeleted != 1 || result.NodeLabelsRemoved != 1 {
			t.Fatalf("unexpected node cascade result: %#v", result)
		}
		if _, err := s.ScanNodes("Person"); !errors.Is(err, store.ErrUnknownNodeLabel) {
			t.Fatalf("expected removed node label to be unknown, got %v", err)
		}
		edgeStream, err := s.AllEdges()
		if err != nil {
			t.Fatalf("AllEdges: %v", err)
		}
		edges := mustCollect(t, edgeStream, nil)
		for _, edge := range edges {
			if edge.From.Label == "Person" || edge.To.Label == "Person" {
				t.Fatalf("cascade left dangling edge: %#v", edge)
			}
		}
	})
}

func TestMemstoreContract(t *testing.T) {
	testStoreContract(t, func() store.RWStore { return memstore.New() })

	testStoreContract(t, func() store.RWStore {
		s, _ := indexedStore.New(t.TempDir())
		w, _ := s.Write()
		return w
	})
}
