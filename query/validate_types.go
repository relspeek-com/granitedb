package query

// invalidTypeUsageValidator checks type compatibility for node constants and
// predicate expressions.
type invalidTypeUsageValidator struct {
	labelTypes validatedLabelTypes
	facts      *querySchemaFacts
}

func (validator invalidTypeUsageValidator) ValidateQuery(q Query) (struct{}, error) {
	if validator.facts == nil {
		return struct{}{}, nil
	}
	err := interpretQuery(q, validator)
	if err == nil {
		propagateExpressionTypes(validator.facts, validator.labelTypes)
	}
	return struct{}{}, err
}

func (validator invalidTypeUsageValidator) Match(pattern Pattern) error {
	return interpretPattern(pattern, invalidTypePatternValidator{labelTypes: validator.labelTypes})
}

func (validator invalidTypeUsageValidator) Join(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) LeftJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) AntiJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Union(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Intersect(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Diff(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Filter(input Query, where Expr) error {
	if err := validateInputQuery(input, validator.facts, validator); err != nil {
		return err
	}
	return validatePredicateTypes(where, refineExpressionSchema(validator.facts.Input().Schema(), where), validator.labelTypes)
}

func (validator invalidTypeUsageValidator) Project(input Query, _ []Var) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Rename(input Query, _, _ Var) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Distinct(input Query) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator invalidTypeUsageValidator) Map(source Query, mapping Mapping) error {
	if err := validateSourceQuery(source, validator.facts, validator); err != nil {
		return err
	}
	_, decls, _, err := compileMapping(mapping, validator.facts.Source().Schema(), validator.labelTypes)
	if err == nil && len(mapping.Contracts) > 0 {
		_, decls, err = compileContractMapping(Pattern{}, validator.facts.Source().Schema(), nil, mapping.Contracts, validator.labelTypes)
	}
	if err == nil {
		for _, decl := range decls {
			validator.facts.output[decl.Name] = decl
		}
	}
	return err
}

func (validator invalidTypeUsageValidator) withFacts(facts *querySchemaFacts) queryValidator[struct{}] {
	validator.facts = facts
	return validator
}

// invalidTypePatternValidator checks node constants inside patterns against the
// registered label value types.
type invalidTypePatternValidator struct {
	labelTypes validatedLabelTypes
}

func (invalidTypePatternValidator) Zero() error {
	return nil
}

func (invalidTypePatternValidator) Merge(left, right error) error {
	if left != nil {
		return left
	}
	return right
}

func (validator invalidTypePatternValidator) Node(node NodeExpr) error {
	return interpretNodeExpr(node, validator)
}

func (validator invalidTypePatternValidator) Edge(edge EdgePattern) error {
	if err := interpretNodeExpr(edge.From, validator); err != nil {
		return err
	}
	return interpretNodeExpr(edge.To, validator)
}

func (validator invalidTypePatternValidator) PathEdge(pathEdge PathEdge) error {
	if err := interpretNodeExpr(pathEdge.From, validator); err != nil {
		return err
	}
	return interpretNodeExpr(pathEdge.To, validator)
}

func (invalidTypePatternValidator) NodeVar(Label, Var) error {
	return nil
}

func (validator invalidTypePatternValidator) NodeConst(label Label, value Value) error {
	if label == "" || value == nil {
		return nil
	}
	registeredType, err := validator.labelTypes.registeredType(label)
	if err != nil {
		return err
	}
	if value.Type() != registeredType {
		return newQueryValidationError(
			errQueryValidationInvalidTypeUsage,
			"query validation: label %q expects %s but got %s",
			label,
			valueTypeName(registeredType),
			valueTypeName(value.Type()),
		)
	}
	return nil
}

func (validator invalidTypePatternValidator) NodeBoundConst(label Label, _ Var, value Value) error {
	return validator.NodeConst(label, value)
}

func (invalidTypePatternValidator) NodeComputed(Label, Expr, Var) error {
	return mapError("match node value must be a literal")
}

func (invalidTypePatternValidator) NodeAnon() error {
	return nil
}

type exprValidationResult struct {
	valueType     ValueType
	label         Label
	nodeType      ValueType
	nodeTypeKnown bool
	err           error
}

// typeExprValidator interprets expressions into their resulting value type and
// reports the first type error it encounters.
type typeExprValidator struct {
	schema     validationSchema
	labelTypes validatedLabelTypes
}

func validatePredicateTypes(expr Expr, schema validationSchema, labelTypes validatedLabelTypes) error {
	result := interpretExpr(expr, typeExprValidator{schema: schema, labelTypes: labelTypes})
	if result.err != nil {
		return result.err
	}
	if result.valueType != TypeBool {
		return newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: filter predicate must be bool")
	}
	return nil
}

func (interpreter typeExprValidator) Var(name Var) exprValidationResult {
	decl, err := validationSchemaRequire(interpreter.schema, name)
	if err != nil {
		return exprValidationResult{err: err}
	}
	typ, known := interpreter.labelTypes[decl.Label]
	if decl.ValueTypeKnown {
		typ, known = decl.ValueType, true
	}
	return exprValidationResult{valueType: entityValueType(decl.Kind), label: decl.Label, nodeType: typ, nodeTypeKnown: known}

}

func (typeExprValidator) Literal(value Value) exprValidationResult {
	return exprValidationResult{valueType: value.Type()}
}

func (interpreter typeExprValidator) Eq(left, right Expr) exprValidationResult {
	return interpreter.validateComparableOperands(left, right)
}

func (interpreter typeExprValidator) Neq(left, right Expr) exprValidationResult {
	return interpreter.validateComparableOperands(left, right)
}

func (interpreter typeExprValidator) Lt(left, right Expr) exprValidationResult {
	return interpreter.validateOrderedOperands(left, right)
}

func (interpreter typeExprValidator) Lte(left, right Expr) exprValidationResult {
	return interpreter.validateOrderedOperands(left, right)
}

func (interpreter typeExprValidator) Gt(left, right Expr) exprValidationResult {
	return interpreter.validateOrderedOperands(left, right)
}

func (interpreter typeExprValidator) Gte(left, right Expr) exprValidationResult {
	return interpreter.validateOrderedOperands(left, right)
}

func (interpreter typeExprValidator) And(left, right Expr) exprValidationResult {
	interpreter.schema = refineExpressionSchema(interpreter.schema, And{left, right})
	return interpreter.validateBooleanOperands(left, right)
}

func (interpreter typeExprValidator) Or(left, right Expr) exprValidationResult {
	return interpreter.validateBooleanOperands(left, right)
}

func (interpreter typeExprValidator) Not(inner Expr) exprValidationResult {
	innerResult := interpretExpr(inner, interpreter)
	if innerResult.err != nil {
		return innerResult
	}
	if innerResult.valueType != TypeBool {
		return exprValidationResult{err: newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: boolean operator requires bool operand")}
	}
	return exprValidationResult{valueType: TypeBool}
}

func (interpreter typeExprValidator) Add(left, right Expr) exprValidationResult {
	leftResult := interpretExpr(left, interpreter)
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretExpr(right, interpreter)
	if rightResult.err != nil {
		return rightResult
	}
	if leftResult.valueType == typeUnknown || rightResult.valueType == typeUnknown {
		return exprValidationResult{valueType: typeUnknown}
	}
	if leftResult.valueType != rightResult.valueType || (leftResult.valueType != TypeInt64 && leftResult.valueType != TypeFloat64) {
		return exprValidationResult{err: newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: addition requires matching int64 or float64 operands")}
	}
	return exprValidationResult{valueType: leftResult.valueType}
}

func (interpreter typeExprValidator) validateComparableOperands(left, right Expr) exprValidationResult {
	leftResult := interpretExpr(left, interpreter)
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretExpr(right, interpreter)
	if rightResult.err != nil {
		return rightResult
	}
	if leftResult.valueType != rightResult.valueType && leftResult.valueType != typeUnknown && rightResult.valueType != typeUnknown {
		return exprValidationResult{err: newQueryValidationError(
			errQueryValidationInvalidTypeUsage,
			"query validation: cannot compare %s to %s",
			valueTypeName(leftResult.valueType),
			valueTypeName(rightResult.valueType),
		)}
	}
	return exprValidationResult{valueType: TypeBool}
}

func (interpreter typeExprValidator) validateBooleanOperands(left, right Expr) exprValidationResult {
	leftResult := interpretExpr(left, interpreter)
	if leftResult.err != nil {
		return leftResult
	}
	rightResult := interpretExpr(right, interpreter)
	if rightResult.err != nil {
		return rightResult
	}
	if leftResult.valueType != TypeBool || rightResult.valueType != TypeBool {
		return exprValidationResult{err: newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: boolean operator requires bool operands")}
	}
	return exprValidationResult{valueType: TypeBool}
}

const (
	typeNode ValueType = 100 + iota
	typeEdge
	typePath
	typeUnknown
)

func entityValueType(kind VarKind) ValueType { return typeNode + ValueType(kind) }
func (v typeExprValidator) Field(inner Expr, field Access) exprValidationResult {
	result := interpretExpr(inner, v)
	if result.err != nil {
		return result
	}
	switch field {
	case AccessValue:
		if result.valueType == typeNode {
			if result.nodeTypeKnown {
				return exprValidationResult{valueType: result.nodeType}
			}
			if result.label == "" || v.labelTypes == nil {
				return exprValidationResult{valueType: typeUnknown}
			}
			typ, err := v.labelTypes.registeredType(result.label)
			return exprValidationResult{valueType: typ, err: err}
		}
	case AccessLabel:
		if result.valueType == typeNode || result.valueType == typeEdge {
			return exprValidationResult{valueType: TypeString}
		}
	case AccessFrom, AccessTo:
		if result.valueType == typeEdge {
			return exprValidationResult{valueType: typeNode}
		}
	}
	return exprValidationResult{err: newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: invalid entity field access")}
}

func (v typeExprValidator) validateOrderedOperands(left, right Expr) exprValidationResult {
	result := v.validateComparableOperands(left, right)
	if result.err != nil {
		return result
	}
	l, r := interpretExpr(left, v), interpretExpr(right, v)
	if l.valueType != r.valueType || (l.valueType != TypeString && l.valueType != TypeInt64 && l.valueType != TypeFloat64) {
		return exprValidationResult{err: mapError("ordered comparison requires a known, matching scalar type")}
	}
	return result
}

func (v typeExprValidator) Binding(ref BindingExpr) exprValidationResult {
	if ref.Constrained {
		return exprValidationResult{err: mapError("binding reference %q contains matching constraints", ref.Name)}
	}
	decl, err := validationSchemaRequire(v.schema, ref.Name)
	if err != nil {
		return exprValidationResult{err: err}
	}
	if decl.Kind != ref.Kind {
		return exprValidationResult{err: mapError("binding %q has the wrong entity kind", ref.Name)}
	}
	return v.Var(ref.Name)
}

func (v typeExprValidator) NodeComputed(label Label, value Expr, bind Var) exprValidationResult {
	if label == "" || bind == "" {
		return exprValidationResult{err: mapError("new bound output node requires label, value and binding")}
	}
	result := interpretExpr(value, v)
	if result.err != nil {
		return result
	}
	if result.valueType == typeUnknown {
		if v.labelTypes == nil {
			return exprValidationResult{valueType: typeNode, label: label}
		}
		return exprValidationResult{err: mapError("computed output node value must be a known scalar")}
	}
	if result.valueType >= typeNode {
		return exprValidationResult{err: mapError("computed output node value must be a known scalar")}
	}
	if registered, ok := v.labelTypes[label]; ok && registered != result.valueType {
		return exprValidationResult{err: newQueryValidationError(errQueryValidationInvalidTypeUsage, "query validation: label %q expects %s but got %s", label, valueTypeName(registered), valueTypeName(result.valueType))}
	}
	return exprValidationResult{valueType: typeNode, label: label, nodeType: result.valueType, nodeTypeKnown: true}
}
