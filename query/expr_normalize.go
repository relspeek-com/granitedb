package query

func normalizeExpr(expr Expr) Expr {
	switch typed := expr.(type) {
	case ExprBuilder:
		return normalizeExpr(typed.p)
	case NodeExpression:
		return normalizeExpr(typed.expr)
	case PathExpression:
		return normalizeExpr(typed.expr)
	case EdgeExpression:
		return normalizeExpr(typed.expr)
	case ChangeExpr:
		return ChangeExpr{normalizeExpr(typed.Inner), typed.Field, normalizeExpr(typed.Replacement)}
	case FieldExpr:
		return FieldExpr{normalizeExpr(typed.Inner), typed.Field}
	case BindingExpr:
		return typed.Name
	case NodeComputed:
		typed.Value = normalizeExpr(typed.Value)
		return typed
	case Var:
		return typed
	case Lit[string]:
		return typed
	case Lit[int64]:
		return typed
	case Lit[float64]:
		return typed
	case Lit[bool]:
		return typed
	case Eq:
		return Eq{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Neq:
		return Neq{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Lt:
		return Lt{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Lte:
		return Lte{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Gt:
		return Gt{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Gte:
		return Gte{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case And:
		return And{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Or:
		return Or{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	case Not:
		return Not{Inner: normalizeExpr(typed.Inner)}
	case Add:
		return Add{Left: normalizeExpr(typed.Left), Right: normalizeExpr(typed.Right)}
	default:
		panic("query planning: unsupported expression normalization")
	}
}
