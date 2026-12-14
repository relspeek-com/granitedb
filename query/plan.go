package query

import (
	"errors"
	"fmt"
)

// ErrUnsupportedQueryShape reports a semantically valid query that planning
// does not support yet.
var ErrUnsupportedQueryShape = errors.New("query planning: unsupported query shape")

// LogicalPlan is the sealed semantic plan form produced from a Query.
type LogicalPlan interface {
	isLogicalPlan()
}

// MatchBoundNodePlan matches all nodes with a label and binds each value.
type MatchBoundNodePlan struct {
	Pattern Pattern
	Label   Label
	Bind    Var
	Schema  []VarDecl
}

// MatchConstNodePlan checks whether one concrete node exists.
type MatchConstNodePlan struct {
	Pattern Pattern
	Label   Label
	Value   Value
	Schema  []VarDecl
}

// MatchValueNodePlan scans every label for nodes with Value.
type MatchValueNodePlan struct {
	Pattern Pattern
	Bind    Var
	Value   Value
	Schema  []VarDecl
}

// MatchBoundConstNodePlan checks whether one concrete node exists and binds its value.
type MatchBoundConstNodePlan struct {
	Pattern Pattern
	Label   Label
	Bind    Var
	Value   Value
	Schema  []VarDecl
}

// MatchBoundRangeNodePlan matches all nodes satisfying one range comparison and binds each value.
type MatchBoundRangeNodePlan struct {
	Pattern    Pattern
	Label      Label
	Bind       Var
	Comparison ValueComparison
	Value      Value
	Schema     []VarDecl
}

// MatchEdgePlan matches one edge pattern and returns endpoint and optional edge bindings.
type MatchEdgePlan struct {
	Pattern Pattern
	Edge    EdgePattern
	Schema  []VarDecl
}

// JoinPlan combines two logical subplans using natural-join semantics.
type JoinPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// LeftJoinPlan combines two logical subplans using left outer-join semantics.
type LeftJoinPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// AntiJoinPlan keeps left rows that have no compatible row on the right.
type AntiJoinPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// UnionPlan concatenates two compatible logical subplans.
type UnionPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// IntersectPlan keeps rows present in both compatible subplans.
type IntersectPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// DiffPlan removes right-side rows from a compatible left subplan.
type DiffPlan struct {
	Pattern Pattern
	Left    LogicalPlan
	Right   LogicalPlan
	Schema  []VarDecl
}

// FilterPlan filters child rows by a boolean predicate.
type FilterPlan struct {
	Pattern   Pattern
	Input     LogicalPlan
	Predicate Expr
	Schema    []VarDecl
}

// ProjectPlan keeps only a requested set of variables from its input.
type ProjectPlan struct {
	Pattern Pattern
	Input   LogicalPlan
	Vars    []Var
	Schema  []VarDecl
}

// RenamePlan renames one output variable while preserving its binding kind.
type RenamePlan struct {
	Pattern Pattern
	Input   LogicalPlan
	Old     Var
	New     Var
	Schema  []VarDecl
}

// DistinctPlan removes duplicate rows while preserving first-seen order.
type DistinctPlan struct {
	Pattern Pattern
	Input   LogicalPlan
	Schema  []VarDecl
}

func (MatchBoundNodePlan) isLogicalPlan()      {}
func (MatchConstNodePlan) isLogicalPlan()      {}
func (MatchValueNodePlan) isLogicalPlan()      {}
func (MatchBoundConstNodePlan) isLogicalPlan() {}
func (MatchBoundRangeNodePlan) isLogicalPlan() {}
func (MatchEdgePlan) isLogicalPlan()           {}
func (JoinPlan) isLogicalPlan()                {}
func (LeftJoinPlan) isLogicalPlan()            {}
func (AntiJoinPlan) isLogicalPlan()            {}
func (UnionPlan) isLogicalPlan()               {}
func (IntersectPlan) isLogicalPlan()           {}
func (DiffPlan) isLogicalPlan()                {}
func (FilterPlan) isLogicalPlan()              {}
func (ProjectPlan) isLogicalPlan()             {}
func (RenamePlan) isLogicalPlan()              {}
func (DistinctPlan) isLogicalPlan()            {}

type planResult struct {
	plan LogicalPlan
	err  error
}

type queryPlanner struct{}

// Plan compiles a validated query into a semantic logical plan.
func Plan(q Query) (LogicalPlan, error) {
	result := interpretQuery(q, queryPlanner{})
	if result.err != nil {
		return nil, result.err
	}
	return result.plan, nil
}

func (queryPlanner) Match(pattern Pattern) planResult {
	return planPatternMatch(pattern)
}

func planPatternMatch(pattern Pattern) planResult {
	pattern = Merge(pattern)
	leaves := make([]LogicalPlan, 0, len(pattern.Nodes)+len(pattern.Edges)+len(pattern.PathEdges))
	for _, node := range pattern.Nodes {
		leaf, err := planNodeLeaf(node)
		if err != nil {
			return planResult{err: err}
		}
		leaves = append(leaves, leaf)
	}
	for _, edge := range pattern.Edges {
		leaf, err := planEdgeLeaf(edge)
		if err != nil {
			return planResult{err: err}
		}
		leaves = append(leaves, leaf)
	}
	for _, pathEdge := range pattern.PathEdges {
		leaf, err := planPathLeaf(pathEdge)
		if err != nil {
			return planResult{err: err}
		}
		leaves = append(leaves, leaf)
	}
	if len(leaves) == 0 {
		return unsupportedQueryShape("empty match pattern")
	}
	result := foldJoinPlans(leaves)
	if result.err != nil {
		return result
	}
	if joinPlan, ok := result.plan.(JoinPlan); ok {
		joinPlan.Pattern = pattern
		joinPlan.Schema = mustMergeLeafSchemas(leaves)
		result.plan = joinPlan
	}
	return result
}

func planSingleNodeMatch(pattern Pattern) planResult {
	switch node := pattern.Nodes[0].(type) {
	case NodeVar:
		return planResult{plan: MatchBoundNodePlan{
			Pattern: pattern,
			Label:   node.Label,
			Bind:    node.Bind,
			Schema:  []VarDecl{{Name: node.Bind, Kind: VarKindNode, Label: node.Label}},
		}}
	case NodeConst:
		if node.Value == nil {
			return planResult{plan: MatchBoundNodePlan{Pattern: pattern, Label: node.Label}}
		}
		if node.Label == "" {
			return planResult{plan: MatchValueNodePlan{Pattern: pattern, Value: node.Value}}
		}
		return planResult{plan: MatchConstNodePlan{
			Pattern: pattern,
			Label:   node.Label,
			Value:   node.Value,
			Schema:  nil,
		}}
	case NodeBoundConst:
		if node.Label == "" {
			return planResult{plan: MatchValueNodePlan{Pattern: pattern, Bind: node.Bind, Value: node.Value, Schema: []VarDecl{{Name: node.Bind, Kind: VarKindNode}}}}
		}
		return planResult{plan: MatchBoundConstNodePlan{
			Pattern: pattern,
			Label:   node.Label,
			Bind:    node.Bind,
			Value:   node.Value,
			Schema:  []VarDecl{{Name: node.Bind, Kind: VarKindNode, Label: node.Label}},
		}}
	case NodeAnon:
		return planResult{plan: MatchBoundNodePlan{Pattern: pattern}}
	default:
		panic("query.Plan: unsupported node expression")
	}
}

func planSingleEdgeMatch(pattern Pattern) planResult {
	edge := pattern.Edges[0]
	return planResult{plan: MatchEdgePlan{
		Pattern: pattern,
		Edge:    edge,
		Schema:  edgePlanSchema(edge),
	}}
}

func planNodeLeaf(node NodeExpr) (LogicalPlan, error) {
	result := planSingleNodeMatch(Merge(node))
	if result.err != nil {
		return nil, result.err
	}
	return result.plan, nil
}

func planEdgeLeaf(edge EdgePattern) (LogicalPlan, error) {
	result := planSingleEdgeMatch(Merge(edge))
	if result.err != nil {
		return nil, result.err
	}
	return result.plan, nil
}

func foldJoinPlans(leaves []LogicalPlan) planResult {
	joined := leaves[0]
	for _, leaf := range leaves[1:] {
		next, err := newJoinPlan(joined, leaf)
		if err != nil {
			return planResult{err: err}
		}
		joined = next
	}
	return planResult{plan: joined}
}

func leafLiteralConstraintCount(plan LogicalPlan) int {
	switch typed := plan.(type) {
	case MatchConstNodePlan:
		return 1
	case MatchBoundConstNodePlan:
		return 1
	case MatchBoundRangeNodePlan:
		return 1
	case MatchEdgePlan:
		return nodeLiteralConstraintCount(typed.Edge.From) + nodeLiteralConstraintCount(typed.Edge.To)
	case MatchPathPlan:
		return nodeLiteralConstraintCount(typed.PathEdge.From) + nodeLiteralConstraintCount(typed.PathEdge.To)
	default:
		return 0
	}
}

func nodeLiteralConstraintCount(node NodeExpr) int {
	switch node.(type) {
	case NodeConst, NodeBoundConst:
		return 1
	}
	return 0
}

func schemaVarSet(schema []VarDecl) map[Var]struct{} {
	vars := make(map[Var]struct{}, len(schema))
	for _, decl := range schema {
		vars[decl.Name] = struct{}{}
	}
	return vars
}

func unionVarSets(left, right map[Var]struct{}) map[Var]struct{} {
	merged := make(map[Var]struct{}, len(left)+len(right))
	for name := range left {
		merged[name] = struct{}{}
	}
	for name := range right {
		merged[name] = struct{}{}
	}
	return merged
}

func edgePlanSchema(edge EdgePattern) []VarDecl {
	schema := make([]VarDecl, 0, 3)
	seen := make(map[Var]struct{}, 3)
	appendNodeDecl := func(node NodeExpr) {
		var bind Var
		var label Label
		switch typed := node.(type) {
		case NodeVar:
			bind = typed.Bind
			label = typed.Label
		case NodeBoundConst:
			bind = typed.Bind
			label = typed.Label
		default:
			return
		}
		if bind == "" {
			return
		}
		if _, exists := seen[bind]; exists {
			return
		}
		seen[bind] = struct{}{}
		schema = append(schema, VarDecl{Name: bind, Kind: VarKindNode, Label: label})
	}

	appendNodeDecl(edge.From)
	appendNodeDecl(edge.To)
	if edge.As != "" {
		schema = append(schema, VarDecl{Name: edge.As, Kind: VarKindEdge, Label: edge.Label})
	}
	return schema
}

func unsupportedQueryShape(shape string) planResult {
	return planResult{err: fmt.Errorf("query planning: unsupported query shape: %s: %w", shape, ErrUnsupportedQueryShape)}
}
