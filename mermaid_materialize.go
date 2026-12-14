package granitedb

import (
	"fmt"

	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
)

func materializeRelationSubgraphs(rel graph.Relation) ([]graph.Subgraph, error) {
	matches, err := materializeRelationMatches(rel)
	if err != nil {
		return nil, err
	}
	subgraphs := make([]graph.Subgraph, 0, len(matches))
	for _, match := range matches {
		subgraphs = append(subgraphs, match.subgraph)
	}
	return subgraphs, nil
}

func materializeRelationMatches(rel graph.Relation) ([]mermaidMatch, error) {
	rows := make([]graph.Binding, 0)
	for row := range rel.Bindings.Rows {
		rows = append(rows, row)
	}

	matches := make([]mermaidMatch, 0, len(rows))
	for _, row := range rows {
		match, err := materializeRelationMatch(rel.Pattern, row)
		if err != nil {
			return nil, err
		}
		matches = append(matches, match)
	}
	return matches, nil
}

func materializeRelationMatch(pattern query.Pattern, row graph.Binding) (mermaidMatch, error) {
	nodeByKey := map[string]graph.Node{}
	edgeByKey := map[string]graph.Edge{}
	annotations := mermaidAnnotations{
		nodeVars: map[string][]query.Var{},
		edgeVars: map[string][]query.Var{},
	}

	for _, node := range pattern.Nodes {
		materialized, err := resolvePatternNode(node, row)
		if err != nil {
			return mermaidMatch{}, err
		}
		key := nodeKey(materialized)
		nodeByKey[key] = materialized
		annotateNodeExpr(node, materialized, annotations)
	}

	for _, edge := range pattern.Edges {
		materialized, err := resolvePatternEdge(edge, row)
		if err != nil {
			return mermaidMatch{}, err
		}
		edgeKey := edgeKey(materialized)
		edgeByKey[edgeKey] = materialized
		nodeByKey[nodeKey(materialized.From)] = materialized.From
		nodeByKey[nodeKey(materialized.To)] = materialized.To
		annotateNodeExpr(edge.From, materialized.From, annotations)
		annotateNodeExpr(edge.To, materialized.To, annotations)
		appendAnnotatedVar(annotations.edgeVars, edgeKey, edge.As)
	}

	for _, pathEdge := range pattern.PathEdges {
		materialized, err := resolvePatternPath(pathEdge, row)
		if err != nil {
			return mermaidMatch{}, err
		}
		if from, err := resolvePatternNode(pathEdge.From, row); err == nil {
			nodeByKey[nodeKey(from)] = from
			annotateNodeExpr(pathEdge.From, from, annotations)
		}
		if to, err := resolvePatternNode(pathEdge.To, row); err == nil {
			nodeByKey[nodeKey(to)] = to
			annotateNodeExpr(pathEdge.To, to, annotations)
		}
		for _, edge := range materialized {
			edgeKey := edgeKey(edge)
			edgeByKey[edgeKey] = edge
			nodeByKey[nodeKey(edge.From)] = edge.From
			nodeByKey[nodeKey(edge.To)] = edge.To
			appendAnnotatedVar(annotations.edgeVars, edgeKey, pathEdge.As)
		}
	}

	return mermaidMatch{
		subgraph: graph.Subgraph{
			Nodes: sortedNodes(nodeByKey),
			Edges: sortedEdges(edgeByKey),
		},
		annotations: annotations,
	}, nil
}

func resolvePatternPath(pathEdge query.PathEdge, row graph.Binding) (graph.Path, error) {
	if pathEdge.As == "" {
		return nil, fmt.Errorf("granitedb: Mermaid export requires a bound path variable")
	}
	bound, ok := row[pathEdge.As]
	if !ok {
		return nil, fmt.Errorf("granitedb: missing path binding for %q", pathEdge.As)
	}
	materialized, ok := bound.(graph.Path)
	if !ok {
		return nil, fmt.Errorf("granitedb: path binding %q has unexpected type %T", pathEdge.As, bound)
	}
	return materialized, nil
}

func resolvePatternEdge(edge query.EdgePattern, row graph.Binding) (graph.Edge, error) {
	if edge.As != "" {
		bound, ok := row[edge.As]
		if !ok {
			return graph.Edge{}, fmt.Errorf("granitedb: missing edge binding for %q", edge.As)
		}
		materialized, ok := bound.(graph.Edge)
		if !ok {
			return graph.Edge{}, fmt.Errorf("granitedb: edge binding %q has unexpected type %T", edge.As, bound)
		}
		return materialized, nil
	}

	from, err := resolvePatternNode(edge.From, row)
	if err != nil {
		return graph.Edge{}, err
	}
	to, err := resolvePatternNode(edge.To, row)
	if err != nil {
		return graph.Edge{}, err
	}
	return graph.Edge{From: from, Label: edge.Label, To: to}, nil
}

func resolvePatternNode(node query.NodeExpr, row graph.Binding) (graph.Node, error) {
	switch typed := node.(type) {
	case query.NodeVar:
		bound, ok := row[typed.Bind]
		if !ok {
			return graph.Node{}, fmt.Errorf("granitedb: missing node binding for %q", typed.Bind)
		}
		value, ok := bound.(graph.Node)
		if !ok {
			return graph.Node{}, fmt.Errorf("granitedb: node binding %q has unexpected type %T", typed.Bind, bound)
		}
		return value, nil
	case query.NodeConst:
		return graph.Node{Label: typed.Label, Value: typed.Value}, nil
	case query.NodeBoundConst:
		return graph.Node{Label: typed.Label, Value: typed.Value}, nil
	case query.NodeAnon:
		return graph.Node{}, fmt.Errorf("granitedb: Mermaid export cannot materialize anonymous nodes without bindings")
	default:
		return graph.Node{}, fmt.Errorf("granitedb: unsupported node expression %T", node)
	}
}

func mergeSubgraphs(subgraphs []graph.Subgraph) graph.Subgraph {
	nodeByKey := map[string]graph.Node{}
	edgeByKey := map[string]graph.Edge{}
	for _, subgraph := range subgraphs {
		for _, node := range subgraph.Nodes {
			nodeByKey[nodeKey(node)] = node
		}
		for _, edge := range subgraph.Edges {
			edgeByKey[edgeKey(edge)] = edge
		}
	}
	return graph.Subgraph{
		Nodes: sortedNodes(nodeByKey),
		Edges: sortedEdges(edgeByKey),
	}
}
