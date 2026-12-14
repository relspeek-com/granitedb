package execution

import "github.com/relspeek-com/granitedb/query"

func lowerMatchEdgePlan(plan query.MatchEdgePlan) PhysicalPlan {
	if plan.Edge.Label == "" {
		return edgeScanPlan{Pattern: plan.Pattern, Edge: plan.Edge, Schema: cloneSchema(plan.Schema)}
	}
	switch {
	case isConstNodeExpr(plan.Edge.From) && isConstNodeExpr(plan.Edge.To):
		return edgeLookupPlan{Pattern: plan.Pattern, Edge: plan.Edge, Schema: cloneSchema(plan.Schema)}
	case isConstNodeExpr(plan.Edge.From):
		return edgeExpandPlan{Pattern: plan.Pattern, Edge: plan.Edge, Direction: edgeExpandOut, Schema: cloneSchema(plan.Schema)}
	case isConstNodeExpr(plan.Edge.To):
		return edgeExpandPlan{Pattern: plan.Pattern, Edge: plan.Edge, Direction: edgeExpandIn, Schema: cloneSchema(plan.Schema)}
	default:
		return edgeScanPlan{Pattern: plan.Pattern, Edge: plan.Edge, Schema: cloneSchema(plan.Schema)}
	}
}

func lowerMatchPathPlan(plan query.MatchPathPlan) PhysicalPlan {
	switch {
	case isConstNodeExpr(plan.PathEdge.From) && isConstNodeExpr(plan.PathEdge.To):
		return pathLookupPlan{Pattern: plan.Pattern, PathEdge: plan.PathEdge, Schema: cloneSchema(plan.Schema)}
	case isConstNodeExpr(plan.PathEdge.From):
		return pathExpandPlan{Pattern: plan.Pattern, PathEdge: plan.PathEdge, Direction: edgeExpandOut, Schema: cloneSchema(plan.Schema)}
	case isConstNodeExpr(plan.PathEdge.To):
		return pathExpandPlan{Pattern: plan.Pattern, PathEdge: plan.PathEdge, Direction: edgeExpandIn, Schema: cloneSchema(plan.Schema)}
	default:
		return pathScanPlan{Pattern: plan.Pattern, PathEdge: plan.PathEdge, Schema: cloneSchema(plan.Schema)}
	}
}

func lowerJoinPlan(plan query.JoinPlan) (PhysicalPlan, bool, error) {
	if lowered, ok, err := lowerBoundEdgeJoin(plan.Left, plan.Right, plan.Pattern, plan.Schema); ok || err != nil {
		return lowered, ok, err
	}
	if lowered, ok, err := lowerBoundEdgeJoin(plan.Right, plan.Left, plan.Pattern, plan.Schema); ok || err != nil {
		return lowered, ok, err
	}
	if lowered, ok, err := lowerBoundPathJoin(plan.Left, plan.Right, plan.Pattern, plan.Schema); ok || err != nil {
		return lowered, ok, err
	}
	if lowered, ok, err := lowerBoundPathJoin(plan.Right, plan.Left, plan.Pattern, plan.Schema); ok || err != nil {
		return lowered, ok, err
	}
	return nil, false, nil
}

func lowerBoundEdgeJoin(inputLogical, edgeLogical query.LogicalPlan, pattern query.Pattern, schema []query.VarDecl) (PhysicalPlan, bool, error) {
	edgePlan, ok := edgeLogical.(query.MatchEdgePlan)
	if !ok || edgePlan.Edge.Label == "" {
		return nil, false, nil
	}
	direction, ok := boundExpandDirection(edgePlan.Edge, schemaVarSet(logicalPlanSchema(inputLogical)))
	if !ok {
		return nil, false, nil
	}
	input, err := Plan(inputLogical)
	if err != nil {
		return nil, false, err
	}
	return edgeExpandPlan{
		Pattern:   pattern,
		Input:     input,
		Edge:      edgePlan.Edge,
		Direction: direction,
		Schema:    cloneSchema(schema),
	}, true, nil
}

func lowerBoundPathJoin(inputLogical, pathLogical query.LogicalPlan, pattern query.Pattern, schema []query.VarDecl) (PhysicalPlan, bool, error) {
	pathPlan, ok := pathLogical.(query.MatchPathPlan)
	if !ok {
		return nil, false, nil
	}
	direction, ok := boundPathExpandDirection(pathPlan.PathEdge, schemaVarSet(logicalPlanSchema(inputLogical)))
	if !ok {
		return nil, false, nil
	}
	input, err := Plan(inputLogical)
	if err != nil {
		return nil, false, err
	}
	return pathExpandPlan{
		Pattern:   pattern,
		Input:     input,
		PathEdge:  pathPlan.PathEdge,
		Direction: direction,
		Schema:    cloneSchema(schema),
	}, true, nil
}

func boundExpandDirection(edge query.EdgePattern, available map[query.Var]struct{}) (edgeExpandDirection, bool) {
	if nodeExprBoundBy(edge.From, available) {
		return edgeExpandOut, true
	}
	if nodeExprBoundBy(edge.To, available) {
		return edgeExpandIn, true
	}
	return 0, false
}

func boundPathExpandDirection(pathEdge query.PathEdge, available map[query.Var]struct{}) (edgeExpandDirection, bool) {
	if nodeExprBoundBy(pathEdge.From, available) {
		return edgeExpandOut, true
	}
	if nodeExprBoundBy(pathEdge.To, available) {
		return edgeExpandIn, true
	}
	return 0, false
}

func nodeExprBoundBy(node query.NodeExpr, available map[query.Var]struct{}) bool {
	var bind query.Var
	switch typed := node.(type) {
	case query.NodeVar:
		bind = typed.Bind
	case query.NodeBoundConst:
		bind = typed.Bind
	default:
		return false
	}
	_, ok := available[bind]
	return ok
}

func isConstNodeExpr(node query.NodeExpr) bool {
	switch n := node.(type) {
	case query.NodeConst:
		return n.Label != "" && n.Value != nil
	case query.NodeBoundConst:
		return n.Label != "" && n.Value != nil
	default:
		return false
	}
}

func cloneSchema(schema []query.VarDecl) []query.VarDecl {
	if len(schema) == 0 {
		return nil
	}
	return append([]query.VarDecl(nil), schema...)
}

func cloneVars(vars []query.Var) []query.Var {
	if len(vars) == 0 {
		return nil
	}
	return append([]query.Var(nil), vars...)
}

func sharedLogicalPlanVars(left, right query.LogicalPlan) []query.Var {
	leftVars := schemaVarSet(logicalPlanSchema(left))
	shared := make([]query.Var, 0)
	for _, decl := range logicalPlanSchema(right) {
		if _, ok := leftVars[decl.Name]; ok {
			shared = append(shared, decl.Name)
		}
	}
	return shared
}

func logicalPlanSchema(plan query.LogicalPlan) []query.VarDecl {
	switch typed := plan.(type) {
	case query.MatchBoundNodePlan:
		return typed.Schema
	case query.MatchConstNodePlan:
		return typed.Schema
	case query.MatchValueNodePlan:
		return typed.Schema
	case query.MatchBoundConstNodePlan:
		return typed.Schema
	case query.MatchBoundRangeNodePlan:
		return typed.Schema
	case query.MatchEdgePlan:
		return typed.Schema
	case query.MatchPathPlan:
		return typed.Schema
	case query.JoinPlan:
		return typed.Schema
	case query.LeftJoinPlan:
		return typed.Schema
	case query.AntiJoinPlan:
		return typed.Schema
	case query.UnionPlan:
		return typed.Schema
	case query.IntersectPlan:
		return typed.Schema
	case query.DiffPlan:
		return typed.Schema
	case query.FilterPlan:
		return typed.Schema
	case query.ProjectPlan:
		return typed.Schema
	case query.RenamePlan:
		return typed.Schema
	case query.MapPlan:
		return typed.Schema
	case query.DistinctPlan:
		return typed.Schema
	default:
		panic("granitedb: unsupported logical plan schema extraction")
	}
}

func schemaVarSet(schema []query.VarDecl) map[query.Var]struct{} {
	vars := make(map[query.Var]struct{}, len(schema))
	for _, decl := range schema {
		vars[decl.Name] = struct{}{}
	}
	return vars
}
