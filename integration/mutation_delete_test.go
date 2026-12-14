package integration_test

import (
	"testing"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
)

func TestSessionMutate_DeleteMatchedNodeWithoutIncidentEdges(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Node().Label("Person").Value(query.Val("alice")),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	store.resetCallCount()
	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))),
		false,
		"person",
	))
	if err != nil {
		t.Fatalf("Mutate delete node: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}
	if store.lookupNodeCalls != 0 {
		t.Fatalf("delete should use execution refs instead of node lookup, got %d LookupNode calls", store.lookupNodeCalls)
	}

	got, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))))
	if err != nil {
		t.Fatalf("Query after delete node: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 0 {
		t.Fatalf("expected no person rows after delete, got %#v", rows)
	}
}

func TestSessionMutate_DeleteMatchedEdgeByBinding(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	store.resetCallCount()
	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")).Bind("edge"),
		)),
		false,
		"edge",
	))
	if err != nil {
		t.Fatalf("Mutate delete edge: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}
	if store.lookupNodeCalls != 0 || store.lookupEdgeCalls != 0 {
		t.Fatalf("delete should use execution refs instead of lookup, got %d LookupNode and %d LookupEdge calls", store.lookupNodeCalls, store.lookupEdgeCalls)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")),
	)))
	if err != nil {
		t.Fatalf("Query after delete edge: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 0 {
		t.Fatalf("expected no edge rows after delete, got %#v", rows)
	}

	gotNodes, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))))
	if err != nil {
		t.Fatalf("Query nodes after delete edge: %v", err)
	}
	requireRelationEqualIgnoreRowOrder(t, gotNodes, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "person", Kind: query.VarKindNode, Label: "Person"}},
			Rows: bindingRows(
				graph.Binding{"person": graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{"person": graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})
}

func TestSessionMutate_DeleteConcreteEdgeUsesExecutionRef(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	store.resetCallCount()
	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))).Bind("edge"),
		)),
		false,
		"edge",
	))
	if err != nil {
		t.Fatalf("Mutate concrete edge delete: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}
	if store.lookupNodeCalls != 2 || store.lookupEdgeCalls != 1 {
		t.Fatalf("delete should reuse the concrete edge ref from execution, got %d LookupNode and %d LookupEdge calls", store.lookupNodeCalls, store.lookupEdgeCalls)
	}
}

func TestSessionMutate_DeleteContractedVirtualEdgeDoesNotDeleteStorageEdge(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := query.Node().Label("Person").Bind("a")
	b := query.Node().Label("Person").Bind("b")
	e := query.Edge().From(a).Label("KNOWS").To(b).Bind("e")
	contracted := query.Match(query.Merge(e)).Map(
		query.Contract("a", "b").Into("Person", query.Val("merged")),
	)
	result, err := session.Mutate(query.Delete(contracted, false, "e"))
	if err != nil {
		t.Fatalf("delete virtual contracted edge: %v", err)
	}
	if result != (granitedb.MutationResult{}) {
		t.Fatalf("virtual edge produced storage mutation: %#v", result)
	}

	stored, err := session.Query(query.Match(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	)))
	if err != nil {
		t.Fatalf("query stored edge: %v", err)
	}
	if rows := collectBindingRows(t, stored.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("contracted virtual delete removed storage edge: %#v", rows)
	}
}

func TestSessionMutate_DeleteIdentityMappedEdgeDeletesStorageEdge(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := query.Node().Bind("a")
	b := query.Node().Bind("b")
	e := query.Edge().From(a).Label("KNOWS").To(b).Bind("e")
	mapped := query.Match(query.Merge(e)).Map(a, b, e)
	result, err := session.Mutate(query.Delete(mapped, false, "e"))
	if err != nil {
		t.Fatalf("delete identity-mapped edge: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1}) {
		t.Fatalf("identity-mapped edge did not retain its storage reference: %#v", result)
	}
}

func TestSessionMutate_DeleteContractedEdgeDeletesExistingStorageEdge(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	merged := query.Node().Label("Person").Value(query.Val("merged"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
		query.Edge().From(merged).Label("KNOWS").To(merged),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := alice.Bind("a")
	b := bob.Bind("b")
	e := query.Edge().From(a).Label("KNOWS").To(b).Bind("e")
	contracted := query.Match(query.Merge(e)).Map(
		query.Contract("a", "b").Into("Person", query.Val("merged")),
	)
	result, err := session.Mutate(query.Delete(contracted, false, "e"))
	if err != nil {
		t.Fatalf("delete contracted storage edge: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1}) {
		t.Fatalf("contracted edge did not resolve to its storage edge: %#v", result)
	}

	remaining, err := session.Query(query.Match(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	)))
	if err != nil {
		t.Fatalf("query original edge: %v", err)
	}
	if rows := collectBindingRows(t, remaining.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("contract deleted the source edge: %#v", rows)
	}
}

func TestSessionMutate_DeleteNodeWithIncidentEdgesFailsWithoutDetach(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	_, err = session.Mutate(query.Delete(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice"))),
		false,
		"person",
	))
	if err == nil {
		t.Fatal("expected non-detach node delete with incident edge to fail")
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)))
	if err != nil {
		t.Fatalf("Query after failed delete: %v", err)
	}
	requireRelationEqual(t, got, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "friend", Kind: query.VarKindNode, Label: "Person"}},
			Rows:   bindingRows(graph.Binding{"friend": graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionMutate_DetachDeleteRemovesNodeAndIncidentEdges(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("bob"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("carol"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).Filter(query.Node().Bind("person").GetValue().Eq(query.Val("bob"))),
		true,
		"person",
	))
	if err != nil {
		t.Fatalf("Mutate detach delete: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 2}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")),
	)))
	if err != nil {
		t.Fatalf("Query after detach delete: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 0 {
		t.Fatalf("expected no edge rows after detach delete, got %#v", rows)
	}
}

func TestSessionMutate_DeleteDeduplicatesNodeTargetsAcrossRows(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("carol"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
		)),
		true,
		"friend",
	))
	if err != nil {
		t.Fatalf("Mutate duplicate target delete: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 2}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}
}

func TestSessionMutate_DeleteDeduplicatesEdgeTargetsAcrossRows(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
		query.Node().Label("Product").Value(query.Val("widget-x")),
		query.Node().Label("Product").Value(query.Val("widget-y")),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")).Bind("edge"),
		)).Join(query.Match(query.Merge(query.Node().Label("Product").Bind("product")))),
		false,
		"edge",
	))
	if err != nil {
		t.Fatalf("Mutate duplicate edge target delete: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}
}

func TestSessionMutate_DeleteMixedTargetsDeletesEdgesBeforeNodes(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")).Bind("edge"),
		)).Filter(query.Node().Bind("from").GetValue().Eq(query.Val("alice"))),
		false,
		"edge",
		"from",
	))
	if err != nil {
		t.Fatalf("Mutate mixed delete: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))))
	if err != nil {
		t.Fatalf("Query after mixed delete: %v", err)
	}
	requireRelationEqual(t, got, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "person", Kind: query.VarKindNode, Label: "Person"}},
			Rows:   bindingRows(graph.Binding{"person": graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionMutate_DeleteEmptySourceWritesNothing(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	result, err := session.Mutate(query.Delete(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))),
		false,
		"person",
	))
	if err != nil {
		t.Fatalf("Mutate delete empty source: %v", err)
	}
	if result != (granitedb.MutationResult{}) {
		t.Fatalf("expected empty source to report no deletions, got %#v", result)
	}
}
