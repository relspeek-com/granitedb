package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"strings"
	"testing"
)

func TestSessionQuery_FilterEq_FiltersMatchedRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	queryPattern := query.Merge(query.Node().Label("Person").Bind("person"))
	expectedPattern := query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("alice")})
	result, err := session.Query(query.Match(queryPattern).Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice"))))
	if err != nil {
		t.Fatalf("expected filter query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_FilterBooleanComposition_FiltersMatchedRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(query.Node().Label("Person").Bind("person"))
	result, err := session.Query(query.Match(expectedPattern).Filter(
		query.All(query.Val(true), query.Any(query.Node().Bind("person").GetValue().Eq(query.Val("alice")), query.Val(false))).Not(),
	))
	if err != nil {
		t.Fatalf("expected boolean filter query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_FilterComparison_FiltersMatchedRows(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, ageNode(20), ageNode(40))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Age", query.TypeInt64)

	expectedPattern := query.Merge(query.Node().Label("Age").Bind("age"))
	result, err := session.Query(query.Match(expectedPattern).Filter(query.Node().Bind("age").GetValue().Gt(query.Val(int64(30)))))
	if err != nil {
		t.Fatalf("expected comparison filter query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("age"), Kind: query.VarKindNode, Label: query.Label("Age")}},
			Rows:   bindingRows(graph.Binding{query.Var("age"): graph.Node{Label: "Age", Value: query.Val(int64(40))}}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_FilterAfterJoin_FiltersJoinedRows(t *testing.T) {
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
	result, err := session.Query(query.Match(expectedPattern).Filter(query.Node().Bind("isolated").GetValue().Eq(query.Node().Bind("to").GetValue())))
	if err != nil {
		t.Fatalf("expected filter-after-join query to succeed, got %v", err)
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
			Rows: bindingRows(graph.Binding{
				query.Var("isolated"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("from"):     graph.Node{Label: "Person", Value: query.Val("alice")},
				query.Var("to"):       graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("knows"):    knows,
			}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 2 {
		t.Fatalf("expected two store calls, got %d", store.callCount)
	}
}

func TestSessionQuery_RejectsFilterPredicateOutsideScopeBeforeStore(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	_, err := session.Query(query.Match(query.Merge(
		query.Node().Label("Person").Bind("person"),
	)).Filter(query.Node().Bind("missing").GetValue().Eq(query.Val("alice"))))
	if err == nil {
		t.Fatal("expected error for filter predicate variable outside input scope")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
	if store.callCount != 0 {
		t.Fatalf("expected no store calls, got %d", store.callCount)
	}
}
