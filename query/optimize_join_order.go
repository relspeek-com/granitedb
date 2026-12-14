package query

// joinOrderOptimizer rewrites a join tree like this:
//
//	Join(Join(A, B), C)
//	  -> flatten to [A, B, C]
//	  -> pick seed leaf with best local selectivity
//	     priority: more literals, then narrower schema
//	  -> grow the prefix greedily
//	     pick next leaf sharing the most vars with the prefix
//	  -> if nothing connects, start a new disconnected component
//	  -> fold back into a Join tree
//
// Non-join operators stay attached to their subplans while the join skeleton is
// reordered.
type joinOrderOptimizer struct{}

func (optimizer joinOrderOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
	switch typed := plan.(type) {
	case MapPlan:
		input, err := optimizer.OptimizePlan(typed.Input)
		typed.Input = input
		return typed, err

	case JoinPlan:
		return optimizer.optimizeJoinOrder(typed)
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
		return typed, nil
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

func (optimizer joinOrderOptimizer) optimizeJoinOrder(plan JoinPlan) (LogicalPlan, error) {
	left, err := optimizer.OptimizePlan(plan.Left)
	if err != nil {
		return nil, err
	}
	right, err := optimizer.OptimizePlan(plan.Right)
	if err != nil {
		return nil, err
	}

	leaves := flattenJoinLeaves(JoinPlan{
		Pattern: plan.Pattern,
		Left:    left,
		Right:   right,
		Schema:  append([]VarDecl(nil), plan.Schema...),
	})
	optimizedLeaves := optimizePatternJoinOrder(leaves)
	result := foldJoinPlans(optimizedLeaves)
	if result.err != nil {
		return nil, result.err
	}

	optimized, ok := result.plan.(JoinPlan)
	if !ok {
		return result.plan, nil
	}
	optimized.Pattern = plan.Pattern
	optimized.Schema = append([]VarDecl(nil), plan.Schema...)
	return optimized, nil
}

func flattenJoinLeaves(plan LogicalPlan) []LogicalPlan {
	join, ok := plan.(JoinPlan)
	if !ok {
		return []LogicalPlan{plan}
	}

	leaves := flattenJoinLeaves(join.Left)
	leaves = append(leaves, flattenJoinLeaves(join.Right)...)
	return leaves
}

func optimizePatternJoinOrder(leaves []LogicalPlan) []LogicalPlan {
	if len(leaves) <= 1 {
		return append([]LogicalPlan(nil), leaves...)
	}

	remaining := append([]LogicalPlan(nil), leaves...)
	ordered := make([]LogicalPlan, 0, len(leaves))
	seedIndex := filterUnconnectedLeafIndex(remaining)
	seed := remaining[seedIndex]
	ordered = append(ordered, seed)
	currentVars := schemaVarSet(planSchema(seed))
	remaining = append(remaining[:seedIndex], remaining[seedIndex+1:]...)

	for len(remaining) != 0 {
		nextIndex := filterNextConnectedLeafIndex(remaining, currentVars)
		if nextIndex == -1 {
			nextIndex = filterUnconnectedLeafIndex(remaining)
		}
		next := remaining[nextIndex]
		ordered = append(ordered, next)
		currentVars = unionVarSets(currentVars, schemaVarSet(planSchema(next)))
		remaining = append(remaining[:nextIndex], remaining[nextIndex+1:]...)
	}

	return ordered
}

func filterNextConnectedLeafIndex(leaves []LogicalPlan, currentVars map[Var]struct{}) int {
	bestIndex := -1
	bestShared := 0
	bestSchemaLen := -1
	for i, leaf := range leaves {
		shared := sharedVarCount(currentVars, planSchema(leaf))
		if shared == 0 {
			continue
		}
		schemaLen := len(planSchema(leaf))
		if shared > bestShared || (shared == bestShared && schemaLen > bestSchemaLen) {
			bestIndex = i
			bestShared = shared
			bestSchemaLen = schemaLen
		}
	}
	return bestIndex
}

func filterUnconnectedLeafIndex(leaves []LogicalPlan) int {
	bestIndex := 0
	bestLiteralCount := leafLiteralConstraintCount(leaves[0])
	bestSchemaLen := len(planSchema(leaves[0]))
	for i := 1; i < len(leaves); i++ {
		literalCount := leafLiteralConstraintCount(leaves[i])
		schemaLen := len(planSchema(leaves[i]))
		if literalCount > bestLiteralCount || (literalCount == bestLiteralCount && schemaLen < bestSchemaLen) {
			bestIndex = i
			bestLiteralCount = literalCount
			bestSchemaLen = schemaLen
		}
	}
	return bestIndex
}

func sharedVarCount(currentVars map[Var]struct{}, schema []VarDecl) int {
	shared := 0
	for _, decl := range schema {
		if _, ok := currentVars[decl.Name]; ok {
			shared++
		}
	}
	return shared
}
