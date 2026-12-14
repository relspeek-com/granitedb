package integration_test

import (
	"testing"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
)

func registerMutationTestSchema(t *testing.T, session *granitedb.Session) {
	t.Helper()

	for _, label := range []struct {
		name      query.Label
		valueType query.ValueType
	}{
		{name: "Person", valueType: query.TypeString},
		{name: "Product", valueType: query.TypeString},
	} {
		if err := session.RegisterNodeLabel(label.name, label.valueType); err != nil {
			t.Fatalf("RegisterNodeLabel(%s): %v", label.name, err)
		}
	}
	for _, label := range []query.Label{"KNOWS", "RECOMMENDED"} {
		if err := session.RegisterEdgeLabel(label); err != nil {
			t.Fatalf("RegisterEdgeLabel(%s): %v", label, err)
		}
	}
}

func TestSessionMutate_RewriteDeletesLHSOnlyNodeAndPreservesBoundEdge(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	carol := query.Node().Label("Person").Value(query.Val("carol"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
		query.Edge().From(alice).Label("RECOMMENDED").To(carol),
		query.Edge().From(bob).Label("RECOMMENDED").To(carol),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := query.Node().Label("Person").Bind("a")
	b := query.Node().Label("Person").Bind("b")
	c := query.Node().Label("Person").Bind("c")
	carried := query.Edge().Bind("carried")
	result, err := session.Mutate(query.Rewrite(
		query.Merge(
			query.Edge().From(a).Label("KNOWS").To(b),
			carried.From(a).Label("RECOMMENDED").To(c),
		),
		query.Merge(a, carried),
	))
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 2}) {
		t.Fatalf("unexpected rewrite result: %#v", result)
	}

	remaining, err := session.Query(query.Match(query.Merge(
		query.Edge().From(alice).Label("RECOMMENDED").To(carol),
	)))
	if err != nil {
		t.Fatalf("query carried edge: %v", err)
	}
	if rows := collectBindingRows(t, remaining.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected carried edge to remain, got %#v", rows)
	}

	deleted, err := session.Query(query.Match(query.Merge(bob)))
	if err != nil {
		t.Fatalf("query deleted node: %v", err)
	}
	if rows := collectBindingRows(t, deleted.Bindings.Rows); len(rows) != 0 {
		t.Fatalf("expected lhs-only node to be deleted, got %#v", rows)
	}
}

func TestSessionMutate_RewriteReplacesEdgeBetweenAnchors(t *testing.T) {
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
	result, err := session.Mutate(query.Rewrite(
		query.Merge(query.Edge().From(a).Label("KNOWS").To(b)),
		query.Merge(query.Edge().From(a).Label("RECOMMENDED").To(b)),
	))
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if result != (granitedb.MutationResult{EdgesDeleted: 1, EdgesCreated: 1}) {
		t.Fatalf("unexpected rewrite result: %#v", result)
	}

	rewritten, err := session.Query(query.Match(query.Merge(
		query.Edge().From(alice).Label("RECOMMENDED").To(bob),
	)))
	if err != nil {
		t.Fatalf("query rewritten edge: %v", err)
	}
	if rows := collectBindingRows(t, rewritten.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected replacement edge, got %#v", rows)
	}
}

func TestSessionMutate_RewritePatchesBoundNodeAndPreservesExternalEdges(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)
	if err := session.RegisterNodeLabel("User", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(User): %v", err)
	}

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	p := query.Node().Label("Person").Value(query.Val("alice")).Bind("p")
	result, err := session.Mutate(query.Rewrite(query.Merge(p), query.Node().Bind("p").WithLabel("User")))
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if result != (granitedb.MutationResult{}) {
		t.Fatalf("expected patch-only result, got %#v", result)
	}

	updated := query.Node().Label("User").Value(query.Val("alice"))
	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(updated).Label("KNOWS").To(bob),
	)))
	if err != nil {
		t.Fatalf("query patched edge: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected external edge to survive patch, got %#v", rows)
	}
}

func TestSessionMutate_RewriteMergesWhenPatchedIdentityExists(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)
	if err := session.RegisterNodeLabel("User", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(User): %v", err)
	}

	personAlice := query.Node().Label("Person").Value(query.Val("alice"))
	userAlice := query.Node().Label("User").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		userAlice,
		query.Edge().From(personAlice).Label("KNOWS").To(bob),
		query.Edge().From(bob).Label("KNOWS").To(personAlice),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	p := query.Node().Label("Person").Value(query.Val("alice")).Bind("p")
	result, err := session.Mutate(query.Rewrite(query.Merge(p), query.Node().Bind("p").WithLabel("User")))
	if err != nil {
		t.Fatalf("rewrite merge: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 2, EdgesCreated: 2}) {
		t.Fatalf("unexpected merge result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(userAlice).Label("KNOWS").To(bob),
		query.Edge().From(bob).Label("KNOWS").To(userAlice),
	)))
	if err != nil {
		t.Fatalf("query rewired edges: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected both edges to be rewired, got %#v", rows)
	}
}

func TestSessionMutate_RewriteSwapsNodeIdentitiesAndRedirectsExternalEdges(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	a := query.Node().Label("Person").Value(query.Val("a"))
	b := query.Node().Label("Person").Value(query.Val("b"))
	c := query.Node().Label("Person").Value(query.Val("c"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(a).Label("KNOWS").To(b),
		query.Edge().From(c).Label("RECOMMENDED").To(a),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	matchedA := query.Node().Label("Person").Value(query.Val("a")).Bind("a")
	matchedB := query.Node().Label("Person").Value(query.Val("b")).Bind("b")
	if _, err := session.Mutate(query.Rewrite(
		query.Merge(query.Edge().From(matchedA).Label("KNOWS").To(matchedB)),
		query.Node().Bind("a").WithValue(query.Val("b")),
		query.Node().Bind("b").WithValue(query.Val("a")),
	)); err != nil {
		t.Fatalf("rewrite identity swap: %v", err)
	}

	redirected, err := session.Query(query.Match(query.Merge(
		query.Edge().From(c).Label("RECOMMENDED").To(b),
	)))
	if err != nil {
		t.Fatalf("query redirected external edge: %v", err)
	}
	if rows := collectBindingRows(t, redirected.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected external edge to follow a's new identity b, got %#v", rows)
	}
}

func TestSessionQuery_MapContractBuildsVirtualContractedGraph(t *testing.T) {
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
	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(a).Label("KNOWS").To(b),
	)).Map(query.Contract("a", "b").Into("Person", query.Val("merged"))))
	if err != nil {
		t.Fatalf("virtual contract: %v", err)
	}

	merged := query.Node().Label("Person").Value(query.Val("merged"))
	requireRelationEqual(t, got, graph.Relation{
		Pattern: query.Merge(
			merged,
			query.Edge().From(merged).Label("KNOWS").To(merged),
		),
		Bindings: graph.BindingTable{Rows: bindingRows(graph.Binding{})},
	})
}

func TestSessionMutate_RewriteContractCollapsesNodesAndRedirectsEdges(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	carol := query.Node().Label("Person").Value(query.Val("carol"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
		query.Edge().From(carol).Label("KNOWS").To(alice),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := query.Node().Label("Person").Value(query.Val("alice")).Bind("a")
	b := query.Node().Label("Person").Value(query.Val("bob")).Bind("b")
	result, err := session.Mutate(query.Rewrite(
		query.Merge(query.Edge().From(a).Label("KNOWS").To(b)),
		query.Contract("a", "b").Into("Person", query.Val("merged")),
	))
	if err != nil {
		t.Fatalf("rewrite contract: %v", err)
	}
	if result != (granitedb.MutationResult{NodesDeleted: 1, EdgesDeleted: 1, EdgesCreated: 1}) {
		t.Fatalf("unexpected contract result: %#v", result)
	}

	merged := query.Node().Label("Person").Value(query.Val("merged"))
	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(merged).Label("KNOWS").To(merged),
		query.Edge().From(carol).Label("KNOWS").To(merged),
	)))
	if err != nil {
		t.Fatalf("query contracted graph: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected contracted loop and redirected external edge, got %#v", rows)
	}
}

func TestSessionMutate_RewriteContractTransformsBoundEdgeBeforeMaterializingRHS(t *testing.T) {
	session := granitedb.NewSession(newCountingStore())
	registerMutationTestSchema(t, session)

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	carol := query.Node().Label("Person").Value(query.Val("carol"))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(carol),
	))); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	a := query.Node().Label("Person").Value(query.Val("alice")).Bind("a")
	c := query.Node().Label("Person").Value(query.Val("carol")).Bind("c")
	boundEdge := query.Edge().From(a).Label("KNOWS").To(c).Bind("e")
	if _, err := session.Mutate(query.Rewrite(
		query.Merge(boundEdge),
		query.Contract("a", "c").Into("Person", query.Val("merged")),
	)); err != nil {
		t.Fatalf("rewrite contract with bound edge: %v", err)
	}

	merged := query.Node().Label("Person").Value(query.Val("merged"))
	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(merged).Label("KNOWS").To(merged),
	)))
	if err != nil {
		t.Fatalf("query contracted loop: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("expected only the contracted loop, got %#v", rows)
	}

	remaining, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))))
	if err != nil {
		t.Fatalf("query remaining nodes: %v", err)
	}
	requireRelationEqual(t, remaining, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "person", Kind: query.VarKindNode, Label: "Person"}},
			Rows: bindingRows(graph.Binding{
				"person": graph.Node{Label: "Person", Value: query.Val("merged")},
			}),
		},
	})
}

func TestSessionMutate_InsertCreatesConcretePattern(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	result, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("Mutate insert: %v", err)
	}
	if result != (granitedb.MutationResult{NodesCreated: 2, EdgesCreated: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)))
	if err != nil {
		t.Fatalf("Query inserted pattern: %v", err)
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

func TestSessionMutate_InsertDeduplicatesExistingPattern(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	mutation := query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	))
	if _, err := session.Mutate(mutation); err != nil {
		t.Fatalf("initial insert: %v", err)
	}
	result, err := session.Mutate(mutation)
	if err != nil {
		t.Fatalf("duplicate insert: %v", err)
	}
	if result != (granitedb.MutationResult{}) {
		t.Fatalf("expected duplicate insert to report no creations, got %#v", result)
	}
}

func TestSessionMutate_InsertFromCreatesPatternForEachSourceRow(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("carol"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.InsertFrom(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
		)),
		query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
		),
	))
	if err != nil {
		t.Fatalf("Mutate insert-from: %v", err)
	}
	if result != (granitedb.MutationResult{NodesCreated: 1, EdgesCreated: 2}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
	)))
	if err != nil {
		t.Fatalf("Query insert-from result: %v", err)
	}
	requireRelationEqualIgnoreRowOrder(t, got, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "friend", Kind: query.VarKindNode, Label: "Person"}},
			Rows: bindingRows(
				graph.Binding{"friend": graph.Node{Label: "Person", Value: query.Val("bob")}},
				graph.Binding{"friend": graph.Node{Label: "Person", Value: query.Val("carol")}},
			),
		},
	})
}

func TestSessionMutate_InsertFromProjectedSourceCreatesPattern(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	result, err := session.Mutate(query.InsertFrom(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
		)).Project("friend"),
		query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
		),
	))
	if err != nil {
		t.Fatalf("Mutate insert-from projected source: %v", err)
	}
	if result != (granitedb.MutationResult{NodesCreated: 1, EdgesCreated: 1}) {
		t.Fatalf("unexpected mutation result: %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
	)))
	if err != nil {
		t.Fatalf("Query insert-from projected result: %v", err)
	}
	requireRelationEqual(t, got, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("RECOMMENDED").To(query.Node().Label("Product").Value(query.Val("widget-x"))),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: "friend", Kind: query.VarKindNode, Label: "Person"}},
			Rows:   bindingRows(graph.Binding{"friend": graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionMutate_InsertFromEmptySourceWritesNothing(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	result, err := session.Mutate(query.InsertFrom(
		query.Match(query.Merge(query.Node().Label("Person").Value(query.Val("missing")))),
		query.Merge(query.Node().Label("Product").Value(query.Val("widget-x"))),
	))
	if err != nil {
		t.Fatalf("Mutate insert-from empty source: %v", err)
	}
	if result != (granitedb.MutationResult{}) {
		t.Fatalf("expected empty source to report no creations, got %#v", result)
	}

	got, err := session.Query(query.Match(query.Merge(query.Node().Label("Product").Value(query.Val("widget-x")))))
	if err != nil {
		t.Fatalf("Query product after empty insert-from: %v", err)
	}
	if rows := collectBindingRows(t, got.Bindings.Rows); len(rows) != 0 {
		t.Fatalf("expected no product row after empty insert-from, got %#v", rows)
	}
}

func TestSessionMutate_InsertFromMappedSource(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.InsertFrom(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
			Map(query.Merge(query.Node().Label("Person").Bind("person"))),
		query.Merge(query.Node().Label("Person").Bind("person")),
	))
	if err != nil {
		t.Fatalf("mapped source: %v", err)
	}

}

func TestSessionMutate_RejectsInvalidInsertBeforeStoreWrite(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	registerMutationTestSchema(t, session)

	_, err := session.Mutate(query.Insert(query.Merge(query.Node().Label("Unknown").Value(query.Val("alice")))))
	if err == nil {
		t.Fatal("expected invalid insert to fail")
	}
	if store.callCount != 0 {
		t.Fatalf("expected no write calls after invalid insert, got %d", store.callCount)
	}
}
