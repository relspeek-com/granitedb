package query

import (
	"errors"
	"strings"
	"testing"
)

func mutationTestSchema() Schema {
	schema := testSchema(map[Label]ValueType{
		"Person":  TypeString,
		"Company": TypeString,
		"Age":     TypeInt64,
	})
	schema.EdgeLabels["WORKS_AT"] = struct{}{}
	return schema
}

func TestValidateMutation_AllowsConcreteInsert(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(
			Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
		)),
		mutationTestSchema(),
	)
	if err != nil {
		t.Fatalf("expected concrete insert to validate, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertVariable(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(Node().Label("Person").Bind("person"))),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected insert variable to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertAnonymousNode(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(Edge().From(Node()).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))))),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected insert anonymous node to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertPathEdge(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(Path().From(Node().Label("Person").Value(Val("alice"))).To(Node().Label("Person").Value(Val("bob"))).Via(Step("KNOWS")))),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected insert path edge to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertEdgeBinding(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(
			Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))).Bind("edge"),
		)),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected insert edge binding to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertUnregisteredLabel(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(Node().Label("Unknown").Value(Val("alice")))),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected unregistered label to fail validation")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected unregistered label error, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertLiteralTypeMismatch(t *testing.T) {
	err := ValidateMutation(
		Insert(Merge(Node().Label("Person").Value(Val(int64(1))))),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected type mismatch to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidTypeUsage) {
		t.Fatalf("expected invalid type usage, got %v", err)
	}
}

func TestValidateMutation_AllowsInsertFromSourceVariable(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Node().Label("Person").Bind("person"))),
			Merge(Edge().From(Node().Label("Person").Bind("person")).Label("WORKS_AT").To(Node().Label("Company").Value(Val("Acme")))),
		),
		mutationTestSchema(),
	)
	if err != nil {
		t.Fatalf("expected insert-from to validate, got %v", err)
	}
}

func TestValidateMutation_RejectsEmptySourceQuery(t *testing.T) {
	tests := []struct {
		name     string
		mutation Mutation
	}{
		{name: "insert from nil", mutation: InsertFrom(nil)},
		{name: "insert from empty builder", mutation: InsertFrom(QueryBuilder{})},
		{name: "delete from nil", mutation: Delete(nil, false, "person")},
		{name: "delete from empty builder", mutation: Delete(QueryBuilder{}, false, "person")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateMutation(test.mutation, mutationTestSchema())
			if !errors.Is(err, errQueryValidationInvalidQuery) {
				t.Fatalf("expected invalid-query error, got %v", err)
			}
		})
	}
}

func TestValidateMutation_RejectsInsertFromUnboundWildcardEdgeSource(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(
				Edge().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")),
			)),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected unbound wildcard edge source to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
	if !strings.Contains(err.Error(), "wildcard edges must be bound") {
		t.Fatalf("expected error to explain wildcard edge binding requirement, got %q", err)
	}
}

func TestValidateMutation_RejectsInsertFromUnboundPathSource(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(
				Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Step("WORKS_AT")),
			)),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected unbound path source to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
	if !strings.Contains(err.Error(), "paths must be bound") {
		t.Fatalf("expected error to explain path binding requirement, got %q", err)
	}
}

func TestValidateMutation_RejectsInsertFromMissingSourceVariable(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Node().Label("Person").Bind("person"))),
			Merge(Node().Label("Person").Bind("friend")),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected missing source variable to fail validation")
	}
	if !errors.Is(err, errQueryValidationMissingMutationSourceBinding) {
		t.Fatalf("expected missing mutation source binding, got %v", err)
	}
	if !strings.Contains(err.Error(), "friend") {
		t.Fatalf("expected error to mention missing variable, got %q", err)
	}
}

func TestValidateMutation_RejectsInsertFromSourceLabelMismatch(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Node().Label("Person").Bind("person"))),
			Merge(Node().Label("Company").Bind("person")),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected source label mismatch to fail validation")
	}
	if !errors.Is(err, errQueryValidationInconsistentVariableDeclaration) {
		t.Fatalf("expected inconsistent variable declaration, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertFromEdgeBindingVariable(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS").To(Node().Label("Person").Bind("b")).Bind("edge"))),
			Merge(Node().Label("Person").Bind("edge")),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected edge variable target to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertFromAnonymousNode(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Node().Label("Person").Bind("person"))),
			Merge(Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node())),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected anonymous target node to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsInsertFromPathEdge(t *testing.T) {
	err := ValidateMutation(
		InsertFrom(
			Match(Merge(Node().Label("Person").Bind("person"))),
			Merge(Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Company").Value(Val("Acme"))).Via(Step("WORKS_AT"))),
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected path target to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_AllowsDeleteNodeTarget(t *testing.T) {
	err := ValidateMutation(
		Delete(
			Match(Merge(Node().Label("Person").Bind("person"))),
			false,
			"person",
		),
		mutationTestSchema(),
	)
	if err != nil {
		t.Fatalf("expected delete node target to validate, got %v", err)
	}
}

func TestValidateMutation_AllowsDeleteEdgeTarget(t *testing.T) {
	err := ValidateMutation(
		Delete(
			Match(Merge(
				Edge().From(Node().Label("Person").Bind("person")).Label("WORKS_AT").To(Node().Label("Company").Bind("company")).Bind("edge"),
			)),
			false,
			"edge",
		),
		mutationTestSchema(),
	)
	if err != nil {
		t.Fatalf("expected delete edge target to validate, got %v", err)
	}
}

func TestValidateMutation_RejectsDeleteMissingSourceVariable(t *testing.T) {
	err := ValidateMutation(
		Delete(
			Match(Merge(Node().Label("Person").Bind("person"))),
			false,
			"missing",
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected missing delete source variable to fail validation")
	}
	if !errors.Is(err, errQueryValidationMissingMutationSourceBinding) {
		t.Fatalf("expected missing mutation source binding, got %v", err)
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected error to mention missing variable, got %q", err)
	}
}

func TestValidateMutation_RejectsDeletePathTarget(t *testing.T) {
	err := ValidateMutation(
		Delete(
			Match(Merge(
				Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Company").Bind("company")).Via(Step("WORKS_AT")).Bind("path"),
			)),
			false,
			"path",
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected path delete target to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}

func TestValidateMutation_RejectsDeleteWithoutTargets(t *testing.T) {
	err := ValidateMutation(
		Delete(
			Match(Merge(Node().Label("Person").Bind("person"))),
			false,
		),
		mutationTestSchema(),
	)
	if err == nil {
		t.Fatal("expected empty delete target list to fail validation")
	}
	if !errors.Is(err, errQueryValidationInvalidMutationPattern) {
		t.Fatalf("expected invalid mutation pattern, got %v", err)
	}
}
