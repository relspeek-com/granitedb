package granitedb

import (
	"fmt"

	"github.com/relspeek-com/granitedb/execution"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// applyRewrite transforms the union of all LHS matches into the union of all
// RHS materializations. Computing the sets before mutating the store makes
// overlapping matches independent of their execution order.
func applyRewrite(writer store.WriteStoreGuard, mutation query.RewriteMutation) (MutationResult, error) {
	schema, err := writer.Schema()
	if err != nil {
		return MutationResult{}, err
	}
	rhsPattern, assignments, contracts, err := query.CompileRewriteMapping(mutation.LHS, mutation.RHS, schema)
	if err != nil {
		return MutationResult{}, err
	}
	relation, err := executeQuery(query.Match(mutation.LHS), writer)
	if err != nil {
		return MutationResult{}, err
	}

	delta, err := collectRewriteDelta(relation, mutation.LHS, rhsPattern, assignments, contracts)
	if err != nil {
		return MutationResult{}, err
	}
	if !delta.matched {
		return MutationResult{}, nil
	}

	nodeIDs, edgeIDs, err := resolveRewriteDeletes(writer, delta.deletedNodes(), delta.deletedEdges())
	if err != nil {
		return MutationResult{}, err
	}
	result, err := deleteRewriteTargets(writer, nodeIDs, edgeIDs)
	if err != nil {
		return MutationResult{}, err
	}
	updated, err := applyRewriteNodeUpdates(writer, delta.nodeUpdates)
	if err != nil {
		return MutationResult{}, err
	}
	result.NodesDeleted += updated.NodesDeleted
	result.EdgesDeleted += updated.EdgesDeleted
	result.EdgesCreated += updated.EdgesCreated

	created, err := applyMaterialized(writer, materializedNodes(delta.rhsNodes), materializedEdges(delta.rhsEdges))
	if err != nil {
		return MutationResult{}, err
	}
	result.NodesCreated += created.NodesCreated
	result.EdgesCreated += created.EdgesCreated
	return result, nil
}

type rewriteDelta struct {
	matched     bool
	lhsNodes    graphSet[graph.Node]
	lhsEdges    graphSet[graph.Edge]
	rhsNodes    graphSet[graph.Node]
	rhsEdges    graphSet[graph.Edge]
	nodeUpdates orderedNodeUpdates
}

type nodeUpdate struct {
	source store.Node
	target graph.Node
}

type nodeMerge struct {
	sourceID store.NodeID
	targetID store.NodeID
}

type orderedNodeUpdates struct {
	values map[graph.Node]graph.Node
	order  []graph.Node
}

func newOrderedNodeUpdates() orderedNodeUpdates {
	return orderedNodeUpdates{values: make(map[graph.Node]graph.Node)}
}

func (updates *orderedNodeUpdates) add(from, to graph.Node) error {
	if previous, exists := updates.values[from]; exists {
		if previous != to {
			return fmt.Errorf("granitedb: rewrite assigns conflicting values to node (%q, %v)", from.Label, query.ToQueryValue(from.Value))
		}
		return nil
	}
	updates.values[from] = to
	updates.order = append(updates.order, from)
	return nil
}

type graphSet[T comparable] struct {
	values map[T]struct{}
	order  []T
}

func newGraphSet[T comparable]() graphSet[T] {
	return graphSet[T]{values: make(map[T]struct{})}
}

func (set *graphSet[T]) add(value T) {
	if _, exists := set.values[value]; exists {
		return
	}
	set.values[value] = struct{}{}
	set.order = append(set.order, value)
}

func (set graphSet[T]) difference(other graphSet[T]) []T {
	values := make([]T, 0)
	for _, value := range set.order {
		if _, exists := other.values[value]; !exists {
			values = append(values, value)
		}
	}
	return values
}

func collectRewriteDelta(relation execution.Relation, lhsPattern, rhsPattern query.Pattern, assignments []query.MapAssignment, contracts []query.ContractPart) (rewriteDelta, error) {
	delta := rewriteDelta{
		lhsNodes:    newGraphSet[graph.Node](),
		lhsEdges:    newGraphSet[graph.Edge](),
		rhsNodes:    newGraphSet[graph.Node](),
		rhsEdges:    newGraphSet[graph.Edge](),
		nodeUpdates: newOrderedNodeUpdates(),
	}
	if relation.Bindings.Rows == nil {
		return delta, nil
	}
	err := relation.Bindings.Rows.ForEach(func(row execution.Binding) error {
		lhsBinding := row.GraphBinding()
		lhs, err := materializeRelationMatch(lhsPattern, lhsBinding)
		if err != nil {
			return fmt.Errorf("granitedb: materialize rewrite lhs: %w", err)
		}
		rhsBinding, err := materializeRewriteBinding(row, assignments, contracts)
		if err != nil {
			return err
		}
		rhs, err := materializeRelationMatch(rhsPattern, rhsBinding)
		if err != nil {
			return fmt.Errorf("granitedb: materialize rewrite rhs: %w", err)
		}
		for _, assignment := range assignments {
			if assignment.Kind != query.VarKindNode {
				continue
			}
			from, source := lhsBinding[assignment.Name].(graph.Node)
			to, target := rhsBinding[assignment.Name].(graph.Node)
			if !source || !target || from == to {
				continue
			}
			if err := delta.nodeUpdates.add(from, to); err != nil {
				return err
			}
		}
		for _, contract := range contracts {
			target := graph.Node{Label: contract.Into.Label, Value: contract.Into.Value}
			for _, name := range contract.Nodes {
				from, source := lhsBinding[name].(graph.Node)
				if !source || from == target {
					continue
				}
				if err := delta.nodeUpdates.add(from, target); err != nil {
					return err
				}
			}
		}
		delta.matched = true
		addRewriteSubgraph(&delta.lhsNodes, &delta.lhsEdges, lhs.subgraph)
		addRewriteSubgraph(&delta.rhsNodes, &delta.rhsEdges, rhs.subgraph)
		return nil
	})
	return delta, err
}

func materializeRewriteBinding(row execution.Binding, assignments []query.MapAssignment, contracts []query.ContractPart) (graph.Binding, error) {
	if len(contracts) > 0 {
		var err error
		row, err = execution.ContractBinding(row, contracts)
		if err != nil {
			return nil, err
		}
	}
	binding := row.GraphBinding()
	for _, assignment := range assignments {
		value, err := execution.EvaluateExpr(assignment.Expression, row)
		if err != nil {
			return nil, fmt.Errorf("granitedb: evaluate rewrite rhs binding %q: %w", assignment.Name, err)
		}
		switch entity := value.(type) {
		case graph.Node:
			binding[assignment.Name] = entity
		case graph.Edge:
			binding[assignment.Name] = entity
		case graph.Path:
			binding[assignment.Name] = entity
		default:
			return nil, fmt.Errorf("granitedb: rewrite rhs binding %q produced %T", assignment.Name, value)
		}
	}
	return binding, nil
}

func addRewriteSubgraph(nodes *graphSet[graph.Node], edges *graphSet[graph.Edge], subgraph graph.Subgraph) {
	for _, node := range subgraph.Nodes {
		nodes.add(node)
	}
	for _, edge := range subgraph.Edges {
		edges.add(edge)
		nodes.add(edge.From)
		nodes.add(edge.To)
	}
}

func (delta rewriteDelta) deletedNodes() []graph.Node {
	deleted := delta.lhsNodes.difference(delta.rhsNodes)
	kept := make([]graph.Node, 0, len(deleted))
	for _, node := range deleted {
		if _, updated := delta.nodeUpdates.values[node]; !updated {
			kept = append(kept, node)
		}
	}
	return kept
}

func (delta rewriteDelta) deletedEdges() []graph.Edge {
	return delta.lhsEdges.difference(delta.rhsEdges)
}

func applyRewriteNodeUpdates(writer store.WriteStoreGuard, updates orderedNodeUpdates) (MutationResult, error) {
	planned, sourceIDs, err := planRewriteNodeUpdates(writer, updates)
	if err != nil {
		return MutationResult{}, err
	}

	var result MutationResult
	patches := make([]store.NodePatch, 0, len(planned))
	merges := make([]nodeMerge, 0)
	targets, targetGroups, err := resolveRewriteTargets(writer, planned)
	if err != nil {
		return MutationResult{}, err
	}
	for _, update := range planned {
		target, exists := targets[update.target]
		if exists && target.ID != update.source.ID {
			if _, updated := sourceIDs[target.ID]; !updated {
				merges = append(merges, nodeMerge{sourceID: update.source.ID, targetID: target.ID})
				continue
			}
		}
		if group := targetGroups[update.target]; len(group) > 1 && group[0].source.ID != update.source.ID {
			merges = append(merges, nodeMerge{sourceID: update.source.ID, targetID: group[0].source.ID})
			continue
		}
		patches = append(patches, store.NodePatch{
			ID:    update.source.ID,
			Label: update.target.Label,
			Value: update.target.Value,
		})
	}

	for _, merge := range merges {
		merged, err := mergeRewriteNodes(writer, merge.sourceID, merge.targetID)
		if err != nil {
			return MutationResult{}, err
		}
		result.NodesDeleted += merged.NodesDeleted
		result.EdgesDeleted += merged.EdgesDeleted
		result.EdgesCreated += merged.EdgesCreated
	}
	if _, err := writer.PatchNodes(patches...); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func planRewriteNodeUpdates(writer store.ReadStore, updates orderedNodeUpdates) ([]nodeUpdate, map[store.NodeID]struct{}, error) {
	planned := make([]nodeUpdate, 0, len(updates.order))
	sourceIDs := make(map[store.NodeID]struct{}, len(updates.order))
	for _, from := range updates.order {
		source, found, err := writer.LookupNode(from.Label, from.Value)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			return nil, nil, fmt.Errorf("granitedb: rewrite node %q no longer exists", from.Label)
		}
		planned = append(planned, nodeUpdate{source: source, target: updates.values[from]})
		sourceIDs[source.ID] = struct{}{}
	}
	return planned, sourceIDs, nil
}

func resolveRewriteTargets(writer store.ReadStore, updates []nodeUpdate) (map[graph.Node]store.Node, map[graph.Node][]nodeUpdate, error) {
	targets := make(map[graph.Node]store.Node, len(updates))
	targetGroups := make(map[graph.Node][]nodeUpdate, len(updates))
	for _, update := range updates {
		targetGroups[update.target] = append(targetGroups[update.target], update)
		if _, resolved := targets[update.target]; resolved {
			continue
		}
		target, found, err := writer.LookupNode(update.target.Label, update.target.Value)
		if err != nil {
			return nil, nil, err
		}
		if found {
			targets[update.target] = target
		}
	}
	return targets, targetGroups, nil
}

func mergeRewriteNodes(writer store.WriteStoreGuard, sourceID, targetID store.NodeID) (MutationResult, error) {
	edges, err := writer.AllEdges()
	if err != nil {
		return MutationResult{}, err
	}
	visible, err := edges.Collect()
	if err != nil {
		return MutationResult{}, err
	}
	edgeIDs := make([]store.EdgeID, 0)
	replacements := make([]store.EdgeInput, 0)
	for _, edge := range visible {
		if edge.From.ID != sourceID && edge.To.ID != sourceID {
			continue
		}
		edgeIDs = append(edgeIDs, edge.ID)
		from, to := edge.From.ID, edge.To.ID
		if from == sourceID {
			from = targetID
		}
		if to == sourceID {
			to = targetID
		}
		replacements = append(replacements, store.EdgeInput{From: from, Label: edge.Label, To: to})
	}
	result := MutationResult{}
	if len(edgeIDs) > 0 {
		deleted, err := writer.DeleteEdges(edgeIDs...)
		if err != nil {
			return MutationResult{}, err
		}
		result.EdgesDeleted = int(deleted)
	}
	deleted, err := writer.DeleteNodes(sourceID)
	if err != nil {
		return MutationResult{}, err
	}
	result.NodesDeleted = int(deleted)
	if len(replacements) > 0 {
		_, created, err := writer.AddEdges(replacements...)
		if err != nil {
			return MutationResult{}, err
		}
		result.EdgesCreated = int(created)
	}
	return result, nil
}

func resolveRewriteDeletes(storage store.ReadStore, nodes []graph.Node, edges []graph.Edge) ([]store.NodeID, []store.EdgeID, error) {
	nodeIDs := make(map[graph.Node]store.NodeID, len(nodes)+2*len(edges))
	lookupNode := func(node graph.Node) (store.NodeID, error) {
		if id, ok := nodeIDs[node]; ok {
			return id, nil
		}
		matched, found, err := storage.LookupNode(node.Label, node.Value)
		if err != nil {
			return 0, err
		}
		if !found {
			return 0, fmt.Errorf("granitedb: rewrite node %q no longer exists", node.Label)
		}
		nodeIDs[node] = matched.ID
		return matched.ID, nil
	}

	deletedNodes := make([]store.NodeID, 0, len(nodes))
	for _, node := range nodes {
		id, err := lookupNode(node)
		if err != nil {
			return nil, nil, err
		}
		deletedNodes = append(deletedNodes, id)
	}

	deletedEdges := make([]store.EdgeID, 0, len(edges))
	for _, edge := range edges {
		from, err := lookupNode(edge.From)
		if err != nil {
			return nil, nil, err
		}
		to, err := lookupNode(edge.To)
		if err != nil {
			return nil, nil, err
		}
		matched, found, err := storage.LookupEdge(edge.Label, from, to)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			return nil, nil, fmt.Errorf("granitedb: rewrite edge %q no longer exists", edge.Label)
		}
		deletedEdges = append(deletedEdges, matched.ID)
	}
	return deletedNodes, deletedEdges, nil
}

func deleteRewriteTargets(writer store.WriteStoreGuard, nodeIDs []store.NodeID, edgeIDs []store.EdgeID) (MutationResult, error) {
	var result MutationResult
	if len(edgeIDs) > 0 {
		deleted, err := writer.DeleteEdges(edgeIDs...)
		if err != nil {
			return MutationResult{}, err
		}
		result.EdgesDeleted = int(deleted)
	}
	if len(nodeIDs) > 0 {
		deleted, incident, err := writer.DetachDeleteNodes(nodeIDs...)
		if err != nil {
			return MutationResult{}, err
		}
		result.NodesDeleted = int(deleted)
		result.EdgesDeleted += int(incident)
	}
	return result, nil
}

func materializedNodes(nodes graphSet[graph.Node]) []materializedNode {
	materialized := make([]materializedNode, 0, len(nodes.order))
	for _, node := range nodes.order {
		materialized = append(materialized, materializedNode{Label: node.Label, Value: node.Value})
	}
	return materialized
}

func materializedEdges(edges graphSet[graph.Edge]) []materializedEdge {
	materialized := make([]materializedEdge, 0, len(edges.order))
	for _, edge := range edges.order {
		materialized = append(materialized, materializedEdge{
			From:  materializedNode{Label: edge.From.Label, Value: edge.From.Value},
			Label: edge.Label,
			To:    materializedNode{Label: edge.To.Label, Value: edge.To.Value},
		})
	}
	return materialized
}
