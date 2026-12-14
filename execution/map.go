package execution

import (
	"fmt"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type mapPlan struct {
	Input       PhysicalPlan
	Pattern     query.Pattern
	Schema      []query.VarDecl
	Assignments []query.MapAssignment
	Contracts   []query.ContractPart
}

func (mapPlan) isExecutionPlan() {}

func executeMap(storage store.ReadStore, plan mapPlan) (Relation, error) {
	source, err := Execute(storage, plan.Input)
	if err != nil {
		return Relation{}, err
	}
	if len(plan.Contracts) > 0 {
		return executeContractMap(storage, source, plan)
	}
	labels := map[query.Label]query.ValueType{}
	if err := seedMappedLabels(plan.Pattern, labels); err != nil {
		return Relation{}, err
	}
	if source.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	rows := newMappedBindingRows(source.Bindings.Rows, func(row Binding) (Binding, error) {
		return materializeMappedBinding(storage, row, plan.Assignments, labels)
	})
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeContractMap(storage store.ReadStore, source Relation, plan mapPlan) (Relation, error) {
	if source.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	rows := newMappedBindingRows(source.Bindings.Rows, func(row Binding) (Binding, error) {
		mapped, err := contractBinding(row, plan.Contracts, newSyntheticRefs())
		if err != nil {
			return Binding{}, err
		}
		return resolveMappedRefs(storage, mapped)
	})
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

// ContractBinding applies contracts to all node, edge, and path references in
// a binding. Changed edges become synthetic because they no longer identify a
// physical storage edge.
func ContractBinding(row Binding, contracts []query.ContractPart) (Binding, error) {
	return contractBinding(row, contracts, newSyntheticRefs())
}

func contractBinding(row Binding, contracts []query.ContractPart, refs *syntheticRefs) (Binding, error) {
	mapped := cloneBinding(row)
	// A join can retain a physical node binding while a mapped edge still holds
	// the equivalent synthetic endpoint. Contract graph nodes by their domain
	// identity, rather than their execution-local reference IDs, so both forms
	// are redirected together.
	replacements := make(map[graph.Node]NodeRef)
	for _, contract := range contracts {
		target := refs.node(graph.Node{Label: contract.Into.Label, Value: contract.Into.Value})
		for _, name := range contract.Nodes {
			node, ok := row.Nodes[name]
			if !ok {
				return Binding{}, fmt.Errorf("granitedb: contract node binding %q is missing", name)
			}
			identity := graphNodeFromRef(node)
			if previous, exists := replacements[identity]; exists && previous.ID != target.ID {
				return Binding{}, fmt.Errorf("granitedb: contract assigns node binding %q to conflicting targets", name)
			}
			replacements[identity] = target
			delete(mapped.Nodes, name)
		}
	}
	for name, edge := range mapped.Edges {
		changed := false
		if replacement, ok := replacements[graphNodeFromRef(edge.From)]; ok {
			edge.From = replacement
			changed = true
		}
		if replacement, ok := replacements[graphNodeFromRef(edge.To)]; ok {
			edge.To = replacement
			changed = true
		}
		if changed {
			edge.ID = refs.edgeID(graphEdgeFromRef(edge))
		}
		mapped.Edges[name] = edge
	}
	for name, path := range mapped.Paths {
		for i, edge := range path.Edges {
			changed := false
			if replacement, ok := replacements[graphNodeFromRef(edge.From)]; ok {
				edge.From = replacement
				changed = true
			}
			if replacement, ok := replacements[graphNodeFromRef(edge.To)]; ok {
				edge.To = replacement
				changed = true
			}
			if changed {
				edge.ID = refs.edgeID(graphEdgeFromRef(edge))
			}
			path.Edges[i] = edge
		}
		mapped.Paths[name] = path
	}
	return mapped, nil
}
func checkMappedNode(node graph.Node, labels map[query.Label]query.ValueType) error {
	if node.Label == "" || node.Value == nil {
		return fmt.Errorf("granitedb: mapped node requires label and value")
	}
	if previous, ok := labels[node.Label]; ok && previous != node.Value.Type() {
		return fmt.Errorf("granitedb: mapped label %q has conflicting value types", node.Label)
	}
	labels[node.Label] = node.Value.Type()
	return nil
}

func evaluateChange(expr query.ChangeExpr, binding Binding) (any, error) {
	inner, err := evaluateExpr(expr.Inner, binding)
	if err != nil {
		return nil, err
	}
	replacement, err := evaluateExpr(expr.Replacement, binding)
	if err != nil {
		return nil, err
	}
	switch entity := inner.(type) {
	case graph.Node:
		switch expr.Field {
		case query.AccessLabel:
			label, ok := replacement.(string)
			if !ok || label == "" {
				break
			}
			entity.Label = label
			return entity, nil
		case query.AccessValue:
			value, err := literalValue(replacement)
			if err != nil {
				return nil, err
			}
			entity.Value = value
			return entity, nil
		}
	case graph.Edge:
		switch expr.Field {
		case query.AccessLabel:
			label, ok := replacement.(string)
			if !ok || label == "" {
				break
			}
			entity.Label = label
			return entity, nil
		case query.AccessFrom:
			node, ok := replacement.(graph.Node)
			if !ok {
				break
			}
			entity.From = node
			return entity, nil
		case query.AccessTo:
			node, ok := replacement.(graph.Node)
			if !ok {
				break
			}
			entity.To = node
			return entity, nil
		}
	}
	return nil, fmt.Errorf("granitedb: invalid mapped field replacement")
}

func literalValue(value any) (query.Value, error) {
	switch v := value.(type) {
	case string:
		return query.Val(v), nil
	case int64:
		return query.Val(v), nil
	case float64:
		return query.Val(v), nil
	case bool:
		return query.Val(v), nil
	default:
		return nil, fmt.Errorf("granitedb: invalid node value %T", value)
	}
}

func seedMappedLabels(pattern query.Pattern, labels map[query.Label]query.ValueType) error {
	nodes := append([]query.NodeExpr(nil), pattern.Nodes...)
	for _, edge := range pattern.Edges {
		nodes = append(nodes, edge.From, edge.To)
	}
	for _, node := range nodes {
		switch n := node.(type) {
		case query.NodeConst:
			if err := checkMappedNode(graph.Node{Label: n.Label, Value: n.Value}, labels); err != nil {
				return err
			}
		case query.NodeBoundConst:
			if err := checkMappedNode(graph.Node{Label: n.Label, Value: n.Value}, labels); err != nil {
				return err
			}
		}
	}
	return nil
}
