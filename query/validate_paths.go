package query

// pathShapeValidator checks path-expression invariants that do not depend on
// the store schema.
type pathShapeValidator struct{}

func (pathShapeValidator) ValidateQuery(q Query) (struct{}, error) {
	return struct{}{}, interpretQuery(q, pathShapeQueryValidator{})
}

type pathShapeQueryValidator struct{}

func (validator pathShapeQueryValidator) Match(pattern Pattern) error {
	return interpretPattern(pattern, pathShapePatternValidator{})
}

func (validator pathShapeQueryValidator) Join(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) LeftJoin(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) AntiJoin(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) Union(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) Intersect(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) Diff(left, right Query) error {
	return validateQueryPair(left, right, pathShapeValidator{})
}

func (validator pathShapeQueryValidator) Filter(input Query, _ Expr) error {
	_, err := pathShapeValidator{}.ValidateQuery(input)
	return err
}

func (validator pathShapeQueryValidator) Project(input Query, _ []Var) error {
	_, err := pathShapeValidator{}.ValidateQuery(input)
	return err
}

func (validator pathShapeQueryValidator) Rename(input Query, _, _ Var) error {
	_, err := pathShapeValidator{}.ValidateQuery(input)
	return err
}

func (validator pathShapeQueryValidator) Distinct(input Query) error {
	_, err := pathShapeValidator{}.ValidateQuery(input)
	return err
}

func (validator pathShapeQueryValidator) Map(source Query, mapping Mapping) error {
	_, err := (pathShapeValidator{}).ValidateQuery(source)
	return err
}

type pathShapePatternValidator struct{}

func (pathShapePatternValidator) Zero() error {
	return nil
}

func (pathShapePatternValidator) Merge(left, right error) error {
	if left != nil {
		return left
	}
	return right
}

func (pathShapePatternValidator) Node(NodeExpr) error {
	return nil
}

func (pathShapePatternValidator) Edge(EdgePattern) error {
	return nil
}

func (pathShapePatternValidator) PathEdge(pathEdge PathEdge) error {
	if pathEdge.Path == nil {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path expression must be non-nil")
	}
	return interpretPathExpr(pathEdge.Path, pathShapePathExprValidator{})
}

type pathShapePathExprValidator struct{}

func (pathShapePathExprValidator) EdgeStep(Label) error {
	return nil
}

func (pathShapePathExprValidator) Through(Label, Label) error {
	return nil
}

func (validator pathShapePathExprValidator) PathSeq(steps []PathExpr) error {
	if len(steps) == 0 {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path sequence must contain at least one step")
	}
	for _, step := range steps {
		if step == nil {
			return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path sequence step must be non-nil")
		}
		if err := interpretPathExpr(step, validator); err != nil {
			return err
		}
	}
	return nil
}

func (validator pathShapePathExprValidator) PathAlt(options []PathExpr) error {
	if len(options) == 0 {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path alternation must contain at least one option")
	}
	for _, option := range options {
		if option == nil {
			return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path alternation option must be non-nil")
		}
		if err := interpretPathExpr(option, validator); err != nil {
			return err
		}
	}
	return nil
}

func (validator pathShapePathExprValidator) PathRepeat(inner PathExpr, min, max int) error {
	if inner == nil {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: repeated path expression must be non-nil")
	}
	if min < 0 {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path repeat min must be non-negative")
	}
	if max < -1 {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path repeat max must be -1 or non-negative")
	}
	if max != -1 && max < min {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: path repeat max must be greater than or equal to min")
	}
	if max == -1 && pathExprCanMatchEmpty(inner) {
		return newQueryValidationError(errQueryValidationInvalidPathUsage, "query validation: unbounded path repeat inner expression must consume at least one edge")
	}
	return interpretPathExpr(inner, validator)
}

func pathExprCanMatchEmpty(path PathExpr) bool {
	switch typed := path.(type) {
	case EdgeStep, Through:
		return false
	case PathSeq:
		if len(typed.Steps) == 0 {
			return true
		}
		for _, step := range typed.Steps {
			if !pathExprCanMatchEmpty(step) {
				return false
			}
		}
		return true
	case PathAlt:
		for _, option := range typed.Options {
			if pathExprCanMatchEmpty(option) {
				return true
			}
		}
		return false
	case PathRepeat:
		return typed.Min == 0 || pathExprCanMatchEmpty(typed.Inner)
	default:
		return false
	}
}
