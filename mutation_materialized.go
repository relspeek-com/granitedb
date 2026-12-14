package granitedb

import (
	"fmt"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

func materializeInsertFromRow(m query.InsertFromMutation, pattern query.Pattern, row graph.Binding) ([]materializedNode, []materializedEdge, error) {
	if !m.FromSource {
		return materializePattern(m.Pattern, row)
	}
	match, err := materializeRelationMatch(pattern, row)
	if err != nil {
		return nil, nil, err
	}
	nodes := make([]materializedNode, 0, len(match.subgraph.Nodes))
	edges := make([]materializedEdge, 0, len(match.subgraph.Edges))
	for _, n := range match.subgraph.Nodes {
		nodes = append(nodes, materializedNode{n.Label, n.Value})
	}
	for _, e := range match.subgraph.Edges {
		edges = append(edges, materializedEdge{materializedNode{e.From.Label, e.From.Value}, e.Label, materializedNode{e.To.Label, e.To.Value}})
	}
	return nodes, edges, nil
}

// Validate the entire materialized batch before any store write.
func validateMaterialized(storage store.ReadStore, nodes []materializedNode, edges []materializedEdge) error {
	schema, err := storage.Schema()
	if err != nil {
		return err
	}
	for _, node := range nodes {
		typ, ok := schema.NodeLabels[node.Label]
		if !ok {
			return fmt.Errorf("granitedb: unregistered label %q", node.Label)
		}
		if node.Value == nil || node.Value.Type() != typ {
			return fmt.Errorf("granitedb: invalid value type for label %q", node.Label)
		}
	}
	for _, edge := range edges {
		if _, ok := schema.EdgeLabels[edge.Label]; !ok {
			return fmt.Errorf("granitedb: unregistered edge label %q", edge.Label)
		}
	}
	return nil
}
