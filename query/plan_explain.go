package query

import (
	"fmt"
	"strings"
)

// ExplainPlan plans q and renders the resulting logical plan as a tree.
func ExplainPlan(q Query) (string, error) {
	plan, err := Plan(q)
	if err != nil {
		return "", err
	}
	optimized, err := Optimize(plan)
	if err != nil {
		return "", err
	}
	return FormatLogicalPlan(optimized)
}

// FormatLogicalPlan renders a logical plan tree in a stable human-readable form.
func FormatLogicalPlan(plan LogicalPlan) (string, error) {
	var builder strings.Builder
	if err := writeLogicalPlanNode(&builder, plan, "", true, true); err != nil {
		return "", err
	}
	return builder.String(), nil
}

func writeLogicalPlanNode(builder *strings.Builder, plan LogicalPlan, prefix string, last, root bool) error {
	continuationPrefix := prefix
	if root {
		builder.WriteString(planHeadline(plan))
		builder.WriteByte('\n')
		continuationPrefix = "  "
	} else {
		builder.WriteString(prefix)
		if last {
			builder.WriteString("└─ ")
			continuationPrefix += "   "
		} else {
			builder.WriteString("├─ ")
			continuationPrefix += "│  "
		}
		builder.WriteString(planHeadline(plan))
		builder.WriteByte('\n')
	}

	details, err := planDetails(plan)
	if err != nil {
		return err
	}
	for _, detail := range details {
		builder.WriteString(continuationPrefix)
		builder.WriteString(detail)
		builder.WriteByte('\n')
	}

	switch typed := plan.(type) {
	case JoinPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case LeftJoinPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case AntiJoinPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case UnionPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case IntersectPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case DiffPlan:
		if err := writeLogicalPlanNode(builder, typed.Left, continuationPrefix, false, false); err != nil {
			return err
		}
		if err := writeLogicalPlanNode(builder, typed.Right, continuationPrefix, true, false); err != nil {
			return err
		}
	case FilterPlan:
		if err := writeLogicalPlanNode(builder, typed.Input, continuationPrefix, true, false); err != nil {
			return err
		}
	case ProjectPlan:
		if err := writeLogicalPlanNode(builder, typed.Input, continuationPrefix, true, false); err != nil {
			return err
		}
	case RenamePlan:
		if err := writeLogicalPlanNode(builder, typed.Input, continuationPrefix, true, false); err != nil {
			return err
		}
	case MapPlan:
		return writeLogicalPlanNode(builder, typed.Input, continuationPrefix, true, false)
	case DistinctPlan:
		if err := writeLogicalPlanNode(builder, typed.Input, continuationPrefix, true, false); err != nil {
			return err
		}
	}
	return nil
}

func planHeadline(plan LogicalPlan) string {
	switch plan.(type) {
	case MatchBoundNodePlan:
		return "MatchBoundNode"
	case MatchConstNodePlan:
		return "MatchConstNode"
	case MatchValueNodePlan:
		return "MatchValueNode"
	case MatchBoundConstNodePlan:
		return "MatchBoundConstNode"
	case MatchBoundRangeNodePlan:
		return "MatchBoundRangeNode"
	case MatchEdgePlan:
		return "MatchEdge"
	case MatchPathPlan:
		return "MatchPath"
	case JoinPlan:
		return "Join"
	case LeftJoinPlan:
		return "LeftJoin"
	case AntiJoinPlan:
		return "AntiJoin"
	case UnionPlan:
		return "Union"
	case IntersectPlan:
		return "Intersect"
	case DiffPlan:
		return "Diff"
	case FilterPlan:
		return "Filter"
	case ProjectPlan:
		return "Project"
	case RenamePlan:
		return "Rename"
	case MapPlan:
		return "Map"
	case DistinctPlan:
		return "Distinct"
	default:
		panic("query plan formatting: unsupported logical plan")
	}
}

func planDetails(plan LogicalPlan) ([]string, error) {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		return []string{
			fmt.Sprintf("label=%s", typed.Label),
			fmt.Sprintf("bind=%s", typed.Bind),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case MatchConstNodePlan:
		return []string{
			fmt.Sprintf("label=%s", typed.Label),
			fmt.Sprintf("value=%s", formatValue(typed.Value)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case MatchValueNodePlan:
		return []string{fmt.Sprintf("value=%s", formatValue(typed.Value)), fmt.Sprintf("bind=%s", typed.Bind), fmt.Sprintf("schema=%s", formatSchema(typed.Schema))}, nil
	case MatchBoundConstNodePlan:
		return []string{
			fmt.Sprintf("label=%s", typed.Label),
			fmt.Sprintf("bind=%s", typed.Bind),
			fmt.Sprintf("value=%s", formatValue(typed.Value)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case MatchBoundRangeNodePlan:
		return []string{
			fmt.Sprintf("label=%s", typed.Label),
			fmt.Sprintf("bind=%s", typed.Bind),
			fmt.Sprintf("comparison=%s %s", typed.Comparison, formatValue(typed.Value)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case MatchEdgePlan:
		return []string{
			fmt.Sprintf("label=%s", typed.Edge.Label),
			fmt.Sprintf("from=%s", formatNodeExpr(typed.Edge.From)),
			fmt.Sprintf("to=%s", formatNodeExpr(typed.Edge.To)),
			fmt.Sprintf("bind=%s", formatOptionalVar(typed.Edge.As)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case MatchPathPlan:
		traversal, err := formatPathTraversal(typed.PathEdge.Options.Traversal)
		if err != nil {
			return nil, err
		}
		return []string{
			fmt.Sprintf("path=%s", FormatPathExpr(typed.PathEdge.Path)),
			fmt.Sprintf("from=%s", formatNodeExpr(typed.PathEdge.From)),
			fmt.Sprintf("to=%s", formatNodeExpr(typed.PathEdge.To)),
			fmt.Sprintf("bind=%s", formatOptionalVar(typed.PathEdge.As)),
			fmt.Sprintf("traversal=%s", traversal),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
			fmt.Sprintf("literals=%d", leafLiteralConstraintCount(typed)),
		}, nil
	case JoinPlan:
		return []string{
			fmt.Sprintf("shared=%s", formatVars(sharedPlanVars(typed.Left, typed.Right))),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case LeftJoinPlan:
		return []string{
			fmt.Sprintf("shared=%s", formatVars(sharedPlanVars(typed.Left, typed.Right))),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case AntiJoinPlan:
		return []string{
			fmt.Sprintf("shared=%s", formatVars(sharedPlanVars(typed.Left, typed.Right))),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case UnionPlan:
		return []string{
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case IntersectPlan:
		return []string{
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case DiffPlan:
		return []string{
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case FilterPlan:
		return []string{
			fmt.Sprintf("predicate=%s", formatExpr(typed.Predicate)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case ProjectPlan:
		return []string{
			fmt.Sprintf("vars=%s", formatVars(typed.Vars)),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case RenamePlan:
		return []string{
			fmt.Sprintf("rename=%s -> %s", typed.Old, typed.New),
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	case MapPlan:
		details := make([]string, 0, 2)
		if len(typed.Assignments) > 0 {
			details = append(details, fmt.Sprintf("assignments=%s", formatMapAssignments(typed.Assignments)))
		}
		return append(details, fmt.Sprintf("schema=%s", formatSchema(typed.Schema))), nil
	case DistinctPlan:
		return []string{
			fmt.Sprintf("schema=%s", formatSchema(typed.Schema)),
		}, nil
	default:
		return nil, fmt.Errorf("query plan formatting: unsupported logical plan %T", plan)
	}
}

func formatPathTraversal(traversal PathTraversalType) (string, error) {
	switch traversal {
	case PathTraversalDFS:
		return "dfs", nil
	case PathTraversalBFS:
		return "bfs", nil
	default:
		return "", fmt.Errorf("query plan formatting: unsupported path traversal type %d", traversal)
	}
}

func sharedPlanVars(left, right LogicalPlan) []Var {
	leftVars := schemaVarSet(planSchema(left))
	shared := make([]Var, 0)
	for _, decl := range planSchema(right) {
		if _, ok := leftVars[decl.Name]; ok {
			shared = append(shared, decl.Name)
		}
	}
	return shared
}

func formatNodeExpr(node NodeExpr) string {
	switch typed := node.(type) {
	case NodeVar:
		return fmt.Sprintf("%s($%s)", typed.Label, typed.Bind)
	case NodeConst:
		return fmt.Sprintf("%s(%s)", typed.Label, formatValue(typed.Value))
	case NodeBoundConst:
		return fmt.Sprintf("%s($%s=%s)", typed.Label, typed.Bind, formatValue(typed.Value))
	case NodeAnon:
		return "_"
	default:
		panic("query plan formatting: unsupported node expression")
	}
}

func formatSchema(schema []VarDecl) string {
	if len(schema) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(schema))
	for _, decl := range schema {
		parts = append(parts, fmt.Sprintf("%s:%s", decl.Name, formatVarDecl(decl)))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatVarDecl(decl VarDecl) string {
	switch decl.Kind {
	case VarKindNode:
		return fmt.Sprintf("node(%s)", decl.Label)
	case VarKindEdge:
		return fmt.Sprintf("edge(%s)", decl.Label)
	case VarKindPath:
		if decl.Label != "" {
			return fmt.Sprintf("path(%s)", decl.Label)
		}
		return "path"
	default:
		return fmt.Sprintf("kind(%d)", decl.Kind)
	}
}

func formatVars(vars []Var) string {
	if len(vars) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(vars))
	for _, name := range vars {
		parts = append(parts, string(name))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatOptionalVar(name Var) string {
	if name == "" {
		return "-"
	}
	return string(name)
}

func formatMapAssignments(assignments []MapAssignment) string {
	if len(assignments) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(assignments))
	for _, assignment := range assignments {
		parts = append(parts, fmt.Sprintf("$%s = %s", assignment.Name, formatExpr(assignment.Expression)))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatValue(value Value) string {
	switch typed := value.(type) {
	case Lit[string]:
		return fmt.Sprintf("%q", typed.V)
	case Lit[int64]:
		return fmt.Sprintf("%d", typed.V)
	case Lit[float64]:
		return fmt.Sprintf("%g", typed.V)
	case Lit[bool]:
		return fmt.Sprintf("%t", typed.V)
	default:
		return fmt.Sprintf("%v", value)
	}
}

func formatExpr(expr Expr) string {
	switch typed := expr.(type) {
	case NodeLiteralExpr:
		return fmt.Sprintf("%s(%s)", typed.Label, formatValue(typed.Value))
	case EdgeLiteralExpr:
		return fmt.Sprintf("%s -[%s]-> %s", formatExpr(typed.From), typed.Label, formatExpr(typed.To))
	case ChangeExpr:
		return fmt.Sprintf("with.%s(%s, %s)", typed.Field.String(), formatExpr(typed.Inner), formatExpr(typed.Replacement))
	case FieldExpr:
		return fmt.Sprintf("%s.%s", formatExpr(typed.Inner), typed.Field.String())
	case BindingExpr:
		return fmt.Sprintf("$%s", typed.Name)
	case Var:
		return fmt.Sprintf("$%s", typed)
	case Lit[string]:
		return formatValue(typed)
	case Lit[int64]:
		return formatValue(typed)
	case Lit[float64]:
		return formatValue(typed)
	case Lit[bool]:
		return formatValue(typed)
	case Eq:
		return fmt.Sprintf("(%s == %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Neq:
		return fmt.Sprintf("(%s != %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Lt:
		return fmt.Sprintf("(%s < %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Lte:
		return fmt.Sprintf("(%s <= %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Gt:
		return fmt.Sprintf("(%s > %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Gte:
		return fmt.Sprintf("(%s >= %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case And:
		return fmt.Sprintf("(%s && %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Or:
		return fmt.Sprintf("(%s || %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case Not:
		return fmt.Sprintf("!(%s)", formatExpr(typed.Inner))
	case Add:
		return fmt.Sprintf("(%s + %s)", formatExpr(typed.Left), formatExpr(typed.Right))
	case NodeComputed:
		return fmt.Sprintf("node(%s, %s) as $%s", typed.Label, formatExpr(typed.Value), typed.Bind)
	default:
		panic("query plan formatting: unsupported expression")
	}
}
