package query

import (
	"errors"
	"fmt"
)

var (
	errQueryValidationUnregisteredLabel               = errors.New("query validation: unregistered label")
	errQueryValidationUnknownVariable                 = errors.New("query validation: unknown variable")
	errQueryValidationInconsistentVariableDeclaration = errors.New("query validation: inconsistent variable declaration")
	errQueryValidationMissingMapSourceBinding         = errors.New("query validation: missing map source binding")
	errQueryValidationInvalidTypeUsage                = errors.New("query validation: invalid type usage")
	errQueryValidationInvalidPathUsage                = errors.New("query validation: invalid path usage")
	errQueryValidationInvalidQuery                    = errors.New("query validation: invalid query")
)

type queryValidationError struct {
	kind    error
	message string
}

func (err queryValidationError) Error() string {
	return err.message
}

func (err queryValidationError) Unwrap() error {
	return err.kind
}

func newQueryValidationError(kind error, format string, args ...any) error {
	return queryValidationError{kind: kind, message: fmt.Sprintf(format, args...)}
}

type queryValidator[T any] interface {
	ValidateQuery(q Query) (T, error)
}

type schemaFactsBackedValidator interface {
	queryValidator[struct{}]
	withFacts(*querySchemaFacts) queryValidator[struct{}]
}

func validateQueryPair[T any](left, right Query, validator queryValidator[T]) error {
	if _, err := validator.ValidateQuery(left); err != nil {
		return err
	}
	_, err := validator.ValidateQuery(right)
	return err
}

func validateExprPair(left, right Expr, validator exprInterpreter[error]) error {
	if err := interpretExpr(left, validator); err != nil {
		return err
	}
	return interpretExpr(right, validator)
}

func validateInputQuery(input Query, facts *querySchemaFacts, validator schemaFactsBackedValidator) error {
	childFacts := facts.Input()
	_, err := validator.withFacts(&childFacts).ValidateQuery(input)
	return err
}

func validateSourceQuery(source Query, facts *querySchemaFacts, validator schemaFactsBackedValidator) error {
	childFacts := facts.Source()
	_, err := validator.withFacts(&childFacts).ValidateQuery(source)
	return err
}

func validateFactPair(left, right Query, facts *querySchemaFacts, validator schemaFactsBackedValidator) error {
	leftFacts := facts.Left()
	if _, err := validator.withFacts(&leftFacts).ValidateQuery(left); err != nil {
		return err
	}
	rightFacts := facts.Right()
	_, err := validator.withFacts(&rightFacts).ValidateQuery(right)
	return err
}

func valueTypeName(valueType ValueType) string {
	switch valueType {
	case TypeString:
		return "string"
	case TypeInt64:
		return "int64"
	case TypeFloat64:
		return "float64"
	case TypeBool:
		return "bool"
	default:
		return fmt.Sprintf("ValueType(%d)", valueType)
	}
}
