package query

import (
	"reflect"
	"testing"
)

func collectEdgePlansWithLabel(plan LogicalPlan, label Label) []MatchEdgePlan {
	switch typed := plan.(type) {
	case MatchEdgePlan:
		if typed.Edge.Label == label {
			return []MatchEdgePlan{typed}
		}
		return nil
	case JoinPlan:
		matches := collectEdgePlansWithLabel(typed.Left, label)
		matches = append(matches, collectEdgePlansWithLabel(typed.Right, label)...)
		return matches
	case LeftJoinPlan:
		matches := collectEdgePlansWithLabel(typed.Left, label)
		matches = append(matches, collectEdgePlansWithLabel(typed.Right, label)...)
		return matches
	case UnionPlan:
		matches := collectEdgePlansWithLabel(typed.Left, label)
		matches = append(matches, collectEdgePlansWithLabel(typed.Right, label)...)
		return matches
	case IntersectPlan:
		matches := collectEdgePlansWithLabel(typed.Left, label)
		matches = append(matches, collectEdgePlansWithLabel(typed.Right, label)...)
		return matches
	case DiffPlan:
		matches := collectEdgePlansWithLabel(typed.Left, label)
		matches = append(matches, collectEdgePlansWithLabel(typed.Right, label)...)
		return matches
	case FilterPlan:
		return collectEdgePlansWithLabel(typed.Input, label)
	case ProjectPlan:
		return collectEdgePlansWithLabel(typed.Input, label)
	case RenamePlan:
		return collectEdgePlansWithLabel(typed.Input, label)
	case DistinctPlan:
		return collectEdgePlansWithLabel(typed.Input, label)
	default:
		return nil
	}
}

func collectFilterPlans(plan LogicalPlan) []FilterPlan {
	switch typed := plan.(type) {
	case FilterPlan:
		matches := []FilterPlan{typed}
		matches = append(matches, collectFilterPlans(typed.Input)...)
		return matches
	case JoinPlan:
		matches := collectFilterPlans(typed.Left)
		matches = append(matches, collectFilterPlans(typed.Right)...)
		return matches
	case LeftJoinPlan:
		matches := collectFilterPlans(typed.Left)
		matches = append(matches, collectFilterPlans(typed.Right)...)
		return matches
	case UnionPlan:
		matches := collectFilterPlans(typed.Left)
		matches = append(matches, collectFilterPlans(typed.Right)...)
		return matches
	case IntersectPlan:
		matches := collectFilterPlans(typed.Left)
		matches = append(matches, collectFilterPlans(typed.Right)...)
		return matches
	case DiffPlan:
		matches := collectFilterPlans(typed.Left)
		matches = append(matches, collectFilterPlans(typed.Right)...)
		return matches
	case ProjectPlan:
		return collectFilterPlans(typed.Input)
	case RenamePlan:
		return collectFilterPlans(typed.Input)
	case DistinctPlan:
		return collectFilterPlans(typed.Input)
	default:
		return nil
	}
}

func TestOptimize_SeparatesRawPlanningFromJoinReordering(t *testing.T) {
	query := Match(Merge(
		Node().Label("Person").Bind("isolated"),
		Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
	))

	raw, err := Plan(query)
	if err != nil {
		t.Fatalf("expected raw planning to succeed, got %v", err)
	}
	rawJoin, ok := raw.(JoinPlan)
	if !ok {
		t.Fatalf("expected raw match plan to produce a join, got %T", raw)
	}
	if _, ok := rawJoin.Left.(MatchBoundNodePlan); !ok {
		t.Fatalf("expected raw planner to keep lexical leaf order, got left %T", rawJoin.Left)
	}
	if _, ok := rawJoin.Right.(MatchEdgePlan); !ok {
		t.Fatalf("expected raw planner to keep edge leaf on the right, got right %T", rawJoin.Right)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}
	optimizedJoin, ok := optimized.(JoinPlan)
	if !ok {
		t.Fatalf("expected optimized plan to remain a join, got %T", optimized)
	}
	if _, ok := optimizedJoin.Left.(MatchEdgePlan); !ok {
		t.Fatalf("expected optimizer to move constrained edge leaf first, got left %T", optimizedJoin.Left)
	}
	if _, ok := optimizedJoin.Right.(MatchBoundNodePlan); !ok {
		t.Fatalf("expected optimizer to move disconnected node leaf second, got right %T", optimizedJoin.Right)
	}
	if !reflect.DeepEqual(planSchema(optimizedJoin), planSchema(rawJoin)) {
		t.Fatalf("expected optimization to preserve root schema, got %#v from %#v", planSchema(optimizedJoin), planSchema(rawJoin))
	}
}

func TestOptimize_MergesNestedFilters(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Node().Bind("person").GetValue().Eq(Val("alice"))).
			Filter(Node().Bind("person").GetValue().Neq(Val("bob"))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	filterPlan, ok := optimized.(FilterPlan)
	if !ok {
		t.Fatalf("expected optimized plan to stay a filter, got %T", optimized)
	}
	if _, ok := filterPlan.Input.(FilterPlan); ok {
		t.Fatalf("expected nested filters to be merged, got %#v", optimized)
	}
	if _, ok := filterPlan.Predicate.(Neq); !ok {
		t.Fatalf("expected node equality predicate to rewrite into the leaf and only neq to remain, got %T", filterPlan.Predicate)
	}
	boundConst, ok := filterPlan.Input.(MatchBoundConstNodePlan)
	if !ok {
		t.Fatalf("expected filter input to be rewritten to a bound-const node leaf, got %T", filterPlan.Input)
	}
	if boundConst.Bind != "person" || boundConst.Label != "Person" {
		t.Fatalf("expected rewritten leaf to preserve binding and label, got %#v", boundConst)
	}
	if !reflect.DeepEqual(boundConst.Value, Val("alice")) {
		t.Fatalf("expected rewritten leaf to pin alice, got %#v", boundConst.Value)
	}
}

func TestOptimize_PushesFilterIntoJoinSide(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Node().Label("Person").Bind("person"),
			Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
		)).Filter(Node().Bind("knows").GetValue().Eq(Node().Bind("knows").GetValue())),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	joinPlan, ok := optimized.(JoinPlan)
	if !ok {
		t.Fatalf("expected pushdown to remove top filter, got %T", optimized)
	}
	var pushedFilter FilterPlan
	switch left := joinPlan.Left.(type) {
	case FilterPlan:
		pushedFilter = left
		if _, ok := joinPlan.Right.(MatchBoundNodePlan); !ok {
			t.Fatalf("expected unrelated side to remain plain leaf, got %T", joinPlan.Right)
		}
	case MatchBoundNodePlan:
		rightFilter, ok := joinPlan.Right.(FilterPlan)
		if !ok {
			t.Fatalf("expected one join side to receive pushed predicate, got %T and %T", joinPlan.Left, joinPlan.Right)
		}
		pushedFilter = rightFilter
	default:
		t.Fatalf("expected join inputs to contain one pushed filter and one plain leaf, got %T and %T", joinPlan.Left, joinPlan.Right)
	}
	if _, ok := pushedFilter.Input.(MatchEdgePlan); !ok {
		t.Fatalf("expected predicate to wrap the edge leaf, got %T", pushedFilter.Input)
	}
	if !reflect.DeepEqual(planSchema(joinPlan), planSchema(raw)) {
		t.Fatalf("expected pushdown to preserve root schema, got %#v from %#v", planSchema(joinPlan), planSchema(raw))
	}
}

func TestOptimize_KeepsRightOnlyLeftJoinPredicateAboveJoin(t *testing.T) {
	left := Match(Merge(Node().Label("Person").Bind("person")))
	right := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")),
	))
	raw, err := Plan(left.LeftJoin(right).Filter(Node().Bind("friend").GetValue().Eq(Val("bob"))))
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	filterPlan, ok := optimized.(FilterPlan)
	if !ok {
		t.Fatalf("expected right-only left join predicate to remain above join, got %T", optimized)
	}
	if _, ok := filterPlan.Input.(LeftJoinPlan); !ok {
		t.Fatalf("expected filter input to remain a left join, got %T", filterPlan.Input)
	}
	if !reflect.DeepEqual(filterPlan.Predicate, Eq{Left: FieldExpr{Inner: Var("friend"), Field: AccessValue}, Right: Val("bob")}) {
		t.Fatalf("expected predicate to be preserved, got %#v", filterPlan.Predicate)
	}
}

func TestOptimize_DescendsThroughProjectionForJoinReordering(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Node().Label("Person").Bind("isolated"),
			Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
		)).Project("isolated"),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	projectPlan, ok := optimized.(ProjectPlan)
	if !ok {
		t.Fatalf("expected root projection to be preserved, got %T", optimized)
	}
	joinPlan, ok := projectPlan.Input.(JoinPlan)
	if !ok {
		t.Fatalf("expected projection input to remain a join, got %T", projectPlan.Input)
	}
	if _, ok := joinPlan.Left.(MatchEdgePlan); !ok {
		t.Fatalf("expected optimizer to reorder projected input join, got left %T", joinPlan.Left)
	}
	if _, ok := joinPlan.Right.(MatchBoundNodePlan); !ok {
		t.Fatalf("expected optimizer to keep disconnected node second, got right %T", joinPlan.Right)
	}
}

func TestOptimize_PushesFilterThroughProjectionIntoJoinSide(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Node().Label("Person").Bind("person"),
			Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
		)).
			Project("knows").
			Filter(Node().Bind("knows").GetValue().Eq(Node().Bind("knows").GetValue())),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	projectPlan, ok := optimized.(ProjectPlan)
	if !ok {
		t.Fatalf("expected filter to push below projection, got %T", optimized)
	}
	if !reflect.DeepEqual(planSchema(projectPlan), planSchema(raw)) {
		t.Fatalf("expected projection schema to be preserved, got %#v from %#v", planSchema(projectPlan), planSchema(raw))
	}
	joinPlan, ok := projectPlan.Input.(JoinPlan)
	if !ok {
		t.Fatalf("expected pushed filter to expose projection input join, got %T", projectPlan.Input)
	}
	filters := collectFilterPlans(joinPlan)
	if len(filters) != 1 {
		t.Fatalf("expected one pushed filter under projection, got %#v", filters)
	}
	if _, ok := filters[0].Input.(MatchEdgePlan); !ok {
		t.Fatalf("expected projected edge predicate to push into edge join side, got %T", filters[0].Input)
	}
}

func TestOptimize_KeepsCrossJoinPredicateAboveJoin(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Node().Label("Person").Bind("isolated"),
			Edge().From(Node().Label("Person").Bind("from")).Label("KNOWS").To(Node().Label("Person").Bind("to")).Bind("knows"),
		)).Filter(Node().Bind("isolated").GetValue().Eq(Node().Bind("to").GetValue())),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	filterPlan, ok := optimized.(FilterPlan)
	if !ok {
		t.Fatalf("expected cross-join predicate to stay above join, got %T", optimized)
	}
	if _, ok := filterPlan.Input.(JoinPlan); !ok {
		t.Fatalf("expected filter to still wrap a join, got %T", filterPlan.Input)
	}
}

func TestOptimize_PushesFilterIntoUnionBranches(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Union(Match(Merge(Node().Label("Person").Bind("person")))).
			Filter(Node().Bind("person").GetValue().Eq(Val("alice"))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	unionPlan, ok := optimized.(UnionPlan)
	if !ok {
		t.Fatalf("expected optimized root to be UnionPlan, got %T", optimized)
	}
	if _, ok := unionPlan.Left.(MatchBoundConstNodePlan); !ok {
		t.Fatalf("expected left branch to rewrite to bound const node, got %T", unionPlan.Left)
	}
	if _, ok := unionPlan.Right.(MatchBoundConstNodePlan); !ok {
		t.Fatalf("expected right branch to rewrite to bound const node, got %T", unionPlan.Right)
	}
	if !reflect.DeepEqual(planSchema(unionPlan), planSchema(raw)) {
		t.Fatalf("expected union optimization to preserve root schema, got %#v from %#v", planSchema(unionPlan), planSchema(raw))
	}
}

func TestOptimize_PushesFilterThroughDistinct(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Distinct().
			Filter(Node().Bind("person").GetValue().Eq(Val("alice"))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	distinctPlan, ok := optimized.(DistinctPlan)
	if !ok {
		t.Fatalf("expected optimized root to remain distinct, got %T", optimized)
	}
	if _, ok := distinctPlan.Input.(MatchBoundConstNodePlan); !ok {
		t.Fatalf("expected filter below distinct to rewrite to bound const node, got %T", distinctPlan.Input)
	}
	if !reflect.DeepEqual(planSchema(distinctPlan), planSchema(raw)) {
		t.Fatalf("expected distinct optimization to preserve root schema, got %#v from %#v", planSchema(distinctPlan), planSchema(raw))
	}
}
