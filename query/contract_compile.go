package query

import (
	"fmt"
	"sort"
)

func compileContractMapping(input Pattern, source validationSchema, sourceOrder []VarDecl, contracts []ContractPart, types validatedLabelTypes) (Pattern, []VarDecl, error) {
	replacements := make(map[Var]NodeConst)
	labels := make(map[Label]ValueType)
	targets := make(map[NodeConst]struct{})
	targetOrder := make([]NodeConst, 0, len(contracts))
	for _, contract := range contracts {
		if len(contract.Nodes) < 2 {
			return Pattern{}, nil, mapError("contract requires at least two nodes")
		}
		if contract.Into.Label == "" || contract.Into.Value == nil {
			return Pattern{}, nil, mapError("contract target requires a label and value")
		}
		if expected, registered := types[contract.Into.Label]; registered && expected != contract.Into.Value.Type() {
			return Pattern{}, nil, newQueryValidationError(errQueryValidationInvalidTypeUsage, "query map: contract target label %q expects %v, got %v", contract.Into.Label, expected, contract.Into.Value.Type())
		}
		if previous, exists := labels[contract.Into.Label]; exists && previous != contract.Into.Value.Type() {
			return Pattern{}, nil, mapError("contract target label %q has conflicting value types", contract.Into.Label)
		}
		labels[contract.Into.Label] = contract.Into.Value.Type()
		if _, exists := targets[contract.Into]; !exists {
			targets[contract.Into] = struct{}{}
			targetOrder = append(targetOrder, contract.Into)
		}

		seen := make(map[Var]struct{}, len(contract.Nodes))
		for _, name := range contract.Nodes {
			if _, duplicate := seen[name]; duplicate {
				return Pattern{}, nil, mapError("contract repeats node %q", name)
			}
			seen[name] = struct{}{}
			decl, ok := source[name]
			if !ok || decl.Kind != VarKindNode {
				return Pattern{}, nil, fmt.Errorf("%w: node %q missing from map source", errQueryValidationMissingMapSourceBinding, name)
			}
			if previous, exists := replacements[name]; exists && previous != contract.Into {
				return Pattern{}, nil, mapError("node %q belongs to conflicting contracts", name)
			}
			replacements[name] = contract.Into
		}
	}

	pattern := Pattern{}
	for _, node := range input.Nodes {
		if name, bound := nodeBinding(node); bound {
			if _, contracted := replacements[name]; contracted {
				continue
			}
		}
		pattern.Nodes = append(pattern.Nodes, node)
	}
	for _, target := range targetOrder {
		pattern.Nodes = append(pattern.Nodes, target)
	}
	for _, edge := range input.Edges {
		edge.From = replaceContractNode(edge.From, replacements)
		edge.To = replaceContractNode(edge.To, replacements)
		pattern.Edges = append(pattern.Edges, edge)
	}
	for _, path := range input.PathEdges {
		path.From = replaceContractNode(path.From, replacements)
		path.To = replaceContractNode(path.To, replacements)
		pattern.PathEdges = append(pattern.PathEdges, path)
	}

	output := make([]VarDecl, 0, len(source))
	for _, decl := range orderedContractSchema(source, sourceOrder) {
		if _, contracted := replacements[decl.Name]; !contracted {
			output = append(output, decl)
		}
	}
	return pattern, output, nil
}

func orderedContractSchema(source validationSchema, sourceOrder []VarDecl) []VarDecl {
	if len(sourceOrder) > 0 {
		return sourceOrder
	}
	ordered := make([]VarDecl, 0, len(source))
	remaining := make([]Var, 0, len(source))
	for name := range source {
		remaining = append(remaining, name)
	}
	sort.Slice(remaining, func(i, j int) bool { return remaining[i] < remaining[j] })
	for _, name := range remaining {
		ordered = append(ordered, source[name])
	}
	return ordered
}

func nodeBinding(node NodeExpr) (Var, bool) {
	switch typed := node.(type) {
	case NodeVar:
		return typed.Bind, true
	case NodeBoundConst:
		return typed.Bind, true
	default:
		return "", false
	}
}

func replaceContractNode(node NodeExpr, replacements map[Var]NodeConst) NodeExpr {
	if name, bound := nodeBinding(node); bound {
		if replacement, exists := replacements[name]; exists {
			return replacement
		}
	}
	return node
}
