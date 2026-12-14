package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_LeftJoin_PreservesUnmatchedLeftRows(t *testing.T) {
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
	result, err := session.Query(left.LeftJoin(query.Match(rightPattern)))
	if err != nil {
		t.Fatalf("expected left join query to succeed, got %v", err)
	}

	expectedEdge := graph.Edge{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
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
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("knows"): expectedEdge},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("friend"): nil, query.Var("knows"): nil},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("carol")}, query.Var("friend"): nil, query.Var("knows"): nil},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}

func TestSessionQuery_LeftJoin_EmitsOneRowPerCompatibleRightRow(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[0], ids[2]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice")))
	right := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	))
	result, err := session.Query(left.LeftJoin(right))
	if err != nil {
		t.Fatalf("expected left join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(
			query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("alice")},
			query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("carol")}},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}

func TestSessionQuery_LeftJoin_WithEmptyLeftReturnsEmptyRelation(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("missing")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend")))
	result, err := session.Query(left.LeftJoin(right))
	if err != nil {
		t.Fatalf("expected left join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(
			query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("missing")},
			query.Node().Label("Person").Bind("friend"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
		},
	}
	requireRelationEqual(t, result, expected)
}

func TestSessionQuery_LeftJoin_WithEmptyRightPreservesLeftRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))).
		Filter(query.Node().Bind("friend").GetValue().Eq(query.Val("missing")))
	result, err := session.Query(left.LeftJoin(right))
	if err != nil {
		t.Fatalf("expected left join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(
			query.Node().Label("Person").Bind("person"),
			query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("friend"), Value: query.Val("missing")},
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("friend"): nil},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}, query.Var("friend"): nil},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}

func TestSessionQuery_FilterAfterLeftJoinOnOptionalVarFiltersUnmatchedRows(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	right := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	))
	result, err := session.Query(left.LeftJoin(right).Filter(query.Node().Bind("friend").GetValue().Eq(query.Val("bob"))))
	if err != nil {
		t.Fatalf("expected filter after left join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(
			query.Node().Label("Person").Bind("person"),
			query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}, query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	}
	requireRelationEqual(t, result, expected)
}

func TestSessionQuery_AntiJoin_KeepsRowsWithoutCompatibleRightRow(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	right := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")).Bind("knows"),
	))
	result, err := session.Query(left.AntiJoin(right))
	if err != nil {
		t.Fatalf("expected anti join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("carol")}},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}

func TestSessionQuery_AntiJoin_WithEmptyRightPreservesLeftRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	left := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))).
		Filter(query.Node().Bind("friend").GetValue().Eq(query.Val("missing")))
	result, err := session.Query(left.AntiJoin(right))
	if err != nil {
		t.Fatalf("expected anti join query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: query.Merge(query.Node().Label("Person").Bind("person")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}},
				graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}
