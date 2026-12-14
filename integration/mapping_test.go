package integration_test

import (
	"testing"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
)

func mapTestSession(t *testing.T) *granitedb.Session {
	t.Helper()
	s := granitedb.NewSession(memstore.New())
	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Mutate(query.Insert(query.Merge(query.Node().Label("Person").Value(query.Val("bob")), query.Node().Label("Person").Value(query.Val("carol"))))); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMapCreatesVirtualNodesAndPreservesMultiplicity(t *testing.T) {
	s := mapTestSession(t)
	q := query.Match(query.Merge(query.Node().Label("Person").Bind("p"))).Map(query.Node().Bind("p").WithLabel("Virtual").WithValue(query.Val("alice")))
	result, err := s.Query(q.Filter(query.Node().Bind("p").GetValue().Eq(query.Val("alice"))))
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 2 {
		t.Fatalf("rows: %#v", rows)
	}
	for _, row := range rows {
		if row["p"] != (graph.Node{Label: "Virtual", Value: query.Val("alice")}) {
			t.Fatalf("row: %#v", row)
		}
	}
	result, err = s.Query(q.Distinct())
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("distinct: %#v", rows)
	}
	schema, err := s.Schema()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := schema.NodeLabels["Virtual"]; ok {
		t.Fatal("Map registered a label")
	}
	if _, err = s.Mutate(query.InsertFrom(q)); err == nil {
		t.Fatal("unregistered output accepted by InsertFrom")
	}
	if err = s.RegisterNodeLabel("Virtual", query.TypeString); err != nil {
		t.Fatal(err)
	}
	mutation, err := s.Mutate(query.InsertFrom(q))
	if err != nil {
		t.Fatal(err)
	}
	if mutation.NodesCreated != 1 {
		t.Fatalf("mutation: %#v", mutation)
	}
}

func TestMapInfersValueTypeAcrossVirtualLabel(t *testing.T) {
	s := mapTestSession(t)
	q := query.Match(query.Merge(query.Node().Label("Person").Bind("p"))).Map(query.Node().Bind("p").WithLabel("Virtual")).Filter(query.Node().Bind("p").GetValue().Eq(query.Val("bob")))
	result, err := s.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("rows: %#v", rows)
	}
}

func TestMapRejectsConflictingLabelTypes(t *testing.T) {
	s := mapTestSession(t)
	_, err := s.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("p"))).Map(query.Merge(query.Node().Label("Mixed").Value(query.Val("string"))), query.Node().Bind("p").WithLabel("Mixed").WithValue(query.Val(int64(1)))))
	if err == nil {
		t.Fatal("mixed label types accepted")
	}
}

func TestInsertFromValidatesAllMappedValuesBeforeWriting(t *testing.T) {
	s := mapTestSession(t)
	q := query.Match(query.Merge(query.Node().Label("Person").Bind("p"))).Map(query.Node().Bind("p").WithValue(query.Val(int64(1))))
	if _, err := s.Mutate(query.InsertFrom(q)); err == nil {
		t.Fatal("incompatible stored type accepted")
	}
	result, err := s.Query(query.Match(query.Merge(query.Node().Label("Person").Bind("p"))))
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 2 {
		t.Fatalf("storage changed: %#v", rows)
	}
}

func TestMapContractDoesNotRedirectUncontractedVirtualEndpoint(t *testing.T) {
	s := granitedb.NewSession(memstore.New())
	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatal(err)
	}
	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := s.Mutate(query.Insert(query.Merge(query.Edge().From(alice).Label("KNOWS").To(bob)))); err != nil {
		t.Fatal(err)
	}

	a := query.Node().Bind("a")
	b := query.Node().Bind("b")
	e := query.Edge().Bind("e")
	firstMap := query.Match(e.From(a).Label("KNOWS").To(b)).Map(
		a.WithValue(query.Val("virtual-a")),
		b.WithValue(query.Val("virtual-b")),
		e.WithFrom(a.WithValue(query.Val("virtual-a"))).WithTo(b.WithValue(query.Val("virtual-c"))),
	)
	result, err := s.Query(firstMap.Map(query.Contract("a", "b").Into("Person", query.Val("merged"))))
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 1 {
		t.Fatalf("rows: %#v", rows)
	}
	if edge := rows[0]["e"]; edge != (graph.Edge{
		From:  graph.Node{Label: "Person", Value: query.Val("merged")},
		Label: "KNOWS",
		To:    graph.Node{Label: "Person", Value: query.Val("virtual-c")},
	}) {
		t.Fatalf("contract redirected unrelated virtual endpoint: %#v", edge)
	}
}

func TestMapContractRedirectsMappedEdgeAfterJoinPrefersPhysicalNodes(t *testing.T) {
	s := granitedb.NewSession(memstore.New())
	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatal(err)
	}

	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	if _, err := s.Mutate(query.Insert(query.Merge(
		query.Edge().From(alice).Label("KNOWS").To(bob),
	))); err != nil {
		t.Fatal(err)
	}

	a := query.Node().Bind("a")
	b := query.Node().Bind("b")
	e := query.Edge().Bind("e")
	mappedEdge := query.Match(e.From(a).Label("KNOWS").To(b)).Map(a, b, e)
	physicalNodes := query.Match(query.Merge(
		query.Node().Label("Person").Bind("a"),
		query.Node().Label("Person").Bind("b"),
	))

	result, err := s.Query(mappedEdge.Join(physicalNodes).Map(
		query.Contract("a", "b").Into("Person", query.Val("merged")),
	))
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 1 {
		t.Fatalf("rows: %#v", rows)
	}
	want := graph.Edge{
		From:  graph.Node{Label: "Person", Value: query.Val("merged")},
		Label: "KNOWS",
		To:    graph.Node{Label: "Person", Value: query.Val("merged")},
	}
	if got := rows[0]["e"]; got != want {
		t.Fatalf("contract did not redirect mapped edge after join: got %#v, want %#v", got, want)
	}
}

func TestMapContractRejectsConflictingTargetsForOneNode(t *testing.T) {
	s := granitedb.NewSession(memstore.New())
	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatal(err)
	}
	loop := query.Node().Label("Person").Value(query.Val("loop"))
	if _, err := s.Mutate(query.Insert(query.Merge(query.Edge().From(loop).Label("KNOWS").To(loop)))); err != nil {
		t.Fatal(err)
	}

	a := query.Node().Bind("a")
	b := query.Node().Bind("b")
	_, err := s.Query(query.Match(query.Edge().From(a).Label("KNOWS").To(b)).Map(
		query.Contract("a").Into("Person", query.Val("first")),
		query.Contract("b").Into("Person", query.Val("second")),
	))
	if err == nil {
		t.Fatal("contract accepted conflicting targets for one node")
	}
}
