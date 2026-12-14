package execution

import (
	"fmt"
	"reflect"

	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
)

func evaluatePredicate(expr query.Expr, binding Binding) (bool, error) {
	value, err := evaluateExpr(expr, binding)
	if err != nil {
		return false, err
	}
	boolean, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("granitedb: predicate did not evaluate to bool")
	}
	return boolean, nil
}

func evaluateExpr(expr query.Expr, binding Binding) (any, error) {
	switch typed := expr.(type) {
	case query.NodeLiteralExpr:
		return graph.Node{Label: typed.Label, Value: typed.Value}, nil
	case query.NodeComputed:
		value, err := evaluateExpr(typed.Value, binding)
		if err != nil {
			return nil, err
		}
		literal, err := literalValue(value)
		if err != nil {
			return nil, err
		}
		return graph.Node{Label: typed.Label, Value: literal}, nil
	case query.EdgeLiteralExpr:
		from, to, err := evaluateExprPair(typed.From, typed.To, binding)
		if err != nil {
			return nil, err
		}
		f, ok := from.(graph.Node)
		t, ok2 := to.(graph.Node)
		if !ok || !ok2 {
			return nil, fmt.Errorf("granitedb: invalid mapped edge endpoints")
		}
		return graph.Edge{From: f, Label: typed.Label, To: t}, nil
	case query.ChangeExpr:
		return evaluateChange(typed, binding)
	case query.FieldExpr:
		value, err := evaluateExpr(typed.Inner, binding)
		if err != nil {
			return nil, err
		}
		switch entity := value.(type) {
		case graph.Node:
			if typed.Field == query.AccessValue {
				return unwrapQueryValue(entity.Value)
			}
			if typed.Field == query.AccessLabel {
				return entity.Label, nil
			}
		case graph.Edge:
			switch typed.Field {
			case query.AccessLabel:
				return entity.Label, nil
			case query.AccessFrom:
				return entity.From, nil
			case query.AccessTo:
				return entity.To, nil
			}
		}
		return nil, fmt.Errorf("granitedb: invalid field access on %T", value)
	case query.BindingExpr:
		return evaluateExpr(typed.Name, binding)
	case query.Var:
		value, ok := binding.valueForVar(typed)
		if !ok {
			return nil, fmt.Errorf("granitedb: missing binding for variable %q", typed)
		}
		return value, nil
	case query.Lit[string]:
		return typed.V, nil
	case query.Lit[int64]:
		return typed.V, nil
	case query.Lit[float64]:
		return typed.V, nil
	case query.Lit[bool]:
		return typed.V, nil
	case query.Eq:
		left, right, err := evaluateExprPair(typed.Left, typed.Right, binding)
		if err != nil {
			return nil, err
		}
		return reflect.DeepEqual(left, right), nil
	case query.Neq:
		left, right, err := evaluateExprPair(typed.Left, typed.Right, binding)
		if err != nil {
			return nil, err
		}
		return !reflect.DeepEqual(left, right), nil
	case query.Lt:
		return evaluateOrderedComparison(typed.Left, typed.Right, binding, func(cmp int) bool { return cmp < 0 })
	case query.Lte:
		return evaluateOrderedComparison(typed.Left, typed.Right, binding, func(cmp int) bool { return cmp <= 0 })
	case query.Gt:
		return evaluateOrderedComparison(typed.Left, typed.Right, binding, func(cmp int) bool { return cmp > 0 })
	case query.Gte:
		return evaluateOrderedComparison(typed.Left, typed.Right, binding, func(cmp int) bool { return cmp >= 0 })
	case query.And:
		left, err := evaluatePredicate(typed.Left, binding)
		if err != nil {
			return nil, err
		}
		if !left {
			return false, nil
		}
		right, err := evaluatePredicate(typed.Right, binding)
		if err != nil {
			return nil, err
		}
		return left && right, nil
	case query.Or:
		left, err := evaluatePredicate(typed.Left, binding)
		if err != nil {
			return nil, err
		}
		if left {
			return true, nil
		}
		right, err := evaluatePredicate(typed.Right, binding)
		if err != nil {
			return nil, err
		}
		return right, nil
	case query.Not:
		inner, err := evaluatePredicate(typed.Inner, binding)
		if err != nil {
			return nil, err
		}
		return !inner, nil
	case query.Add:
		left, right, err := evaluateExprPair(typed.Left, typed.Right, binding)
		if err != nil {
			return nil, err
		}
		switch l := left.(type) {
		case int64:
			r, ok := right.(int64)
			if ok {
				return l + r, nil
			}
		case float64:
			r, ok := right.(float64)
			if ok {
				return l + r, nil
			}
		}
		return nil, fmt.Errorf("granitedb: addition requires matching int64 or float64 operands")
	default:
		return nil, fmt.Errorf("granitedb: unsupported expression %T", expr)
	}
}

// EvaluateExpr evaluates a graph expression against one execution binding.
// Mutation execution uses it to apply the same entity transformations as Map.
func EvaluateExpr(expr query.Expr, binding Binding) (any, error) {
	return evaluateExpr(expr, binding)
}

func evaluateExprPair(leftExpr, rightExpr query.Expr, binding Binding) (any, any, error) {
	left, err := evaluateExpr(leftExpr, binding)
	if err != nil {
		return nil, nil, err
	}
	right, err := evaluateExpr(rightExpr, binding)
	if err != nil {
		return nil, nil, err
	}
	return left, right, nil
}

func evaluateOrderedComparison(leftExpr, rightExpr query.Expr, binding Binding, accept func(int) bool) (bool, error) {
	left, right, err := evaluateExprPair(leftExpr, rightExpr, binding)
	if err != nil {
		return false, err
	}
	if reflect.TypeOf(left) != reflect.TypeOf(right) {
		return false, nil
	}
	cmp, err := compareOrderedValues(left, right)
	if err != nil {
		return false, err
	}
	return accept(cmp), nil
}

func compareOrderedValues(left, right any) (int, error) {
	switch leftTyped := left.(type) {
	case string:
		rightTyped, ok := right.(string)
		if !ok {
			return 0, fmt.Errorf("granitedb: incomparable values %T and %T", left, right)
		}
		switch {
		case leftTyped < rightTyped:
			return -1, nil
		case leftTyped > rightTyped:
			return 1, nil
		default:
			return 0, nil
		}
	case int64:
		rightTyped, ok := right.(int64)
		if !ok {
			return 0, fmt.Errorf("granitedb: incomparable values %T and %T", left, right)
		}
		switch {
		case leftTyped < rightTyped:
			return -1, nil
		case leftTyped > rightTyped:
			return 1, nil
		default:
			return 0, nil
		}
	case float64:
		rightTyped, ok := right.(float64)
		if !ok {
			return 0, fmt.Errorf("granitedb: incomparable values %T and %T", left, right)
		}
		switch {
		case leftTyped < rightTyped:
			return -1, nil
		case leftTyped > rightTyped:
			return 1, nil
		default:
			return 0, nil
		}
	default:
		return 0, fmt.Errorf("granitedb: unsupported ordered values %T and %T", left, right)
	}
}

func unwrapBindingValue(value any) (any, error) {
	queryValue, ok := value.(query.Value)
	if !ok {
		return nil, fmt.Errorf("granitedb: unsupported binding value %T", value)
	}
	return unwrapQueryValue(queryValue)
}

func unwrapQueryValue(value query.Value) (any, error) {
	switch typed := value.(type) {
	case query.Lit[string]:
		return typed.V, nil
	case query.Lit[int64]:
		return typed.V, nil
	case query.Lit[float64]:
		return typed.V, nil
	case query.Lit[bool]:
		return typed.V, nil
	default:
		return nil, fmt.Errorf("granitedb: unsupported query value %T", value)
	}
}
