package query

// PathExpr describes a constraint on a path in the graph.
type PathExpr interface {
	isPathExpr()
}

// PathTraversalType selects the physical traversal algorithm for a path edge.
type PathTraversalType int

const (
	PathTraversalDFS PathTraversalType = iota
	PathTraversalBFS
)

// PathOptions carries execution preferences for a path expression.
type PathOptions struct {
	Traversal PathTraversalType
}

// EdgeStep is the AST representation of a single directed edge step in a path expression.
type EdgeStep struct {
	Label Label
}

// Through constrains both edge label and intermediate node label.
type Through struct {
	EdgeLabel Label
	NodeLabel Label
}

// PathSeq is the AST representation of a concatenation of path expressions.
type PathSeq struct {
	Steps []PathExpr
}

// PathAlt is the AST representation of an alternation of path expressions.
type PathAlt struct {
	Options []PathExpr
}

// PathRepeat repeats an inner path expression between Min and Max times.
type PathRepeat struct {
	Inner PathExpr
	Min   int
	Max   int
}

func (EdgeStep) isPathExpr()   {}
func (Through) isPathExpr()    {}
func (PathSeq) isPathExpr()    {}
func (PathAlt) isPathExpr()    {}
func (PathRepeat) isPathExpr() {}

// Step creates an EdgeStep path expression.
func Step(label string) EdgeStep {
	return EdgeStep{Label: Label(label)}
}

// Thru creates a Through path expression.
func Thru(edgeLabel, nodeLabel string) Through {
	return Through{EdgeLabel: Label(edgeLabel), NodeLabel: Label(nodeLabel)}
}

// Seq creates a sequential path expression.
func Seq(steps ...PathExpr) PathSeq {
	return clonePathExpr(PathSeq{Steps: steps}).(PathSeq)
}

// Alt creates an alternation path expression.
func Alt(options ...PathExpr) PathAlt {
	return clonePathExpr(PathAlt{Options: options}).(PathAlt)
}

// Star creates a zero-or-more repetition.
func Star(inner PathExpr) PathRepeat {
	return PathRepeat{Inner: clonePathExpr(inner), Min: 0, Max: -1}
}

// Plus creates a one-or-more repetition.
func Plus(inner PathExpr) PathRepeat {
	return PathRepeat{Inner: clonePathExpr(inner), Min: 1, Max: -1}
}

// Times creates a bounded repetition [min, max].
func Times(inner PathExpr, min, max int) PathRepeat {
	return PathRepeat{Inner: clonePathExpr(inner), Min: min, Max: max}
}
