package integration_test

import (
	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"strings"
	"testing"
)

func TestSessionRenderPhysicalPlan_SharedHospitalMarket_AnchorsBothBranchesOnHospitals(t *testing.T) {
	session := granitedb.NewSession(memstore.New())
	for _, label := range []string{"Founder", "Startup", "Market"} {
		session.RegisterLabel(label, query.TypeString)
	}
	for _, label := range []query.Label{"FOUNDED", "SELLS_TO"} {
		if err := session.RegisterEdgeLabel(label); err != nil {
			t.Fatalf("RegisterEdgeLabel(%s): %v", label, err)
		}
	}

	q := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Founder").Bind("founderA")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startupA")).Bind("foundedA"),
		query.Edge().From(query.Node().Label("Startup").Bind("startupA")).Label("SELLS_TO").To(query.Node().Label("Market").Bind("market")).Bind("sellsA"),
	)).Join(
		query.Match(query.Merge(
			query.Edge().From(query.Node().Label("Founder").Bind("founderB")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startupB")).Bind("foundedB"),
			query.Edge().From(query.Node().Label("Startup").Bind("startupB")).Label("SELLS_TO").To(query.Node().Label("Market").Bind("market")).Bind("sellsB"),
		)),
	).Filter(
		query.Node().Bind("founderA").GetValue().Lt(query.Node().Bind("founderB").GetValue()).And(
			query.Node().Bind("market").GetValue().Eq(query.Val("Hospitals")),
		),
	)

	planned, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected physical plan rendering to succeed, got %v", err)
	}

	if strings.Count(planned, "ExpandIn<br/>") != 4 {
		t.Fatalf("expected both branches to lower to two ExpandIn operators, got plan %q", planned)
	}
	if strings.Contains(planned, "NestedLoopJoin") {
		t.Fatalf("expected hospital-anchored branches to lower without a nested-loop join, got plan %q", planned)
	}
	if strings.Contains(planned, "ExpandOut<br/>") {
		t.Fatalf("expected no ExpandOut operators after hospital anchoring, got plan %q", planned)
	}
	if strings.Contains(planned, "($market == &quot;Hospitals&quot;)") {
		t.Fatalf("expected market literal filter to be rewritten into edge constraints, got plan %q", planned)
	}
}

func TestSessionRenderPhysicalPlan_PathTraversalOption(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	q := query.Match(query.Merge(
		query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Plus(query.Step("KNOWS"))).Bind("path").WithTraversal(query.PathTraversalBFS),
	))

	planned, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected path physical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(planned, "PathExpandOut") {
		t.Fatalf("expected constant start path to lower to PathExpandOut, got %q", planned)
	}
	if !strings.Contains(planned, "(bfs)") {
		t.Fatalf("expected physical plan to render configured BFS traversal, got %q", planned)
	}
}

func TestSessionQuery_LeftJoinPhysicalPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	q := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		LeftJoin(query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))))
	planned, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected physical plan Mermaid to succeed, got %v", err)
	}
	if !strings.Contains(planned, "LeftOuterNestedLoopJoin") {
		t.Fatalf("expected physical plan Mermaid to contain LeftOuterNestedLoopJoin, got %q", planned)
	}
}

func TestSessionQuery_AntiJoinPhysicalPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	q := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
		AntiJoin(query.Match(query.Merge(query.Node().Label("Person").Bind("friend"))))
	planned, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected physical plan Mermaid to succeed, got %v", err)
	}
	if !strings.Contains(planned, "AntiNestedLoopJoin") {
		t.Fatalf("expected physical plan Mermaid to contain AntiNestedLoopJoin, got %q", planned)
	}
}

func TestSessionQuery_UnionPhysicalPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	planned, err := session.RenderPhysicalPlanMermaid(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
			Union(query.Match(query.Merge(query.Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected union physical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(planned, "Union") {
		t.Fatalf("expected physical plan Mermaid to contain Union, got %q", planned)
	}
}

func TestSessionQuery_DiffPhysicalPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	planned, err := session.RenderPhysicalPlanMermaid(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
			Diff(query.Match(query.Merge(query.Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected diff physical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(planned, "Diff") {
		t.Fatalf("expected physical plan Mermaid to contain Diff, got %q", planned)
	}
}

func TestSessionQuery_IntersectPhysicalPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	planned, err := session.RenderPhysicalPlanMermaid(
		query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).
			Intersect(query.Match(query.Merge(query.Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected intersect physical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(planned, "Intersect") {
		t.Fatalf("expected physical plan Mermaid to contain Intersect, got %q", planned)
	}
}

func TestSessionQuery_DistinctPlanMermaidRenders(t *testing.T) {
	store := newCountingStore()
	mustAddNodes(t, store, personNode("alice"))
	store.resetCallCount()

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	q := query.Match(query.Merge(query.Node().Label("Person").Bind("person"))).Distinct()
	logical, err := session.RenderLogicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected distinct logical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(logical, "Distinct") {
		t.Fatalf("expected logical plan Mermaid to contain Distinct, got %q", logical)
	}
	physical, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		t.Fatalf("expected distinct physical plan rendering to succeed, got %v", err)
	}
	if !strings.Contains(physical, "Distinct") {
		t.Fatalf("expected physical plan Mermaid to contain Distinct, got %q", physical)
	}
}
