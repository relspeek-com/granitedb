package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_ProjectNodeFromEdge_ReturnsProjectedBinding(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	result, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend"))
	if err != nil {
		t.Fatalf("expected projected edge query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("friend")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_ProjectMultipleVars_UsesRequestedSchemaOrder(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	result, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person"))
	if err != nil {
		t.Fatalf("expected projected edge query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Node().Label("Person").Bind("friend"),
			query.Node().Label("Person").Bind("person"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")},
			}),
		},
	})
}

func TestSessionQuery_ProjectEdgeBindingWithoutEndpoints(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	result, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("knows"))
	if err != nil {
		t.Fatalf("expected projected edge query to succeed, got %v", err)
	}

	expectedEdge := graph.Edge{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}
	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node()).Label("KNOWS").To(query.Node()).Bind("knows"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("knows"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")}},
			Rows:   bindingRows(graph.Binding{query.Var("knows"): expectedEdge}),
		},
	})
}

func TestSessionQuery_ProjectPathBindingWithoutEndpoint(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	pathExpr := query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("path")
	result, err := session.Query(query.Match(query.Merge(pathExpr)).Project("path"))
	if err != nil {
		t.Fatalf("expected projected path query to succeed, got %v", err)
	}

	expectedPath := graph.Path{{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}}
	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node()).Via(query.Plus(query.Step("KNOWS"))).Bind("path"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("path"), Kind: query.VarKindPath}},
			Rows:   bindingRows(graph.Binding{query.Var("path"): expectedPath}),
		},
	})
}

func TestSessionQuery_ProjectAfterFilter_ReturnsProjectedFilteredRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice"))).
		Project("person"))
	if err != nil {
		t.Fatalf("expected project-after-filter query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("alice")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}}),
		},
	})
}

func TestSessionQuery_FilterAfterProject_FiltersProjectedRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Project("person").
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("bob"))))
	if err != nil {
		t.Fatalf("expected filter-after-project query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("bob")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_ProjectEmptyResult_PreservesProjectedSchema(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("missing"))).
		Project("person"))
	if err != nil {
		t.Fatalf("expected empty projected query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("missing")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
		},
	})
}
