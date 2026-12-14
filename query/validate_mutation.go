package query

import "errors"

var (
	errQueryValidationMissingMutationSourceBinding = errors.New("query validation: missing mutation source binding")
	errQueryValidationInvalidMutationPattern       = errors.New("query validation: invalid mutation pattern")
)

// ValidateMutation checks mutation labels, types, and materialization shape
// against the registered graph schema.
func ValidateMutation(m Mutation, schema Schema) error {
	schema = schema.Clone()

	switch typed := m.(type) {
	case InsertMutation:
		if err := validateMutationPatternLabelsAndTypes(typed.Pattern, schema); err != nil {
			return err
		}
		return validateInsertPattern(typed.Pattern)
	case InsertFromMutation:
		if err := Validate(typed.Source, schema); err != nil {
			return err
		}
		if typed.FromSource {
			plan, err := Plan(typed.Source)
			if err != nil {
				return err
			}
			pattern := planPattern(plan)
			if err := validateMutationPatternLabelsAndTypes(pattern, schema); err != nil {
				return err
			}
			return validateInsertFromSourcePattern(pattern)
		}
		sourceSchema, err := inferQuerySchema(typed.Source)
		if err != nil {
			return err
		}
		if err := validateMutationPatternLabelsAndTypes(typed.Pattern, schema); err != nil {
			return err
		}
		return validateInsertFromPattern(typed.Pattern, sourceSchema)
	case DeleteMutation:
		if err := Validate(typed.Source, schema); err != nil {
			return err
		}
		sourceSchema, err := inferQuerySchema(typed.Source)
		if err != nil {
			return err
		}
		return validateDeleteTargets(typed.Targets, sourceSchema)
	case RewriteMutation:
		return validateRewrite(typed, schema)
	default:
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: unsupported mutation %T", m)
	}
}

func validateRewrite(m RewriteMutation, schema Schema) error {
	if len(m.LHS.PathEdges) > 0 {
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: rewrite patterns cannot contain path edges")
	}
	if err := Validate(Match(m.LHS), schema); err != nil {
		return err
	}
	if err := validateRewriteSourcePattern(m.LHS); err != nil {
		return err
	}
	rhs, _, _, err := CompileRewriteMapping(m.LHS, m.RHS, schema)
	if err != nil {
		return err
	}
	return validateMutationPatternLabelsAndTypes(rhs, schema)
}

func validateRewriteSourcePattern(pattern Pattern) error {
	for _, node := range pattern.Nodes {
		if err := validateMaterializableSourceNode(node); err != nil {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: rewrite lhs %v", err)
		}
	}
	for _, edge := range pattern.Edges {
		if edge.As != "" {
			continue
		}
		if edge.Label == "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: unbound rewrite lhs edges require a label")
		}
		if err := validateMaterializableSourceNode(edge.From); err != nil {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: rewrite lhs edge source %v", err)
		}
		if err := validateMaterializableSourceNode(edge.To); err != nil {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: rewrite lhs edge target %v", err)
		}
	}
	return nil
}

func validateInsertFromSourcePattern(pattern Pattern) error {
	for _, node := range pattern.Nodes {
		if err := validateMaterializableSourceNode(node); err != nil {
			return err
		}
	}
	for _, edge := range pattern.Edges {
		if edge.As != "" {
			continue
		}
		if edge.Label == "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from source wildcard edges must be bound")
		}
		if err := validateMaterializableSourceNode(edge.From); err != nil {
			return err
		}
		if err := validateMaterializableSourceNode(edge.To); err != nil {
			return err
		}
	}
	for _, pathEdge := range pattern.PathEdges {
		if pathEdge.As == "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from source paths must be bound")
		}
	}
	return nil
}

func validateMaterializableSourceNode(node NodeExpr) error {
	switch typed := node.(type) {
	case NodeVar:
		if typed.Bind != "" {
			return nil
		}
	case NodeConst:
		if typed.Label != "" && typed.Value != nil {
			return nil
		}
	case NodeBoundConst:
		if typed.Label != "" && typed.Value != nil {
			return nil
		}
	}
	return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from source contains an unmaterializable node expression %T", node)
}

func validateMutationPatternLabelsAndTypes(pattern Pattern, schema Schema) error {
	if err := interpretPattern(pattern, unregisteredLabelValidator{schema: schema}); err != nil {
		return err
	}
	return interpretPattern(pattern, invalidTypePatternValidator{labelTypes: validatedLabelTypes(schema.NodeLabels)})
}

func validateInsertPattern(pattern Pattern) error {
	if len(pattern.PathEdges) > 0 {
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert pattern cannot contain path edges")
	}
	for _, node := range pattern.Nodes {
		if err := validateInsertNodeExpr(node); err != nil {
			return err
		}
	}
	for _, edge := range pattern.Edges {
		if edge.As != "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert pattern cannot bind edge %q", edge.As)
		}
		if err := validateInsertNodeExpr(edge.From); err != nil {
			return err
		}
		if err := validateInsertNodeExpr(edge.To); err != nil {
			return err
		}
	}
	return nil
}

func validateInsertNodeExpr(node NodeExpr) error {
	switch n := node.(type) {
	case NodeConst:
		if n.Label != "" && n.Value != nil {
			return nil
		}
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: inserted nodes require a label and value")
	default:
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert nodes must be concrete values, got %T", node)
	}
}

func validateInsertFromPattern(pattern Pattern, sourceSchema validationSchema) error {
	if len(pattern.PathEdges) > 0 {
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from pattern cannot contain path edges")
	}
	for _, node := range pattern.Nodes {
		if err := validateInsertFromNodeExpr(node, sourceSchema); err != nil {
			return err
		}
	}
	for _, edge := range pattern.Edges {
		if edge.As != "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from pattern cannot bind edge %q", edge.As)
		}
		if err := validateInsertFromNodeExpr(edge.From, sourceSchema); err != nil {
			return err
		}
		if err := validateInsertFromNodeExpr(edge.To, sourceSchema); err != nil {
			return err
		}
	}
	return nil
}

func validateInsertFromNodeExpr(node NodeExpr, sourceSchema validationSchema) error {
	switch typed := node.(type) {
	case NodeConst:
		return validateInsertNodeExpr(typed)
	case NodeVar:
		if typed.Bind == "" {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from node variable bind must be non-empty")
		}
		decl, ok := sourceSchema[typed.Bind]
		if !ok {
			return newQueryValidationError(
				errQueryValidationMissingMutationSourceBinding,
				"query validation: variable %q missing from insert-from source",
				typed.Bind,
			)
		}
		if decl.Kind != VarKindNode {
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from variable %q is not a node binding", typed.Bind)
		}
		if decl.Label != typed.Label {
			return newQueryValidationError(
				errQueryValidationInconsistentVariableDeclaration,
				"query validation: insert-from variable %q has source label %q but target label %q",
				typed.Bind,
				decl.Label,
				typed.Label,
			)
		}
		return nil
	default:
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: insert-from nodes must be source variables or concrete values, got %T", node)
	}
}

func validateDeleteTargets(targets []Var, sourceSchema validationSchema) error {
	if len(targets) == 0 {
		return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: delete mutation must target at least one variable")
	}
	for _, target := range targets {
		decl, ok := sourceSchema[target]
		if !ok {
			return newQueryValidationError(
				errQueryValidationMissingMutationSourceBinding,
				"query validation: variable %q missing from delete source",
				target,
			)
		}
		switch decl.Kind {
		case VarKindNode, VarKindEdge:
		default:
			return newQueryValidationError(errQueryValidationInvalidMutationPattern, "query validation: delete target %q must be a node or edge binding", target)
		}
	}
	return nil
}
