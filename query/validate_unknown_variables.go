package query

// unknownVariableValidator checks that query operators and expressions only
// reference variables available in the input schema.
type unknownVariableValidator struct {
	facts *querySchemaFacts
}

func (validator unknownVariableValidator) ValidateQuery(q Query) (struct{}, error) {
	if validator.facts == nil {
		return struct{}{}, nil
	}
	return struct{}{}, interpretQuery(q, validator)
}

func (unknownVariableValidator) Match(Pattern) error {
	return nil
}

func (validator unknownVariableValidator) Join(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) LeftJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) AntiJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) Union(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) Intersect(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) Diff(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator unknownVariableValidator) Filter(input Query, where Expr) error {
	if err := validateInputQuery(input, validator.facts, validator); err != nil {
		return err
	}
	return interpretExpr(where, unknownVariableExprValidator{schema: validator.facts.Input().Schema()})
}

func (validator unknownVariableValidator) Project(input Query, vars []Var) error {
	if err := validateInputQuery(input, validator.facts, validator); err != nil {
		return err
	}
	_, err := validationSchemaProject(validator.facts.Input().Schema(), vars)
	return err
}

func (validator unknownVariableValidator) Rename(input Query, oldName, _ Var) error {
	if err := validateInputQuery(input, validator.facts, validator); err != nil {
		return err
	}
	_, err := validationSchemaRequire(validator.facts.Input().Schema(), oldName)
	return err
}

func (validator unknownVariableValidator) Distinct(input Query) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator unknownVariableValidator) Map(source Query, _ Mapping) error {
	return validateSourceQuery(source, validator.facts, validator)
}

func (validator unknownVariableValidator) withFacts(facts *querySchemaFacts) queryValidator[struct{}] {
	validator.facts = facts
	return validator
}

// unknownVariableExprValidator walks an expression and reports the first
// variable reference that is outside the provided schema.
type unknownVariableExprValidator struct {
	schema validationSchema
}

func (validator unknownVariableExprValidator) Var(name Var) error {
	_, err := validationSchemaRequire(validator.schema, name)
	return err
}

func (unknownVariableExprValidator) Literal(Value) error {
	return nil
}

func (validator unknownVariableExprValidator) Eq(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Neq(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Lt(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Lte(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Gt(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Gte(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) And(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Or(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) Not(inner Expr) error {
	return interpretExpr(inner, validator)
}

func (validator unknownVariableExprValidator) Add(left, right Expr) error {
	return validateExprPair(left, right, validator)
}

func (validator unknownVariableExprValidator) NodeComputed(_ Label, value Expr, _ Var) error {
	return interpretExpr(value, validator)
}

func (v unknownVariableExprValidator) Field(inner Expr, _ Access) error {
	return interpretExpr(inner, v)
}

func (v unknownVariableExprValidator) Change(inner Expr, _ Access, replacement Expr) error {
	return validateExprPair(inner, replacement, v)
}

func (v unknownVariableExprValidator) Binding(ref BindingExpr) error { return v.Var(ref.Name) }
