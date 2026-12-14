package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestSessionQuery_RenameNodeBinding_ReturnsRenamedBinding(t *testing.T) {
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
	)).Rename("friend", "colleague"))
	if err != nil {
		t.Fatalf("expected renamed edge query to succeed, got %v", err)
	}

	expectedEdge := graph.Edge{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}
	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Bind("person")).Label("KNOWS").To(query.Node().Label("Person").Bind("colleague")).Bind("knows"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("colleague"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("knows"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("person"):    graph.Node{Label: "Person", Value: query.Val("alice")},
				query.Var("colleague"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("knows"):     expectedEdge,
			}),
		},
	})
}

func TestSessionQuery_RenameEdgeBinding_PreservesEdgeValue(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	result, err := session.Query(query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))).Bind("knows"),
	)).Rename("knows", "relationship"))
	if err != nil {
		t.Fatalf("expected renamed edge binding query to succeed, got %v", err)
	}

	expectedEdge := graph.Edge{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}
	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))).Bind("relationship"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("relationship"), Kind: query.VarKindEdge, Label: query.Label("KNOWS")}},
			Rows:   bindingRows(graph.Binding{query.Var("relationship"): expectedEdge}),
		},
	})
}

func TestSessionQuery_RenamePathBinding_PreservesPathValue(t *testing.T) {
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
	result, err := session.Query(query.Match(query.Merge(pathExpr)).Rename("path", "route"))
	if err != nil {
		t.Fatalf("expected renamed path query to succeed, got %v", err)
	}

	expectedPath := graph.Path{{
		From:  graph.Node{Label: query.Label("Person"), Value: query.Val("alice")},
		Label: query.Label("KNOWS"),
		To:    graph.Node{Label: query.Label("Person"), Value: query.Val("bob")},
	}}
	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("route"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{
				{Name: query.Var("friend"), Kind: query.VarKindNode, Label: query.Label("Person")},
				{Name: query.Var("route"), Kind: query.VarKindPath},
			},
			Rows: bindingRows(graph.Binding{
				query.Var("friend"): graph.Node{Label: "Person", Value: query.Val("bob")},
				query.Var("route"):  expectedPath,
			}),
		},
	})
}

func TestSessionQuery_FilterAfterRename_FiltersOnNewName(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"), personNode("bob"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Rename("person", "knownPerson").
		Filter(query.Node().Bind("knownPerson").GetValue().Eq(query.Val("bob"))))
	if err != nil {
		t.Fatalf("expected filter-after-rename query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{
			Label: query.Label("Person"),
			Bind:  query.Var("knownPerson"),
			Value: query.Val("bob"),
		}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("knownPerson"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("knownPerson"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_JoinAfterRename_UsesRenamedVariable(t *testing.T) {
	store := newCountingStore()
	mustSeedPeopleKnows(t, store, "alice", "bob")
	mustAddNodes(t, store, personNode("carol"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
	)).Rename("friend", "person")
	right := query.Match(query.Merge(query.Node().Label("Person").Bind("person")))
	result, err := session.Query(left.Join(right))
	if err != nil {
		t.Fatalf("expected join-after-rename query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(
			query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("person")),
			query.Node().Label("Person").Bind("person"),
		),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("person"), Kind: query.VarKindNode, Label: query.Label("Person")}},
			Rows:   bindingRows(graph.Binding{query.Var("person"): graph.Node{Label: "Person", Value: query.Val("bob")}}),
		},
	})
}

func TestSessionQuery_RenameEmptyResult_PreservesRenamedSchema(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		Filter(query.Node().Bind("person").GetValue().Eq(query.Val("missing"))).
		Rename("person", "knownPerson"))
	if err != nil {
		t.Fatalf("expected empty renamed query to succeed, got %v", err)
	}

	requireRelationEqual(t, result, graph.Relation{
		Pattern: query.Merge(query.NodeBoundConst{Label: query.Label("Person"), Bind: query.Var("knownPerson"), Value: query.Val("missing")}),
		Bindings: graph.BindingTable{
			Schema: []query.VarDecl{{Name: query.Var("knownPerson"), Kind: query.VarKindNode, Label: query.Label("Person")}},
		},
	})
}
