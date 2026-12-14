package query

func renamePlanPattern(pattern Pattern, oldName, newName Var) Pattern {
	out := Pattern{}
	for _, node := range pattern.Nodes {
		out.Nodes = append(out.Nodes, renameNodeExpr(node, oldName, newName))
	}
	for _, edge := range pattern.Edges {
		edge.From = renameNodeExpr(edge.From, oldName, newName)
		edge.To = renameNodeExpr(edge.To, oldName, newName)
		if edge.As == oldName {
			edge.As = newName
		}
		out.Edges = append(out.Edges, edge)
	}
	for _, pathEdge := range pattern.PathEdges {
		pathEdge.From = renameNodeExpr(pathEdge.From, oldName, newName)
		pathEdge.To = renameNodeExpr(pathEdge.To, oldName, newName)
		if pathEdge.As == oldName {
			pathEdge.As = newName
		}
		out.PathEdges = append(out.PathEdges, pathEdge)
	}
	return out
}

func renameNodeExpr(node NodeExpr, oldName, newName Var) NodeExpr {
	switch typed := node.(type) {
	case NodeVar:
		if typed.Bind == oldName {
			typed.Bind = newName
		}
		return typed
	case NodeBoundConst:
		if typed.Bind == oldName {
			typed.Bind = newName
		}
		return typed
	default:
		return node
	}
}

func projectPlanPattern(pattern Pattern, schema []VarDecl) Pattern {
	kept := schemaVarSet(schema)
	out := Pattern{}
	representedNodes := map[Var]struct{}{}

	for _, edge := range pattern.Edges {
		if edge.As == "" || !varSetContains(kept, edge.As) {
			continue
		}
		edge.From = projectNodeExpr(edge.From, kept)
		edge.To = projectNodeExpr(edge.To, kept)
		collectRepresentedNode(edge.From, representedNodes)
		collectRepresentedNode(edge.To, representedNodes)
		out.Edges = append(out.Edges, edge)
	}
	for _, pathEdge := range pattern.PathEdges {
		if pathEdge.As == "" || !varSetContains(kept, pathEdge.As) {
			continue
		}
		pathEdge.From = projectNodeExpr(pathEdge.From, kept)
		pathEdge.To = projectNodeExpr(pathEdge.To, kept)
		collectRepresentedNode(pathEdge.From, representedNodes)
		collectRepresentedNode(pathEdge.To, representedNodes)
		out.PathEdges = append(out.PathEdges, pathEdge)
	}
	for _, node := range pattern.Nodes {
		if !nodeExprBindingKept(node, kept) {
			continue
		}
		collectRepresentedNode(node, representedNodes)
		out.Nodes = append(out.Nodes, node)
	}
	for _, decl := range schema {
		if decl.Kind != VarKindNode {
			continue
		}
		if _, ok := representedNodes[decl.Name]; ok {
			continue
		}
		out.Nodes = append(out.Nodes, NodeVar{Label: decl.Label, Bind: decl.Name})
	}
	return out
}

func projectNodeExpr(node NodeExpr, kept map[Var]struct{}) NodeExpr {
	switch typed := node.(type) {
	case NodeVar:
		if varSetContains(kept, typed.Bind) {
			return typed
		}
		return NodeAnon{}
	case NodeBoundConst:
		if varSetContains(kept, typed.Bind) {
			return typed
		}
		return NodeConst{Label: typed.Label, Value: typed.Value}
	default:
		return node
	}
}

func nodeExprBindingKept(node NodeExpr, kept map[Var]struct{}) bool {
	switch typed := node.(type) {
	case NodeVar:
		return varSetContains(kept, typed.Bind)
	case NodeBoundConst:
		return varSetContains(kept, typed.Bind)
	default:
		return false
	}
}

func collectRepresentedNode(node NodeExpr, represented map[Var]struct{}) {
	switch typed := node.(type) {
	case NodeVar:
		represented[typed.Bind] = struct{}{}
	case NodeBoundConst:
		represented[typed.Bind] = struct{}{}
	}
}

func varSetContains(vars map[Var]struct{}, name Var) bool {
	_, ok := vars[name]
	return ok
}

func mergePlanPatterns(left, right Pattern) Pattern {
	return Pattern{
		Nodes:     append(append([]NodeExpr(nil), left.Nodes...), right.Nodes...),
		Edges:     append(append([]EdgePattern(nil), left.Edges...), right.Edges...),
		PathEdges: append(append([]PathEdge(nil), left.PathEdges...), right.PathEdges...),
	}
}
