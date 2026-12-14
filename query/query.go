package query

// Query is an expression in the graph query algebra.
type Query interface {
	isQuery()
}

type MatchQuery struct {
	Pattern Pattern
}

type JoinQuery struct {
	Left  Query
	Right Query
}

type LeftJoinQuery struct {
	Left  Query
	Right Query
}

type AntiJoinQuery struct {
	Left  Query
	Right Query
}

type UnionQuery struct {
	Left  Query
	Right Query
}

type IntersectQuery struct {
	Left  Query
	Right Query
}

type DiffQuery struct {
	Left  Query
	Right Query
}

type FilterQuery struct {
	Input Query
	Where Expr
}

type ProjectQuery struct {
	Input Query
	Vars  []Var
}

type RenameQuery struct {
	Input Query
	Old   Var
	New   Var
}

type DistinctQuery struct {
	Input Query
}

// MapQuery returns a virtual relation under the given pattern shape.
type MapQuery struct {
	Source  Query
	Mapping Mapping
}

func (MatchQuery) isQuery()     {}
func (JoinQuery) isQuery()      {}
func (LeftJoinQuery) isQuery()  {}
func (AntiJoinQuery) isQuery()  {}
func (UnionQuery) isQuery()     {}
func (IntersectQuery) isQuery() {}
func (DiffQuery) isQuery()      {}
func (FilterQuery) isQuery()    {}
func (ProjectQuery) isQuery()   {}
func (RenameQuery) isQuery()    {}
func (DistinctQuery) isQuery()  {}
func (MapQuery) isQuery()       {}

// QueryBuilder wraps a Query and provides a fluent API.
type QueryBuilder struct{ q Query }

func (QueryBuilder) isQuery() {}

func (b QueryBuilder) Filter(pred Expr) QueryBuilder {
	return QueryBuilder{FilterQuery{Input: b.q, Where: pred}}
}

func (b QueryBuilder) Join(right Query) QueryBuilder {
	return QueryBuilder{JoinQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) LeftJoin(right Query) QueryBuilder {
	return QueryBuilder{LeftJoinQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) AntiJoin(right Query) QueryBuilder {
	return QueryBuilder{AntiJoinQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) Union(right Query) QueryBuilder {
	return QueryBuilder{UnionQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) Intersect(right Query) QueryBuilder {
	return QueryBuilder{IntersectQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) Diff(right Query) QueryBuilder {
	return QueryBuilder{DiffQuery{Left: b.q, Right: right}}
}

func (b QueryBuilder) Project(vars ...Var) QueryBuilder {
	return QueryBuilder{ProjectQuery{Input: b.q, Vars: vars}}
}

func (b QueryBuilder) Rename(old, to Var) QueryBuilder {
	return QueryBuilder{RenameQuery{Input: b.q, Old: old, New: to}}
}

func (b QueryBuilder) Distinct() QueryBuilder {
	return QueryBuilder{DistinctQuery{Input: b.q}}
}

func (b QueryBuilder) Map(parts ...MapPart) QueryBuilder {
	return QueryBuilder{MapQuery{Source: b.q, Mapping: mappingOf(parts)}}
}

// Match creates a new query that evaluates pattern against the graph.
func Match(parts ...PatternExpr) QueryBuilder {
	return QueryBuilder{MatchQuery{Pattern: Merge(parts...)}}
}
