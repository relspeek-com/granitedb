package query

type validatedLabelTypes map[Label]ValueType

func (labelTypes validatedLabelTypes) registeredType(label Label) (ValueType, error) {
	registeredType, ok := labelTypes[label]
	if !ok {
		return 0, newQueryValidationError(errQueryValidationUnregisteredLabel, "query validation: unregistered label %q", label)
	}
	return registeredType, nil
}

// unregisteredLabelValidator checks that every referenced node label is known
// to the supplied label-type registry.
type unregisteredLabelValidator struct {
	schema Schema
}

func (validator unregisteredLabelValidator) ValidateQuery(q Query) (validatedLabelTypes, error) {
	if err := interpretQuery(q, validator); err != nil {
		return nil, err
	}
	return validatedLabelTypes(validator.schema.NodeLabels), nil
}

func (validator unregisteredLabelValidator) Match(pattern Pattern) error {
	return interpretPattern(pattern, validator)
}

func (validator unregisteredLabelValidator) Join(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) LeftJoin(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) AntiJoin(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) Union(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) Intersect(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) Diff(left, right Query) error {
	return validateQueryPair(left, right, validator)
}

func (validator unregisteredLabelValidator) Filter(input Query, _ Expr) error {
	_, err := validator.ValidateQuery(input)
	return err
}

func (validator unregisteredLabelValidator) Project(input Query, _ []Var) error {
	_, err := validator.ValidateQuery(input)
	return err
}

func (validator unregisteredLabelValidator) Rename(input Query, _, _ Var) error {
	_, err := validator.ValidateQuery(input)
	return err
}

func (validator unregisteredLabelValidator) Distinct(input Query) error {
	_, err := validator.ValidateQuery(input)
	return err
}

func (validator unregisteredLabelValidator) Map(source Query, mapping Mapping) error {
	_, err := validator.ValidateQuery(source)
	return err
}

func (unregisteredLabelValidator) Zero() error {
	return nil
}

func (unregisteredLabelValidator) Merge(left, right error) error {
	if left != nil {
		return left
	}
	return right
}

func (validator unregisteredLabelValidator) Node(node NodeExpr) error {
	return interpretNodeExpr(node, validator)
}

func (validator unregisteredLabelValidator) Edge(edge EdgePattern) error {
	if err := validator.validateEdgeRegistered(edge.Label); err != nil {
		return err
	}
	if err := interpretNodeExpr(edge.From, validator); err != nil {
		return err
	}
	return interpretNodeExpr(edge.To, validator)
}

func (validator unregisteredLabelValidator) PathEdge(pathEdge PathEdge) error {
	if err := interpretNodeExpr(pathEdge.From, validator); err != nil {
		return err
	}
	if err := interpretNodeExpr(pathEdge.To, validator); err != nil {
		return err
	}
	return interpretPathExpr(pathEdge.Path, validator)
}

func (validator unregisteredLabelValidator) NodeVar(label Label, _ Var) error {
	return validator.validateNodeRegistered(label)
}

func (validator unregisteredLabelValidator) NodeConst(label Label, _ Value) error {
	return validator.validateNodeRegistered(label)
}

func (validator unregisteredLabelValidator) NodeBoundConst(label Label, _ Var, _ Value) error {
	return validator.validateNodeRegistered(label)
}

func (validator unregisteredLabelValidator) NodeComputed(label Label, _ Expr, _ Var) error {
	if err := validator.validateNodeRegistered(label); err != nil {
		return err
	}
	return mapError("match node value must be a literal")
}

func (unregisteredLabelValidator) NodeAnon() error {
	return nil
}

func (validator unregisteredLabelValidator) EdgeStep(label Label) error {
	return validator.validateEdgeRegistered(label)
}

func (validator unregisteredLabelValidator) Through(edgeLabel, nodeLabel Label) error {
	if err := validator.validateEdgeRegistered(edgeLabel); err != nil {
		return err
	}
	return validator.validateNodeRegistered(nodeLabel)
}

func (validator unregisteredLabelValidator) PathSeq(steps []PathExpr) error {
	for _, step := range steps {
		if err := interpretPathExpr(step, validator); err != nil {
			return err
		}
	}
	return nil
}

func (validator unregisteredLabelValidator) PathAlt(options []PathExpr) error {
	for _, option := range options {
		if err := interpretPathExpr(option, validator); err != nil {
			return err
		}
	}
	return nil
}

func (validator unregisteredLabelValidator) PathRepeat(inner PathExpr, _, _ int) error {
	return interpretPathExpr(inner, validator)
}

func (validator unregisteredLabelValidator) validateNodeRegistered(label Label) error {
	if label == "" {
		return nil
	}
	if _, ok := validator.schema.NodeLabels[label]; !ok {
		return newQueryValidationError(errQueryValidationUnregisteredLabel, "query validation: unregistered node label %q", label)
	}
	return nil
}

func (validator unregisteredLabelValidator) validateEdgeRegistered(label Label) error {
	if label == "" {
		return nil
	}
	if _, ok := validator.schema.EdgeLabels[label]; !ok {
		return newQueryValidationError(errQueryValidationUnregisteredLabel, "query validation: unregistered edge label %q", label)
	}
	return nil
}
