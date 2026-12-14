package query

import (
	"errors"
	"reflect"
	"testing"
)

type stubQueryValidator[T any] func(Query) (T, error)

func (validator stubQueryValidator[T]) ValidateQuery(q Query) (T, error) {
	return validator(q)
}

func TestAndValidator_CollectsResultsInOrder(t *testing.T) {
	query := Match(Merge(Node()))
	validator := andValidator([]queryValidator[string]{
		stubQueryValidator[string](func(Query) (string, error) { return "first", nil }),
		stubQueryValidator[string](func(Query) (string, error) { return "second", nil }),
	})

	results, err := validator.ValidateQuery(query)
	if err != nil {
		t.Fatalf("expected no composition error, got %v", err)
	}
	if !reflect.DeepEqual(results, []string{"first", "second"}) {
		t.Fatalf("expected ordered validator results, got %#v", results)
	}
}

func TestValidateQuery_PreservesValidatorPrecedence(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Unknown").Bind("person"))).
			Filter(Node().Bind("missing").GetValue().Eq(Val("alice"))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !errors.Is(err, errQueryValidationUnregisteredLabel) {
		t.Fatalf("expected first configured validator to win, got %v", err)
	}
}
