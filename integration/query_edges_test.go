package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_MatchSingleBoundEdge_ReturnsNodeAndEdgeBindings(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	expectedPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected bound edge query to succeed, got %v", err)
	}
	expectedEdge := graph.Edge{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")},
				query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("knows"):  expectedEdge,
			}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_MatchSingleConstEdge_ReturnsEmptyBindingRowOnHit(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected const edge query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Rows: bindingRows(graph.Binding{}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 3 {
		t.Fatalf("expected two endpoint lookups plus one edge lookup, got %d calls", store.callCount)
	}
}

func TestSessionQuery_MatchSingleConstEdge_ReturnsEmptyBindingsOnMiss(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	expectedPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected const edge query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern:  expectedPattern,
		Bindings: graph.BindingTable{},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_MatchPattern_CycleAroundKnownValue_FindsBothDiamonds(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store,
		personNode("a"),
		personNode("b"),
		personNode("c"),
		personNode("d"),
		personNode("e"),
		personNode("f"),
	)
	mustAddEdges(t, store,
		knowsEdge(ids[0], ids[1]),
		knowsEdge(ids[1], ids[2]),
		knowsEdge(ids[2], ids[3]),
		knowsEdge(ids[3], ids[0]),
		knowsEdge(ids[4], ids[5]),
		knowsEdge(ids[5], ids[2]),
		knowsEdge(ids[3], ids[4]),
	)
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("d")).Label("KNOWS").To(query.Node().Label("Person").Bind("a")).Bind("da"),
		query.Edge().From(query.Node().Label("Person").Bind("a")).Label("KNOWS").To(query.Node().Label("Person").Bind("b")).Bind("ab"),
		query.Edge().From(query.Node().Label("Person").Bind("b")).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("c"))).Bind("bc"),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("c"))).Label("KNOWS").To(query.Node().Label("Person").Bind("d")).Bind("cd"),
	)
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected cycle query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("d"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("a"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("da"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
				{Name: query.Var("b"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("ab"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
				{Name: query.Var("bc"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
				{Name: query.Var("cd"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(
				graph.Binding{
					query.Var("d"):  graph.Node{Label: "Person", Value: query.Val("d")},
					query.Var("a"):  graph.Node{Label: "Person", Value: query.Val("a")},
					query.Var("da"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("d")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("a")}},
					query.Var("b"):  graph.Node{Label: "Person", Value: query.Val("b")},
					query.Var("ab"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("a")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("b")}},
					query.Var("bc"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("b")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("c")}},
					query.Var("cd"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("c")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("d")}},
				},
				graph.Binding{
					query.Var("d"):  graph.Node{Label: "Person", Value: query.Val("d")},
					query.Var("a"):  graph.Node{Label: "Person", Value: query.Val("e")},
					query.Var("da"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("d")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("e")}},
					query.Var("b"):  graph.Node{Label: "Person", Value: query.Val("f")},
					query.Var("ab"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("e")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("f")}},
					query.Var("bc"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("f")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("c")}},
					query.Var("cd"): graph.Edge{From: graph.Node{Label: query.Label("Person"), Value: query.Val("c")}, Label: query.Label("KNOWS"), To: graph.Node{Label: query.Label("Person"), Value: query.Val("d")}},
				},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
	if store.expandOutCalls+store.expandInCalls == 0 {
		t.Fatalf("expected cycle query to use bound expansion, got %#v", store)
	}
}
