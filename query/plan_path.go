package query

// MatchPathPlan matches one path edge pattern and returns endpoint and optional path bindings.
type MatchPathPlan struct {
	Pattern  Pattern
	PathEdge PathEdge
	Schema   []VarDecl
}

func (MatchPathPlan) isLogicalPlan() {}

func planSinglePathMatch(pattern Pattern) planResult {
	pathEdge := pattern.PathEdges[0]
	return planResult{plan: MatchPathPlan{
		Pattern:  pattern,
		PathEdge: pathEdge,
		Schema:   pathPlanSchema(pathEdge),
	}}
}

func planPathLeaf(pathEdge PathEdge) (LogicalPlan, error) {
	result := planSinglePathMatch(Merge(pathEdge))
	if result.err != nil {
		return nil, result.err
	}
	return result.plan, nil
}

func pathPlanSchema(pathEdge PathEdge) []VarDecl {
	schema := nodeEndpointSchema(pathEdge.From, pathEdge.To)
	if pathEdge.As != "" {
		schema = append(schema, VarDecl{Name: pathEdge.As, Kind: VarKindPath})
	}
	return schema
}

func nodeEndpointSchema(nodes ...NodeExpr) []VarDecl {
	schema := make([]VarDecl, 0, len(nodes))
	seen := make(map[Var]struct{}, len(nodes))
	for _, node := range nodes {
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
			continue
		}
		if bind == "" {
			continue
		}
		if _, exists := seen[bind]; exists {
			continue
		}
		seen[bind] = struct{}{}
		schema = append(schema, VarDecl{Name: bind, Kind: VarKindNode, Label: label})
	}
	return schema
}
