package query

import (
	"errors"
	"strings"
	"testing"
)

func testSchema(labelTypes map[Label]ValueType) Schema {
	schema := NewSchema()
	for label, valueType := range labelTypes {
		schema.NodeLabels[label] = valueType
	}
	schema.EdgeLabels["KNOWS"] = struct{}{}
	return schema
}

func TestValidateQuery_RejectsEmptyQuery(t *testing.T) {
	tests := []struct {
		name  string
		query Query
	}{
		{name: "nil", query: nil},
		{name: "empty builder", query: QueryBuilder{}},
		{name: "empty child", query: JoinQuery{Left: Match(Merge(Node().Label("Person").Bind("person"))), Right: QueryBuilder{}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.query, testSchema(map[Label]ValueType{"Person": TypeString}))
			if !errors.Is(err, errQueryValidationInvalidQuery) {
				t.Fatalf("expected invalid-query error, got %v", err)
			}
		})
	}
}

func TestValidateQuery_RejectsMalformedExpressions(t *testing.T) {
	source := Match(Merge(Node().Label("Person").Bind("person")))
	tests := []struct {
		name  string
		query Query
	}{
		{name: "nil filter predicate", query: source.Filter(nil)},
		{name: "empty expression builder", query: source.Filter(ExprBuilder{})},
		{name: "nil binary operand", query: source.Filter(Eq{Left: Node().Bind("person").GetValue(), Right: nil})},
		{name: "nil unary operand", query: source.Filter(Not{})},
		{name: "nil field inner", query: source.Filter(FieldExpr{Field: AccessValue})},
		{name: "nil change replacement", query: source.Map(Node().Bind("person").WithValue(nil))},
		{name: "nil map expression", query: MapQuery{Source: source, Mapping: Mapping{Expressions: []Expr{nil}}}},
		{name: "empty map expression builder", query: MapQuery{Source: source, Mapping: Mapping{Expressions: []Expr{ExprBuilder{}}}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.query, testSchema(map[Label]ValueType{"Person": TypeString}))
			if !errors.Is(err, errQueryValidationInvalidQuery) {
				t.Fatalf("expected invalid-query error, got %v", err)
			}
		})
	}
}

func TestValidateQuery_AllowsUnregisteredMapLabel(t *testing.T) {
	err := Validate(Match(Merge(Node().Label("Person").Bind("person"))).Map(Merge(Node().Label("Unknown").Value(Val("alice")))), testSchema(map[Label]ValueType{"Person": TypeString}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateQuery_CoversThroughNodeLabels(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Thru("KNOWS", "Unknown")),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for unregistered through node label")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered-label category, got %v", err)
	}
	if !strings.Contains(err.Error(), "Unknown") {
		t.Fatalf("expected error to mention offending label, got %q", err)
	}
}

func TestValidateQuery_RejectsUnregisteredEdgeLabel(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Edge().From(Node().Label("Person").Bind("person")).Label("UNKNOWN_EDGE").To(Node().Label("Person").Bind("friend")),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for unregistered edge label")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered-label category, got %v", err)
	}
	if !strings.Contains(err.Error(), "UNKNOWN_EDGE") {
		t.Fatalf("expected error to mention offending edge label, got %q", err)
	}
}

func TestValidateQuery_RejectsUnregisteredPathEdgeLabel(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Step("UNKNOWN_EDGE")),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for unregistered path edge label")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered-label category, got %v", err)
	}
	if !strings.Contains(err.Error(), "UNKNOWN_EDGE") {
		t.Fatalf("expected error to mention offending edge label, got %q", err)
	}
}

func TestValidateQuery_CoversNestedPathTraversalLabels(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Seq(
				Alt(Step("KNOWS"), Thru("KNOWS", "Unknown")),
				Star(Thru("KNOWS", "Person")),
			)),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for unregistered label inside nested path traversal")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered-label category, got %v", err)
	}
	if !strings.Contains(err.Error(), "Unknown") {
		t.Fatalf("expected error to mention offending label, got %q", err)
	}
}

func TestValidateQuery_RejectsInvalidPathRepeatBounds(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Times(Step("KNOWS"), 2, 1)),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for invalid path repeat bounds")
	}
	if !errors.Is(err, errQueryValidationInvalidPathUsage) {
		t.Fatalf("expected invalid-path-usage category, got %v", err)
	}
}

func TestValidateQuery_RecurseAcrossQueryWrappers(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Unknown").Bind("person"))).
			Filter(Node().Bind("person").GetValue().Neq(Val("alice"))).
			Rename("person", "knownPerson").
			Distinct(),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for unregistered label inside wrapped query")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered-label category, got %v", err)
	}
	if !strings.Contains(err.Error(), "Unknown") {
		t.Fatalf("expected error to mention offending label, got %q", err)
	}
}

func TestValidateQuery_RejectsFilterPredicateOutsideInputScope(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Node().Bind("missing").GetValue().Eq(Val("alice"))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for filter predicate variable outside input scope")
	}
	if !errors.Is(err, errQueryValidationUnknownVariable) {
		t.Fatalf("expected unknown-variable category, got %v", err)
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_RejectsFilterPredicateTypeMismatch(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Node().Bind("person").GetValue().Eq(Val(int64(1)))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for filter predicate operand type mismatch")
	}
	if !errors.Is(err, errQueryValidationInvalidTypeUsage) {
		t.Fatalf("expected invalid-type-usage category, got %v", err)
	}
	if !strings.Contains(err.Error(), "string") || !strings.Contains(err.Error(), "int64") {
		t.Fatalf("expected type mismatch details, got %q", err)
	}
}

func TestValidateQuery_RejectsProjectVariableOutsideInputScope(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Project("missing"),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for project variable outside input scope")
	}
	if !errors.Is(err, errQueryValidationUnknownVariable) {
		t.Fatalf("expected unknown-variable category, got %v", err)
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_RejectsMapVariableMissingFromSource(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).Map(
			Merge(Node().Label("Person").Bind("friend")),
		),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for map variable missing from source")
	}
	if !errors.Is(err, errQueryValidationMissingMapSourceBinding) {
		t.Fatalf("expected missing-map-source category, got %v", err)
	}
	if !strings.Contains(err.Error(), "friend") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_RejectsInconsistentPatternVariableLabels(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person":  TypeString,
		"Company": TypeString,
	}

	err := Validate(
		Match(Merge(
			Node().Label("Person").Bind("x"),
			Node().Label("Company").Bind("x"),
		)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for inconsistent pattern variable labels")
	}
	if !errors.Is(err, errQueryValidationInconsistentVariableDeclaration) {
		t.Fatalf("expected inconsistent-variable-declaration category, got %v", err)
	}
	if !strings.Contains(err.Error(), "x") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_RejectsNodeConstantTypeMismatch(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Value(Val(int64(1))))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for node constant type mismatch")
	}
	if !errors.Is(err, errQueryValidationInvalidTypeUsage) {
		t.Fatalf("expected invalid-type-usage category, got %v", err)
	}
	if !strings.Contains(err.Error(), "string") || !strings.Contains(err.Error(), "int64") {
		t.Fatalf("expected type mismatch details, got %q", err)
	}
}

func TestValidateQuery_RejectsEmptyNodeVariableBind(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind(""))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for empty node variable bind")
	}
	if !strings.Contains(err.Error(), "non-empty") {
		t.Fatalf("expected descriptive empty-bind error, got %q", err)
	}
}
