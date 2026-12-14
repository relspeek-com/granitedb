package query

import (
	"reflect"
	"testing"
)

func TestOptimize_RenamePreservesMetadataAroundOptimizedChild(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Node().Bind("person").GetValue().Eq(Val("alice"))).
			Rename("person", "knownPerson"),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	renamePlan, ok := optimized.(RenamePlan)
	if !ok {
		t.Fatalf("expected optimized root to remain a rename, got %T", optimized)
	}
	if _, ok := renamePlan.Input.(MatchBoundConstNodePlan); !ok {
		t.Fatalf("expected rename child to be optimized, got %T", renamePlan.Input)
	}
	wantSchema := []VarDecl{{Name: Var("knownPerson"), Kind: VarKindNode, Label: Label("Person")}}
	if !reflect.DeepEqual(renamePlan.Schema, wantSchema) {
		t.Fatalf("expected renamed schema %#v, got %#v", wantSchema, renamePlan.Schema)
	}
	wantPattern := Merge(NodeBoundConst{Label: Label("Person"), Bind: Var("knownPerson"), Value: Val("alice")})
	if !reflect.DeepEqual(renamePlan.Pattern, wantPattern) {
		t.Fatalf("expected renamed optimized pattern %#v, got %#v", wantPattern, renamePlan.Pattern)
	}
}

func TestOptimize_PushesFilterThroughRenameIntoJoinSide(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Node().Label("Person").Bind("person"),
			Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
		)).
			Rename("knows", "connection").
			Filter(Node().Bind("connection").GetValue().Eq(Node().Bind("connection").GetValue())),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	renamePlan, ok := optimized.(RenamePlan)
	if !ok {
		t.Fatalf("expected root rename to be preserved, got %T", optimized)
	}
	if !reflect.DeepEqual(planSchema(renamePlan), planSchema(raw)) {
		t.Fatalf("expected rename schema to be preserved, got %#v from %#v", planSchema(renamePlan), planSchema(raw))
	}
	joinPlan, ok := renamePlan.Input.(JoinPlan)
	if !ok {
		t.Fatalf("expected filter to push below rename into join, got %T", renamePlan.Input)
	}
	filters := collectFilterPlans(joinPlan)
	if len(filters) != 1 {
		t.Fatalf("expected one pushed filter under rename, got %#v", filters)
	}
	if !reflect.DeepEqual(filters[0].Predicate, Eq{Left: FieldExpr{Inner: Var("knows"), Field: AccessValue}, Right: FieldExpr{Inner: Var("knows"), Field: AccessValue}}) {
		t.Fatalf("expected pushed predicate to use pre-rename variable, got %#v", filters[0].Predicate)
	}
	if _, ok := filters[0].Input.(MatchEdgePlan); !ok {
		t.Fatalf("expected renamed edge predicate to push into edge join side, got %T", filters[0].Input)
	}
}

func TestOptimize_RewritesRenamedNodePredicateIntoBoundConstLeaf(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Rename("person", "knownPerson").
			Filter(Node().Bind("knownPerson").GetValue().Eq(Val("alice"))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	renamePlan, ok := optimized.(RenamePlan)
	if !ok {
		t.Fatalf("expected root rename to be preserved, got %T", optimized)
	}
	boundConst, ok := renamePlan.Input.(MatchBoundConstNodePlan)
	if !ok {
		t.Fatalf("expected renamed predicate to rewrite child into bound const node leaf, got %T", renamePlan.Input)
	}
	if boundConst.Bind != "person" || boundConst.Label != "Person" {
		t.Fatalf("expected rewritten child to use pre-rename binding and label, got %#v", boundConst)
	}
	if !reflect.DeepEqual(boundConst.Value, Val("alice")) {
		t.Fatalf("expected rewritten child to pin alice, got %#v", boundConst.Value)
	}
	wantSchema := []VarDecl{{Name: Var("knownPerson"), Kind: VarKindNode, Label: Label("Person")}}
	if !reflect.DeepEqual(renamePlan.Schema, wantSchema) {
		t.Fatalf("expected renamed schema %#v, got %#v", wantSchema, renamePlan.Schema)
	}
	wantPattern := Merge(NodeBoundConst{Label: Label("Person"), Bind: Var("knownPerson"), Value: Val("alice")})
	if !reflect.DeepEqual(renamePlan.Pattern, wantPattern) {
		t.Fatalf("expected renamed optimized pattern %#v, got %#v", wantPattern, renamePlan.Pattern)
	}
}

func TestOptimize_RewritesSharedLiteralNodePredicateIntoBothJoinSides(t *testing.T) {
	raw, err := Plan(
		Match(Merge(
			Edge().From(Node().Label("Founder").Bind("founderA")).Label("FOUNDED").To(Node().Label("Startup").Bind("startupA")).Bind("foundedA"),
			Edge().From(Node().Label("Startup").Bind("startupA")).Label("SELLS_TO").To(Node().Label("Market").Bind("market")).Bind("sellsA"),
		)).Join(
			Match(Merge(
				Edge().From(Node().Label("Founder").Bind("founderB")).Label("FOUNDED").To(Node().Label("Startup").Bind("startupB")).Bind("foundedB"),
				Edge().From(Node().Label("Startup").Bind("startupB")).Label("SELLS_TO").To(Node().Label("Market").Bind("market")).Bind("sellsB"),
			)),
		).Filter(
			Node().Bind("founderA").GetValue().Lt(Node().Bind("founderB").GetValue()).And(
				Node().Bind("market").GetValue().Eq(Val("Hospitals")),
			),
		),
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
		t.Fatalf("expected founder ordering predicate to stay above join, got %T", optimized)
	}
	if _, ok := filterPlan.Predicate.(Lt); !ok {
		t.Fatalf("expected only founder ordering predicate to remain at root, got %T", filterPlan.Predicate)
	}

	joinPlan, ok := filterPlan.Input.(JoinPlan)
	if !ok {
		t.Fatalf("expected root filter input to remain a join, got %T", filterPlan.Input)
	}

	sellsEdges := collectEdgePlansWithLabel(joinPlan, "SELLS_TO")
	if len(sellsEdges) != 2 {
		t.Fatalf("expected optimized plan to contain two SELLS_TO leaves, got %#v", sellsEdges)
	}
	for _, sellsEdge := range sellsEdges {
		market, ok := sellsEdge.Edge.To.(NodeBoundConst)
		if !ok {
			t.Fatalf("expected SELLS_TO market endpoint to be rewritten to bound const, got %T", sellsEdge.Edge.To)
		}
		if market.Bind != "market" {
			t.Fatalf("expected rewritten edge to preserve market binding, got %#v", market)
		}
		if !reflect.DeepEqual(market.Value, Val("Hospitals")) {
			t.Fatalf("expected rewritten edge to pin Hospitals, got %#v", market.Value)
		}
	}
}

func TestOptimize_RewritesStandaloneNodePredicateIntoBoundConstLeaf(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Node().Bind("person").GetValue().Eq(Val("alice"))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	boundConst, ok := optimized.(MatchBoundConstNodePlan)
	if !ok {
		t.Fatalf("expected standalone node predicate to rewrite into bound const node leaf, got %T", optimized)
	}
	if boundConst.Bind != "person" || boundConst.Label != "Person" {
		t.Fatalf("expected rewritten node leaf to preserve binding and label, got %#v", boundConst)
	}
	if !reflect.DeepEqual(boundConst.Value, Val("alice")) {
		t.Fatalf("expected rewritten node leaf to pin alice, got %#v", boundConst.Value)
	}
}

func TestOptimize_RewritesStandaloneNodeRangePredicateIntoBoundRangeLeaf(t *testing.T) {
	raw, err := Plan(
		Match(Merge(Node().Label("Age").Bind("age"))).
			Filter(Node().Bind("age").GetValue().Gt(Val(int64(30)))),
	)
	if err != nil {
		t.Fatalf("expected planning to succeed, got %v", err)
	}

	optimized, err := Optimize(raw)
	if err != nil {
		t.Fatalf("expected optimization to succeed, got %v", err)
	}

	boundRange, ok := optimized.(MatchBoundRangeNodePlan)
	if !ok {
		t.Fatalf("expected standalone node range predicate to rewrite into bound range node leaf, got %T", optimized)
	}
	if boundRange.Bind != "age" || boundRange.Label != "Age" {
		t.Fatalf("expected rewritten node range leaf to preserve binding and label, got %#v", boundRange)
	}
	if boundRange.Comparison != ValueComparisonGt {
		t.Fatalf("expected rewritten node range leaf to preserve comparison, got %#v", boundRange.Comparison)
	}
	if !reflect.DeepEqual(boundRange.Value, Val(int64(30))) {
		t.Fatalf("expected rewritten node range leaf to pin comparison value, got %#v", boundRange.Value)
	}
}
