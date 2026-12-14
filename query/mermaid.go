package query

import (
	"fmt"
	"strings"
)

// FormatQueryMermaid renders a query AST as a Mermaid flowchart.
func FormatQueryMermaid(q Query) (string, error) {
	return FormatQueryMermaidWithDescription(q, "")
}

// FormatQueryMermaidWithDescription renders a query AST as a Mermaid flowchart
// with an optional human-readable summary node above the query tree.
func FormatQueryMermaidWithDescription(q Query, description string) (string, error) {
	builder := &queryMermaidBuilder{}
	builder.lines = append(builder.lines,
		"flowchart TD",
		"  classDef queryNode fill:#f8fafc,stroke:#94a3b8,color:#0f172a,stroke-width:1.5px",
		"  classDef queryLeaf fill:#ecfeff,stroke:#0891b2,color:#164e63,stroke-width:1.5px",
		"  classDef querySummary fill:#fff7ed,stroke:#ea580c,color:#9a3412,stroke-width:1.5px",
	)
	rootID, err := builder.renderQuery(q)
	if err != nil {
		return "", err
	}
	if description != "" {
		summaryID := builder.newSummaryNode(description)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s -.-> %s", summaryID, rootID))
	}
	return strings.Join(builder.lines, "\n"), nil
}

// FormatLogicalPlanMermaid renders a logical plan as a Mermaid flowchart.
func FormatLogicalPlanMermaid(plan LogicalPlan) string {
	builder := &logicalPlanMermaidBuilder{}
	builder.lines = append(builder.lines,
		"flowchart TD",
		"  classDef logicalNode fill:#eff6ff,stroke:#2563eb,color:#1e3a8a,stroke-width:1.5px",
		"  classDef logicalLeaf fill:#ecfccb,stroke:#4d7c0f,color:#365314,stroke-width:1.5px",
	)
	builder.renderPlan(plan)
	return strings.Join(builder.lines, "\n")
}

type queryMermaidBuilder struct {
	nextID int
	lines  []string
}

type logicalPlanMermaidBuilder struct {
	nextID int
	lines  []string
}

func (builder *queryMermaidBuilder) renderQuery(q Query) (string, error) {
	switch typed := q.(type) {
	case QueryBuilder:
		return builder.renderQuery(typed.q)
	case MatchQuery:
		pattern, err := formatPatternMermaid(typed.Pattern)
		if err != nil {
			return "", err
		}
		return builder.newNode("Match", []string{pattern}, true), nil
	case JoinQuery:
		return builder.renderBinaryNode("Join", nil, typed.Left, typed.Right)
	case LeftJoinQuery:
		return builder.renderBinaryNode("LeftJoin", nil, typed.Left, typed.Right)
	case AntiJoinQuery:
		return builder.renderBinaryNode("AntiJoin", nil, typed.Left, typed.Right)
	case UnionQuery:
		return builder.renderBinaryNode("Union", nil, typed.Left, typed.Right)
	case IntersectQuery:
		return builder.renderBinaryNode("Intersect", nil, typed.Left, typed.Right)
	case DiffQuery:
		return builder.renderBinaryNode("Diff", nil, typed.Left, typed.Right)
	case FilterQuery:
		return builder.renderUnaryNode("Filter", []string{formatExpr(normalizeExpr(typed.Where))}, typed.Input)
	case ProjectQuery:
		return builder.renderUnaryNode("Project", []string{formatVars(typed.Vars)}, typed.Input)
	case RenameQuery:
		return builder.renderUnaryNode("Rename", []string{fmt.Sprintf("%s -> %s", typed.Old, typed.New)}, typed.Input)
	case DistinctQuery:
		return builder.renderUnaryNode("Distinct", nil, typed.Input)
	case MapQuery:
		pattern, err := formatPatternMermaid(typed.Mapping.Pattern)
		if err != nil {
			return "", err
		}
		details := []string{pattern}
		for _, expr := range typed.Mapping.Expressions {
			details = append(details, formatExpr(normalizeExpr(expr)))
		}
		return builder.renderUnaryNode("Map", details, typed.Source)
	default:
		return "", fmt.Errorf("query Mermaid formatting: unsupported query node %T", q)
	}
}

func (builder *logicalPlanMermaidBuilder) renderPlan(plan LogicalPlan) string {
	switch typed := plan.(type) {
	case MatchBoundNodePlan, MatchConstNodePlan, MatchBoundConstNodePlan, MatchBoundRangeNodePlan, MatchEdgePlan, MatchPathPlan:
		return builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(plan)}, true)
	case JoinPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case LeftJoinPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case AntiJoinPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case UnionPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case IntersectPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case DiffPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		leftID := builder.renderPlan(typed.Left)
		rightID := builder.renderPlan(typed.Right)
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id
	case FilterPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		inputID := builder.renderPlan(typed.Input)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id
	case ProjectPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		inputID := builder.renderPlan(typed.Input)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id
	case RenamePlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		inputID := builder.renderPlan(typed.Input)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id
	case MapPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		inputID := builder.renderPlan(typed.Input)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id
	case DistinctPlan:
		id := builder.newNode(planHeadline(plan), []string{formatLogicalPlanSummary(typed)}, false)
		inputID := builder.renderPlan(typed.Input)
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id
	default:
		panic(fmt.Sprintf("query Mermaid formatting: unsupported logical plan %T", plan))
	}
}

func (builder *queryMermaidBuilder) renderUnaryNode(title string, details []string, input Query) (string, error) {
	id := builder.newNode(title, details, false)
	child, err := builder.renderQuery(input)
	if err != nil {
		return "", err
	}
	builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, child))
	return id, nil
}

func (builder *queryMermaidBuilder) renderBinaryNode(title string, details []string, left, right Query) (string, error) {
	id := builder.newNode(title, details, false)
	leftID, err := builder.renderQuery(left)
	if err != nil {
		return "", err
	}
	rightID, err := builder.renderQuery(right)
	if err != nil {
		return "", err
	}
	builder.lines = append(builder.lines,
		fmt.Sprintf("  %s --> %s", id, leftID),
		fmt.Sprintf("  %s --> %s", id, rightID),
	)
	return id, nil
}

func (builder *queryMermaidBuilder) newNode(title string, details []string, leaf bool) string {
	id := fmt.Sprintf("q%d", builder.nextID)
	builder.nextID++
	labelParts := []string{title}
	for _, detail := range details {
		if detail == "" {
			continue
		}
		labelParts = append(labelParts, detail)
	}
	builder.lines = append(builder.lines,
		fmt.Sprintf("  %s[%s]", id, quoteQueryMermaidText(strings.Join(labelParts, "\n"))),
	)
	if leaf {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s queryLeaf", id))
	} else {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s queryNode", id))
	}
	return id
}

func (builder *queryMermaidBuilder) newSummaryNode(description string) string {
	id := fmt.Sprintf("s%d", builder.nextID)
	builder.nextID++
	builder.lines = append(builder.lines,
		fmt.Sprintf("  %s[%s]", id, quoteQueryMermaidText(description)),
		fmt.Sprintf("  class %s querySummary", id),
	)
	return id
}

func (builder *logicalPlanMermaidBuilder) newNode(title string, details []string, leaf bool) string {
	id := fmt.Sprintf("l%d", builder.nextID)
	builder.nextID++
	labelParts := []string{title}
	for _, detail := range details {
		if detail == "" {
			continue
		}
		labelParts = append(labelParts, detail)
	}
	builder.lines = append(builder.lines,
		fmt.Sprintf("  %s[%s]", id, quoteQueryMermaidText(strings.Join(labelParts, "\n"))),
	)
	if leaf {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s logicalLeaf", id))
	} else {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s logicalNode", id))
	}
	return id
}

func formatPatternMermaid(pattern Pattern) (string, error) {
	parts := make([]string, 0, len(pattern.Nodes)+len(pattern.Edges)+len(pattern.PathEdges))
	for _, node := range pattern.Nodes {
		parts = append(parts, formatNodeExprMermaid(node))
	}
	for _, edge := range pattern.Edges {
		parts = append(parts, fmt.Sprintf("%s -[%s:%s]-> %s", formatNodeExprMermaid(edge.From), edge.Label, formatOptionalVar(edge.As), formatNodeExprMermaid(edge.To)))
	}
	for _, pathEdge := range pattern.PathEdges {
		formatted, err := formatPathEdgeMermaid(pathEdge)
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("%s -[%s]-> %s", formatNodeExprMermaid(pathEdge.From), formatted, formatNodeExprMermaid(pathEdge.To)))
	}
	return strings.Join(parts, "\n"), nil
}

func formatPathEdgeMermaid(pathEdge PathEdge) (string, error) {
	parts := []string{"path"}
	if pathEdge.As != "" {
		parts = append(parts, "$"+string(pathEdge.As))
	}
	parts = append(parts, "= "+FormatPathExpr(pathEdge.Path))
	traversal, err := formatPathTraversal(pathEdge.Options.Traversal)
	if err != nil {
		return "", err
	}
	parts = append(parts, "traversal="+traversal)
	return strings.Join(parts, " "), nil
}

func formatNodeExprMermaid(node NodeExpr) string {
	switch typed := node.(type) {
	case NodeVar:
		return fmt.Sprintf("%s($%s)", typed.Label, typed.Bind)
	case NodeConst:
		return fmt.Sprintf("%s(%s)", typed.Label, formatValueMermaid(typed.Value))
	case NodeBoundConst:
		return fmt.Sprintf("%s($%s=%s)", typed.Label, typed.Bind, formatValueMermaid(typed.Value))
	case NodeAnon:
		return "_"
	default:
		panic("query Mermaid formatting: unsupported node expression")
	}
}

func formatValueMermaid(value Value) string {
	switch typed := value.(type) {
	case Lit[string]:
		return typed.V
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

func formatLogicalPlanSummary(plan LogicalPlan) string {
	switch typed := plan.(type) {
	case MatchBoundNodePlan:
		return fmt.Sprintf("%s as $%s", typed.Label, typed.Bind)
	case MatchConstNodePlan:
		return fmt.Sprintf("%s = %s", typed.Label, formatValueMermaid(typed.Value))
	case MatchValueNodePlan:
		return fmt.Sprintf("* = %s", formatValueMermaid(typed.Value))
	case MatchBoundConstNodePlan:
		return fmt.Sprintf("%s($%s=%s)", typed.Label, typed.Bind, formatValueMermaid(typed.Value))
	case MatchBoundRangeNodePlan:
		return fmt.Sprintf("%s($%s %s %s)", typed.Label, typed.Bind, typed.Comparison, formatValueMermaid(typed.Value))
	case MatchEdgePlan:
		return formatLogicalPlanEdgeSummary(typed.Edge)
	case MatchPathPlan:
		return formatLogicalPlanPathSummary(typed.PathEdge)
	case JoinPlan:
		shared := sharedPlanVars(typed.Left, typed.Right)
		if len(shared) == 0 {
			return "cross join"
		}
		return fmt.Sprintf("on %s", formatVars(shared))
	case LeftJoinPlan:
		shared := sharedPlanVars(typed.Left, typed.Right)
		if len(shared) == 0 {
			return "cross left join"
		}
		return fmt.Sprintf("on %s", formatVars(shared))
	case AntiJoinPlan:
		shared := sharedPlanVars(typed.Left, typed.Right)
		if len(shared) == 0 {
			return "cross anti join"
		}
		return fmt.Sprintf("on %s", formatVars(shared))
	case UnionPlan:
		return formatSchema(typed.Schema)
	case IntersectPlan:
		return formatSchema(typed.Schema)
	case DiffPlan:
		return formatSchema(typed.Schema)
	case FilterPlan:
		return formatExpr(typed.Predicate)
	case ProjectPlan:
		return formatVars(typed.Vars)
	case RenamePlan:
		return fmt.Sprintf("%s -> %s", typed.Old, typed.New)
	case MapPlan:
		return formatSchema(typed.Schema)
	case DistinctPlan:
		return formatSchema(typed.Schema)
	default:
		panic(fmt.Sprintf("query Mermaid formatting: unsupported logical plan %T", plan))
	}
}

func formatLogicalPlanEdgeSummary(edge EdgePattern) string {
	path := fmt.Sprintf("%s -[%s]-> %s", formatNodeExprMermaid(edge.From), edge.Label, formatNodeExprMermaid(edge.To))
	if edge.As == "" {
		return path
	}
	return fmt.Sprintf("%s as $%s", path, edge.As)
}

func formatLogicalPlanPathSummary(pathEdge PathEdge) string {
	path := fmt.Sprintf("%s -[%s]-> %s", formatNodeExprMermaid(pathEdge.From), FormatPathExpr(pathEdge.Path), formatNodeExprMermaid(pathEdge.To))
	if pathEdge.As == "" {
		return path
	}
	return fmt.Sprintf("%s as $%s", path, pathEdge.As)
}

func quoteQueryMermaidText(text string) string {
	return `"` + escapeQueryMermaidText(text) + `"`
}

func escapeQueryMermaidText(text string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `&quot;`, "\n", `<br/>`)
	return replacer.Replace(text)
}
