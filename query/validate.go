package query

// Validate checks query labels and variable usage against the registered graph schema.
func Validate(q Query, schema Schema) error {
	if _, err := andValidator([]queryValidator[struct{}]{
		queryShapeValidator{},
		pathShapeValidator{},
	}).ValidateQuery(q); err != nil {
		return err
	}
	schema = schema.Clone()
	labels, err := (unregisteredLabelValidator{schema: schema}).ValidateQuery(q)
	if err != nil {
		return err
	}

	facts, err := querySchemaValidator{}.ValidateQuery(q)
	if err != nil {
		return err
	}
	_, err = andValidator([]queryValidator[struct{}]{
		unknownVariableValidator{facts: &facts},
		missingMapSourceBindingValidator{facts: &facts},
		invalidTypeUsageValidator{labelTypes: labels, facts: &facts},
	}).ValidateQuery(q)
	return err
}
