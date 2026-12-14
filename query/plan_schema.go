package query

import "fmt"

func planPattern(plan LogicalPlan) Pattern {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		return typed.Pattern
	case MatchConstNodePlan:
		return typed.Pattern
	case MatchValueNodePlan:
		return typed.Pattern
	case MatchBoundConstNodePlan:
		return typed.Pattern
	case MatchBoundRangeNodePlan:
		return typed.Pattern
	case MatchEdgePlan:
		return typed.Pattern
	case MatchPathPlan:
		return typed.Pattern
	case JoinPlan:
		return typed.Pattern
	case LeftJoinPlan:
		return typed.Pattern
	case AntiJoinPlan:
		return typed.Pattern
	case UnionPlan:
		return typed.Pattern
	case IntersectPlan:
		return typed.Pattern
	case DiffPlan:
		return typed.Pattern
	case FilterPlan:
		return typed.Pattern
	case ProjectPlan:
		return typed.Pattern
	case RenamePlan:
		return typed.Pattern
	case MapPlan:
		return typed.Pattern
	case DistinctPlan:
		return typed.Pattern
	default:
		panic("query planning: unsupported plan pattern extraction")
	}
}

func planSchema(plan LogicalPlan) []VarDecl {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		return typed.Schema
	case MatchConstNodePlan:
		return typed.Schema
	case MatchValueNodePlan:
		return typed.Schema
	case MatchBoundConstNodePlan:
		return typed.Schema
	case MatchBoundRangeNodePlan:
		return typed.Schema
	case MatchEdgePlan:
		return typed.Schema
	case MatchPathPlan:
		return typed.Schema
	case JoinPlan:
		return typed.Schema
	case LeftJoinPlan:
		return typed.Schema
	case AntiJoinPlan:
		return typed.Schema
	case UnionPlan:
		return typed.Schema
	case IntersectPlan:
		return typed.Schema
	case DiffPlan:
		return typed.Schema
	case FilterPlan:
		return typed.Schema
	case ProjectPlan:
		return typed.Schema
	case RenamePlan:
		return typed.Schema
	case MapPlan:
		return typed.Schema
	case DistinctPlan:
		return typed.Schema
	default:
		panic("query planning: unsupported plan schema extraction")
	}
}

func mergePlanSchemas(left, right []VarDecl) ([]VarDecl, error) {
	merged := append([]VarDecl(nil), left...)
	seen := make(map[Var]VarDecl, len(left)+len(right))
	for _, decl := range left {
		seen[decl.Name] = decl
	}
	for _, decl := range right {
		existing, ok := seen[decl.Name]
		if ok {
			combined, compatible := mergeVariableDeclaration(existing, decl)
			if !compatible {
				return nil, fmt.Errorf("query planning: inconsistent schema for variable %q", decl.Name)
			}
			for i := range merged {
				if merged[i].Name == decl.Name {
					merged[i] = combined
				}
			}
			seen[decl.Name] = combined
			continue
		}
		seen[decl.Name] = decl
		merged = append(merged, decl)
	}
	return merged, nil
}

func ensurePlanSchemasCompatible(left, right []VarDecl) error {
	if len(left) != len(right) {
		return fmt.Errorf("query planning: incompatible query schemas")
	}
	byName := make(map[Var]VarDecl, len(right))
	for _, decl := range right {
		byName[decl.Name] = decl
	}
	for _, decl := range left {
		other, ok := byName[decl.Name]
		_, compatible := mergeVariableDeclaration(decl, other)
		if !ok || decl.Label != other.Label || !compatible {
			return fmt.Errorf("query planning: incompatible query schemas")
		}
	}
	return nil
}

func mustMergeLeafSchemas(leaves []LogicalPlan) []VarDecl {
	merged := []VarDecl(nil)
	var err error
	for _, leaf := range leaves {
		merged, err = mergePlanSchemas(merged, planSchema(leaf))
		if err != nil {
			panic(err)
		}
	}
	return merged
}

func dedupeVars(vars []Var) []Var {
	if len(vars) == 0 {
		return nil
	}
	deduped := make([]Var, 0, len(vars))
	seen := make(map[Var]struct{}, len(vars))
	for _, name := range vars {
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		deduped = append(deduped, name)
	}
	return deduped
}

func projectPlanSchema(input []VarDecl, vars []Var) ([]VarDecl, error) {
	byName := make(map[Var]VarDecl, len(input))
	for _, decl := range input {
		byName[decl.Name] = decl
	}
	projected := make([]VarDecl, 0, len(vars))
	for _, name := range vars {
		decl, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("query planning: unknown project variable %q", name)
		}
		projected = append(projected, decl)
	}
	return projected, nil
}

func renamePlanSchema(input []VarDecl, oldName, newName Var) ([]VarDecl, error) {
	if newName == "" {
		return nil, fmt.Errorf("query planning: rename target must be non-empty")
	}
	renamed := make([]VarDecl, 0, len(input))
	found := false
	for _, decl := range input {
		if decl.Name == newName && oldName != newName {
			return nil, fmt.Errorf("query planning: rename target %q already exists", newName)
		}
		if decl.Name != oldName {
			renamed = append(renamed, decl)
			continue
		}
		found = true
		decl.Name = newName
		renamed = append(renamed, decl)
	}
	if !found {
		return nil, fmt.Errorf("query planning: unknown rename variable %q", oldName)
	}
	return renamed, nil
}
