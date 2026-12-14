package execution

import (
	"fmt"
	"strings"

	"github.com/relspeek-com/granitedb/query"
)

// FormatMermaid renders a physical plan as Mermaid.
func FormatMermaid(plan PhysicalPlan) (string, error) {
	builder := &physicalPlanMermaidBuilder{}
	builder.lines = append(builder.lines,
		"flowchart TD",
		"  classDef physicalNode fill:#fff7ed,stroke:#c2410c,color:#7c2d12,stroke-width:1.5px",
		"  classDef physicalLeaf fill:#ecfccb,stroke:#4d7c0f,color:#365314,stroke-width:1.5px",
	)
	if _, err := builder.renderPlan(plan); err != nil {
		return "", err
	}
	return strings.Join(builder.lines, "\n"), nil
}

type physicalPlanMermaidBuilder struct {
	nextID int
	lines  []string
}

func (builder *physicalPlanMermaidBuilder) renderPlan(plan PhysicalPlan) (string, error) {
	switch typed := plan.(type) {
	case nodeScanPlan:
		return builder.newNode("NodeScan", []string{formatNodeScanSummary(typed)}, true), nil
	case nodeLookupPlan:
		return builder.newNode("NodeLookup", []string{formatNodeLookupSummary(typed)}, true), nil
	case nodeValueScanPlan:
		return builder.newNode("NodeValueScan", []string{fmt.Sprintf("value=%v", typed.Value)}, true), nil
	case nodeRangePlan:
		return builder.newNode("NodeRange", []string{formatNodeRangeSummary(typed)}, true), nil
	case edgeScanPlan:
		return builder.newNode("EdgeScan", []string{formatEdgeScanSummary(typed)}, true), nil
	case edgeLookupPlan:
		return builder.newNode("EdgeLookup", []string{formatEdgeLookupSummary(typed)}, true), nil
	case edgeExpandPlan:
		title, err := formatEdgeExpandTitle(typed.Direction)
		if err != nil {
			return "", err
		}
		id := builder.newNode(title, []string{formatEdgeExpandSummary(typed)}, false)
		if typed.Input != nil {
			inputID, err := builder.renderPlan(typed.Input)
			if err != nil {
				return "", err
			}
			builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		}
		return id, nil
	case pathScanPlan:
		summary, err := formatPathSummary(typed.PathEdge)
		if err != nil {
			return "", err
		}
		return builder.newNode("PathScan", []string{summary}, true), nil
	case pathLookupPlan:
		summary, err := formatPathSummary(typed.PathEdge)
		if err != nil {
			return "", err
		}
		return builder.newNode("PathLookup", []string{summary}, true), nil
	case pathExpandPlan:
		title, err := formatPathExpandTitle(typed.Direction)
		if err != nil {
			return "", err
		}
		summary, err := formatPathSummary(typed.PathEdge)
		if err != nil {
			return "", err
		}
		id := builder.newNode(title, []string{summary}, false)
		if typed.Input != nil {
			inputID, err := builder.renderPlan(typed.Input)
			if err != nil {
				return "", err
			}
			builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		}
		return id, nil
	case nestedLoopJoinPlan:
		id := builder.newNode("NestedLoopJoin", []string{
			formatJoinSummary(typed.Shared),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case leftOuterNestedLoopJoinPlan:
		id := builder.newNode("LeftOuterNestedLoopJoin", []string{
			formatJoinSummary(typed.Shared),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case antiNestedLoopJoinPlan:
		id := builder.newNode("AntiNestedLoopJoin", []string{
			formatJoinSummary(typed.Shared),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case unionPlan:
		id := builder.newNode("Union", []string{
			formatPhysicalSchema(typed.Schema),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case intersectPlan:
		id := builder.newNode("Intersect", []string{
			formatPhysicalSchema(typed.Schema),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case diffPlan:
		id := builder.newNode("Diff", []string{
			formatPhysicalSchema(typed.Schema),
		}, false)
		leftID, err := builder.renderPlan(typed.Left)
		if err != nil {
			return "", err
		}
		rightID, err := builder.renderPlan(typed.Right)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines,
			fmt.Sprintf("  %s --> %s", id, leftID),
			fmt.Sprintf("  %s --> %s", id, rightID),
		)
		return id, nil
	case filterPlan:
		id := builder.newNode("Filter", []string{
			formatPhysicalExpr(typed.Predicate),
		}, false)
		inputID, err := builder.renderPlan(typed.Input)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id, nil
	case projectionPlan:
		id := builder.newNode("Projection", []string{
			formatPhysicalVars(typed.Vars),
		}, false)
		inputID, err := builder.renderPlan(typed.Input)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id, nil
	case renamePlan:
		id := builder.newNode("Rename", []string{
			formatRenameSummary(typed.Old, typed.New),
		}, false)
		inputID, err := builder.renderPlan(typed.Input)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id, nil
	case mapPlan:
		id := builder.newNode("Map", []string{
			formatPhysicalSchema(typed.Schema),
		}, false)
		inputID, err := builder.renderPlan(typed.Input)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id, nil
	case distinctPlan:
		id := builder.newNode("Distinct", []string{
			formatPhysicalSchema(typed.Schema),
		}, false)
		inputID, err := builder.renderPlan(typed.Input)
		if err != nil {
			return "", err
		}
		builder.lines = append(builder.lines, fmt.Sprintf("  %s --> %s", id, inputID))
		return id, nil
	default:
		return "", fmt.Errorf("granitedb: unsupported physical plan %T", plan)
	}
}

func (builder *physicalPlanMermaidBuilder) newNode(title string, details []string, leaf bool) string {
	id := fmt.Sprintf("p%d", builder.nextID)
	builder.nextID++
	labelParts := []string{title}
	for _, detail := range details {
		if detail == "" {
			continue
		}
		labelParts = append(labelParts, detail)
	}
	builder.lines = append(builder.lines, fmt.Sprintf("  %s[%s]", id, quotePhysicalMermaidText(strings.Join(labelParts, "\n"))))
	if leaf {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s physicalLeaf", id))
	} else {
		builder.lines = append(builder.lines, fmt.Sprintf("  class %s physicalNode", id))
	}
	return id
}

func formatPathExpandTitle(direction edgeExpandDirection) (string, error) {
	switch direction {
	case edgeExpandOut:
		return "PathExpandOut", nil
	case edgeExpandIn:
		return "PathExpandIn", nil
	default:
		return "", fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
}

func formatPathSummary(pathEdge query.PathEdge) (string, error) {
	traversal, err := formatPhysicalPathTraversal(pathEdge.Options.Traversal)
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("%s -[%s]-> %s", formatPhysicalNodeExpr(pathEdge.From), query.FormatPathExpr(pathEdge.Path), formatPhysicalNodeExpr(pathEdge.To))
	if pathEdge.As == "" {
		return fmt.Sprintf("%s (%s)", path, traversal), nil
	}
	return fmt.Sprintf("%s as $%s (%s)", path, pathEdge.As, traversal), nil
}

func formatPhysicalNodeExpr(node query.NodeExpr) string {
	switch typed := node.(type) {
	case query.NodeVar:
		return fmt.Sprintf("%s($%s)", typed.Label, typed.Bind)
	case query.NodeConst:
		return fmt.Sprintf("%s(%s)", typed.Label, formatPhysicalValue(typed.Value))
	case query.NodeBoundConst:
		return fmt.Sprintf("%s($%s=%s)", typed.Label, typed.Bind, formatPhysicalValue(typed.Value))
	case query.NodeAnon:
		return "_"
	default:
		panic("granitedb: unsupported node expression in physical plan")
	}
}

func formatPhysicalPathTraversal(traversal query.PathTraversalType) (string, error) {
	switch traversal {
	case query.PathTraversalDFS:
		return "dfs", nil
	case query.PathTraversalBFS:
		return "bfs", nil
	default:
		return "", fmt.Errorf("granitedb: unsupported path traversal type %d", traversal)
	}
}

func formatNodeScanSummary(plan nodeScanPlan) string {
	if plan.Bind != "" {
		return fmt.Sprintf("%s as $%s", plan.Label, plan.Bind)
	}
	return string(plan.Label)
}

func formatNodeLookupSummary(plan nodeLookupPlan) string {
	if plan.Bind != "" {
		return fmt.Sprintf("%s($%s=%s)", plan.Label, plan.Bind, formatPhysicalValue(plan.Value))
	}
	return fmt.Sprintf("%s = %s", plan.Label, formatPhysicalValue(plan.Value))
}

func formatNodeRangeSummary(plan nodeRangePlan) string {
	return fmt.Sprintf("%s($%s %s %s)", plan.Label, plan.Bind, plan.Comparison, formatPhysicalValue(plan.Value))
}

func formatEdgeScanSummary(plan edgeScanPlan) string {
	path := fmt.Sprintf("%s -[%s]-> %s", formatPhysicalNodeExpr(plan.Edge.From), plan.Edge.Label, formatPhysicalNodeExpr(plan.Edge.To))
	if plan.Edge.As == "" {
		return path
	}
	return fmt.Sprintf("%s as $%s", path, plan.Edge.As)
}

func formatEdgeLookupSummary(plan edgeLookupPlan) string {
	return formatEdgeScanSummary(edgeScanPlan{Edge: plan.Edge})
}

func formatEdgeExpandTitle(direction edgeExpandDirection) (string, error) {
	switch direction {
	case edgeExpandOut:
		return "ExpandOut", nil
	case edgeExpandIn:
		return "ExpandIn", nil
	default:
		return "", fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
}

func formatEdgeExpandSummary(plan edgeExpandPlan) string {
	return formatEdgeScanSummary(edgeScanPlan{Edge: plan.Edge})
}

func formatJoinSummary(shared []query.Var) string {
	if len(shared) == 0 {
		return "cross join"
	}
	return fmt.Sprintf("on %s", formatPhysicalVars(shared))
}

func formatPhysicalVars(vars []query.Var) string {
	if len(vars) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(vars))
	for _, name := range vars {
		parts = append(parts, string(name))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatPhysicalSchema(schema []query.VarDecl) string {
	if len(schema) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(schema))
	for _, decl := range schema {
		parts = append(parts, string(decl.Name))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatRenameSummary(oldName, newName query.Var) string {
	return fmt.Sprintf("%s -> %s", oldName, newName)
}

func formatPhysicalValue(value query.Value) string {
	switch typed := value.(type) {
	case query.Lit[string]:
		return fmt.Sprintf("%q", typed.V)
	case query.Lit[int64]:
		return fmt.Sprintf("%d", typed.V)
	case query.Lit[float64]:
		return fmt.Sprintf("%g", typed.V)
	case query.Lit[bool]:
		return fmt.Sprintf("%t", typed.V)
	default:
		return fmt.Sprintf("%v", value)
	}
}

func formatPhysicalExpr(expr query.Expr) string {
	switch typed := expr.(type) {
	case query.ChangeExpr:
		return fmt.Sprintf("with.%s(%s, %s)", typed.Field.String(), formatPhysicalExpr(typed.Inner), formatPhysicalExpr(typed.Replacement))
	case query.FieldExpr:
		return fmt.Sprintf("%s.%s", formatPhysicalExpr(typed.Inner), typed.Field.String())
	case query.BindingExpr:
		return fmt.Sprintf("$%s", typed.Name)
	case query.Var:
		return fmt.Sprintf("$%s", typed)
	case query.Lit[string]:
		return formatPhysicalValue(typed)
	case query.Lit[int64]:
		return formatPhysicalValue(typed)
	case query.Lit[float64]:
		return formatPhysicalValue(typed)
	case query.Lit[bool]:
		return formatPhysicalValue(typed)
	case query.Eq:
		return fmt.Sprintf("(%s == %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Neq:
		return fmt.Sprintf("(%s != %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Lt:
		return fmt.Sprintf("(%s < %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Lte:
		return fmt.Sprintf("(%s <= %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Gt:
		return fmt.Sprintf("(%s > %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Gte:
		return fmt.Sprintf("(%s >= %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.And:
		return fmt.Sprintf("(%s && %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Or:
		return fmt.Sprintf("(%s || %s)", formatPhysicalExpr(typed.Left), formatPhysicalExpr(typed.Right))
	case query.Not:
		return fmt.Sprintf("!(%s)", formatPhysicalExpr(typed.Inner))
	default:
		panic("granitedb: unsupported expression in physical plan")
	}
}

func quotePhysicalMermaidText(text string) string {
	return `"` + escapePhysicalMermaidText(text) + `"`
}

func escapePhysicalMermaidText(text string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `&quot;`, "\n", `<br/>`)
	return replacer.Replace(text)
}
