package query

import "reflect"

// boundConstNodeOptimizer rewrites pushed node-equality predicates into edge
// endpoint constraints that still preserve the original binding.
type boundConstNodeOptimizer struct{}

type nodeEqualityConstraint struct {
	name  Var
	label Label
	value Value
}

type nodeRangeConstraint struct {
	name       Var
	label      Label
	comparison ValueComparison
	value      Value
}

func (optimizer boundConstNodeOptimizer) OptimizePlan(plan LogicalPlan) (LogicalPlan, error) {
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
		rewrittenInput, remaining := optimizer.rewriteFilterInput(input, splitExprConjuncts(typed.Predicate))
		if len(remaining) == 0 {
			return rewrittenInput, nil
		}
		typed.Input = rewrittenInput
		typed.Predicate = foldExprConjuncts(remaining)
		typed.Schema = append([]VarDecl(nil), planSchema(rewrittenInput)...)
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

func (boundConstNodeOptimizer) rewriteFilterInput(input LogicalPlan, predicates []Expr) (LogicalPlan, []Expr) {
	current := input
	remaining := make([]Expr, 0, len(predicates))
	for _, predicate := range predicates {
		constraint, ok := extractNodeEqualityConstraint(predicate, planSchema(current))
		if ok {
			rewritten, ok := rewritePlanWithNodeConstraint(current, constraint)
			if !ok {
				remaining = append(remaining, predicate)
				continue
			}
			current = rewritten
			continue
		}
		rangeConstraint, ok := extractNodeRangeConstraint(predicate, planSchema(current))
		if !ok {
			remaining = append(remaining, predicate)
			continue
		}
		rewritten, ok := rewritePlanWithNodeRangeConstraint(current, rangeConstraint)
		if !ok {
			remaining = append(remaining, predicate)
			continue
		}
		current = rewritten
	}
	return current, remaining
}

func extractNodeEqualityConstraint(predicate Expr, schema []VarDecl) (nodeEqualityConstraint, bool) {
	eq, ok := normalizeExpr(predicate).(Eq)
	if !ok {
		return nodeEqualityConstraint{}, false
	}
	if constraint, ok := buildNodeEqualityConstraint(eq.Left, eq.Right, schema); ok {
		return constraint, true
	}
	return buildNodeEqualityConstraint(eq.Right, eq.Left, schema)
}

func buildNodeEqualityConstraint(left, right Expr, schema []VarDecl) (nodeEqualityConstraint, bool) {
	name, ok := scalarNodeVariable(left)
	if !ok {
		return nodeEqualityConstraint{}, false
	}
	value, ok := right.(Value)
	if !ok {
		return nodeEqualityConstraint{}, false
	}
	for _, decl := range schema {
		if decl.Name != name || decl.Kind != VarKindNode || decl.Label == "" {
			continue
		}
		return nodeEqualityConstraint{name: name, label: decl.Label, value: value}, true
	}
	return nodeEqualityConstraint{}, false
}

func extractNodeRangeConstraint(predicate Expr, schema []VarDecl) (nodeRangeConstraint, bool) {
	normalized := normalizeExpr(predicate)
	switch typed := normalized.(type) {
	case Lt:
		if constraint, ok := buildNodeRangeConstraint(typed.Left, typed.Right, ValueComparisonLt, schema); ok {
			return constraint, true
		}
		return buildNodeRangeConstraint(typed.Right, typed.Left, FlipValueComparison(ValueComparisonLt), schema)
	case Lte:
		if constraint, ok := buildNodeRangeConstraint(typed.Left, typed.Right, ValueComparisonLte, schema); ok {
			return constraint, true
		}
		return buildNodeRangeConstraint(typed.Right, typed.Left, FlipValueComparison(ValueComparisonLte), schema)
	case Gt:
		if constraint, ok := buildNodeRangeConstraint(typed.Left, typed.Right, ValueComparisonGt, schema); ok {
			return constraint, true
		}
		return buildNodeRangeConstraint(typed.Right, typed.Left, FlipValueComparison(ValueComparisonGt), schema)
	case Gte:
		if constraint, ok := buildNodeRangeConstraint(typed.Left, typed.Right, ValueComparisonGte, schema); ok {
			return constraint, true
		}
		return buildNodeRangeConstraint(typed.Right, typed.Left, FlipValueComparison(ValueComparisonGte), schema)
	default:
		return nodeRangeConstraint{}, false
	}
}

func buildNodeRangeConstraint(left, right Expr, comparison ValueComparison, schema []VarDecl) (nodeRangeConstraint, bool) {
	name, ok := scalarNodeVariable(left)
	if !ok {
		return nodeRangeConstraint{}, false
	}
	value, ok := right.(Value)
	if !ok {
		return nodeRangeConstraint{}, false
	}
	for _, decl := range schema {
		if decl.Name != name || decl.Kind != VarKindNode || decl.Label == "" {
			continue
		}
		return nodeRangeConstraint{name: name, label: decl.Label, comparison: comparison, value: value}, true
	}
	return nodeRangeConstraint{}, false
}

func rewriteEdgeWithNodeConstraint(edge EdgePattern, constraint nodeEqualityConstraint) (EdgePattern, bool) {
	from, fromChanged, fromSatisfied := rewriteNodeWithConstraint(edge.From, constraint)
	to, toChanged, toSatisfied := rewriteNodeWithConstraint(edge.To, constraint)
	switch {
	case fromChanged:
		edge.From = from
		return edge, true
	case toChanged:
		edge.To = to
		return edge, true
	case fromSatisfied || toSatisfied:
		return edge, true
	default:
		return EdgePattern{}, false
	}
}

func rewritePathWithNodeConstraint(pathEdge PathEdge, constraint nodeEqualityConstraint) (PathEdge, bool) {
	from, fromChanged, fromSatisfied := rewriteNodeWithConstraint(pathEdge.From, constraint)
	to, toChanged, toSatisfied := rewriteNodeWithConstraint(pathEdge.To, constraint)
	switch {
	case fromChanged:
		pathEdge.From = from
		return pathEdge, true
	case toChanged:
		pathEdge.To = to
		return pathEdge, true
	case fromSatisfied || toSatisfied:
		return pathEdge, true
	default:
		return PathEdge{}, false
	}
}

func rewriteNodeWithConstraint(node NodeExpr, constraint nodeEqualityConstraint) (NodeExpr, bool, bool) {
	switch typed := node.(type) {
	case NodeVar:
		if typed.Bind != constraint.name || typed.Label != constraint.label {
			return node, false, false
		}
		return NodeBoundConst{Label: typed.Label, Bind: typed.Bind, Value: constraint.value}, true, true
	case NodeBoundConst:
		if typed.Bind != constraint.name || typed.Label != constraint.label {
			return node, false, false
		}
		if !reflect.DeepEqual(typed.Value, constraint.value) {
			return node, false, false
		}
		return node, false, true
	default:
		return node, false, false
	}
}

func scalarNodeVariable(expr Expr) (Var, bool) {
	field, ok := expr.(FieldExpr)
	if !ok || field.Field != AccessValue {
		return "", false
	}
	if ref, ok := field.Inner.(BindingExpr); ok {
		return ref.Name, ref.Kind == VarKindNode && !ref.Constrained
	}
	name, ok := field.Inner.(Var)
	return name, ok
}
