package query

// queryShapeValidator rejects query trees that interpreter-based validators
// cannot traverse safely.
type queryShapeValidator struct{}

func (queryShapeValidator) ValidateQuery(q Query) (struct{}, error) {
	if !isValidQuery(q) {
		return struct{}{}, newQueryValidationError(errQueryValidationInvalidQuery, "query validation: query must not be nil or contain empty expressions")
	}
	return struct{}{}, nil
}

func isValidQuery(q Query) bool {
	switch typed := q.(type) {
	case QueryBuilder:
		return isValidQuery(typed.q)
	case MatchQuery:
		return true
	case JoinQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case LeftJoinQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case AntiJoinQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case UnionQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case IntersectQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case DiffQuery:
		return isValidQuery(typed.Left) && isValidQuery(typed.Right)
	case FilterQuery:
		return isValidQuery(typed.Input) && isValidExpr(typed.Where)
	case ProjectQuery:
		return isValidQuery(typed.Input)
	case RenameQuery:
		return isValidQuery(typed.Input)
	case DistinctQuery:
		return isValidQuery(typed.Input)
	case MapQuery:
		return isValidQuery(typed.Source) && isValidMapping(typed.Mapping)
	default:
		return false
	}
}

func isValidMapping(mapping Mapping) bool {
	for _, expr := range mapping.Expressions {
		if !isValidExpr(expr) {
			return false
		}
	}
	for _, contract := range mapping.Contracts {
		if len(contract.Nodes) < 2 || contract.Into.Label == "" || contract.Into.Value == nil {
			return false
		}
	}
	return true
}

func isValidExpr(expr Expr) bool {
	switch typed := expr.(type) {
	case ExprBuilder:
		return isValidExpr(typed.p)
	case NodeExpression:
		return isValidExpr(typed.expr)
	case PathExpression:
		return isValidExpr(typed.expr)
	case EdgeExpression:
		return isValidExpr(typed.expr)
	case BindingExpr:
		return true
	case NodeComputed:
		return typed.Label != "" && typed.Bind != "" && isValidExpr(typed.Value)
	case ChangeExpr:
		return isValidExpr(typed.Inner) && isValidExpr(typed.Replacement)
	case FieldExpr:
		return isValidExpr(typed.Inner)
	case Var:
		return true
	case Lit[string]:
		return true
	case Lit[int64]:
		return true
	case Lit[float64]:
		return true
	case Lit[bool]:
		return true
	case Eq:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Neq:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Lt:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Lte:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Gt:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Gte:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case And:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Or:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	case Not:
		return isValidExpr(typed.Inner)
	case Add:
		return isValidExpr(typed.Left) && isValidExpr(typed.Right)
	default:
		return false
	}
}
