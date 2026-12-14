package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_MatchPattern_TwoEdgesWithSharedNodeVariable_JoinsRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"), personNode("dave"))
	mustAddEdges(t, store,
		knowsEdge(ids[0], ids[1]),
		knowsEdge(ids[1], ids[2]),
		knowsEdge(ids[0], ids[3]),
	)
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows1"),
		query.Edge().From(query.Node().Label("Person").Bind("friend")).Label("KNOWS").To(query.Node().Label("Person").Bind("friendOfFriend")).Bind("knows2"),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected multi-edge query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows1"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
				{Name: query.Var("friendOfFriend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows2"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("person"):         graph.Node{Label: "Person", Value: query.Val("alice")},
				query.Var("friend"):         graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("knows1"):         graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("alice")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("bob")}},
				query.Var("friendOfFriend"): graph.Node{Label: "Person", Value: query.Val("carol")},
				query.Var("knows2"):         graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("bob")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("carol")}},
			}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.scanEdgesCalls != 1 {
		t.Fatalf("expected one generic edge scan, got %d", store.scanEdgesCalls)
	}
	if store.expandOutCalls+store.expandInCalls == 0 {
		t.Fatalf("expected shared-edge join to use bound expansion, got %#v", store)
	}
}

func TestSessionQuery_MatchPattern_DisconnectedNodeAndEdge_CrossJoinsRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(
		query.Node().Label("Person").Bind("isolated"),
		query.Edge().From(query.Node().Label("Person").Bind("from")).Label("KNOWS").To(query.Node().Label("Person").Bind("to")).Bind("knows"),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected disconnected pattern query to succeed, got %v", err)
	}
	knows := graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("alice")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("bob")}}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("isolated"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("from"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("to"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("isolated"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("from"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("to"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("knows"): knows},
				graph.Binding{query.Var("isolated"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("from"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("to"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("knows"): knows},
				graph.Binding{query.Var("isolated"): graph.Node{Label: "Person", Value: query.Val("carol")}, query.Var("from"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("to"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("knows"): knows},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
	if store.callCount != 2 {
		t.Fatalf("expected two store calls, got %d", store.callCount)
	}
}

func TestSessionQuery_ExplicitJoin_NaturalJoinsRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	rightPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	)
	result, err := session.Query(left.Join(query.Match(rightPattern)))
	if err != nil {
		t.Fatalf("expected explicit join query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: query.Merge(
			query.Node().Label("Person").Bind("person"),
			query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")},
				query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("knows"): graph.Edge{
					From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
					Label: query.Label("KNOWS"),
					To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
				},
			}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.scanEdgesCalls != 0 {
		t.Fatalf("expected explicit join to avoid generic edge scans, got %d", store.scanEdgesCalls)
	}
	if store.expandOutCalls+store.expandInCalls == 0 {
		t.Fatalf("expected explicit join to use bound expansion, got %#v", store)
	}
}
