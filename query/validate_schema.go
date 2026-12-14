package query

import "fmt"

// schemaResult carries the inferred schema for a subtree together with the
// first schema-related error encountered while interpreting it.
type schemaResult struct {
	schema validationSchema
	facts  querySchemaFacts
	err    error
}

type querySchemaFacts struct {
	output validationSchema
	input  *querySchemaFacts
	left   *querySchemaFacts
	right  *querySchemaFacts
	source *querySchemaFacts
}

func (facts querySchemaFacts) Schema() validationSchema {
	return facts.output
}

func (facts *querySchemaFacts) Input() querySchemaFacts {
	return facts.requireChild("input", facts.input)
}

func (facts *querySchemaFacts) Left() querySchemaFacts {
	return facts.requireChild("left", facts.left)
}

func (facts *querySchemaFacts) Right() querySchemaFacts {
	return facts.requireChild("right", facts.right)
}

func (facts *querySchemaFacts) Source() querySchemaFacts {
	return facts.requireChild("source", facts.source)
}

func (facts *querySchemaFacts) requireChild(name string, child *querySchemaFacts) querySchemaFacts {
	if facts == nil || child == nil {
		panic(fmt.Sprintf("query validation: missing schema facts for %s child", name))
	}
	return *child
}

type querySchemaValidator struct{}

func (querySchemaValidator) ValidateQuery(q Query) (querySchemaFacts, error) {
	result := interpretQuery(q, schemaQueryInterpreter{})
	return result.facts, result.err
}

// validationSchema tracks the variables made available by a query subtree.
type validationSchema map[Var]VarDecl

func newValidationSchema() validationSchema {
	return make(validationSchema)
}

func (schema validationSchema) clone() validationSchema {
	cloned := make(validationSchema, len(schema))
	for name, decl := range schema {
		cloned[name] = decl
	}
	return cloned
}

func validationSchemaAdd(schema validationSchema, decl VarDecl) error {
	if decl.Name == "" {
		return nil
	}
	existing, ok := schema[decl.Name]
	if !ok {
		schema[decl.Name] = decl
		return nil
	}
	merged, compatible := mergeVariableDeclaration(existing, decl)
	if !compatible {
		return newQueryValidationError(
			errQueryValidationInconsistentVariableDeclaration,
			"query validation: variable %q declared inconsistently",
			decl.Name,
		)
	}
	schema[decl.Name] = merged
	return nil
}

func validationSchemaRequire(schema validationSchema, name Var) (VarDecl, error) {
	decl, ok := schema[name]
	if !ok {
		return VarDecl{}, newQueryValidationError(errQueryValidationUnknownVariable, "query validation: unknown variable %q", name)
	}
	return decl, nil
}

func validationSchemaMerge(schema, other validationSchema) (validationSchema, error) {
	merged := schema.clone()
	for _, decl := range other {
		if err := validationSchemaAdd(merged, decl); err != nil {
			return nil, err
		}
	}
	return merged, nil
}

func validationSchemaProject(schema validationSchema, vars []Var) (validationSchema, error) {
	projected := newValidationSchema()
	for _, name := range vars {
		decl, err := validationSchemaRequire(schema, name)
		if err != nil {
			return nil, err
		}
		projected[name] = decl
	}
	return projected, nil
}

func validationSchemaRename(schema validationSchema, oldName, newName Var) (validationSchema, error) {
	if newName == "" {
		return nil, fmt.Errorf("query validation: rename target must be non-empty")
	}
	decl, err := validationSchemaRequire(schema, oldName)
	if err != nil {
		return nil, err
	}
	if _, exists := schema[newName]; exists && oldName != newName {
		return nil, newQueryValidationError(
			errQueryValidationInconsistentVariableDeclaration,
			"query validation: rename target %q already exists",
			newName,
		)
	}
	renamed := schema.clone()
	delete(renamed, oldName)
	decl.Name = newName
	if err := validationSchemaAdd(renamed, decl); err != nil {
		return nil, err
	}
	return renamed, nil
}

func validationSchemaEnsureCompatible(schema, other validationSchema) error {
	if len(schema) != len(other) {
		return fmt.Errorf("query validation: incompatible query schemas")
	}
	for name, decl := range schema {
		otherDecl, ok := other[name]
		_, compatible := mergeVariableDeclaration(decl, otherDecl)
		if !ok || decl.Label != otherDecl.Label || !compatible {
			return fmt.Errorf("query validation: incompatible query schemas")
		}
	}
	return nil
}

func validationSchemaEnsureContains(schema, other validationSchema) error {
	for name, decl := range other {
		existing, ok := schema[name]
		if !ok || existing != decl {
			return newQueryValidationError(
				errQueryValidationMissingMapSourceBinding,
				"query validation: variable %q missing from map source",
				name,
			)
		}
	}
	return nil
}

func inferQuerySchema(q Query) (validationSchema, error) {
	facts, err := querySchemaValidator{}.ValidateQuery(q)
	return facts.output, err
}

func inferPatternSchema(pattern Pattern) (validationSchema, error) {
	result := interpretPattern(pattern, schemaPatternInterpreter{})
	return result.schema, result.err
}

// schemaQueryInterpreter interprets a query into its output schema.
type schemaQueryInterpreter struct{}

func (schemaQueryInterpreter) Match(pattern Pattern) schemaResult {
	schema, err := inferPatternSchema(pattern)
	return schemaResult{schema: schema, facts: querySchemaFacts{output: schema}, err: err}
}

func (interpreter schemaQueryInterpreter) Join(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	schema, err := validationSchemaMerge(leftResult.schema, rightResult.schema)
	return schemaResult{
		schema: schema,
		facts:  querySchemaFacts{output: schema, left: &leftResult.facts, right: &rightResult.facts},
		err:    err,
	}
}

func (interpreter schemaQueryInterpreter) LeftJoin(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	schema, err := validationSchemaMerge(leftResult.schema, rightResult.schema)
	return schemaResult{
		schema: schema,
		facts:  querySchemaFacts{output: schema, left: &leftResult.facts, right: &rightResult.facts},
		err:    err,
	}
}

func (interpreter schemaQueryInterpreter) AntiJoin(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	if _, err := validationSchemaMerge(leftResult.schema, rightResult.schema); err != nil {
		return schemaResult{err: err}
	}
	return schemaResult{
		schema: leftResult.schema,
		facts:  querySchemaFacts{output: leftResult.schema, left: &leftResult.facts, right: &rightResult.facts},
	}
}

func (interpreter schemaQueryInterpreter) Union(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	err = validationSchemaEnsureCompatible(leftResult.schema, rightResult.schema)
	return schemaResult{
		schema: leftResult.schema,
		facts:  querySchemaFacts{output: leftResult.schema, left: &leftResult.facts, right: &rightResult.facts},
		err:    err,
	}
}

func (interpreter schemaQueryInterpreter) Intersect(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	err = validationSchemaEnsureCompatible(leftResult.schema, rightResult.schema)
	return schemaResult{
		schema: leftResult.schema,
		facts:  querySchemaFacts{output: leftResult.schema, left: &leftResult.facts, right: &rightResult.facts},
		err:    err,
	}
}

func (interpreter schemaQueryInterpreter) Diff(left, right Query) schemaResult {
	leftResult, rightResult, err := interpreter.queryPair(left, right)
	if err != nil {
		return schemaResult{err: err}
	}
	err = validationSchemaEnsureCompatible(leftResult.schema, rightResult.schema)
	return schemaResult{
		schema: leftResult.schema,
		facts:  querySchemaFacts{output: leftResult.schema, left: &leftResult.facts, right: &rightResult.facts},
		err:    err,
	}
}

func (interpreter schemaQueryInterpreter) Filter(input Query, where Expr) schemaResult {
	inputResult := interpretQuery(input, interpreter)
	if inputResult.err != nil {
		return inputResult
	}
	output := refineExpressionSchema(inputResult.schema, where)
	return schemaResult{schema: output, facts: querySchemaFacts{output: output, input: &inputResult.facts}}
}

func (interpreter schemaQueryInterpreter) Project(input Query, vars []Var) schemaResult {
	inputResult := interpretQuery(input, interpreter)
	if inputResult.err != nil {
		return inputResult
	}
	schema, err := validationSchemaProject(inputResult.schema, vars)
	return schemaResult{schema: schema, facts: querySchemaFacts{output: schema, input: &inputResult.facts}, err: err}
}

func (interpreter schemaQueryInterpreter) Rename(input Query, oldName, newName Var) schemaResult {
	inputResult := interpretQuery(input, interpreter)
	if inputResult.err != nil {
		return inputResult
	}
	schema, err := validationSchemaRename(inputResult.schema, oldName, newName)
	return schemaResult{schema: schema, facts: querySchemaFacts{output: schema, input: &inputResult.facts}, err: err}
}

func (interpreter schemaQueryInterpreter) Distinct(input Query) schemaResult {
	inputResult := interpretQuery(input, interpreter)
	if inputResult.err != nil {
		return inputResult
	}
	return schemaResult{schema: inputResult.schema, facts: querySchemaFacts{output: inputResult.schema, input: &inputResult.facts}}
}

func (interpreter schemaQueryInterpreter) Map(source Query, mapping Mapping) schemaResult {
	sourceResult := interpretQuery(source, interpreter)
	if sourceResult.err != nil {
		return sourceResult
	}
	_, decls, _, err := compileMapping(mapping, sourceResult.schema, nil)
	if err == nil && len(mapping.Contracts) > 0 {
		_, decls, err = compileContractMapping(Pattern{}, sourceResult.schema, nil, mapping.Contracts, nil)
	}
	output := newValidationSchema()
	for _, decl := range decls {
		output[decl.Name] = decl
	}
	return schemaResult{schema: output, facts: querySchemaFacts{output: output, source: &sourceResult.facts}, err: err}
}

func (interpreter schemaQueryInterpreter) queryPair(left, right Query) (schemaResult, schemaResult, error) {
	leftResult := interpretQuery(left, interpreter)
	if leftResult.err != nil {
		return schemaResult{}, schemaResult{}, leftResult.err
	}
	rightResult := interpretQuery(right, interpreter)
	if rightResult.err != nil {
		return schemaResult{}, schemaResult{}, rightResult.err
	}
	return leftResult, rightResult, nil
}

type schemaPatternInterpreter struct{}

func (schemaPatternInterpreter) Zero() schemaResult {
	return schemaResult{schema: newValidationSchema()}
}

func (schemaPatternInterpreter) Merge(left, right schemaResult) schemaResult {
	if left.err != nil {
		return left
	}
	if right.err != nil {
		return right
	}
	schema, err := validationSchemaMerge(left.schema, right.schema)
	return schemaResult{schema: schema, err: err}
}

func (schemaPatternInterpreter) Node(node NodeExpr) schemaResult {
	return interpretNodeExpr(node, schemaNodeExprInterpreter{})
}

func (interpreter schemaPatternInterpreter) Edge(edge EdgePattern) schemaResult {
	result := interpreter.Merge(
		interpretNodeExpr(edge.From, schemaNodeExprInterpreter{}),
		interpretNodeExpr(edge.To, schemaNodeExprInterpreter{}),
	)
	if result.err != nil {
		return result
	}
	err := validationSchemaAdd(result.schema, VarDecl{Name: edge.As, Kind: VarKindEdge, Label: edge.Label})
	return schemaResult{schema: result.schema, err: err}
}

func (interpreter schemaPatternInterpreter) PathEdge(pathEdge PathEdge) schemaResult {
	result := interpreter.Merge(
		interpretNodeExpr(pathEdge.From, schemaNodeExprInterpreter{}),
		interpretNodeExpr(pathEdge.To, schemaNodeExprInterpreter{}),
	)
	if result.err != nil {
		return result
	}
	err := validationSchemaAdd(result.schema, VarDecl{Name: pathEdge.As, Kind: VarKindPath})
	return schemaResult{schema: result.schema, err: err}
}

// schemaNodeExprInterpreter contributes node bindings to the schema algebra.
type schemaNodeExprInterpreter struct{}

func (schemaNodeExprInterpreter) NodeVar(label Label, bind Var) schemaResult {
	if bind == "" {
		return schemaResult{err: fmt.Errorf("query validation: node variable bind must be non-empty")}
	}
	schema := newValidationSchema()
	err := validationSchemaAdd(schema, VarDecl{Name: bind, Kind: VarKindNode, Label: label})
	return schemaResult{schema: schema, err: err}
}

func (schemaNodeExprInterpreter) NodeConst(Label, Value) schemaResult {
	return schemaResult{schema: newValidationSchema()}
}

func (schemaNodeExprInterpreter) NodeBoundConst(label Label, bind Var, value Value) schemaResult {
	result := schemaNodeExprInterpreter{}.NodeVar(label, bind)
	if result.err == nil && label == "" && value != nil {
		decl := result.schema[bind]
		decl.ValueType = value.Type()
		decl.ValueTypeKnown = true
		result.schema[bind] = decl
	}
	return result
}

func (schemaNodeExprInterpreter) NodeComputed(_ Label, _ Expr, _ Var) schemaResult {
	return schemaResult{err: mapError("match node value must be a literal")}
}

func (schemaNodeExprInterpreter) NodeAnon() schemaResult {
	return schemaResult{schema: newValidationSchema()}
}
