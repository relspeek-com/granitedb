package execution

import (
	"fmt"

	"github.com/relspeek-com/granitedb/query"
)

// PhysicalPlan is the storage-aware execution shape lowered from an optimized logical plan.
type PhysicalPlan interface {
	isExecutionPlan()
}

type nodeScanPlan struct {
	Pattern query.Pattern
	Label   query.Label
	Bind    query.Var
	Schema  []query.VarDecl
}

type nodeLookupPlan struct {
	Pattern query.Pattern
	Label   query.Label
	Bind    query.Var
	Value   query.Value
	Schema  []query.VarDecl
}

type nodeValueScanPlan struct {
	Pattern query.Pattern
	Bind    query.Var
	Value   query.Value
	Schema  []query.VarDecl
}

type nodeRangePlan struct {
	Pattern    query.Pattern
	Label      query.Label
	Bind       query.Var
	Comparison query.ValueComparison
	Value      query.Value
	Schema     []query.VarDecl
}

type edgeScanPlan struct {
	Pattern query.Pattern
	Edge    query.EdgePattern
	Schema  []query.VarDecl
}

type edgeLookupPlan struct {
	Pattern query.Pattern
	Edge    query.EdgePattern
	Schema  []query.VarDecl
}

type edgeExpandDirection int

const (
	edgeExpandOut edgeExpandDirection = iota
	edgeExpandIn
)

type edgeExpandPlan struct {
	Pattern   query.Pattern
	Input     PhysicalPlan
	Edge      query.EdgePattern
	Direction edgeExpandDirection
	Schema    []query.VarDecl
}

type pathScanPlan struct {
	Pattern  query.Pattern
	PathEdge query.PathEdge
	Schema   []query.VarDecl
}

type pathLookupPlan struct {
	Pattern  query.Pattern
	PathEdge query.PathEdge
	Schema   []query.VarDecl
}

type pathExpandPlan struct {
	Pattern   query.Pattern
	Input     PhysicalPlan
	PathEdge  query.PathEdge
	Direction edgeExpandDirection
	Schema    []query.VarDecl
}

type nestedLoopJoinPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Shared  []query.Var
	Schema  []query.VarDecl
}

type leftOuterNestedLoopJoinPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Shared  []query.Var
	Schema  []query.VarDecl
}

type antiNestedLoopJoinPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Shared  []query.Var
	Schema  []query.VarDecl
}

type unionPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Schema  []query.VarDecl
}

type intersectPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Schema  []query.VarDecl
}

type diffPlan struct {
	Pattern query.Pattern
	Left    PhysicalPlan
	Right   PhysicalPlan
	Schema  []query.VarDecl
}

type filterPlan struct {
	Pattern   query.Pattern
	Input     PhysicalPlan
	Predicate query.Expr
	Schema    []query.VarDecl
}

type projectionPlan struct {
	Pattern query.Pattern
	Input   PhysicalPlan
	Vars    []query.Var
	Schema  []query.VarDecl
}

type renamePlan struct {
	Pattern query.Pattern
	Input   PhysicalPlan
	Old     query.Var
	New     query.Var
	Schema  []query.VarDecl
}

type distinctPlan struct {
	Pattern query.Pattern
	Input   PhysicalPlan
	Schema  []query.VarDecl
}

func (nodeScanPlan) isExecutionPlan()                {}
func (nodeLookupPlan) isExecutionPlan()              {}
func (nodeValueScanPlan) isExecutionPlan()           {}
func (nodeRangePlan) isExecutionPlan()               {}
func (edgeScanPlan) isExecutionPlan()                {}
func (edgeLookupPlan) isExecutionPlan()              {}
func (edgeExpandPlan) isExecutionPlan()              {}
func (pathScanPlan) isExecutionPlan()                {}
func (pathLookupPlan) isExecutionPlan()              {}
func (pathExpandPlan) isExecutionPlan()              {}
func (nestedLoopJoinPlan) isExecutionPlan()          {}
func (leftOuterNestedLoopJoinPlan) isExecutionPlan() {}
func (antiNestedLoopJoinPlan) isExecutionPlan()      {}
func (unionPlan) isExecutionPlan()                   {}
func (intersectPlan) isExecutionPlan()               {}
func (diffPlan) isExecutionPlan()                    {}
func (filterPlan) isExecutionPlan()                  {}
func (projectionPlan) isExecutionPlan()              {}
func (renamePlan) isExecutionPlan()                  {}
func (distinctPlan) isExecutionPlan()                {}

// Plan lowers an optimized logical plan into the current physical plan shape.
func Plan(plan query.LogicalPlan) (PhysicalPlan, error) {
	switch typed := plan.(type) {
	case query.MapPlan:
		input, err := Plan(typed.Input)
		if err != nil {
			return nil, err
		}
		return mapPlan{Input: input, Pattern: typed.Pattern, Schema: cloneSchema(typed.Schema), Assignments: typed.Assignments, Contracts: typed.Contracts}, nil
	case query.MatchBoundNodePlan:
		return nodeScanPlan{
			Pattern: typed.Pattern,
			Label:   typed.Label,
			Bind:    typed.Bind,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.MatchConstNodePlan:
		return nodeLookupPlan{
			Pattern: typed.Pattern,
			Label:   typed.Label,
			Bind:    "",
			Value:   typed.Value,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.MatchValueNodePlan:
		return nodeValueScanPlan{Pattern: typed.Pattern, Bind: typed.Bind, Value: typed.Value, Schema: cloneSchema(typed.Schema)}, nil
	case query.MatchBoundConstNodePlan:
		return nodeLookupPlan{
			Pattern: typed.Pattern,
			Label:   typed.Label,
			Bind:    typed.Bind,
			Value:   typed.Value,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.MatchBoundRangeNodePlan:
		return nodeRangePlan{
			Pattern:    typed.Pattern,
			Label:      typed.Label,
			Bind:       typed.Bind,
			Comparison: typed.Comparison,
			Value:      typed.Value,
			Schema:     cloneSchema(typed.Schema),
		}, nil
	case query.MatchEdgePlan:
		return lowerMatchEdgePlan(typed), nil
	case query.MatchPathPlan:
		return lowerMatchPathPlan(typed), nil
	case query.JoinPlan:
		lowered, ok, err := lowerJoinPlan(typed)
		if err != nil {
			return nil, err
		}
		if ok {
			return lowered, nil
		}
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return nestedLoopJoinPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Shared:  cloneVars(sharedLogicalPlanVars(typed.Left, typed.Right)),
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.LeftJoinPlan:
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return leftOuterNestedLoopJoinPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Shared:  cloneVars(sharedLogicalPlanVars(typed.Left, typed.Right)),
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.AntiJoinPlan:
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return antiNestedLoopJoinPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Shared:  cloneVars(sharedLogicalPlanVars(typed.Left, typed.Right)),
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.UnionPlan:
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return unionPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.IntersectPlan:
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return intersectPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.DiffPlan:
		left, err := Plan(typed.Left)
		if err != nil {
			return nil, err
		}
		right, err := Plan(typed.Right)
		if err != nil {
			return nil, err
		}
		return diffPlan{
			Pattern: typed.Pattern,
			Left:    left,
			Right:   right,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.FilterPlan:
		input, err := Plan(typed.Input)
		if err != nil {
			return nil, err
		}
		return filterPlan{
			Pattern:   typed.Pattern,
			Input:     input,
			Predicate: typed.Predicate,
			Schema:    cloneSchema(typed.Schema),
		}, nil
	case query.ProjectPlan:
		input, err := Plan(typed.Input)
		if err != nil {
			return nil, err
		}
		return projectionPlan{
			Pattern: typed.Pattern,
			Input:   input,
			Vars:    cloneVars(typed.Vars),
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.RenamePlan:
		input, err := Plan(typed.Input)
		if err != nil {
			return nil, err
		}
		return renamePlan{
			Pattern: typed.Pattern,
			Input:   input,
			Old:     typed.Old,
			New:     typed.New,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	case query.DistinctPlan:
		input, err := Plan(typed.Input)
		if err != nil {
			return nil, err
		}
		return distinctPlan{
			Pattern: typed.Pattern,
			Input:   input,
			Schema:  cloneSchema(typed.Schema),
		}, nil
	default:
		return nil, fmt.Errorf("granitedb: unsupported logical plan %T", plan)
	}
}
