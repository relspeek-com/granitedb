package query

// filterMergeOptimizer collapses stacked filters into one filter:
//
//	Filter(p2)
//	  over Filter(p1)
//	  over X
//
// becomes:
//
//	Filter(p1 AND p2)
//	  over X
//
// This keeps the same schema and preserves predicate order from inner to outer.
type filterMergeOptimizer struct{}

func (optimizer filterMergeOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
	switch typed := plan.(type) {
	case MapPlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		typed.Input = input
		return typed, err

	case JoinPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		return typed, nil
	case LeftJoinPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		schema, err := mergePlanSchemas(planSchema(left), planSchema(right))
		if err != nil {
			return nil, err
		}
		typed.Pattern = mergePlanPatterns(planPattern(left), planPattern(right))
		typed.Schema = schema
		return typed, nil
	case AntiJoinPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		if _, err := mergePlanSchemas(planSchema(left), planSchema(right)); err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		typed.Pattern = planPattern(left)
		typed.Schema = append([]VarDecl(nil), planSchema(left)...)
		return typed, nil
	case UnionPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		typed.Pattern = planPattern(left)
		typed.Schema = append([]VarDecl(nil), planSchema(left)...)
		return typed, nil
	case IntersectPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		typed.Pattern = planPattern(left)
		typed.Schema = append([]VarDecl(nil), planSchema(left)...)
		return typed, nil
	case DiffPlan:
		left, err := optimizer.OptimizePlan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := optimizer.OptimizePlan(typed.Right)
		if err != nil {
			return nil, err
		}
		typed.Left = left
		typed.Right = right
		typed.Pattern = planPattern(left)
		typed.Schema = append([]VarDecl(nil), planSchema(left)...)
		return typed, nil
	case FilterPlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		if err != nil {
			return nil, err
		}
		typed.Input = input
		inner, ok := typed.Input.(FilterPlan)
		if !ok {
			return typed, nil
		}
		return FilterPlan{
			Pattern:   typed.Pattern,
			Input:     inner.Input,
			Predicate: And{Left: inner.Predicate, Right: typed.Predicate},
			Schema:    append([]VarDecl(nil), typed.Schema...),
		}, nil
	case ProjectPlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		if err != nil {
			return nil, err
		}
		typed.Input = input
		typed.Pattern = projectPlanPattern(planPattern(input), typed.Schema)
		return typed, nil
	case RenamePlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		if err != nil {
			return nil, err
		}
		typed.Input = input
		typed.Pattern = renamePlanPattern(planPattern(input), typed.Old, typed.New)
		return typed, nil
	case DistinctPlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		if err != nil {
			return nil, err
		}
		typed.Input = input
		typed.Pattern = planPattern(input)
		typed.Schema = append([]VarDecl(nil), planSchema(input)...)
		return typed, nil
	default:
		return plan, nil
	}
}
