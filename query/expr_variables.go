package query

func exprVarSet(expr Expr) map[Var]struct{} {
	return interpretExpr(expr, exprVarSetInterpreter{})
}

func renameExprVar(expr Expr, oldName, newName Var) Expr {
	return interpretExpr(expr, exprVarRenamer{oldName: oldName, newName: newName})
}

type exprVarRenamer struct {
	oldName Var
	newName Var
}

func (renamer exprVarRenamer) Var(name Var) Expr {
	if name == renamer.oldName {
		return renamer.newName
	}
	return name
}

func (exprVarRenamer) Literal(value Value) Expr {
	return value.(Expr)
}

func (renamer exprVarRenamer) Eq(left, right Expr) Expr {
	return Eq{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Neq(left, right Expr) Expr {
	return Neq{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Lt(left, right Expr) Expr {
	return Lt{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Lte(left, right Expr) Expr {
	return Lte{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Gt(left, right Expr) Expr {
	return Gt{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Gte(left, right Expr) Expr {
	return Gte{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) And(left, right Expr) Expr {
	return And{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Or(left, right Expr) Expr {
	return Or{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Not(inner Expr) Expr {
	return Not{Inner: renameExprVar(inner, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) Add(left, right Expr) Expr {
	return Add{Left: renameExprVar(left, renamer.oldName, renamer.newName), Right: renameExprVar(right, renamer.oldName, renamer.newName)}
}

func (renamer exprVarRenamer) NodeComputed(label Label, value Expr, bind Var) Expr {
	return NodeComputed{Label: label, Value: renameExprVar(value, renamer.oldName, renamer.newName), Bind: bind}
}

type exprVarSetInterpreter struct{}

func (exprVarSetInterpreter) Var(name Var) map[Var]struct{} {
	return map[Var]struct{}{name: {}}
}

func (exprVarSetInterpreter) Literal(Value) map[Var]struct{} {
	return nil
}

func (exprVarSetInterpreter) Eq(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Neq(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Lt(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Lte(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Gt(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Gte(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) And(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Or(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) Not(inner Expr) map[Var]struct{} {
	return exprVarSet(inner)
}

func (exprVarSetInterpreter) Add(left, right Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(left), exprVarSet(right))
}

func (exprVarSetInterpreter) NodeComputed(_ Label, value Expr, _ Var) map[Var]struct{} {
	return exprVarSet(value)
}

func varSetSubset(left, right map[Var]struct{}) bool {
	for name := range left {
		if _, ok := right[name]; !ok {
			return false
		}
	}
	return true
}

func (r exprVarRenamer) Field(inner Expr, field Access) Expr {
	return FieldExpr{renameExprVar(inner, r.oldName, r.newName), field}
}
func (exprVarSetInterpreter) Field(inner Expr, _ Access) map[Var]struct{} { return exprVarSet(inner) }

func (r exprVarRenamer) Change(inner Expr, field Access, replacement Expr) Expr {
	return ChangeExpr{renameExprVar(inner, r.oldName, r.newName), field, renameExprVar(replacement, r.oldName, r.newName)}
}
func (exprVarSetInterpreter) Change(inner Expr, _ Access, replacement Expr) map[Var]struct{} {
	return unionVarSets(exprVarSet(inner), exprVarSet(replacement))
}

func (r exprVarRenamer) Binding(ref BindingExpr) Expr {
	if ref.Name == r.oldName {
		ref.Name = r.newName
	}
	return ref
}
func (exprVarSetInterpreter) Binding(ref BindingExpr) map[Var]struct{} {
	return map[Var]struct{}{ref.Name: {}}
}
