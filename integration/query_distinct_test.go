package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_DistinctAfterProjectCollapsesDuplicateNodeRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[2], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	result, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)).Project("friend").Distinct())
	if err != nil {
		t.Fatalf("expected distinct projected query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("friend")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_DistinctAfterUnionCollapsesDuplicateRowsLeftFirst(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Lte(query.Val("bob")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Gte(query.Val("bob")))
	result, err := session.Query(left.Union(right).Distinct())
	if err != nil {
		t.Fatalf("expected distinct union query to succeed, got %v", err)
	}

	requireRelationEqualIgnoreRowOrder(t, result, graph.Relation{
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

func TestSessionQuery_DistinctCollapsesDuplicatePathRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	session.RegisterEdgeLabel("KNOWS")

	pathExpr := query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("path")
	base := query.Match(query.Merge(pathExpr)).Project("path")
	result, err := session.Query(base.Union(base).Distinct())
	if err != nil {
		t.Fatalf("expected distinct path query to succeed, got %v", err)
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

func TestSessionQuery_DistinctCollapsesDuplicateEmptySchemaRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	base := query.Match(query.Merge(query.Node().Label("Person").Value(query.Val("alice"))))
	result, err := session.Query(base.Union(base).Distinct())
	if err != nil {
		t.Fatalf("expected distinct empty-schema query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Value(query.Val("alice"))),
		Bindings: graph.BindingTable{
			Schema: nil,
			Rows:   bindingRows(graph.Binding{}),
		},
	})
}
