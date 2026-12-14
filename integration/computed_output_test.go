package integration_test

import (
	"strings"
	"testing"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
)

func computedOutputSession(t *testing.T) *granitedb.Session {
	t.Helper()
	session := granitedb.NewSession(memstore.New())
	if err := session.RegisterNodeLabel("Salary", query.TypeInt64); err != nil {
		t.Fatal(err)
	}
	if err := session.RegisterEdgeLabel("RELATED"); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestMapComputesBoundVirtualNodes(t *testing.T) {
	session := computedOutputSession(t)
	one := query.Node().Label("Salary").Value(query.Val(int64(1)))
	two := query.Node().Label("Salary").Value(query.Val(int64(2)))
	if _, err := session.Mutate(query.Insert(query.Merge(
		query.Edge().From(one).Label("RELATED").To(two),
		query.Edge().From(two).Label("RELATED").To(one),
	))); err != nil {
		t.Fatal(err)
	}

	a := query.Var("a")
	b := query.Var("b")
	computed := query.Match(
		query.Edge().
			From(query.Node().Label("Salary").Bind("a")).
			To(query.Node().Label("Salary").Bind("b")).
			Label("RELATED"),
	).Map(
		query.Node().Label("Salary").Value(a.Value().Add(b.Value())).Bind("c"),
	)

	result, err := session.Query(computed)
	if err != nil {
		t.Fatal(err)
	}
	rows := collectBindingRows(t, result.Bindings.Rows)
	if len(rows) != 2 {
		t.Fatalf("rows: %#v", rows)
	}
	for _, row := range rows {
		if got := row["c"]; got != (graph.Node{Label: "Salary", Value: query.Val(int64(3))}) {
			t.Fatalf("computed node: %#v", got)
		}
	}

	distinct, err := session.Query(computed.Distinct())
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, distinct.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("equal computed nodes were not canonical: %#v", rows)
	}
}

func TestRewriteComputesOutputNodes(t *testing.T) {
	session := computedOutputSession(t)
	a := query.Node().Label("Salary").Value(query.Val(int64(10)))
	b := query.Node().Label("Salary").Value(query.Val(int64(20)))
	if _, err := session.Mutate(query.Insert(query.Merge(query.Edge().From(a).Label("RELATED").To(b)))); err != nil {
		t.Fatal(err)
	}

	if _, err := session.Mutate(query.Rewrite(
		query.Merge(query.Edge().
			From(query.Node().Label("Salary").Bind("a")).
			Label("RELATED").
			To(query.Node().Label("Salary").Bind("b"))),
		query.Node().Label("Salary").Value(query.Var("a").Value().Add(query.Var("b").Value())).Bind("c"),
	)); err != nil {
		t.Fatal(err)
	}

	result, err := session.Query(query.Match(query.Merge(query.Node().Label("Salary").Value(query.Val(int64(30))).Bind("c"))))
	if err != nil {
		t.Fatal(err)
	}
	if rows := collectBindingRows(t, result.Bindings.Rows); len(rows) != 1 {
		t.Fatalf("computed rewrite node: %#v", rows)
	}
}

func TestComputedOutputValidation(t *testing.T) {
	schema := query.Schema{NodeLabels: map[query.Label]query.ValueType{"Salary": query.TypeInt64}}
	source := query.Match(query.Node().Label("Salary").Bind("a"))

	for _, test := range []struct {
		name string
		q    query.Query
	}{
		{
			name: "unknown binding",
			q:    source.Map(query.Node().Label("Salary").Value(query.Var("missing").Value()).Bind("c")),
		},
		{
			name: "invalid node field",
			q:    source.Map(query.Node().Label("Salary").Value(query.Var("a").From().GetValue()).Bind("c")),
		},
		{
			name: "mixed numeric addition",
			q:    source.Map(query.Node().Label("Salary").Value(query.Var("a").Value().Add(query.Val(float64(1)))).Bind("c")),
		},
		{
			name: "output label mismatch",
			q:    source.Map(query.Node().Label("Salary").Value(query.Var("a").Label()).Bind("c")),
		},
		{
			name: "nonliteral match value",
			q:    query.Match(query.Node().Label("Salary").Value(query.Var("a").Value()).Bind("a")),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := query.Validate(test.q, schema); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestExplainPlanRendersComputedOutput(t *testing.T) {
	q := query.Match(query.Node().Label("Source").Bind("a")).Map(
		query.Node().Label("Salary").Value(query.Val(int64(1)).Add(query.Val(int64(2)))).Bind("c"),
	)
	explanation, err := query.ExplainPlan(q)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(explanation, "$c = node(Salary, (1 + 2)) as $c") {
		t.Fatalf("computed expression missing from explain output:\n%s", explanation)
	}
}
