package query

// NodeLiteralExpr and EdgeLiteralExpr are materialization instructions generated
// from output patterns. They are not matching expressions.
type NodeLiteralExpr struct {
	Label Label
	Value Value
}
type EdgeLiteralExpr struct {
	From  Expr
	Label Label
	To    Expr
}

func (NodeLiteralExpr) isExpr() {}
func (EdgeLiteralExpr) isExpr() {}

type mappingCompiler struct {
	source      validationSchema
	types       validatedLabelTypes
	pattern     Pattern
	schema      []VarDecl
	assignments []MapAssignment
	labels      map[Label]ValueType
}

func compileMapping(mapping Mapping, source validationSchema, types validatedLabelTypes) (Pattern, []VarDecl, []MapAssignment, error) {
	c := mappingCompiler{source: source, types: types, labels: map[Label]ValueType{}}
	for _, node := range mapping.Pattern.Nodes {
		if computed, ok := node.(NodeComputed); ok {
			if err := c.computedNode(computed); err != nil {
				return Pattern{}, nil, nil, err
			}
			continue
		}
		if _, err := c.node(node); err != nil {
			return Pattern{}, nil, nil, err
		}
		c.pattern.Nodes = append(c.pattern.Nodes, node)
	}
	for _, edge := range mapping.Pattern.Edges {
		if edge.As != "" && edge.Label == "" {
			if _, fromAnon := edge.From.(NodeAnon); !fromAnon {
				return Pattern{}, nil, nil, mapError("bound output edge %q cannot specify a source", edge.As)
			}
			if _, toAnon := edge.To.(NodeAnon); !toAnon {
				return Pattern{}, nil, nil, mapError("bound output edge %q cannot specify a target", edge.As)
			}
			decl, ok := c.source[edge.As]
			if !ok || decl.Kind != VarKindEdge {
				return Pattern{}, nil, nil, newQueryValidationError(errQueryValidationMissingMapSourceBinding, "query validation: edge %q missing from map source", edge.As)
			}
			if err := c.add(decl, BindingExpr{Name: edge.As, Kind: VarKindEdge}); err != nil {
				return Pattern{}, nil, nil, err
			}
			c.pattern.Edges = append(c.pattern.Edges, edge)
			continue
		}
		from, err := c.node(edge.From)
		if err != nil {
			return Pattern{}, nil, nil, err
		}
		to, err := c.node(edge.To)
		if err != nil {
			return Pattern{}, nil, nil, err
		}
		if edge.Label == "" {
			return Pattern{}, nil, nil, mapError("output edge requires a label")
		}
		if edge.As != "" {
			if err := c.add(VarDecl{Name: edge.As, Kind: VarKindEdge, Label: edge.Label}, EdgeLiteralExpr{from, edge.Label, to}); err != nil {
				return Pattern{}, nil, nil, err
			}
		}
		c.pattern.Edges = append(c.pattern.Edges, edge)
	}
	if len(mapping.Pattern.PathEdges) > 0 {
		return Pattern{}, nil, nil, mapError("output paths must reference a bound path")
	}
	for _, expression := range mapping.Expressions {
		expr := normalizeExpr(expression)
		if computed, ok := expr.(NodeComputed); ok {
			if err := c.computedNode(computed); err != nil {
				return Pattern{}, nil, nil, err
			}
			continue
		}
		result := interpretExpr(expression, typeExprValidator{schema: source, labelTypes: types})
		if result.err != nil {
			return Pattern{}, nil, nil, result.err
		}
		name := expressionBinding(expr)
		if name == "" {
			return Pattern{}, nil, nil, mapError("output expression requires a binding")
		}
		decl := VarDecl{Name: name, Label: result.label, ValueType: result.nodeType, ValueTypeKnown: result.nodeTypeKnown}
		switch result.valueType {
		case typeNode:
			decl.Kind = VarKindNode
			c.pattern.Nodes = append(c.pattern.Nodes, NodeVar{Label: decl.Label, Bind: name})
			if err := c.checkLabel(decl.Label, result.nodeType, result.nodeTypeKnown); err != nil {
				return Pattern{}, nil, nil, err
			}
		case typeEdge:
			decl.Kind = VarKindEdge
			c.pattern.Edges = append(c.pattern.Edges, EdgePattern{From: NodeAnon{}, To: NodeAnon{}, Label: decl.Label, As: name})
		case typePath:
			decl.Kind = VarKindPath
			c.pattern.PathEdges = append(c.pattern.PathEdges, PathEdge{From: NodeAnon{}, To: NodeAnon{}, Path: Star(Step("")), As: name})
		default:
			return Pattern{}, nil, nil, mapError("output expression must produce a graph entity")
		}
		if err := c.add(decl, expr); err != nil {
			return Pattern{}, nil, nil, err
		}
	}
	return c.pattern, c.schema, c.assignments, nil
}

func (c *mappingCompiler) computedNode(node NodeComputed) error {
	result := interpretExpr(node, typeExprValidator{schema: c.source, labelTypes: c.types})
	if result.err != nil {
		return result.err
	}
	if err := c.checkLabel(node.Label, result.nodeType, result.nodeTypeKnown); err != nil {
		return err
	}
	c.pattern.Nodes = append(c.pattern.Nodes, NodeVar{Label: node.Label, Bind: node.Bind})
	return c.add(VarDecl{
		Name:           node.Bind,
		Kind:           VarKindNode,
		Label:          node.Label,
		ValueType:      result.nodeType,
		ValueTypeKnown: result.nodeTypeKnown,
	}, node)
}

// CompileRewriteMapping compiles a Rewrite RHS against bindings produced by its
// LHS. It is shared by validation and mutation execution so both use the same
// mapping semantics as Map.
func CompileRewriteMapping(lhs Pattern, mapping Mapping, schema Schema) (Pattern, []MapAssignment, []ContractPart, error) {
	source, err := inferPatternSchema(lhs)
	if err != nil {
		return Pattern{}, nil, nil, err
	}
	if len(mapping.Contracts) > 0 {
		if len(mapping.Pattern.Nodes) > 0 || len(mapping.Pattern.Edges) > 0 || len(mapping.Expressions) > 0 {
			return Pattern{}, nil, nil, mapError("contract cannot be combined with other rewrite outputs")
		}
		pattern, _, err := compileContractMapping(lhs, source, nil, mapping.Contracts, validatedLabelTypes(schema.NodeLabels))
		return pattern, nil, mapping.Contracts, err
	}
	pattern, _, assignments, err := compileMapping(mapping, source, validatedLabelTypes(schema.NodeLabels))
	if err != nil {
		return Pattern{}, nil, nil, err
	}
	return pattern, assignments, nil, nil
}

func (c *mappingCompiler) checkLabel(label Label, typ ValueType, known bool) error {
	if !known {
		return nil
	}
	if previous, ok := c.labels[label]; ok && previous != typ {
		return mapError("label %q has conflicting value types", label)
	}
	c.labels[label] = typ
	return nil
}

func (c *mappingCompiler) add(decl VarDecl, expr Expr) error {
	for _, existing := range c.schema {
		if existing.Name == decl.Name {
			return mapError("duplicate output binding %q", decl.Name)
		}
	}
	c.schema = append(c.schema, decl)
	c.assignments = append(c.assignments, MapAssignment{decl.Name, expr, decl.Kind})
	return nil
}

func (c *mappingCompiler) node(node NodeExpr) (Expr, error) {
	switch n := node.(type) {
	case NodeBoundConst:
		if n.Label == "" || n.Value == nil || n.Bind == "" {
			return nil, mapError("new bound output node requires label, value and binding")
		}
		expr := NodeLiteralExpr{n.Label, n.Value}
		if err := c.checkLabel(n.Label, n.Value.Type(), true); err != nil {
			return nil, err
		}
		return expr, c.add(VarDecl{Name: n.Bind, Kind: VarKindNode, Label: n.Label, ValueType: n.Value.Type(), ValueTypeKnown: true}, expr)
	case NodeConst:
		if n.Label == "" || n.Value == nil {
			return nil, mapError("output node requires a label and value")
		}
		if err := c.checkLabel(n.Label, n.Value.Type(), true); err != nil {
			return nil, err
		}
		return NodeLiteralExpr{n.Label, n.Value}, nil
	case NodeVar:
		decl, ok := c.source[n.Bind]
		if !ok {
			return nil, newQueryValidationError(errQueryValidationMissingMapSourceBinding, "query validation: variable %q missing from map source", n.Bind)
		}
		if decl.Kind != VarKindNode || (n.Label != "" && n.Label != decl.Label) {
			return nil, mapError("output node %q must preserve its source label; use WithLabel", n.Bind)
		}
		for _, previous := range c.schema {
			if previous.Name == decl.Name {
				if previous.Kind != decl.Kind || previous.Label != decl.Label {
					return nil, mapError("conflicting output binding %q", decl.Name)
				}
				return n.Bind, nil
			}
		}
		if err := c.add(decl, n.Bind); err != nil {
			return nil, err
		}
		typ, known := c.types[decl.Label]
		if decl.ValueTypeKnown {
			typ, known = decl.ValueType, true
		}
		return n.Bind, c.checkLabel(decl.Label, typ, known)
	default:
		return nil, mapError("output node must be concrete or bound, got %T", node)
	}
}
