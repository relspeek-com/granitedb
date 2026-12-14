package granitedb

import (
	"errors"
	"fmt"

	"github.com/relspeek-com/granitedb/execution"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// ErrUnsupportedMutation reports mutation variants that are present in the
// public algebra but not executable by Session yet.
var ErrUnsupportedMutation = errors.New("granitedb: unsupported mutation")

type materializedNode struct {
	Label query.Label
	Value query.Value
}

type materializedEdge struct {
	From  materializedNode
	Label query.Label
	To    materializedNode
}

func (s *Session) mutate(m query.Mutation) (MutationResult, error) {
	switch typed := m.(type) {
	case query.InsertMutation:
		var result MutationResult
		err := s.withWrite(func(writer store.WriteStoreGuard) error {
			if err := validateMutation(m, writer); err != nil {
				return err
			}
			nodes, edges, err := materializePattern(typed.Pattern, nil)
			if err != nil {
				return err
			}
			result, err = applyMaterialized(writer, nodes, edges)
			return err
		})
		return result, err
	case query.InsertFromMutation:
		return s.applyInsertFrom(typed)
	case query.DeleteMutation:
		var result MutationResult
		err := s.withWrite(func(writer store.WriteStoreGuard) error {
			if err := validateMutation(m, writer); err != nil {
				return err
			}
			var err error
			result, err = applyDelete(writer, typed)
			return err
		})
		return result, err
	case query.RewriteMutation:
		var result MutationResult
		err := s.withWrite(func(writer store.WriteStoreGuard) error {
			if err := validateMutation(m, writer); err != nil {
				return err
			}
			var err error
			result, err = applyRewrite(writer, typed)
			return err
		})
		return result, err
	default:
		return MutationResult{}, fmt.Errorf("%w: %T", ErrUnsupportedMutation, m)
	}
}

func validateMutation(m query.Mutation, storage store.ReadStore) error {
	schema, err := storage.Schema()
	if err != nil {
		return err
	}
	return query.ValidateMutation(m, schema)
}

func (s *Session) applyInsertFrom(m query.InsertFromMutation) (MutationResult, error) {
	writer, err := s.store.Write()
	if err != nil {
		return MutationResult{}, err
	}
	if err := validateMutation(m, writer); err != nil {
		return MutationResult{}, rollbackWrite(writer, err)
	}
	relation, err := executeQuery(m.Source, writer)
	if err != nil {
		return MutationResult{}, rollbackWrite(writer, err)
	}

	if relation.Bindings.Rows == nil {
		return MutationResult{}, rollbackWrite(writer, nil)
	}

	nodes := make([]materializedNode, 0)
	edges := make([]materializedEdge, 0)
	if err := relation.Bindings.Rows.ForEach(func(row execution.Binding) error {
		rowNodes, rowEdges, err := materializeInsertFromRow(m, relation.Pattern, row.GraphBinding())
		if err != nil {
			return err
		}
		nodes = append(nodes, rowNodes...)
		edges = append(edges, rowEdges...)
		return nil
	}); err != nil {
		return MutationResult{}, rollbackWrite(writer, err)
	}
	if len(nodes) == 0 && len(edges) == 0 {
		return MutationResult{}, rollbackWrite(writer, nil)
	}

	result, err := applyMaterialized(writer, nodes, edges)
	if err != nil {
		return MutationResult{}, rollbackWrite(writer, err)
	}
	return result, writer.Commit()
}

func applyDelete(writer store.WriteStoreGuard, m query.DeleteMutation) (MutationResult, error) {
	relation, err := executeQuery(m.Source, writer)
	if err != nil {
		return MutationResult{}, err
	}
	if relation.Bindings.Rows == nil {
		return MutationResult{}, nil
	}

	schema := relationSchemaByName(relation.Bindings.Schema)
	nodeIDs := make([]store.NodeID, 0)
	edgeIDs := make([]store.EdgeID, 0)
	seenNodes := make(map[store.NodeID]struct{})
	seenEdges := make(map[store.EdgeID]struct{})

	if err := relation.Bindings.Rows.ForEach(func(row execution.Binding) error {
		for _, target := range m.Targets {
			decl, ok := schema[target]
			if !ok {
				return fmt.Errorf("granitedb: missing delete target declaration for %q", target)
			}
			switch decl.Kind {
			case query.VarKindNode:
				ref, ok := row.Nodes[target]
				if !ok {
					return fmt.Errorf("granitedb: missing node binding for delete variable %q", target)
				}
				if id, ok := execution.PhysicalNodeID(ref); ok {
					nodeIDs = appendUniqueID(nodeIDs, seenNodes, id)
				}
			case query.VarKindEdge:
				ref, ok := row.Edges[target]
				if !ok {
					return fmt.Errorf("granitedb: missing edge binding for delete variable %q", target)
				}
				if id, ok := execution.PhysicalEdgeID(ref); ok {
					edgeIDs = appendUniqueID(edgeIDs, seenEdges, id)
				}
			default:
				return fmt.Errorf("granitedb: unsupported delete target %q of kind %d", target, decl.Kind)
			}
		}
		return nil
	}); err != nil {
		return MutationResult{}, err
	}

	var edgesDeleted uint64
	if len(edgeIDs) > 0 {
		edgesDeleted, err = writer.DeleteEdges(edgeIDs...)
		if err != nil {
			return MutationResult{}, err
		}
	}

	var nodesDeleted uint64
	var incidentEdgesDeleted uint64
	if len(nodeIDs) > 0 {
		if m.Detach {
			nodesDeleted, incidentEdgesDeleted, err = writer.DetachDeleteNodes(nodeIDs...)
		} else {
			nodesDeleted, err = writer.DeleteNodes(nodeIDs...)
		}
		if err != nil {
			return MutationResult{}, err
		}
	}

	return MutationResult{
		NodesDeleted: int(nodesDeleted),
		EdgesDeleted: int(edgesDeleted + incidentEdgesDeleted),
	}, nil
}

func relationSchemaByName(schema []query.VarDecl) map[query.Var]query.VarDecl {
	byName := make(map[query.Var]query.VarDecl, len(schema))
	for _, decl := range schema {
		byName[decl.Name] = decl
	}
	return byName
}

func appendUniqueID[Id comparable](ids []Id, seen map[Id]struct{}, id Id) []Id {
	if _, ok := seen[id]; ok {
		return ids
	}
	seen[id] = struct{}{}
	return append(ids, id)
}

func materializePattern(pattern query.Pattern, row graph.Binding) ([]materializedNode, []materializedEdge, error) {
	nodes := make([]materializedNode, 0, len(pattern.Nodes)+2*len(pattern.Edges))
	edges := make([]materializedEdge, 0, len(pattern.Edges))

	for _, nodeExpr := range pattern.Nodes {
		node, err := materializeNodeExpr(nodeExpr, row)
		if err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, node)
	}
	for _, edgeExpr := range pattern.Edges {
		from, err := materializeNodeExpr(edgeExpr.From, row)
		if err != nil {
			return nil, nil, err
		}
		to, err := materializeNodeExpr(edgeExpr.To, row)
		if err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, from, to)
		edges = append(edges, materializedEdge{
			From:  from,
			Label: edgeExpr.Label,
			To:    to,
		})
	}
	return nodes, edges, nil
}

func materializeNodeExpr(node query.NodeExpr, row graph.Binding) (materializedNode, error) {
	switch typed := node.(type) {
	case query.NodeConst:
		return materializedNode{Label: typed.Label, Value: typed.Value}, nil
	case query.NodeVar:
		value, ok := row[typed.Bind]
		if !ok {
			return materializedNode{}, fmt.Errorf("granitedb: missing binding for insert-from variable %q", typed.Bind)
		}
		nodeValue, ok := value.(graph.Node)
		if !ok {
			return materializedNode{}, fmt.Errorf("granitedb: insert-from variable %q is not a node value", typed.Bind)
		}
		return materializedNode{Label: typed.Label, Value: nodeValue.Value}, nil
	default:
		return materializedNode{}, fmt.Errorf("granitedb: unsupported insert node expression %T", node)
	}
}

func applyMaterialized(writer store.WriteStoreGuard, nodes []materializedNode, edges []materializedEdge) (MutationResult, error) {
	nodeOrder := dedupeMaterializedNodes(nodes, edges)
	if err := validateMaterialized(writer, nodeOrder, edges); err != nil {
		return MutationResult{}, err
	}
	nodeIDs, nodesCreated, err := addMaterializedNodes(writer, nodeOrder)
	if err != nil {
		return MutationResult{}, err
	}

	edgeOrder := dedupeMaterializedEdges(edges)
	edgeInputs := make([]store.EdgeInput, 0, len(edgeOrder))
	for _, edge := range edgeOrder {
		from, ok := nodeIDs[edge.From]
		if !ok {
			return MutationResult{}, fmt.Errorf("granitedb: missing inserted node id for edge source")
		}
		to, ok := nodeIDs[edge.To]
		if !ok {
			return MutationResult{}, fmt.Errorf("granitedb: missing inserted node id for edge target")
		}
		edgeInputs = append(edgeInputs, store.EdgeInput{
			From:  from,
			To:    to,
			Label: edge.Label,
		})
	}

	var edgesCreated uint64
	if len(edgeInputs) > 0 {
		_, edgesCreated, err = writer.AddEdges(edgeInputs...)
		if err != nil {
			return MutationResult{}, err
		}
	}

	return MutationResult{
		NodesCreated: int(nodesCreated),
		EdgesCreated: int(edgesCreated),
	}, nil
}

func dedupeMaterializedNodes(nodes []materializedNode, edges []materializedEdge) []materializedNode {
	seen := make(map[materializedNode]struct{}, len(nodes)+2*len(edges))
	order := make([]materializedNode, 0, len(nodes)+2*len(edges))
	add := func(node materializedNode) {
		if _, ok := seen[node]; ok {
			return
		}
		seen[node] = struct{}{}
		order = append(order, node)
	}

	for _, node := range nodes {
		add(node)
	}
	for _, edge := range edges {
		add(edge.From)
		add(edge.To)
	}
	return order
}

func addMaterializedNodes(writer store.WriteStoreGuard, nodes []materializedNode) (map[materializedNode]store.NodeID, uint64, error) {
	idsByNode := make(map[materializedNode]store.NodeID, len(nodes))
	if len(nodes) == 0 {
		return idsByNode, 0, nil
	}

	inputs := make([]store.NodeInput, 0, len(nodes))
	for _, node := range nodes {
		inputs = append(inputs, store.NodeInput{Label: node.Label, Value: node.Value})
	}
	ids, created, err := writer.AddNodes(inputs...)
	if err != nil {
		return nil, 0, err
	}
	if len(ids) != len(nodes) {
		return nil, 0, fmt.Errorf("granitedb: store returned %d node ids for %d inserted inputs", len(ids), len(nodes))
	}
	for i, id := range ids {
		idsByNode[nodes[i]] = id
	}
	return idsByNode, created, nil
}

func dedupeMaterializedEdges(edges []materializedEdge) []materializedEdge {
	seen := make(map[materializedEdge]struct{}, len(edges))
	order := make([]materializedEdge, 0, len(edges))
	for _, edge := range edges {
		if _, ok := seen[edge]; ok {
			continue
		}
		seen[edge] = struct{}{}
		order = append(order, edge)
	}
	return order
}
