package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_UnionConcatenatesDisjointRowsLeftFirst(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("b")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Gte(query.Val("b")))
	result, err := session.Query(left.Union(right))
	if err != nil {
		t.Fatalf("expected union query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})
}

func TestSessionQuery_UnionPreservesDuplicateRowsAcrossBranches(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice")))
	result, err := session.Query(left.Union(right))
	if err != nil {
		t.Fatalf("expected union query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("alice")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
			),
		},
	})
}

func TestSessionQuery_UnionPreservesDuplicateRowsWithinBranch(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[2], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)).Project("friend")
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))).
		Filter(query.Node().Bind("friend").GetValue().Lt(query.Val("a")))
	result, err := session.Query(left.Union(right))
	if err != nil {
		t.Fatalf("expected union query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("friend")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}},
				graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})
}

func TestSessionQuery_UnionAfterProjectRenamePreservesLeftSchemaOrder(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	pattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)
	left := query.Match(pattern).Project("friend", "person").Rename("friend", "colleague")
	right := query.Match(pattern).Project("person", "friend").Rename("friend", "colleague")
	result, err := session.Query(left.Union(right))
	if err != nil {
		t.Fatalf("expected union query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Node().Label("Person").Bind("colleague"),
			query.Node().Label("Person").Bind("person"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("colleague"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("colleague"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("colleague"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
			),
		},
	})
}

func TestSessionQuery_UnionHandlesEmptyBranches(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	allPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	emptyPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("a")))

	emptyLeft, err := session.Query(emptyPeople.Union(allPeople))
	if err != nil {
		t.Fatalf("expected empty-left union query to succeed, got %v", err)
	}
	requireRelationEqualIgnoreRowOrder(t, emptyLeft, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})

	emptyRight, err := session.Query(allPeople.Union(emptyPeople))
	if err != nil {
		t.Fatalf("expected empty-right union query to succeed, got %v", err)
	}
	requireRelationEqualIgnoreRowOrder(t, emptyRight, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})
}

func TestSessionQuery_DiffRemovesRightRowsFromLeft(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("d")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Gte(query.Val("b")))
	result, err := session.Query(left.Diff(right))
	if err != nil {
		t.Fatalf("expected diff query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}}),
		},
	})
}

func TestSessionQuery_DiffRemovesOneMatchingDuplicatePerRightRow(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[2], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)).Project("friend")
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))).
		Filter(query.Node().Bind("friend").GetValue().Eq(query.Val("bob")))
	result, err := session.Query(left.Diff(right))
	if err != nil {
		t.Fatalf("expected diff query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("friend")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_DiffHandlesEmptyBranches(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	allPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	emptyPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("a")))

	emptyLeft, err := session.Query(emptyPeople.Diff(allPeople))
	if err != nil {
		t.Fatalf("expected empty-left diff query to succeed, got %v", err)
	}
	requireRelationEqual(t, emptyLeft, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
		},
	})

	emptyRight, err := session.Query(allPeople.Diff(emptyPeople))
	if err != nil {
		t.Fatalf("expected empty-right diff query to succeed, got %v", err)
	}
	requireRelationEqualIgnoreRowOrder(t, emptyRight, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	})
}

func TestSessionQuery_IntersectKeepsRowsPresentOnBothSides(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("d")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Gte(query.Val("b")))
	result, err := session.Query(left.Intersect(right))
	if err != nil {
		t.Fatalf("expected intersect query to succeed, got %v", err)
	}

	requireRelationEqualIgnoreRowOrder(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("carol")}},
			),
		},
	})
}

func TestSessionQuery_IntersectKeepsMinimumDuplicateMultiplicity(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[2], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)).Project("friend")
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))).
		Filter(query.Node().Bind("friend").GetValue().Eq(query.Val("bob")))
	result, err := session.Query(left.Intersect(right))
	if err != nil {
		t.Fatalf("expected intersect query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("friend")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_IntersectHandlesEmptyBranches(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	allPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	emptyPeople := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lt(query.Val("a")))

	emptyLeft, err := session.Query(emptyPeople.Intersect(allPeople))
	if err != nil {
		t.Fatalf("expected empty-left intersect query to succeed, got %v", err)
	}
	requireRelationEqual(t, emptyLeft, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
		},
	})

	emptyRight, err := session.Query(allPeople.Intersect(emptyPeople))
	if err != nil {
		t.Fatalf("expected empty-right intersect query to succeed, got %v", err)
	}
	requireRelationEqual(t, emptyRight, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
		},
	})
}
