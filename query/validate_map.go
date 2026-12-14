package query

// missingMapSourceBindingValidator checks that every variable used in a
// map pattern is available from the map source query.
type missingMapSourceBindingValidator struct {
	facts *querySchemaFacts
}

func (validator missingMapSourceBindingValidator) ValidateQuery(q Query) (struct{}, error) {
	if validator.facts == nil {
		return struct{}{}, nil
	}
	return struct{}{}, interpretQuery(q, validator)
}

func (missingMapSourceBindingValidator) Match(Pattern) error {
	return nil
}

func (validator missingMapSourceBindingValidator) Join(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) LeftJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) AntiJoin(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Union(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Intersect(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Diff(left, right Query) error {
	return validateFactPair(left, right, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Filter(input Query, _ Expr) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Project(input Query, _ []Var) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Rename(input Query, _, _ Var) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Distinct(input Query) error {
	return validateInputQuery(input, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) Map(source Query, mapping Mapping) error {
	return validateSourceQuery(source, validator.facts, validator)
}

func (validator missingMapSourceBindingValidator) withFacts(facts *querySchemaFacts) queryValidator[struct{}] {
	validator.facts = facts
	return validator
}
