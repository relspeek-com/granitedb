package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"strings"
	"testing"
)

func TestSessionQuery_RejectsUnknownLabelBeforeStore(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)

	_, err := session.Query(query.Match(query.Merge(
		query.Node().Label("Unknown").Bind("x"),
	)))
	if err == nil {
		t.Fatal("expected error for unregistered label")
	}
	if !strings.Contains(err.Error(), "Unknown") {
		t.Fatalf("expected error to mention offending label, got %q", err)
	}
	if store.callCount != 0 {
		t.Fatalf("expected no store calls, got %d", store.callCount)
	}
}

func TestSessionQuery_RejectsLiteralTypeMismatchBeforeStore(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	_, err := session.Query(query.Match(query.Merge(
		query.Node().Label("Person").Value(query.Val(int64(1))),
	)))
	if err == nil {
		t.Fatal("expected error for mismatched literal type")
	}
	if !strings.Contains(err.Error(), "Person") || !strings.Contains(err.Error(), "string") || !strings.Contains(err.Error(), "int64") {
		t.Fatalf("expected descriptive type mismatch error, got %q", err)
	}
	if store.callCount != 0 {
		t.Fatalf("expected no store calls, got %d", store.callCount)
	}
}

func TestSessionQuery_MatchSingleBoundNode_ReturnsValueBinding(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(query.Node().Label("Person").Bind("person"))
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected bound node query to succeed, got %v", err)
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

func TestSessionQuery_MatchSingleConstNode_ReturnsEmptyBindingRowOnHit(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(query.Node().Label("Person").Value(query.Val("alice")))
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected const node query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: expectedPattern,
		Bindings: graph.BindingTable{
			Rows: bindingRows(graph.Binding{}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.callCount != 1 {
		t.Fatalf("expected one store call, got %d", store.callCount)
	}
}

func TestSessionQuery_MatchSingleConstNode_ReturnsEmptyBindingsOnMiss(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	expectedPattern := query.Merge(query.Node().Label("Person").Value(query.Val("alice")))
	result, err := session.Query(query.Match(expectedPattern))
	if err != nil {
		t.Fatalf("expected const node query to succeed, got %v", err)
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

func TestSessionQuery_WildcardValueNodeComposedWithAnotherMatch(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	pattern := query.Merge(
		query.Node().Value(query.Val("alice")).Bind("anyLabel"),
		query.Node().Label("Person").Bind("person"),
	)
	result, err := session.Query(query.Match(pattern))
	if err != nil {
		t.Fatalf("expected composed wildcard-value query to succeed, got %v", err)
	}

	expected := graph.Relation{
		Pattern: pattern,
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("anyLabel"), Kind: query.VarKindNode},
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
			},
			Rows: bindingRows(
				graph.Binding{
					query.Var("anyLabel"): graph.Node{Label: "Person", Value: query.Val("alice")},
					query.Var("person"):   graph.Node{Label: "Person", Value: query.Val("alice")},
				},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
}

func TestSessionQuery_BoundNodeEqualityPredicate_UsesLookupAndPreservesBinding(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	q := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("alice")))

	result, err := session.Query(q)
	if err != nil {
		t.Fatalf("expected bound node equality query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("person"), Value: query.Val("alice")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("alice")}}),
		},
	}
	requireRelationEqual(t, result, expected)
	if store.lookupNodeCalls != 1 {
		t.Fatalf("expected one node lookup call, got %d", store.lookupNodeCalls)
	}
	if store.scanNodesCalls != 0 {
		t.Fatalf("expected no node scan calls, got %d", store.scanNodesCalls)
	}
}

func TestSessionQuery_BoundNodeRangePredicate_UsesRangeLookupAndPreservesBinding(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, ageNode(18), ageNode(31), ageNode(42))
	store.resetCallCount()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Age", query.TypeInt64)

	q := query.Match(query.Merge(query.Node().Label("Age").Bind("age"))).
		Filter(query.Node().Bind("age").GetValue().Gt(query.Val(int64(30))))

	result, err := session.Query(q)
	if err != nil {
		t.Fatalf("expected bound node range query to succeed, got %v", err)
	}
	expected := graph.Relation{
		Pattern: query.Merge(query.Node().Label("Age").Bind("age")),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("age"), Kind: query.VarKindNode, Label: query.Label("Age")}},
			Rows: bindingRows(
				graph.Binding{query.Var("age"): graph.Node{Label: "Age", Value: query.Val(int64(31))}},
				graph.Binding{query.Var("age"): graph.Node{Label: "Age", Value: query.Val(int64(42))}},
			),
		},
	}
	requireRelationEqualIgnoreRowOrder(t, result, expected)
	if store.rangeNodesCalls != 1 {
		t.Fatalf("expected one node range call, got %d", store.rangeNodesCalls)
	}
	if store.scanNodesCalls != 0 {
		t.Fatalf("expected no node scan calls, got %d", store.scanNodesCalls)
	}
	if store.lookupNodeCalls != 0 {
		t.Fatalf("expected no exact node lookup calls, got %d", store.lookupNodeCalls)
	}
}
