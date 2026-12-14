package query

// Expr is a unified value and boolean expression.
type Expr interface {
	isExpr()
}

func (Var) isExpr()    {}
func (Lit[T]) isExpr() {}

type Eq struct {
	Left  Expr
	Right Expr
}

type Neq struct {
	Left  Expr
	Right Expr
}

type Lt struct {
	Left  Expr
	Right Expr
}

type Lte struct {
	Left  Expr
	Right Expr
}

type Gt struct {
	Left  Expr
	Right Expr
}

type Gte struct {
	Left  Expr
	Right Expr
}

type And struct {
	Left  Expr
	Right Expr
}

type Or struct {
	Left  Expr
	Right Expr
}

type Not struct {
	Inner Expr
}

// Add is numeric addition. The first iteration supports matching int64 or
// float64 operands only.
type Add struct {
	Left  Expr
	Right Expr
}

func (Eq) isExpr()  {}
func (Neq) isExpr() {}
func (Lt) isExpr()  {}
func (Lte) isExpr() {}
func (Gt) isExpr()  {}
func (Gte) isExpr() {}
func (And) isExpr() {}
func (Or) isExpr()  {}
func (Not) isExpr() {}
func (Add) isExpr() {}

// ExprBuilder wraps an Expr and provides a fluent API.
type ExprBuilder struct{ p Expr }

func (ExprBuilder) isExpr() {}

func (b ExprBuilder) And(other Expr) ExprBuilder { return ExprBuilder{And{b.p, other}} }
func (b ExprBuilder) Or(other Expr) ExprBuilder  { return ExprBuilder{Or{b.p, other}} }
func (b ExprBuilder) Not() ExprBuilder           { return ExprBuilder{Not{b.p}} }
func (b ExprBuilder) Add(other Expr) ExprBuilder { return ExprBuilder{Add{b.p, other}} }

func (l Lit[T]) Eq(right Expr) ExprBuilder  { return ExprBuilder{Eq{l, right}} }
func (l Lit[T]) Neq(right Expr) ExprBuilder { return ExprBuilder{Neq{l, right}} }
func (l Lit[T]) Lt(right Expr) ExprBuilder  { return ExprBuilder{Lt{l, right}} }
func (l Lit[T]) Lte(right Expr) ExprBuilder { return ExprBuilder{Lte{l, right}} }
func (l Lit[T]) Gt(right Expr) ExprBuilder  { return ExprBuilder{Gt{l, right}} }
func (l Lit[T]) Gte(right Expr) ExprBuilder { return ExprBuilder{Gte{l, right}} }
func (l Lit[T]) And(right Expr) ExprBuilder { return ExprBuilder{And{l, right}} }
func (l Lit[T]) Or(right Expr) ExprBuilder  { return ExprBuilder{Or{l, right}} }
func (l Lit[T]) Not() ExprBuilder           { return ExprBuilder{Not{l}} }
func (l Lit[T]) Add(right Expr) ExprBuilder { return ExprBuilder{Add{l, right}} }

// All folds exprs left-to-right with And.
func All(exprs ...Expr) ExprBuilder {
	var acc Expr = Val(true)
	for _, expr := range exprs {
		acc = And{acc, expr}
	}
	return ExprBuilder{acc}
}

// Any folds exprs left-to-right with Or.
func Any(exprs ...Expr) ExprBuilder {
	var acc Expr = Val(false)
	for _, expr := range exprs {
		acc = Or{acc, expr}
	}
	return ExprBuilder{acc}
}

func (b ExprBuilder) Eq(right Expr) ExprBuilder { return ExprBuilder{Eq{b.p, right}} }

func (b ExprBuilder) Neq(right Expr) ExprBuilder { return ExprBuilder{Neq{b.p, right}} }

func (b ExprBuilder) Lt(right Expr) ExprBuilder { return ExprBuilder{Lt{b.p, right}} }

func (b ExprBuilder) Lte(right Expr) ExprBuilder { return ExprBuilder{Lte{b.p, right}} }

func (b ExprBuilder) Gt(right Expr) ExprBuilder { return ExprBuilder{Gt{b.p, right}} }

func (b ExprBuilder) Gte(right Expr) ExprBuilder { return ExprBuilder{Gte{b.p, right}} }
