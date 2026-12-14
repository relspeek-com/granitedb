package query

// Optimize applies passes in this order:
//  1. merge stacked filters
//  2. push filter predicates below projections and one-sided predicates below joins
//  3. rewrite node literal predicates into bound node leaves
//  4. merge any filter stacks introduced by rewrites
//  5. reorder joins greedily
func Optimize(plan LogicalPlan) (LogicalPlan, error) {
	return andOptimizer([]logicalPlanOptimizer{
		filterMergeOptimizer{},
		filterPushdownOptimizer{},
		boundConstNodeOptimizer{},
		filterMergeOptimizer{},
		joinOrderOptimizer{},
	}).OptimizePlan(plan)
}
