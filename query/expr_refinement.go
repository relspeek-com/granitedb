package query

// Only unconditional label equalities narrow a binding. OR and NOT deliberately
// provide no type evidence. This pass runs before optimization.
func refineExpressionSchema(schema validationSchema, expr Expr) validationSchema {
	narrowed := schema.clone()
	var visit func(Expr)
	visit = func(expr Expr) {
		switch e := normalizeExpr(expr).(type) {
		case And:
			visit(e.Left)
			visit(e.Right)
		case Eq:
			name, label, ok := labelEquality(e.Left, e.Right)
			if !ok {
				name, label, ok = labelEquality(e.Right, e.Left)
			}
			if !ok {
				return
			}
			decl, exists := narrowed[name]
			if exists && decl.Label == "" {
				decl.Label = label
				narrowed[name] = decl
			}
		}
	}
	visit(expr)
	return narrowed
}
func labelEquality(left, right Expr) (Var, Label, bool) {
	field, ok := left.(FieldExpr)
	if !ok || field.Field != AccessLabel {
		return "", "", false
	}
	name, ok := field.Inner.(Var)
	if !ok {
		return "", "", false
	}
	label, ok := right.(Lit[string])
	return name, label.V, ok
}

// Carry inferred value types through projections, renames and filters. Map may
// introduce labels absent from the stored schema, so registration is not the
// only source of type evidence.
func propagateExpressionTypes(facts *querySchemaFacts, registered validatedLabelTypes) {
	inferred := map[Label]ValueType{}
	conflicting := map[Label]bool{}
	for _, child := range []*querySchemaFacts{facts.input, facts.left, facts.right} {
		if child == nil {
			continue
		}
		for _, decl := range child.output {
			if decl.Kind != VarKindNode || !decl.ValueTypeKnown || decl.Label == "" {
				continue
			}
			if typ, ok := inferred[decl.Label]; ok && typ != decl.ValueType {
				conflicting[decl.Label] = true
			}
			inferred[decl.Label] = decl.ValueType
		}
	}
	for name, decl := range facts.output {
		if decl.Kind != VarKindNode || decl.ValueTypeKnown {
			continue
		}
		typ, ok := inferred[decl.Label]
		if !ok {
			typ, ok = registered[decl.Label]
		}
		if ok && !conflicting[decl.Label] {
			decl.ValueType = typ
			decl.ValueTypeKnown = true
			facts.output[name] = decl
		}
	}
}
