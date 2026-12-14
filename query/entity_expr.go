package query

// Access identifies a field read from a graph entity.
type Access uint8

const (
	AccessValue Access = iota
	AccessLabel
	AccessFrom
	AccessTo
)

// FieldExpr reads a field without changing the source entity.
type FieldExpr struct {
	Inner Expr
	Field Access
}

func (FieldExpr) isExpr() {}

// NodeExpression is an expression whose result is a node.
type NodeExpression struct{ expr Expr }

func (NodeExpression) isExpr()                 {}
func (e NodeExpression) GetValue() ExprBuilder { return ExprBuilder{FieldExpr{e.expr, AccessValue}} }
func (e NodeExpression) GetLabel() ExprBuilder { return ExprBuilder{FieldExpr{e.expr, AccessLabel}} }

// EdgeExpression is an expression whose result is an edge.
type EdgeExpression struct{ expr Expr }

func (EdgeExpression) isExpr()                 {}
func (e EdgeExpression) GetLabel() ExprBuilder { return ExprBuilder{FieldExpr{e.expr, AccessLabel}} }
func (e EdgeExpression) GetFrom() NodeExpression {
	return NodeExpression{FieldExpr{e.expr, AccessFrom}}
}
func (e EdgeExpression) GetTo() NodeExpression { return NodeExpression{FieldExpr{e.expr, AccessTo}} }

func (a Access) String() string {
	switch a {
	case AccessValue:
		return "value"
	case AccessLabel:
		return "label"
	case AccessFrom:
		return "from"
	case AccessTo:
		return "to"
	}
	return "unknown"
}

// PathExpression refers to a materialized path binding.
type PathExpression struct{ expr Expr }

func (PathExpression) isExpr()    {}
func (PathExpression) isMapPart() {}
