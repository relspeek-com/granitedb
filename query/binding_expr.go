package query

// BindingExpr refers to a named entity with an expected kind. Constraints belong
// in Match; retaining them here is an error rather than silently ignoring them.
type BindingExpr struct {
	Name        Var
	Kind        VarKind
	Constrained bool
}

func (BindingExpr) isExpr() {}

// NodeSource provides a typed node expression for edge transformations.
type NodeSource interface{ nodeExpression() Expr }

func (e NodeExpression) nodeExpression() Expr { return e.expr }
func (b NodeBuilder) nodeExpression() Expr {
	return BindingExpr{Name: b.bind, Kind: VarKindNode, Constrained: b.label != "" || b.value != nil}
}
func (b NodeBuilder) expression() NodeExpression            { return NodeExpression{b.nodeExpression()} }
func (b NodeBuilder) GetValue() ExprBuilder                 { return b.expression().GetValue() }
func (b NodeBuilder) GetLabel() ExprBuilder                 { return b.expression().GetLabel() }
func (b NodeBuilder) WithValue(value Expr) NodeExpression   { return b.expression().WithValue(value) }
func (b NodeBuilder) WithLabel(label string) NodeExpression { return b.expression().WithLabel(label) }
func (b NodeBuilder) Eq(other NodeSource) ExprBuilder {
	return ExprBuilder{Eq{b.nodeExpression(), other.nodeExpression()}}
}
func (b NodeBuilder) Neq(other NodeSource) ExprBuilder {
	return ExprBuilder{Neq{b.nodeExpression(), other.nodeExpression()}}
}
func (e NodeExpression) Eq(other NodeSource) ExprBuilder {
	return ExprBuilder{Eq{e.expr, other.nodeExpression()}}
}
func (e NodeExpression) Neq(other NodeSource) ExprBuilder {
	return ExprBuilder{Neq{e.expr, other.nodeExpression()}}
}

func (b EdgeBuilder) expression() EdgeExpression {
	return EdgeExpression{BindingExpr{Name: b.bind, Kind: VarKindEdge, Constrained: b.label != "" || b.from != nil || b.to != nil}}
}
func (b EdgeBuilder) GetLabel() ExprBuilder                   { return b.expression().GetLabel() }
func (b EdgeBuilder) GetFrom() NodeExpression                 { return b.expression().GetFrom() }
func (b EdgeBuilder) GetTo() NodeExpression                   { return b.expression().GetTo() }
func (b EdgeBuilder) WithLabel(label string) EdgeExpression   { return b.expression().WithLabel(label) }
func (b EdgeBuilder) WithFrom(node NodeSource) EdgeExpression { return b.expression().WithFrom(node) }
func (b EdgeBuilder) WithTo(node NodeSource) EdgeExpression   { return b.expression().WithTo(node) }

func (b PathBuilder) expression() PathExpression {
	return PathExpression{BindingExpr{Name: b.bind, Kind: VarKindPath, Constrained: b.from != nil || b.to != nil || b.path != nil}}
}
