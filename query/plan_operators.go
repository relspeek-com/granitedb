package query

func (queryPlanner) Join(left, right Query) planResult {
	return planJoinedQueries(left, right)
}

func planJoinedQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	joined, err := newJoinPlan(leftResult.plan, rightResult.plan)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: joined}
}

func (queryPlanner) LeftJoin(left, right Query) planResult {
	return planLeftJoinedQueries(left, right)
}

func planLeftJoinedQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	joined, err := newLeftJoinPlan(leftResult.plan, rightResult.plan)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: joined}
}

func (queryPlanner) AntiJoin(left, right Query) planResult {
	return planAntiJoinedQueries(left, right)
}

func planAntiJoinedQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	joined, err := newAntiJoinPlan(leftResult.plan, rightResult.plan)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: joined}
}

func (queryPlanner) Union(left, right Query) planResult {
	return planUnionQueries(left, right)
}

func planUnionQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	if err := ensurePlanSchemasCompatible(planSchema(leftResult.plan), planSchema(rightResult.plan)); err != nil {
		return planResult{err: err}
	}
	return planResult{plan: UnionPlan{
		Pattern: planPattern(leftResult.plan),
		Left:    leftResult.plan,
		Right:   rightResult.plan,
		Schema:  append([]VarDecl(nil), planSchema(leftResult.plan)...),
	}}
}

func (queryPlanner) Intersect(left, right Query) planResult {
	return planIntersectQueries(left, right)
}

func planIntersectQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	if err := ensurePlanSchemasCompatible(planSchema(leftResult.plan), planSchema(rightResult.plan)); err != nil {
		return planResult{err: err}
	}
	return planResult{plan: IntersectPlan{
		Pattern: planPattern(leftResult.plan),
		Left:    leftResult.plan,
		Right:   rightResult.plan,
		Schema:  append([]VarDecl(nil), planSchema(leftResult.plan)...),
	}}
}

func (queryPlanner) Diff(left, right Query) planResult {
	return planDiffQueries(left, right)
}

func planDiffQueries(left, right Query) planResult {
	leftResult := interpretQuery(left, queryPlanner{})
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretQuery(right, queryPlanner{})
	if rightResult.err != nil {
		return rightResult
	}
	if err := ensurePlanSchemasCompatible(planSchema(leftResult.plan), planSchema(rightResult.plan)); err != nil {
		return planResult{err: err}
	}
	return planResult{plan: DiffPlan{
		Pattern: planPattern(leftResult.plan),
		Left:    leftResult.plan,
		Right:   rightResult.plan,
		Schema:  append([]VarDecl(nil), planSchema(leftResult.plan)...),
	}}
}

func (queryPlanner) Filter(input Query, where Expr) planResult {
	return planFilterQuery(input, where)
}

func planFilterQuery(input Query, where Expr) planResult {
	inputResult := interpretQuery(input, queryPlanner{})
	if inputResult.err != nil {
		return inputResult
	}
	return planResult{plan: FilterPlan{
		Pattern:   planPattern(inputResult.plan),
		Input:     inputResult.plan,
		Predicate: normalizeExpr(where),
		Schema:    append([]VarDecl(nil), planSchema(inputResult.plan)...),
	}}
}

func (queryPlanner) Project(input Query, vars []Var) planResult {
	return planProjectQuery(input, vars)
}

func planProjectQuery(input Query, vars []Var) planResult {
	inputResult := interpretQuery(input, queryPlanner{})
	if inputResult.err != nil {
		return inputResult
	}
	projectedVars := dedupeVars(vars)
	schema, err := projectPlanSchema(planSchema(inputResult.plan), projectedVars)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: ProjectPlan{
		Pattern: projectPlanPattern(planPattern(inputResult.plan), schema),
		Input:   inputResult.plan,
		Vars:    projectedVars,
		Schema:  schema,
	}}
}

func (queryPlanner) Rename(input Query, oldName, newName Var) planResult {
	return planRenameQuery(input, oldName, newName)
}

func planRenameQuery(input Query, oldName, newName Var) planResult {
	inputResult := interpretQuery(input, queryPlanner{})
	if inputResult.err != nil {
		return inputResult
	}
	schema, err := renamePlanSchema(planSchema(inputResult.plan), oldName, newName)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: RenamePlan{
		Pattern: renamePlanPattern(planPattern(inputResult.plan), oldName, newName),
		Input:   inputResult.plan,
		Old:     oldName,
		New:     newName,
		Schema:  schema,
	}}
}

func (queryPlanner) Distinct(input Query) planResult {
	return planDistinctQuery(input)
}

func planDistinctQuery(input Query) planResult {
	inputResult := interpretQuery(input, queryPlanner{})
	if inputResult.err != nil {
		return inputResult
	}
	return planResult{plan: DistinctPlan{
		Pattern: planPattern(inputResult.plan),
		Input:   inputResult.plan,
		Schema:  append([]VarDecl(nil), planSchema(inputResult.plan)...),
	}}
}

func newJoinPlan(left, right LogicalPlan) (LogicalPlan, error) {
	schema, err := mergePlanSchemas(planSchema(left), planSchema(right))
	if err != nil {
		return nil, err
	}
	return JoinPlan{Pattern: mergePlanPatterns(planPattern(left), planPattern(right)), Left: left, Right: right, Schema: schema}, nil
}

func newLeftJoinPlan(left, right LogicalPlan) (LogicalPlan, error) {
	schema, err := mergePlanSchemas(planSchema(left), planSchema(right))
	if err != nil {
		return nil, err
	}
	return LeftJoinPlan{Pattern: mergePlanPatterns(planPattern(left), planPattern(right)), Left: left, Right: right, Schema: schema}, nil
}

func newAntiJoinPlan(left, right LogicalPlan) (LogicalPlan, error) {
	if _, err := mergePlanSchemas(planSchema(left), planSchema(right)); err != nil {
		return nil, err
	}
	return AntiJoinPlan{Pattern: planPattern(left), Left: left, Right: right, Schema: append([]VarDecl(nil), planSchema(left)...)}, nil
}
