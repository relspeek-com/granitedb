package granitedb

import (
	"fmt"
	"sort"
	"strings"

	"github.com/relspeek-com/granitedb/execution"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type mermaidHighlightStyle struct {
	nodeFill   string
	nodeStroke string
	nodeText   string
	edgeStroke string
	edgeText   string
}

var mermaidHighlightPalette = []mermaidHighlightStyle{
	{nodeFill: "#dcfce7", nodeStroke: "#16a34a", nodeText: "#14532d", edgeStroke: "#16a34a", edgeText: "#166534"},
	{nodeFill: "#ffedd5", nodeStroke: "#ea580c", nodeText: "#9a3412", edgeStroke: "#ea580c", edgeText: "#c2410c"},
	{nodeFill: "#dbeafe", nodeStroke: "#2563eb", nodeText: "#1e3a8a", edgeStroke: "#2563eb", edgeText: "#1d4ed8"},
	{nodeFill: "#fce7f3", nodeStroke: "#db2777", nodeText: "#9d174d", edgeStroke: "#db2777", edgeText: "#be185d"},
}

type mermaidHighlights struct {
	nodes map[string]struct{}
	edges map[string]struct{}
}

type mermaidAnnotations struct {
	nodeVars map[string][]query.Var
	edgeVars map[string][]query.Var
}

type mermaidMatch struct {
	subgraph    graph.Subgraph
	annotations mermaidAnnotations
}

func newMermaidHighlights(subgraph graph.Subgraph) mermaidHighlights {
	highlights := mermaidHighlights{
		nodes: make(map[string]struct{}, len(subgraph.Nodes)),
		edges: make(map[string]struct{}, len(subgraph.Edges)),
	}
	for _, node := range subgraph.Nodes {
		highlights.nodes[nodeKey(node)] = struct{}{}
	}
	for _, edge := range subgraph.Edges {
		highlights.edges[edgeKey(edge)] = struct{}{}
	}
	return highlights
}

func (highlights mermaidHighlights) hasNode(node graph.Node) bool {
	_, ok := highlights.nodes[nodeKey(node)]
	return ok
}

func (highlights mermaidHighlights) hasEdge(edge graph.Edge) bool {
	_, ok := highlights.edges[edgeKey(edge)]
	return ok
}

func (annotations mermaidAnnotations) nodeLabelSuffix(node graph.Node) string {
	return formatVarAnnotation(annotations.nodeVars[nodeKey(node)])
}

func (annotations mermaidAnnotations) edgeLabelSuffix(edge graph.Edge) string {
	return formatVarAnnotation(annotations.edgeVars[edgeKey(edge)])
}

func loadStoreSubgraph(store store.PersistentStore) (graph.Subgraph, error) {
	storeReader, err := store.Read()
	if err != nil {
		return graph.Subgraph{}, err
	}
	defer storeReader.Close()
	nodes, err := storeReader.AllNodes()
	if err != nil {
		return graph.Subgraph{}, err
	}
	edges, err := storeReader.AllEdges()
	if err != nil {
		return graph.Subgraph{}, err
	}
	nodesC, err := nodes.Collect()
	if err != nil {
		return graph.Subgraph{}, err
	}
	edgesC, err := edges.Collect()
	if err != nil {
		return graph.Subgraph{}, err
	}

	materializedNodes := make([]graph.Node, 0, len(nodesC))
	for _, node := range nodesC {
		materializedNodes = append(materializedNodes, nodeFromStore(node))
	}
	materializedEdges := make([]graph.Edge, 0, len(edgesC))
	for _, edge := range edgesC {
		materializedEdges = append(materializedEdges, edgeFromStore(edge))
	}

	return graph.Subgraph{Nodes: materializedNodes, Edges: materializedEdges}, nil
}

func nodeFromStore(node store.Node) graph.Node {
	return graph.Node{Label: node.Label, Value: node.Value}
}

func edgeFromStore(edge store.Edge) graph.Edge {
	return graph.Edge{
		From:  nodeFromStore(edge.From),
		Label: edge.Label,
		To:    nodeFromStore(edge.To),
	}
}

// RenderQueryMermaid renders a query AST as Mermaid.
func RenderQueryMermaid(q query.Query) (string, error) {
	return query.FormatQueryMermaid(q)
}

// RenderQueryMermaidWithDescription renders a query AST as Mermaid with a summary node.
func RenderQueryMermaidWithDescription(q query.Query, description string) (string, error) {
	return query.FormatQueryMermaidWithDescription(q, description)
}

// RenderLogicalPlanMermaid validates, plans, optimizes, and renders q as logical-plan Mermaid.
func (s *Session) RenderLogicalPlanMermaid(q query.Query) (string, error) {
	reader, err := s.store.Read()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	optimized, err := optimizedLogicalPlan(q, reader)
	if err != nil {
		return "", err
	}
	return query.FormatLogicalPlanMermaid(optimized), nil
}

// RenderPhysicalPlanMermaid validates, plans, optimizes, lowers, and renders q as physical-plan Mermaid.
func (s *Session) RenderPhysicalPlanMermaid(q query.Query) (string, error) {
	reader, err := s.store.Read()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	optimized, err := optimizedLogicalPlan(q, reader)
	if err != nil {
		return "", err
	}
	physical, err := execution.Plan(optimized)
	if err != nil {
		return "", err
	}
	return execution.FormatMermaid(physical)
}

// RenderStoreMermaid renders the whole reachable store contents as one Mermaid graph.
func RenderStoreMermaid(store store.PersistentStore) (string, error) {
	subgraph, err := loadStoreSubgraph(store)
	if err != nil {
		return "", err
	}
	return renderSubgraphMermaid(subgraph, mermaidHighlights{}, mermaidAnnotations{}, mermaidHighlightPalette[0]), nil
}

// RenderRelationMermaid renders the union of all matched subgraphs in rel as one Mermaid graph.
func RenderRelationMermaid(rel graph.Relation) (string, error) {
	subgraphs, err := materializeRelationSubgraphs(rel)
	if err != nil {
		return "", err
	}
	merged := mergeSubgraphs(subgraphs)
	return renderSubgraphMermaid(merged, newMermaidHighlights(merged), mermaidAnnotations{}, mermaidHighlightPalette[0]), nil
}

// RenderRelationRowsMermaid renders one Mermaid graph per matched subgraph row.
func RenderRelationRowsMermaid(rel graph.Relation) ([]string, error) {
	matches, err := materializeRelationMatches(rel)
	if err != nil {
		return nil, err
	}
	sortMermaidMatches(matches)
	diagrams := make([]string, 0, len(matches))
	for i, match := range matches {
		diagrams = append(diagrams, renderSubgraphMermaid(match.subgraph, newMermaidHighlights(match.subgraph), match.annotations, pickMermaidHighlightStyle(i)))
	}
	return diagrams, nil
}

// RenderStoreOverlayRowsMermaid renders the whole store once per result row and
// highlights the row's matched subgraph with a row-specific color.
func RenderStoreOverlayRowsMermaid(store store.PersistentStore, rel graph.Relation) ([]string, error) {
	storeSubgraph, err := loadStoreSubgraph(store)
	if err != nil {
		return nil, err
	}
	matches, err := materializeRelationMatches(rel)
	if err != nil {
		return nil, err
	}
	sortMermaidMatches(matches)
	diagrams := make([]string, 0, len(matches))
	for i, match := range matches {
		diagrams = append(diagrams, renderSubgraphMermaid(storeSubgraph, newMermaidHighlights(match.subgraph), match.annotations, pickMermaidHighlightStyle(i)))
	}
	return diagrams, nil
}

func sortMermaidMatches(matches []mermaidMatch) {
	sort.Slice(matches, func(i, j int) bool {
		return mermaidMatchSortKey(matches[i]) < mermaidMatchSortKey(matches[j])
	})
}

func mermaidMatchSortKey(match mermaidMatch) string {
	return renderSubgraphMermaid(match.subgraph, newMermaidHighlights(match.subgraph), match.annotations, mermaidHighlightPalette[0])
}

func renderSubgraphMermaid(subgraph graph.Subgraph, highlights mermaidHighlights, annotations mermaidAnnotations, style mermaidHighlightStyle) string {
	var builder strings.Builder
	builder.WriteString("graph LR\n")
	builder.WriteString("  classDef storeNode fill:#f8fafc,stroke:#94a3b8,color:#0f172a,stroke-width:1.5px\n")
	builder.WriteString("  classDef resultNode fill:")
	builder.WriteString(style.nodeFill)
	builder.WriteString(",stroke:")
	builder.WriteString(style.nodeStroke)
	builder.WriteString(",color:")
	builder.WriteString(style.nodeText)
	builder.WriteString(",stroke-width:2.5px\n")

	nodes := append([]graph.Node(nil), subgraph.Nodes...)
	sort.Slice(nodes, func(i, j int) bool {
		return nodeKey(nodes[i]) < nodeKey(nodes[j])
	})

	nodeIDs := make(map[string]string, len(nodes))
	for i, node := range nodes {
		key := nodeKey(node)
		id := fmt.Sprintf("n%d", i)
		nodeIDs[key] = id
		builder.WriteString("  ")
		builder.WriteString(id)
		builder.WriteString("[")
		builder.WriteString(quoteMermaidText(formatNodeLabel(node) + annotations.nodeLabelSuffix(node)))
		builder.WriteString("]\n")
		builder.WriteString("  class ")
		builder.WriteString(id)
		builder.WriteByte(' ')
		if highlights.hasNode(node) {
			builder.WriteString("resultNode\n")
		} else {
			builder.WriteString("storeNode\n")
		}
	}

	edges := append([]graph.Edge(nil), subgraph.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		return edgeKey(edges[i]) < edgeKey(edges[j])
	})
	highlightedEdgeIndexes := make([]int, 0)
	for i, edge := range edges {
		builder.WriteString("  ")
		builder.WriteString(nodeIDs[nodeKey(edge.From)])
		builder.WriteString(" -->|")
		builder.WriteString(escapeMermaidText(string(edge.Label) + annotations.edgeLabelSuffix(edge)))
		builder.WriteString("| ")
		builder.WriteString(nodeIDs[nodeKey(edge.To)])
		builder.WriteString("\n")
		if highlights.hasEdge(edge) {
			highlightedEdgeIndexes = append(highlightedEdgeIndexes, i)
		}
	}
	builder.WriteString("  linkStyle default stroke:#94a3b8,stroke-width:1.5px,color:#334155\n")
	for _, index := range highlightedEdgeIndexes {
		builder.WriteString("  linkStyle ")
		builder.WriteString(fmt.Sprintf("%d", index))
		builder.WriteString(" stroke:")
		builder.WriteString(style.edgeStroke)
		builder.WriteString(",stroke-width:3px,color:")
		builder.WriteString(style.edgeText)
		builder.WriteString("\n")
	}

	return builder.String()
}

func sortedNodes(nodeByKey map[string]graph.Node) []graph.Node {
	keys := make([]string, 0, len(nodeByKey))
	for key := range nodeByKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	nodes := make([]graph.Node, 0, len(keys))
	for _, key := range keys {
		nodes = append(nodes, nodeByKey[key])
	}
	return nodes
}

func sortedEdges(edgeByKey map[string]graph.Edge) []graph.Edge {
	keys := make([]string, 0, len(edgeByKey))
	for key := range edgeByKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	edges := make([]graph.Edge, 0, len(keys))
	for _, key := range keys {
		edges = append(edges, edgeByKey[key])
	}
	return edges
}

func nodeKey(node graph.Node) string {
	return string(node.Label) + ":" + formatMermaidValue(node.Value)
}

func edgeKey(edge graph.Edge) string {
	return nodeKey(edge.From) + "->" + string(edge.Label) + "->" + nodeKey(edge.To)
}

func formatNodeLabel(node graph.Node) string {
	return string(node.Label) + `: ` + formatMermaidValue(node.Value)
}

func pickMermaidHighlightStyle(index int) mermaidHighlightStyle {
	if len(mermaidHighlightPalette) == 0 {
		panic("granitedb: Mermaid highlight palette must not be empty")
	}
	return mermaidHighlightPalette[index%len(mermaidHighlightPalette)]
}

func appendAnnotatedVar(dst map[string][]query.Var, key string, name query.Var) {
	if name == "" {
		return
	}
	for _, existing := range dst[key] {
		if existing == name {
			return
		}
	}
	dst[key] = append(dst[key], name)
}

func annotateNodeExpr(node query.NodeExpr, materialized graph.Node, annotations mermaidAnnotations) {
	typed, ok := node.(query.NodeVar)
	if ok {
		appendAnnotatedVar(annotations.nodeVars, nodeKey(materialized), typed.Bind)
		return
	}
	boundConst, ok := node.(query.NodeBoundConst)
	if !ok {
		return
	}
	appendAnnotatedVar(annotations.nodeVars, nodeKey(materialized), boundConst.Bind)
}

func formatVarAnnotation(vars []query.Var) string {
	if len(vars) == 0 {
		return ""
	}
	parts := make([]string, 0, len(vars))
	for _, name := range vars {
		parts = append(parts, "$"+string(name))
	}
	return "\n" + strings.Join(parts, ", ")
}

func formatMermaidValue(value query.Value) string {
	switch typed := value.(type) {
	case query.Lit[string]:
		return typed.V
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

func quoteMermaidText(text string) string {
	return `"` + escapeMermaidText(text) + `"`
}

func escapeMermaidText(text string) string {
	replacer := strings.NewReplacer(`\\`, `\\\\`, `"`, `\\"`, "\n", `<br/>`)
	return replacer.Replace(text)
}
