package query

import (
	"errors"
	"testing"
)

func TestQuerySchemaValidator_ReturnsOutputFacts(t *testing.T) {
	query := Match(Merge(Node().Label("Person").Bind("person")))

	facts, err := querySchemaValidator{}.ValidateQuery(query)
	if err != nil {
		t.Fatalf("expected schema facts, got %v", err)
	}
	decl, ok := facts.output["person"]
	if !ok {
		t.Fatal("expected schema facts to include bound variable")
	}
	if decl.Kind != VarKindNode || decl.Label != "Person" {
		t.Fatalf("unexpected schema declaration: %#v", decl)
	}
}

func TestQuerySchemaValidator_PreservesSchemaErrors(t *testing.T) {
	query := Match(Merge(
		Node().Label("Person").Bind("shared"),
		Node().Label("Company").Bind("shared"),
	))

	_, err := querySchemaValidator{}.ValidateQuery(query)
	if !errors.Is(err, errQueryValidationInconsistentVariableDeclaration) {
		t.Fatalf("expected matching schema error to be preserved, got %v", err)
	}
	if err == nil {
		t.Fatal("expected matching schema error")
	}
}
