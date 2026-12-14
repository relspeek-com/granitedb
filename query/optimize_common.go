package query

// logicalPlanOptimizer rewrites a logical plan while preserving semantics.
type logicalPlanOptimizer interface {
	OptimizePlan(plan LogicalPlan) (LogicalPlan, error)
}

// compositionOptimizer applies logical-plan optimizers in sequence.
type compositionOptimizer struct {
	optimizers []logicalPlanOptimizer
}

func andOptimizer(optimizers []logicalPlanOptimizer) compositionOptimizer {
	return compositionOptimizer{optimizers: append([]logicalPlanOptimizer(nil), optimizers...)}
}

func (optimizer compositionOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
	current := plan
	for _, next := range optimizer.optimizers {
		optimized, err := next.OptimizePlan(current)
		if err != nil {
			return nil, err
		}
		current = optimized
	}
	return current, nil
}
