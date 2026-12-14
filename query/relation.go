package query

// VarKind describes what kind of entity a variable binds to.
type VarKind int

const (
	VarKindNode VarKind = iota
	VarKindEdge
	VarKindPath
)

// VarDecl declares a variable's name, kind, and label.
type VarDecl struct {
	Name           Var
	Kind           VarKind
	Label          Label
	ValueType      ValueType
	ValueTypeKnown bool
}

func mergeVariableDeclaration(left, right VarDecl) (VarDecl, bool) {
	if left.Name != right.Name || left.Kind != right.Kind || (left.Label != "" && right.Label != "" && left.Label != right.Label) {
		return VarDecl{}, false
	}
	if left.Label == "" {
		left.Label = right.Label
	}
	if !left.ValueTypeKnown {
		left.ValueType = right.ValueType
		left.ValueTypeKnown = right.ValueTypeKnown
	} else if right.ValueTypeKnown && left.ValueType != right.ValueType {
		return VarDecl{}, false
	}
	return left, true
}
