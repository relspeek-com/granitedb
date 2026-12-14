package query

import "fmt"

// NodeExpr identifies a node expression in a pattern.
type NodeExpr interface {
	isNodeExpr()
	PatternExpr
}

// NodeVar matches any node with the given label and binds the matched node.
type NodeVar struct {
	Label Label
	Bind  Var
}

// NodeConst matches one specific concrete node.
type NodeConst struct {
	Label Label
	Value Value
}

// NodeBoundConst matches one specific concrete node and binds it.
// It is used by internal logical rewrites that preserve a node variable while
// tightening it to a literal value.
type NodeBoundConst struct {
	Label Label
	Bind  Var
	Value Value
}

// NodeComputed constructs a virtual output node. It is valid only on a Map or
// mutation RHS; Match rejects it because match constraints must be literals.
type NodeComputed struct {
	Label Label
	Value Expr
	Bind  Var
}

// NodeAnon matches any node without producing a binding.
type NodeAnon struct{}

func (NodeVar) isNodeExpr()        {}
func (NodeConst) isNodeExpr()      {}
func (NodeBoundConst) isNodeExpr() {}
func (NodeComputed) isNodeExpr()   {}
func (NodeAnon) isNodeExpr()       {}
func (NodeComputed) isExpr()       {}
func (NodeComputed) isMapPart()    {}

// PatternExpr is a sealed component accepted by Merge.
type PatternExpr interface {
	isPatternExpr()
}

func (Pattern) isPatternExpr()        {}
func (NodeVar) isPatternExpr()        {}
func (NodeConst) isPatternExpr()      {}
func (NodeBoundConst) isPatternExpr() {}
func (NodeComputed) isPatternExpr()   {}
func (NodeAnon) isPatternExpr()       {}
func (EdgePattern) isPatternExpr()    {}
func (PathEdge) isPatternExpr()       {}

// EdgePattern is the AST representation of a directed labeled edge.
type EdgePattern struct {
	From  NodeExpr
	Label Label
	To    NodeExpr
	As    Var
}

// Bind returns a copy of e that binds the matched edge to the given variable.
func (e EdgePattern) Bind(name string) EdgePattern {
	e.As = Var(name)
	return e
}

// PathEdge is the AST representation of a generalized edge that matches paths.
type PathEdge struct {
	From    NodeExpr
	To      NodeExpr
	Path    PathExpr
	As      Var
	Options PathOptions
}

// Bind returns a copy of p that binds the matched path to the given variable.
func (p PathEdge) Bind(name string) PathEdge {
	p.As = Var(name)
	return p
}

// WithTraversal returns a copy of p with a preferred physical traversal algorithm.
func (p PathEdge) WithTraversal(traversal PathTraversalType) PathEdge {
	p.Options.Traversal = traversal
	return p
}

// Pattern describes a subgraph to match.
type Pattern struct {
	Nodes     []NodeExpr
	Edges     []EdgePattern
	PathEdges []PathEdge
}

// Merge creates a pattern from mixed pattern parts.
func Merge(parts ...PatternExpr) Pattern {
	pattern := Pattern{}
	for _, part := range parts {
		switch typed := any(part).(type) {
		case NodeBuilder:
			pattern.Nodes = append(pattern.Nodes, typed.build())
		case EdgeBuilder:
			pattern.Edges = append(pattern.Edges, typed.build())
		case PathBuilder:
			pattern.PathEdges = append(pattern.PathEdges, typed.build())
		case Pattern:
			for _, node := range typed.Nodes {
				pattern.Nodes = append(pattern.Nodes, normalizeNode(node))
			}
			for _, edge := range typed.Edges {
				edge.From = normalizeNode(edge.From)
				edge.To = normalizeNode(edge.To)
				pattern.Edges = append(pattern.Edges, edge)
			}
			for _, path := range typed.PathEdges {
				path.From = normalizeNode(path.From)
				path.To = normalizeNode(path.To)
				path.Path = clonePathExpr(path.Path)
				pattern.PathEdges = append(pattern.PathEdges, path)
			}
		case NodeVar:
			pattern.Nodes = append(pattern.Nodes, typed)
		case NodeConst:
			pattern.Nodes = append(pattern.Nodes, typed)
		case NodeBoundConst:
			pattern.Nodes = append(pattern.Nodes, typed)
		case NodeComputed:
			pattern.Nodes = append(pattern.Nodes, typed)
		case NodeAnon:
			pattern.Nodes = append(pattern.Nodes, typed)
		case EdgePattern:
			typed.From = normalizeNode(typed.From)
			typed.To = normalizeNode(typed.To)
			pattern.Edges = append(pattern.Edges, typed)
		case PathEdge:
			typed.Path = clonePathExpr(typed.Path)
			typed.From = normalizeNode(typed.From)
			typed.To = normalizeNode(typed.To)
			pattern.PathEdges = append(pattern.PathEdges, typed)
		default:
			panic(fmt.Sprintf("query.Merge: unsupported pattern part type %T", part))
		}
	}
	return pattern
}
