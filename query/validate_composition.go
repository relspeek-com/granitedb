package query

// compositionValidator evaluates validators in order and collects their
// results without deciding what the caller should do with them.
type compositionValidator[T any] struct {
	validators []queryValidator[T]
}

func andValidator[T any](validators []queryValidator[T]) compositionValidator[T] {
	return compositionValidator[T]{validators: append([]queryValidator[T](nil), validators...)}
}

func (validator compositionValidator[T]) ValidateQuery(q Query) ([]T, error) {
	results := make([]T, 0, len(validator.validators))
	for _, current := range validator.validators {
		result, err := current.ValidateQuery(q)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}
