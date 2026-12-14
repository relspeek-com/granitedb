package query

// queryInterpreter interprets a Query AST into a caller-chosen result type.
// It is internal traversal infrastructure for validation-style passes.
type queryInterpreter[T any] interface {
	Match(pattern Pattern) T
	Join(left, right Query) T
	LeftJoin(left, right Query) T
	AntiJoin(left, right Query) T
	Union(left, right Query) T
	Intersect(left, right Query) T
	Diff(left, right Query) T
	Filter(input Query, where Expr) T
	Project(input Query, vars []Var) T
	Rename(input Query, oldName, newName Var) T
	Distinct(input Query) T
	Map(source Query, mapping Mapping) T
}

// exprInterpreter interprets an Expr AST into a caller-chosen result type.
// It is internal traversal infrastructure for validation-style passes.
type exprInterpreter[T any] interface {
	Var(name Var) T
	Binding(ref BindingExpr) T
	Field(inner Expr, field Access) T
	Change(inner Expr, field Access, replacement Expr) T
	Literal(value Value) T
	Eq(left, right Expr) T
	Neq(left, right Expr) T
	Lt(left, right Expr) T
	Lte(left, right Expr) T
	Gt(left, right Expr) T
	Gte(left, right Expr) T
	And(left, right Expr) T
	Or(left, right Expr) T
	Not(inner Expr) T
	Add(left, right Expr) T
	NodeComputed(label Label, value Expr, bind Var) T
}

// patternInterpreter interprets a Pattern by combining the results of its
// nodes, edges, and path edges into a caller-chosen result type.
type patternInterpreter[T any] interface {
	Zero() T
	Merge(left, right T) T
	Node(node NodeExpr) T
	Edge(edge EdgePattern) T
	PathEdge(pathEdge PathEdge) T
}

// nodeExprInterpreter interprets a NodeExpr AST into a caller-chosen result type.
type nodeExprInterpreter[T any] interface {
	NodeVar(label Label, bind Var) T
	NodeConst(label Label, value Value) T
	NodeBoundConst(label Label, bind Var, value Value) T
	NodeComputed(label Label, value Expr, bind Var) T
	NodeAnon() T
}

// pathExprInterpreter interprets a PathExpr AST into a caller-chosen result type.
type pathExprInterpreter[T any] interface {
	EdgeStep(label Label) T
	Through(edgeLabel, nodeLabel Label) T
	PathSeq(steps []PathExpr) T
	PathAlt(options []PathExpr) T
	PathRepeat(inner PathExpr, min, max int) T
}

// interpretQuery routes a Query through a generic interpreter while unwrapping
// fluent builder wrappers.
func interpretQuery[T any](q Query, interpreter queryInterpreter[T]) T {
	switch typed := q.(type) {
	case QueryBuilder:
		return interpretQuery(typed.q, interpreter)
	case MatchQuery:
		return interpreter.Match(typed.Pattern)
	case JoinQuery:
		return interpreter.Join(typed.Left, typed.Right)
	case LeftJoinQuery:
		return interpreter.LeftJoin(typed.Left, typed.Right)
	case AntiJoinQuery:
		return interpreter.AntiJoin(typed.Left, typed.Right)
	case UnionQuery:
		return interpreter.Union(typed.Left, typed.Right)
	case IntersectQuery:
		return interpreter.Intersect(typed.Left, typed.Right)
	case DiffQuery:
		return interpreter.Diff(typed.Left, typed.Right)
	case FilterQuery:
		return interpreter.Filter(typed.Input, typed.Where)
	case ProjectQuery:
		return interpreter.Project(typed.Input, typed.Vars)
	case RenameQuery:
		return interpreter.Rename(typed.Input, typed.Old, typed.New)
	case DistinctQuery:
		return interpreter.Distinct(typed.Input)
	case MapQuery:
		return interpreter.Map(typed.Source, typed.Mapping)
	default:
		panic("query.InterpretQuery: unsupported query node")
	}
}

// interpretPattern routes a Pattern through a generic interpreter.
func interpretPattern[T any](pattern Pattern, interpreter patternInterpreter[T]) T {
	result := interpreter.Zero()
	for _, node := range pattern.Nodes {
		result = interpreter.Merge(result, interpreter.Node(node))
	}
	for _, edge := range pattern.Edges {
		result = interpreter.Merge(result, interpreter.Edge(edge))
	}
	for _, pathEdge := range pattern.PathEdges {
		result = interpreter.Merge(result, interpreter.PathEdge(pathEdge))
	}
	return result
}

// interpretNodeExpr routes a NodeExpr through a generic interpreter.
func interpretNodeExpr[T any](node NodeExpr, interpreter nodeExprInterpreter[T]) T {
	switch typed := normalizeNode(node).(type) {
	case NodeVar:
		return interpreter.NodeVar(typed.Label, typed.Bind)
	case NodeConst:
		return interpreter.NodeConst(typed.Label, typed.Value)
	case NodeBoundConst:
		return interpreter.NodeBoundConst(typed.Label, typed.Bind, typed.Value)
	case NodeComputed:
		return interpreter.NodeComputed(typed.Label, typed.Value, typed.Bind)
	case NodeAnon:
		return interpreter.NodeAnon()
	default:
		panic("query.InterpretNodeExpr: unsupported node expression")
	}
}

// interpretPathExpr routes a PathExpr through a generic interpreter.
func interpretPathExpr[T any](path PathExpr, interpreter pathExprInterpreter[T]) T {
	switch typed := path.(type) {
	case EdgeStep:
		return interpreter.EdgeStep(typed.Label)
	case Through:
		return interpreter.Through(typed.EdgeLabel, typed.NodeLabel)
	case PathSeq:
		return interpreter.PathSeq(typed.Steps)
	case PathAlt:
		return interpreter.PathAlt(typed.Options)
	case PathRepeat:
		return interpreter.PathRepeat(typed.Inner, typed.Min, typed.Max)
	default:
		panic("query.InterpretPathExpr: unsupported path expression")
	}
}

// interpretExpr routes an Expr through a generic interpreter while unwrapping
// fluent builder wrappers.
func interpretExpr[T any](expr Expr, interpreter exprInterpreter[T]) T {
	switch typed := expr.(type) {
	case ExprBuilder:
		return interpretExpr(typed.p, interpreter)
	case NodeExpression:
		return interpretExpr(typed.expr, interpreter)
	case PathExpression:
		return interpretExpr(typed.expr, interpreter)
	case EdgeExpression:
		return interpretExpr(typed.expr, interpreter)
	case BindingExpr:
		return interpreter.Binding(typed)
	case NodeComputed:
		return interpreter.NodeComputed(typed.Label, typed.Value, typed.Bind)
	case ChangeExpr:
		return interpreter.Change(typed.Inner, typed.Field, typed.Replacement)
	case FieldExpr:
		return interpreter.Field(typed.Inner, typed.Field)
	case Var:
		return interpreter.Var(typed)
	case Lit[string]:
		return interpreter.Literal(typed)
	case Lit[int64]:
		return interpreter.Literal(typed)
	case Lit[float64]:
		return interpreter.Literal(typed)
	case Lit[bool]:
		return interpreter.Literal(typed)
	case Eq:
		return interpreter.Eq(typed.Left, typed.Right)
	case Neq:
		return interpreter.Neq(typed.Left, typed.Right)
	case Lt:
		return interpreter.Lt(typed.Left, typed.Right)
	case Lte:
		return interpreter.Lte(typed.Left, typed.Right)
	case Gt:
		return interpreter.Gt(typed.Left, typed.Right)
	case Gte:
		return interpreter.Gte(typed.Left, typed.Right)
	case And:
		return interpreter.And(typed.Left, typed.Right)
	case Or:
		return interpreter.Or(typed.Left, typed.Right)
	case Not:
		return interpreter.Not(typed.Inner)
	case Add:
		return interpreter.Add(typed.Left, typed.Right)
	default:
		panic("query.InterpretExpr: unsupported expression node")
	}
}
