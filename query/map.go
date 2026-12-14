package query

import "fmt"

// MapPart is either an output pattern or an entity expression.
type MapPart interface{ isMapPart() }

func (Pattern) isMapPart()        {}
func (NodeExpression) isMapPart() {}
func (EdgeExpression) isMapPart() {}
func (ContractPart) isMapPart()   {}

// Mapping separates output construction from matching constraints.
type Mapping struct {
	Pattern     Pattern
	Expressions []Expr
	Contracts   []ContractPart
}

// ContractPart replaces several bound nodes with one concrete node. In Map it
// transforms only the virtual result graph; Rewrite persists the same change.
type ContractPart struct {
	Nodes []Var
	Into  NodeConst
}

type ContractBuilder struct {
	nodes []Var
}

// Contract starts a node contraction. Into supplies the concrete identity of
// the replacement node.
func Contract(nodes ...Var) ContractBuilder {
	return ContractBuilder{nodes: append([]Var(nil), nodes...)}
}

func (c ContractBuilder) IntoNode(node NodeExpr) ContractPart {
	concrete, _ := normalizeNode(node).(NodeConst)
	return ContractPart{Nodes: append([]Var(nil), c.nodes...), Into: concrete}
}

func (c ContractBuilder) Into(label Label, value Value) ContractPart {
	return c.IntoNode(NodeConst{Label: label, Value: value})
}

// ChangeExpr creates an entity copy with one field replaced.
type ChangeExpr struct {
	Inner       Expr
	Field       Access
	Replacement Expr
}

func (ChangeExpr) isExpr() {}

func (e NodeExpression) WithValue(value Expr) NodeExpression {
	return NodeExpression{ChangeExpr{e.expr, AccessValue, value}}
}
func (e NodeExpression) WithLabel(label string) NodeExpression {
	return NodeExpression{ChangeExpr{e.expr, AccessLabel, Val(label)}}
}
func (e EdgeExpression) WithLabel(label string) EdgeExpression {
	return EdgeExpression{ChangeExpr{e.expr, AccessLabel, Val(label)}}
}
func (e EdgeExpression) WithFrom(node NodeSource) EdgeExpression {
	return EdgeExpression{ChangeExpr{e.expr, AccessFrom, node.nodeExpression()}}
}
func (e EdgeExpression) WithTo(node NodeSource) EdgeExpression {
	return EdgeExpression{ChangeExpr{e.expr, AccessTo, node.nodeExpression()}}
}

// MapAssignment evaluates an expression into an output binding.
type MapAssignment struct {
	Name       Var
	Expression Expr
	Kind       VarKind
}
type MapPlan struct {
	Input       LogicalPlan
	Pattern     Pattern
	Schema      []VarDecl
	Assignments []MapAssignment
	Contracts   []ContractPart
}

func (MapPlan) isLogicalPlan() {}

func mappingOf(parts []MapPart) Mapping {
	m := Mapping{}
	for _, part := range parts {
		switch p := part.(type) {
		case NodeBuilder:
			node := p.build()
			if computed, ok := node.(NodeComputed); ok {
				m.Expressions = append(m.Expressions, computed)
				continue
			}
			m.Pattern = Merge(m.Pattern, node)
		case EdgeBuilder:
			if p.from == nil && p.to == nil && p.label == "" {
				m.Expressions = append(m.Expressions, p.expression())
			} else {
				m.Pattern = Merge(m.Pattern, p)
			}
		case PathBuilder:
			m.Expressions = append(m.Expressions, p.expression())
		case Pattern:
			m.Pattern = Merge(m.Pattern, p)
		case NodeExpression:
			m.Expressions = append(m.Expressions, p)
		case NodeComputed:
			m.Expressions = append(m.Expressions, p)
		case EdgeExpression:
			m.Expressions = append(m.Expressions, p)
		case PathExpression:
			m.Expressions = append(m.Expressions, p)
		case ContractPart:
			m.Contracts = append(m.Contracts, p)
		}
	}
	return m
}

func expressionBinding(expr Expr) Var {
	switch e := normalizeExpr(expr).(type) {
	case BindingExpr:
		return e.Name
	case Var:
		return e
	case ChangeExpr:
		return expressionBinding(e.Inner)
	case FieldExpr:
		return expressionBinding(e.Inner)
	case NodeComputed:
		return e.Bind
	}
	return ""
}

func (queryPlanner) Map(source Query, mapping Mapping) planResult {
	input := interpretQuery(source, queryPlanner{})
	if input.err != nil {
		return input
	}
	schema := newValidationSchema()
	for _, decl := range planSchema(input.plan) {
		schema[decl.Name] = decl
	}
	pattern, output, assignments, err := compileMapping(mapping, schema, nil)
	if err != nil {
		return planResult{err: err}
	}
	if len(mapping.Contracts) == 0 {
		return planResult{plan: MapPlan{Input: input.plan, Pattern: pattern, Schema: output, Assignments: assignments}}
	}
	if len(mapping.Pattern.Nodes) > 0 || len(mapping.Pattern.Edges) > 0 || len(mapping.Expressions) > 0 {
		return planResult{err: mapError("contract cannot be combined with other map outputs")}
	}
	pattern, output, err = compileContractMapping(planPattern(input.plan), schema, planSchema(input.plan), mapping.Contracts, nil)
	if err != nil {
		return planResult{err: err}
	}
	return planResult{plan: MapPlan{Input: input.plan, Pattern: pattern, Schema: output, Contracts: mapping.Contracts}}
}

func mapError(format string, args ...any) error {
	return newQueryValidationError(errQueryValidationInvalidTypeUsage, "query map: %s", fmt.Sprintf(format, args...))
}
