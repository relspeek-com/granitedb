package query

import (
	"errors"
	"testing"
)

type stubLogicalPlanOptimizer func(LogicalPlan) (LogicalPlan, error)

func (optimizer stubLogicalPlanOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
	return optimizer(plan)
}

func TestAndOptimizer_AppliesOptimizersInOrder(t *testing.T) {
	basePlan := MatchBoundNodePlan{
		Pattern: Merge(Node().Label("Person").Bind("person")),
		Label:   "Person",
		Bind:    "person",
		Schema:  []VarDecl{{Name: "person", Kind: VarKindNode, Label: "Person"}},
	}
	calls := make([]string, 0, 2)
	optimizer := andOptimizer([]logicalPlanOptimizer{
		stubLogicalPlanOptimizer(func(plan LogicalPlan) (LogicalPlan, error) {
			calls = append(calls, "first")
			return FilterPlan{
				Pattern:   planPattern(plan),
				Input:     plan,
				Predicate: Node().Bind("person").GetValue().Eq(Val("alice")),
				Schema:    append([]VarDecl(nil), planSchema(plan)...),
			}, nil
		}),
		stubLogicalPlanOptimizer(func(plan LogicalPlan) (LogicalPlan, error) {
			calls = append(calls, "second")
			if _, ok := plan.(FilterPlan); !ok {
				t.Fatalf("expected second optimizer to observe first optimizer output, got %T", plan)
			}
			return plan, nil
		}),
	})

	optimized, err := optimizer.OptimizePlan(basePlan)
	if err != nil {
		t.Fatalf("expected no optimizer error, got %v", err)
	}
	if calls[0] != "first" || calls[1] != "second" {
		t.Fatalf("expected optimizer order to be preserved, got %#v", calls)
	}
	if _, ok := optimized.(FilterPlan); !ok {
		t.Fatalf("expected composed optimizer output, got %T", optimized)
	}
}

func TestAndOptimizer_PreservesOptimizerPrecedence(t *testing.T) {
	boom := errors.New("boom")
	optimizer := andOptimizer([]logicalPlanOptimizer{
		stubLogicalPlanOptimizer(func(plan LogicalPlan) (LogicalPlan, error) {
			return nil, boom
		}),
		stubLogicalPlanOptimizer(func(plan LogicalPlan) (LogicalPlan, error) {
			t.Fatal("expected later optimizer to be skipped after failure")
			return plan, nil
		}),
	})

	_, err := optimizer.OptimizePlan(MatchConstNodePlan{Pattern: Merge(Node().Label("Person").Value(Val("alice"))), Label: "Person", Value: Val("alice")})
	if !errors.Is(err, boom) {
		t.Fatalf("expected first optimizer error to win, got %v", err)
	}
}
