package query

// filterPushdownOptimizer moves one-sided filter conjuncts below a join:
//
//	Filter(a_only AND join_pred AND b_only)
//	  over Join(A, B)
//
// becomes:
//
//	Filter(join_pred)
//	  over Join(Filter(a_only) over A,
//	            Filter(b_only) over B)
//
// A conjunct is pushable only when all variables it references belong to one
// child schema. Cross-side predicates stay above the join.
type filterPushdownOptimizer struct{}

func (optimizer filterPushdownOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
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
		switch input := typed.Input.(type) {
		case ProjectPlan:
			return optimizer.pushDownFilterThroughProject(typed, input)
		case RenamePlan:
			return optimizer.pushDownFilterThroughRename(typed, input)
		case DistinctPlan:
			return optimizer.pushDownFilterThroughDistinct(typed, input)
		case JoinPlan:
			return optimizer.pushDownFilter(typed, input), nil
		case UnionPlan:
			return optimizer.pushDownFilterThroughUnion(typed, input)
		case IntersectPlan:
			return optimizer.pushDownFilterThroughIntersect(typed, input)
		case DiffPlan:
			return optimizer.pushDownFilterThroughDiff(typed, input)
		default:
			return typed, nil
		}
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

func (optimizer filterPushdownOptimizer) pushDownFilterThroughProject(filterPlan FilterPlan, projectPlan ProjectPlan) (LogicalPlan, error) {
	if !varSetSubset(exprVarSet(filterPlan.Predicate), schemaVarSet(projectPlan.Schema)) {
		return filterPlan, nil
	}

	pushedFilter := FilterPlan{
		Pattern:   planPattern(projectPlan.Input),
		Input:     projectPlan.Input,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(projectPlan.Input)...),
	}
	input, err := optimizer.OptimizePlan(pushedFilter)
	if err != nil {
		return nil, err
	}
	projectPlan.Input = input
	projectPlan.Pattern = projectPlanPattern(planPattern(input), projectPlan.Schema)
	return projectPlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilterThroughRename(filterPlan FilterPlan, renamePlan RenamePlan) (LogicalPlan, error) {
	pushedPredicate := renameExprVar(filterPlan.Predicate, renamePlan.New, renamePlan.Old)
	pushedFilter := FilterPlan{
		Pattern:   planPattern(renamePlan.Input),
		Input:     renamePlan.Input,
		Predicate: pushedPredicate,
		Schema:    append([]VarDecl(nil), planSchema(renamePlan.Input)...),
	}
	input, err := optimizer.OptimizePlan(pushedFilter)
	if err != nil {
		return nil, err
	}
	renamePlan.Input = input
	renamePlan.Pattern = renamePlanPattern(planPattern(input), renamePlan.Old, renamePlan.New)
	return renamePlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilterThroughUnion(filterPlan FilterPlan, unionPlan UnionPlan) (LogicalPlan, error) {
	left, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(unionPlan.Left),
		Input:     unionPlan.Left,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(unionPlan.Left)...),
	})
	if err != nil {
		return nil, err
	}
	right, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(unionPlan.Right),
		Input:     unionPlan.Right,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(unionPlan.Right)...),
	})
	if err != nil {
		return nil, err
	}
	unionPlan.Left = left
	unionPlan.Right = right
	unionPlan.Pattern = planPattern(left)
	unionPlan.Schema = append([]VarDecl(nil), planSchema(left)...)
	return unionPlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilterThroughIntersect(filterPlan FilterPlan, intersectPlan IntersectPlan) (LogicalPlan, error) {
	left, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(intersectPlan.Left),
		Input:     intersectPlan.Left,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(intersectPlan.Left)...),
	})
	if err != nil {
		return nil, err
	}
	right, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(intersectPlan.Right),
		Input:     intersectPlan.Right,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(intersectPlan.Right)...),
	})
	if err != nil {
		return nil, err
	}
	intersectPlan.Left = left
	intersectPlan.Right = right
	intersectPlan.Pattern = planPattern(left)
	intersectPlan.Schema = append([]VarDecl(nil), planSchema(left)...)
	return intersectPlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilterThroughDiff(filterPlan FilterPlan, diffPlan DiffPlan) (LogicalPlan, error) {
	left, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(diffPlan.Left),
		Input:     diffPlan.Left,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(diffPlan.Left)...),
	})
	if err != nil {
		return nil, err
	}
	right, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(diffPlan.Right),
		Input:     diffPlan.Right,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(diffPlan.Right)...),
	})
	if err != nil {
		return nil, err
	}
	diffPlan.Left = left
	diffPlan.Right = right
	diffPlan.Pattern = planPattern(left)
	diffPlan.Schema = append([]VarDecl(nil), planSchema(left)...)
	return diffPlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilterThroughDistinct(filterPlan FilterPlan, distinctPlan DistinctPlan) (LogicalPlan, error) {
	input, err := optimizer.OptimizePlan(FilterPlan{
		Pattern:   planPattern(distinctPlan.Input),
		Input:     distinctPlan.Input,
		Predicate: filterPlan.Predicate,
		Schema:    append([]VarDecl(nil), planSchema(distinctPlan.Input)...),
	})
	if err != nil {
		return nil, err
	}
	distinctPlan.Input = input
	distinctPlan.Pattern = planPattern(input)
	distinctPlan.Schema = append([]VarDecl(nil), planSchema(input)...)
	return distinctPlan, nil
}

func (optimizer filterPushdownOptimizer) pushDownFilter(filterPlan FilterPlan, joinPlan JoinPlan) LogicalPlan {
	conjuncts := splitExprConjuncts(filterPlan.Predicate)
	leftSchema := schemaVarSet(planSchema(joinPlan.Left))
	rightSchema := schemaVarSet(planSchema(joinPlan.Right))

	leftPredicates := make([]Expr, 0, len(conjuncts))
	rightPredicates := make([]Expr, 0, len(conjuncts))
	remainingPredicates := make([]Expr, 0, len(conjuncts))
	for _, predicate := range conjuncts {
		vars := exprVarSet(predicate)
		inLeft := varSetSubset(vars, leftSchema)
		inRight := varSetSubset(vars, rightSchema)
		switch {
		case inLeft && inRight:
			leftPredicates = append(leftPredicates, predicate)
			rightPredicates = append(rightPredicates, predicate)
		case inLeft:
			leftPredicates = append(leftPredicates, predicate)
		case inRight:
			rightPredicates = append(rightPredicates, predicate)
		default:
			remainingPredicates = append(remainingPredicates, predicate)
		}
	}

	joinPlan.Left = wrapPlanWithFilters(joinPlan.Left, leftPredicates)
	joinPlan.Right = wrapPlanWithFilters(joinPlan.Right, rightPredicates)
	if len(remainingPredicates) == 0 {
		return joinPlan
	}
	filterPlan.Input = joinPlan
	filterPlan.Predicate = foldExprConjuncts(remainingPredicates)
	return filterPlan
}

func wrapPlanWithFilters(plan LogicalPlan, predicates []Expr) LogicalPlan {
	wrapped := plan
	for _, predicate := range predicates {
		wrapped = FilterPlan{
			Pattern:   planPattern(wrapped),
			Input:     wrapped,
			Predicate: predicate,
			Schema:    append([]VarDecl(nil), planSchema(wrapped)...),
		}
	}
	return wrapped
}

func splitExprConjuncts(expr Expr) []Expr {
	switch typed := expr.(type) {
	case And:
		parts := splitExprConjuncts(typed.Left)
		parts = append(parts, splitExprConjuncts(typed.Right)...)
		return parts
	default:
		return []Expr{expr}
	}
}

func foldExprConjuncts(exprs []Expr) Expr {
	if len(exprs) == 0 {
		panic("query optimization: cannot fold empty conjunction")
	}
	joined := exprs[0]
	for _, expr := range exprs[1:] {
		joined = And{Left: joined, Right: expr}
	}
	return joined
}
