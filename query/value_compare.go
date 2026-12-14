package query

import "fmt"

// ValueComparison identifies a comparison against a node value.
type ValueComparison int

const (
	ValueComparisonEq ValueComparison = iota
	ValueComparisonNeq
	ValueComparisonLt
	ValueComparisonLte
	ValueComparisonGt
	ValueComparisonGte
)

func (comparison ValueComparison) String() string {
	switch comparison {
	case ValueComparisonEq:
		return "=="
	case ValueComparisonNeq:
		return "!="
	case ValueComparisonLt:
		return "<"
	case ValueComparisonLte:
		return "<="
	case ValueComparisonGt:
		return ">"
	case ValueComparisonGte:
		return ">="
	default:
		panic("query value comparison: unsupported comparison")
	}
}

// FlipValueComparison swaps operand order while preserving predicate semantics.
func FlipValueComparison(comparison ValueComparison) ValueComparison {
	switch comparison {
	case ValueComparisonEq, ValueComparisonNeq:
		return comparison
	case ValueComparisonLt:
		return ValueComparisonGt
	case ValueComparisonLte:
		return ValueComparisonGte
	case ValueComparisonGt:
		return ValueComparisonLt
	case ValueComparisonGte:
		return ValueComparisonLte
	default:
		panic("query value comparison: unsupported comparison flip")
	}
}

// CompareValues compares two query values of the same ordered type.
func CompareValues(left, right Value) (int, error) {
	switch leftTyped := left.(type) {
	case Lit[string]:
		rightTyped, ok := right.(Lit[string])
		if !ok {
			return 0, fmt.Errorf("query value comparison: mismatched value types %T and %T", left, right)
		}
		switch {
		case leftTyped.V < rightTyped.V:
			return -1, nil
		case leftTyped.V > rightTyped.V:
			return 1, nil
		default:
			return 0, nil
		}
	case Lit[int64]:
		rightTyped, ok := right.(Lit[int64])
		if !ok {
			return 0, fmt.Errorf("query value comparison: mismatched value types %T and %T", left, right)
		}
		switch {
		case leftTyped.V < rightTyped.V:
			return -1, nil
		case leftTyped.V > rightTyped.V:
			return 1, nil
		default:
			return 0, nil
		}
	case Lit[float64]:
		rightTyped, ok := right.(Lit[float64])
		if !ok {
			return 0, fmt.Errorf("query value comparison: mismatched value types %T and %T", left, right)
		}
		switch {
		case leftTyped.V < rightTyped.V:
			return -1, nil
		case leftTyped.V > rightTyped.V:
			return 1, nil
		default:
			return 0, nil
		}
	case Lit[bool]:
		return 0, fmt.Errorf("query value comparison: bool does not support ordered comparison")
	default:
		return 0, fmt.Errorf("query value comparison: unsupported value types %T and %T", left, right)
	}
}

// MatchesValueComparison reports whether left comparison right holds.
func MatchesValueComparison(left Value, comparison ValueComparison, right Value) (bool, error) {
	switch comparison {
	case ValueComparisonEq:
		return CompareValuesOrEqual(left, right)
	case ValueComparisonNeq:
		match, err := CompareValuesOrEqual(left, right)
		if err != nil {
			return false, err
		}
		return !match, nil
	default:
		cmp, err := CompareValues(left, right)
		if err != nil {
			return false, err
		}
		switch comparison {
		case ValueComparisonLt:
			return cmp < 0, nil
		case ValueComparisonLte:
			return cmp <= 0, nil
		case ValueComparisonGt:
			return cmp > 0, nil
		case ValueComparisonGte:
			return cmp >= 0, nil
		default:
			panic("query value comparison: unsupported comparison")
		}
	}
}

func CompareValuesOrEqual(left, right Value) (bool, error) {
	if left.Type() != right.Type() {
		return false, fmt.Errorf("query value comparison: mismatched value types %T and %T", left, right)
	}
	cmp, err := CompareValues(left, right)
	if err == nil {
		return cmp == 0, nil
	}
	if _, ok := left.(Lit[bool]); ok {
		rightTyped, ok := right.(Lit[bool])
		if !ok {
			return false, fmt.Errorf("query value comparison: mismatched value types %T and %T", left, right)
		}
		return left.(Lit[bool]).V == rightTyped.V, nil
	}
	return false, err
}
