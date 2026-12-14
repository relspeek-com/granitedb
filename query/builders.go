package query

// NodeBuilder describes independent constraints on a node. Setters return copies.
type NodeBuilder struct {
	label Label
	value Expr
	bind  Var
	bound bool
}

func Node() NodeBuilder                              { return NodeBuilder{} }
func (b NodeBuilder) Label(label string) NodeBuilder { b.label = label; return b }
func (b NodeBuilder) Value(value Expr) NodeBuilder   { b.value = value; return b }
func (b NodeBuilder) Bind(name string) NodeBuilder   { b.bind = Var(name); b.bound = true; return b }
func (NodeBuilder) isNodeExpr()                      {}
func (NodeBuilder) isPatternExpr()                   {}
func (NodeBuilder) isMapPart()                       {}
func (b NodeBuilder) build() NodeExpr {
	if value, ok := b.value.(Value); ok {
		if b.bound {
			return NodeBoundConst{Label: b.label, Value: value, Bind: b.bind}
		}
		return NodeConst{Label: b.label, Value: value}
	}
	if b.bound {
		if b.value != nil {
			return NodeComputed{Label: b.label, Value: b.value, Bind: b.bind}
		}
		return NodeVar{Label: b.label, Bind: b.bind}
	}
	if b.value != nil || b.label != "" {
		if b.value != nil {
			return NodeComputed{Label: b.label, Value: b.value}
		}
		return NodeConst{Label: b.label}
	}
	return NodeAnon{}
}
func normalizeNode(node NodeExpr) NodeExpr {
	if b, ok := node.(NodeBuilder); ok {
		return b.build()
	}
	if node == nil {
		return NodeAnon{}
	}
	return node
}

// EdgeBuilder describes a directed edge. Omitted endpoints and label are wildcards.
type EdgeBuilder struct {
	from  NodeExpr
	to    NodeExpr
	label Label
	bind  Var
}

func Edge() EdgeBuilder                              { return EdgeBuilder{} }
func (b EdgeBuilder) From(node NodeExpr) EdgeBuilder { b.from = node; return b }
func (b EdgeBuilder) To(node NodeExpr) EdgeBuilder   { b.to = node; return b }
func (b EdgeBuilder) Label(label string) EdgeBuilder { b.label = label; return b }
func (b EdgeBuilder) Bind(name string) EdgeBuilder   { b.bind = Var(name); return b }
func (EdgeBuilder) isPatternExpr()                   {}
func (EdgeBuilder) isMapPart()                       {}
func (b EdgeBuilder) build() EdgePattern {
	return EdgePattern{From: normalizeNode(b.from), To: normalizeNode(b.to), Label: b.label, As: b.bind}
}

// PathBuilder describes endpoints and a regular path expression.
type PathBuilder struct {
	from    NodeExpr
	to      NodeExpr
	path    PathExpr
	bind    Var
	options PathOptions
}

func Path() PathBuilder                              { return PathBuilder{} }
func (b PathBuilder) From(node NodeExpr) PathBuilder { b.from = node; return b }
func (b PathBuilder) To(node NodeExpr) PathBuilder   { b.to = node; return b }
func (b PathBuilder) Via(path PathExpr) PathBuilder  { b.path = clonePathExpr(path); return b }
func (b PathBuilder) Bind(name string) PathBuilder   { b.bind = Var(name); return b }
func (b PathBuilder) WithTraversal(traversal PathTraversalType) PathBuilder {
	b.options.Traversal = traversal
	return b
}
func (PathBuilder) isPatternExpr() {}
func (PathBuilder) isMapPart()     {}
func (b PathBuilder) build() PathEdge {
	return PathEdge{From: normalizeNode(b.from), To: normalizeNode(b.to), Path: clonePathExpr(b.path), As: b.bind, Options: b.options}
}
func clonePathExpr(path PathExpr) PathExpr {
	switch p := path.(type) {
	case PathSeq:
		p.Steps = append([]PathExpr(nil), p.Steps...)
		for i, v := range p.Steps {
			p.Steps[i] = clonePathExpr(v)
		}
		return p
	case PathAlt:
		p.Options = append([]PathExpr(nil), p.Options...)
		for i, v := range p.Options {
			p.Options[i] = clonePathExpr(v)
		}
		return p
	case PathRepeat:
		p.Inner = clonePathExpr(p.Inner)
		return p
	default:
		return path
	}
}
