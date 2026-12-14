package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"testing"
)

func fluentSession(t *testing.T) *granitedb.Session {
	t.Helper()
	s := granitedb.NewSession(memstore.New())
	for _, label := range []string{"Person", "Account"} {
		if err := s.RegisterNodeLabel(label, query.TypeString); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RegisterNodeLabel("Age", query.TypeInt64); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterEdgeLabel("OWNS"); err != nil {
		t.Fatal(err)
	}
	alice := query.Node().Label("Person").Value(query.Val("alice"))
	bob := query.Node().Label("Person").Value(query.Val("bob"))
	account := query.Node().Label("Account").Value(query.Val("alice"))
	_, err := s.Mutate(query.Insert(query.Merge(alice, bob, account, query.Node().Label("Age").Value(query.Val(int64(30))), query.Edge().From(alice).To(bob).Label("KNOWS"), query.Edge().From(bob).To(account).Label("OWNS"))))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFluentPartialPatterns(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	e := query.Edge().Bind("e")
	cases := []struct {
		name  string
		q     query.Query
		count int
	}{
		{"all nodes", query.Match(p), 4},
		{"anonymous nodes", query.Match(query.Node()), 4},
		{"label only", query.Match(query.Node().Label("Person")), 2},
		{"value across labels", query.Match(p.Value(query.Val("alice"))), 2},
		{"anonymous value", query.Match(query.Node().Value(query.Val("alice"))), 2},
		{"constant binding", query.Match(p.Value(query.Val("alice")).Label("Person")), 1},
		{"all edges", query.Match(e), 2},
		{"edge label", query.Match(e.Label("KNOWS")), 1},
		{"edge source value", query.Match(e.From(query.Node().Value(query.Val("alice")))), 1},
		{"edge field", query.Match(e).Filter(e.GetLabel().Eq(query.Val("KNOWS"))), 1},
		{"endpoint field", query.Match(e).Filter(e.GetTo().GetLabel().Eq(query.Val("Account"))), 1},
		{"shared partially constrained node", query.Match(query.Merge(p.Label("Person"), e.From(p))), 2},
		{"wildcard path ends", query.Match(query.Path().Via(query.Step("KNOWS")).Bind("route")), 1},
		{"value path start", query.Match(query.Path().From(query.Node().Value(query.Val("alice"))).Via(query.Step("KNOWS")).Bind("route")), 1},
		{"wildcard path label", query.Match(query.Path().Via(query.Step("")).Bind("route")), 2},
		{"label narrowed scalar", query.Match(p).Filter(p.GetLabel().Eq(query.Val("Age"))).Filter(p.GetValue().Gt(query.Val(int64(20)))), 1},
		{"label narrowed conjunction", query.Match(p).Filter(query.All(p.GetValue().Gt(query.Val(int64(20))), p.GetLabel().Eq(query.Val("Age")))), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := s.Query(tc.q)
			if err != nil {
				t.Fatal(err)
			}
			rows := collectBindingRows(t, result.Bindings.Rows)
			if len(rows) != tc.count {
				t.Fatalf("want %d rows, got %#v", tc.count, rows)
			}
			for _, row := range rows {
				if _, exists := row[""]; exists {
					t.Fatal("anonymous binding leaked")
				}
			}
		})
	}
}

func TestFluentMapEdgeCopiesAndExplicitEndpointChanges(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	e := query.Edge().Bind("e")
	source := query.Match(e.From(p).Label("KNOWS"))
	mapped := source.Map(p.WithValue(query.Val("changed")), e.WithLabel("VIRTUAL").WithFrom(p.WithValue(query.Val("changed"))))
	result, err := s.Query(mapped)
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 1 {
		t.Fatalf("rows: %#v", rows)
	}
	node := graph.Node{Label: "Person", Value: query.Val("changed")}
	edge := rows[0]["e"].(graph.Edge)
	if rows[0]["p"] != node || edge.From != node || edge.Label != "VIRTUAL" || edge.To.Value != query.Val("bob") {
		t.Fatalf("mapped row: %#v", rows[0])
	}
	original, err := s.Query(source)
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, original.Bindings.Rows); rows[0]["p"].(graph.Node).Value != query.Val("alice") {
		t.Fatal("Map changed the source")
	}
	unchanged, err := s.Query(source.Map(p.WithValue(query.Val("changed")), e))
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, unchanged.Bindings.Rows); rows[0]["e"].(graph.Edge).From.Value != query.Val("alice") {
		t.Fatal("Map implicitly rewrote an edge")
	}
	if _, err = s.Mutate(query.InsertFrom(mapped)); err == nil {
		t.Fatal("unregistered mapped edge accepted")
	}
}

func TestFluentReferencesRejectInvalidKindsAndConstraints(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	invalid := []query.Query{
		query.Match(p).Filter(query.Edge().Bind("p").GetLabel().Eq(query.Val("Person"))),
		query.Match(p).Filter(p.Label("Person").GetValue().Eq(query.Val("alice"))),
		query.Match(p).Map(p.Label("Account")),
		query.Match(p).Filter(p.GetValue().Gt(query.Val(int64(1)))),
		query.Match(query.Path().Bind("route")),
	}
	for _, q := range invalid {
		if _, err := s.Query(q); err == nil {
			t.Fatalf("invalid query accepted: %#v", q)
		}
	}
	if _, err := s.Mutate(query.Insert(query.Merge(query.Node().Value(query.Val("alice"))))); err == nil {
		t.Fatal("partial stored node accepted")
	}
}

func TestFluentMapComposesWithExpressionsAndRelationalOperators(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	source := query.Match(p.Label("Person"))
	nested := source.Map(p.WithLabel("Virtual")).Project("p").Rename("p", "renamed")
	renamed := query.Node().Bind("renamed")
	q := nested.Filter(renamed.GetValue().Gt(query.Val("a"))).Map(renamed.WithValue(renamed.GetValue()))
	result, err := s.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 2 {
		t.Fatalf("rows: %#v", rows)
	}
	q = source.Union(source.Map(p.WithValue(query.Val("alice")))).Distinct()
	result, err = s.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 2 {
		t.Fatalf("union rows: %#v", rows)
	}
	path := query.Path().Bind("route")
	result, err = s.Query(query.Match(path.Via(query.Step("KNOWS"))).Map(path))
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("path rows: %#v", rows)
	}
	result, err = s.Query(source.Map(query.Node().Label("Fresh").Value(query.Val("literal")).Bind("new")))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range collectBindingRows(t, result.Bindings.Rows) {
		if row["new"] != (graph.Node{Label: "Fresh", Value: query.Val("literal")}) {
			t.Fatalf("literal row: %#v", row)
		}
	}
}

func TestMappedNodesJoinStoredEdgesByIdentity(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	e := query.Edge().Bind("e")
	source := query.Match(p.Label("Person")).Map(p.WithValue(query.Val("alice"))).Distinct()
	queries := []query.Query{
		source.Join(query.Match(e.From(p).Label("KNOWS"))),
		source.Join(query.Match(query.Path().From(p).Via(query.Step("KNOWS")).Bind("route"))),
	}
	for _, q := range queries {
		result, err := s.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 1 {
			t.Fatalf("join rows: %#v", rows)
		}
	}
}

func TestFluentMapRendering(t *testing.T) {
	s := fluentSession(t)
	p := query.Node().Bind("p")
	q := query.Match(p.Label("Person")).Map(p.WithLabel("Virtual").WithValue(query.Val("alice")))
	if _, err := query.FormatQueryMermaid(q); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenderLogicalPlanMermaid(q); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenderPhysicalPlanMermaid(q); err != nil {
		t.Fatal(err)
	}
	if _, err := query.ExplainPlan(q); err != nil {
		t.Fatal(err)
	}
	relation, err := s.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := granitedb.RenderRelationMermaid(relation); err != nil {
		t.Fatal(err)
	}
}
