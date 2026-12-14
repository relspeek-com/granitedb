package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_PathFromConstNode_ReturnsEndpointAndPathBindings(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store,
		personNode("alice"),
		personNode("bob"),
		personNode("carol"),
		personNode("dave"),
	)
	mustAddEdges(t, store,
		knowsEdge(ids[0], ids[1]),
		knowsEdge(ids[1], ids[2]),
		knowsEdge(ids[0], ids[3]),
	)
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	expectedPattern := query.Merge(
		query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("path"),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected path query to succeed, got %v", err)
	}

	alice := graph.Node{Label: query.Label("Person"), Value: query.Val("alice")}
	bob := graph.Node{Label: query.Label("Person"), Value: query.Val("bob")}
	carol := graph.Node{Label: query.Label("Person"), Value: query.Val("carol")}
	dave := graph.Node{Label: query.Label("Person"), Value: query.Val("dave")}
	aliceBob := graph.Edge{From: alice, Label: query.Label("KNOWS"), To: bob}
	bobCarol := graph.Edge{From: bob, Label: query.Label("KNOWS"), To: carol}
	aliceDave := graph.Edge{From: alice, Label: query.Label("KNOWS"), To: dave}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("path"), Kind: query.VarKindPath},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("path"): graph.Path{aliceBob}},
				graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("carol")}, query.Var("path"): graph.Path{aliceBob, bobCarol}},
				graph.Binding{query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("dave")}, query.Var("path"): graph.Path{aliceDave}},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
	if store.expandOutCalls == 0 {
		t.Fatalf("expected path query to expand outward from the constant start, got %#v", store)
	}
}

func TestSessionQuery_PathJoin_UsesBoundPathExpansion(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store,
		knowsEdge(ids[0], ids[1]),
		knowsEdge(ids[1], ids[2]),
	)
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice")))
	right := query.Match(query.Merge(
		query.Path().From(query.Node().Label("Person").Bind("person")).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("path"),
	))

	result, err := session.Query(left.Join(right))
	if err != nil {
		t.Fatalf("expected path join query to succeed, got %v", err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 2 {
		t.Fatalf("expected two reachable friends from alice, got %#v", rows)
	}
	if store.scanNodesCalls != 0 {
		t.Fatalf("expected rewritten start binding to avoid node scans, got %d", store.scanNodesCalls)
	}
	if store.expandOutCalls == 0 {
		t.Fatalf("expected path join to use bound outward expansion, got %#v", store)
	}
}
