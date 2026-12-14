package query

func rewritePlanWithNodeConstraint(plan LogicalPlan, constraint nodeEqualityConstraint) (LogicalPlan, bool) {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		if typed.Bind != constraint.name || typed.Label != constraint.label {
			return nil, false
		}
		node := NodeBoundConst{Label: typed.Label, Bind: typed.Bind, Value: constraint.value}
		return MatchBoundConstNodePlan{
			Pattern: Merge(node),
			Label:   typed.Label,
			Bind:    typed.Bind,
			Value:   constraint.value,
			Schema:  append([]VarDecl(nil), typed.Schema...),
		}, true
	case MatchEdgePlan:
		edge, ok := rewriteEdgeWithNodeConstraint(typed.Edge, constraint)
		if !ok {
			return nil, false
		}
		typed.Edge = edge
		typed.Pattern = Merge(edge)
		return typed, true
	case MatchPathPlan:
		pathEdge, ok := rewritePathWithNodeConstraint(typed.PathEdge, constraint)
		if !ok {
			return nil, false
		}
		typed.PathEdge = pathEdge
		typed.Pattern = Merge(pathEdge)
		typed.Schema = pathPlanSchema(pathEdge)
		return typed, true
	case JoinPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		schema, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right))
		if err != nil {
			panic(err)
		}
		typed.Pattern = mergePlanPatterns(planPattern(typed.Left), planPattern(typed.Right))
		typed.Schema = schema
		return typed, true
	case LeftJoinPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		if !leftChanged {
			return nil, false
		}
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		typed.Left = left
		if rightChanged {
			typed.Right = right
		}
		schema, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right))
		if err != nil {
			panic(err)
		}
		typed.Pattern = mergePlanPatterns(planPattern(typed.Left), planPattern(typed.Right))
		typed.Schema = schema
		return typed, true
	case AntiJoinPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		if !leftChanged {
			return nil, false
		}
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		typed.Left = left
		if rightChanged {
			typed.Right = right
		}
		if _, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right)); err != nil {
			panic(err)
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case UnionPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case IntersectPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case DiffPlan:
		left, leftChanged := rewritePlanWithNodeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case FilterPlan:
		input, ok := rewritePlanWithNodeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = planPattern(input)
		typed.Schema = append([]VarDecl(nil), planSchema(input)...)
		return typed, true
	case ProjectPlan:
		input, ok := rewritePlanWithNodeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = projectPlanPattern(planPattern(input), typed.Schema)
		return typed, true
	case RenamePlan:
		input, ok := rewritePlanWithNodeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = renamePlanPattern(planPattern(input), typed.Old, typed.New)
		return typed, true
	case DistinctPlan:
		input, ok := rewritePlanWithNodeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = planPattern(input)
		typed.Schema = append([]VarDecl(nil), planSchema(input)...)
		return typed, true
	default:
		return nil, false
	}
}

func rewritePlanWithNodeRangeConstraint(plan LogicalPlan, constraint nodeRangeConstraint) (LogicalPlan, bool) {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		if typed.Bind != constraint.name || typed.Label != constraint.label {
			return nil, false
		}
		return MatchBoundRangeNodePlan{
			Pattern:    typed.Pattern,
			Label:      typed.Label,
			Bind:       typed.Bind,
			Comparison: constraint.comparison,
			Value:      constraint.value,
			Schema:     append([]VarDecl(nil), typed.Schema...),
		}, true
	case JoinPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		schema, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right))
		if err != nil {
			panic(err)
		}
		typed.Pattern = mergePlanPatterns(planPattern(typed.Left), planPattern(typed.Right))
		typed.Schema = schema
		return typed, true
	case LeftJoinPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		if !leftChanged {
			return nil, false
		}
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		typed.Left = left
		if rightChanged {
			typed.Right = right
		}
		schema, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right))
		if err != nil {
			panic(err)
		}
		typed.Pattern = mergePlanPatterns(planPattern(typed.Left), planPattern(typed.Right))
		typed.Schema = schema
		return typed, true
	case AntiJoinPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		if !leftChanged {
			return nil, false
		}
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		typed.Left = left
		if rightChanged {
			typed.Right = right
		}
		if _, err := mergePlanSchemas(planSchema(typed.Left), planSchema(typed.Right)); err != nil {
			panic(err)
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case UnionPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case IntersectPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case DiffPlan:
		left, leftChanged := rewritePlanWithNodeRangeConstraint(typed.Left, constraint)
		right, rightChanged := rewritePlanWithNodeRangeConstraint(typed.Right, constraint)
		if !leftChanged && !rightChanged {
			return nil, false
		}
		if leftChanged {
			typed.Left = left
		}
		if rightChanged {
			typed.Right = right
		}
		typed.Pattern = planPattern(typed.Left)
		typed.Schema = append([]VarDecl(nil), planSchema(typed.Left)...)
		return typed, true
	case FilterPlan:
		input, ok := rewritePlanWithNodeRangeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = planPattern(input)
		typed.Schema = append([]VarDecl(nil), planSchema(input)...)
		return typed, true
	case ProjectPlan:
		input, ok := rewritePlanWithNodeRangeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = projectPlanPattern(planPattern(input), typed.Schema)
		return typed, true
	case RenamePlan:
		input, ok := rewritePlanWithNodeRangeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = renamePlanPattern(planPattern(input), typed.Old, typed.New)
		return typed, true
	case DistinctPlan:
		input, ok := rewritePlanWithNodeRangeConstraint(typed.Input, constraint)
		if !ok {
			return nil, false
		}
		typed.Input = input
		typed.Pattern = planPattern(input)
		typed.Schema = append([]VarDecl(nil), planSchema(input)...)
		return typed, true
	default:
		return nil, false
	}
}
