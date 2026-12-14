package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func TestEntityFieldsPreserveNodeIdentity(t *testing.T) {
	s := granitedb.NewSession(memstore.New())
	for _, label := range []string{"Person", "Account"} {
		if err := s.RegisterNodeLabel(label, query.TypeString); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Mutate(query.Insert(query.Merge(query.Node().Label(label).Value(query.Val("alice"))))); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Mutate(query.Insert(query.Merge(query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Account").Value(query.Val("alice")))))); err != nil {
		t.Fatal(err)
	}
	q := query.Match(query.Merge(query.Edge().From(query.Node().Label("Person").Bind("p")).Label("KNOWS").To(query.Node().Label("Account").Bind("a")).Bind("e"))).Filter(query.All(
		query.Edge().Bind("e").GetFrom().GetLabel().Eq(query.Val("Person")),
		query.Edge().Bind("e").GetTo().GetLabel().Eq(query.Val("Account")),
		query.Edge().Bind("e").GetLabel().Eq(query.Val("KNOWS")),
		query.Node().Bind("p").Neq(query.Node().Bind("a")),
	))
	result, err := s.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 1 {
		t.Fatalf("rows: %#v", rows)
	}
	if got := rows[0]["p"]; got != (graph.Node{Label: "Person", Value: query.Val("alice")}) {
		t.Fatalf("node: %#v", got)
	}
}
