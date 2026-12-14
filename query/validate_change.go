package query

func (v typeExprValidator) Change(inner Expr, field Access, replacement Expr) exprValidationResult {
	entity := interpretExpr(inner, v)
	if entity.err != nil {
		return entity
	}
	value := interpretExpr(replacement, v)
	if value.err != nil {
		return value
	}
	switch field {
	case AccessValue:
		if entity.valueType == typeNode && (value.valueType < typeNode || value.valueType == typeUnknown) {
			entity.nodeType = value.valueType
			entity.nodeTypeKnown = value.valueType != typeUnknown
			return entity
		}
	case AccessLabel:
		label, ok := normalizeExpr(replacement).(Lit[string])
		if (entity.valueType == typeNode || entity.valueType == typeEdge) && ok && label.V != "" {
			entity.label = label.V
			return entity
		}
	case AccessFrom, AccessTo:
		if entity.valueType == typeEdge && value.valueType == typeNode {
			return entity
		}
	}
	return exprValidationResult{err: mapError("invalid entity field replacement")}
}
