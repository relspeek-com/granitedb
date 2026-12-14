package query

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlan_Union_PreservesLeftPatternAndSchemaOrder(t *testing.T) {
	left := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person")
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("person", "friend")

	plan, err := Plan(left.Union(right))
	if err != nil {
		t.Fatalf("expected union planning to succeed, got %v", err)
	}

	union, ok := plan.(UnionPlan)
	if !ok {
		t.Fatalf("expected UnionPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(union.Schema, wantSchema) {
		t.Fatalf("expected left schema order %#v, got %#v", wantSchema, union.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("friend"),
		Node().Label("Person").Bind("person"),
	)
	if !reflect.DeepEqual(union.Pattern, wantPattern) {
		t.Fatalf("expected left pattern %#v, got %#v", wantPattern, union.Pattern)
	}
}

func TestPlan_LeftJoin_MergesPatternAndSchemaInLeftThenRightOrder(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	))

	plan, err := Plan(left.LeftJoin(right))
	if err != nil {
		t.Fatalf("expected left join planning to succeed, got %v", err)
	}

	leftJoin, ok := plan.(LeftJoinPlan)
	if !ok {
		t.Fatalf("expected LeftJoinPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("knows"), Kind: VarKindEdge, Label: Label("KNOWS")},
	}
	if !reflect.DeepEqual(leftJoin.Schema, wantSchema) {
		t.Fatalf("expected merged schema %#v, got %#v", wantSchema, leftJoin.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("person"),
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)
	if !reflect.DeepEqual(leftJoin.Pattern, wantPattern) {
		t.Fatalf("expected merged pattern %#v, got %#v", wantPattern, leftJoin.Pattern)
	}
}

func TestPlan_LeftJoin_RejectsIncompatibleSharedVariables(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("shared")))
	right := Match(Merge(Node().Label("Company").Bind("shared")))

	_, err := Plan(left.LeftJoin(right))
	if err == nil {
		t.Fatal("expected incompatible left join schema error")
	}
	if !strings.Contains(err.Error(), "inconsistent schema") {
		t.Fatalf("expected inconsistent-schema error, got %q", err)
	}
}

func TestPlan_AntiJoin_PreservesLeftPatternAndSchema(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	))

	plan, err := Plan(left.AntiJoin(right))
	if err != nil {
		t.Fatalf("expected anti join planning to succeed, got %v", err)
	}

	antiJoin, ok := plan.(AntiJoinPlan)
	if !ok {
		t.Fatalf("expected AntiJoinPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(antiJoin.Schema, wantSchema) {
		t.Fatalf("expected left schema %#v, got %#v", wantSchema, antiJoin.Schema)
	}
	wantPattern := Merge(Node().Label("Person").Bind("person"))
	if !reflect.DeepEqual(antiJoin.Pattern, wantPattern) {
		t.Fatalf("expected left pattern %#v, got %#v", wantPattern, antiJoin.Pattern)
	}
}

func TestPlan_AntiJoin_RejectsIncompatibleSharedVariables(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("shared")))
	right := Match(Merge(Node().Label("Company").Bind("shared")))

	_, err := Plan(left.AntiJoin(right))
	if err == nil {
		t.Fatal("expected incompatible anti join schema error")
	}
	if !strings.Contains(err.Error(), "inconsistent schema") {
		t.Fatalf("expected inconsistent-schema error, got %q", err)
	}
}

func TestPlan_Union_RejectsIncompatibleSchemas(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(Node().Label("Company").Bind("person")))

	_, err := Plan(left.Union(right))
	if err == nil {
		t.Fatal("expected incompatible union schema error")
	}
	if !strings.Contains(err.Error(), "incompatible") {
		t.Fatalf("expected incompatible-schema error, got %q", err)
	}
}

func TestPlan_Diff_PreservesLeftPatternAndSchemaOrder(t *testing.T) {
	left := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person")
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("person", "friend")

	plan, err := Plan(left.Diff(right))
	if err != nil {
		t.Fatalf("expected diff planning to succeed, got %v", err)
	}

	diff, ok := plan.(DiffPlan)
	if !ok {
		t.Fatalf("expected DiffPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(diff.Schema, wantSchema) {
		t.Fatalf("expected left schema order %#v, got %#v", wantSchema, diff.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("friend"),
		Node().Label("Person").Bind("person"),
	)
	if !reflect.DeepEqual(diff.Pattern, wantPattern) {
		t.Fatalf("expected left pattern %#v, got %#v", wantPattern, diff.Pattern)
	}
}

func TestPlan_Intersect_PreservesLeftPatternAndSchemaOrder(t *testing.T) {
	left := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person")
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("person", "friend")

	plan, err := Plan(left.Intersect(right))
	if err != nil {
		t.Fatalf("expected intersect planning to succeed, got %v", err)
	}

	intersect, ok := plan.(IntersectPlan)
	if !ok {
		t.Fatalf("expected IntersectPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(intersect.Schema, wantSchema) {
		t.Fatalf("expected left schema order %#v, got %#v", wantSchema, intersect.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("friend"),
		Node().Label("Person").Bind("person"),
	)
	if !reflect.DeepEqual(intersect.Pattern, wantPattern) {
		t.Fatalf("expected left pattern %#v, got %#v", wantPattern, intersect.Pattern)
	}
}

func TestPlan_Intersect_RejectsIncompatibleSchemas(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(Node().Label("Company").Bind("person")))

	_, err := Plan(left.Intersect(right))
	if err == nil {
		t.Fatal("expected incompatible intersect schema error")
	}
	if !strings.Contains(err.Error(), "incompatible") {
		t.Fatalf("expected incompatible-schema error, got %q", err)
	}
}

func TestPlan_Diff_RejectsIncompatibleSchemas(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(Node().Label("Company").Bind("person")))

	_, err := Plan(left.Diff(right))
	if err == nil {
		t.Fatal("expected incompatible diff schema error")
	}
	if !strings.Contains(err.Error(), "incompatible") {
		t.Fatalf("expected incompatible-schema error, got %q", err)
	}
}

func TestExplainPlan_Union_RendersSchemaAndChildren(t *testing.T) {
	planText, err := ExplainPlan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Union(Match(Merge(Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected union plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Union") {
		t.Fatalf("expected plan to contain Union, got %q", planText)
	}
	if strings.Count(planText, "MatchBoundNode") != 2 {
		t.Fatalf("expected both union children in plan, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[person:node(Person)]") {
		t.Fatalf("expected union schema in plan, got %q", planText)
	}
}

func TestExplainPlan_Diff_RendersSchemaAndChildren(t *testing.T) {
	planText, err := ExplainPlan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Diff(Match(Merge(Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected diff plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Diff") {
		t.Fatalf("expected plan to contain Diff, got %q", planText)
	}
	if strings.Count(planText, "MatchBoundNode") != 2 {
		t.Fatalf("expected both diff children in plan, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[person:node(Person)]") {
		t.Fatalf("expected diff schema in plan, got %q", planText)
	}
}

func TestExplainPlan_Intersect_RendersSchemaAndChildren(t *testing.T) {
	planText, err := ExplainPlan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Intersect(Match(Merge(Node().Label("Person").Bind("person")))),
	)
	if err != nil {
		t.Fatalf("expected intersect plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Intersect") {
		t.Fatalf("expected plan to contain Intersect, got %q", planText)
	}
	if strings.Count(planText, "MatchBoundNode") != 2 {
		t.Fatalf("expected both intersect children in plan, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[person:node(Person)]") {
		t.Fatalf("expected intersect schema in plan, got %q", planText)
	}
}
