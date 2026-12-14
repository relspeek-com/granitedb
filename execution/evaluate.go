package execution

import (
	"fmt"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	"github.com/DanielSvub/stream"
)

// Execute runs a physical plan against the store and preserves execution refs.
func Execute(storage store.ReadStore, plan PhysicalPlan) (Relation, error) {
	switch typed := plan.(type) {
	case mapPlan:
		return executeMap(storage, typed)
	case nodeScanPlan:
		return executeNodeScanPlan(storage, typed)
	case nodeLookupPlan:
		return executeNodeLookupPlan(storage, typed)
	case nodeValueScanPlan:
		return executeNodeValueScanPlan(storage, typed)
	case nodeRangePlan:
		return executeNodeRangePlan(storage, typed)
	case edgeScanPlan:
		return executeEdgeScanPlan(storage, typed)
	case edgeLookupPlan:
		return executeEdgeLookupPlan(storage, typed)
	case edgeExpandPlan:
		return executeEdgeExpandPlan(storage, typed)
	case pathScanPlan:
		return executePathScanPlan(storage, typed)
	case pathLookupPlan:
		return executePathLookupPlan(storage, typed)
	case pathExpandPlan:
		return executePathExpandPlan(storage, typed)
	case nestedLoopJoinPlan:
		return executeNestedLoopJoinPlan(storage, typed)
	case leftOuterNestedLoopJoinPlan:
		return executeLeftOuterNestedLoopJoinPlan(storage, typed)
	case antiNestedLoopJoinPlan:
		return executeAntiNestedLoopJoinPlan(storage, typed)
	case unionPlan:
		return executeUnionPlan(storage, typed)
	case intersectPlan:
		return executeIntersectPlan(storage, typed)
	case diffPlan:
		return executeDiffPlan(storage, typed)
	case filterPlan:
		return executeFilterPlan(storage, typed)
	case projectionPlan:
		return executeProjectionPlan(storage, typed)
	case renamePlan:
		return executeRenamePlan(storage, typed)
	case distinctPlan:
		return executeDistinctPlan(storage, typed)
	default:
		return Relation{}, fmt.Errorf("granitedb: unsupported physical plan %T", plan)
	}
}

func executeNodeScanPlan(storage store.ReadStore, plan nodeScanPlan) (Relation, error) {
	matches, err := scanMatchingNodes(storage, plan.Label, nil)
	if err != nil {
		return Relation{}, err
	}
	return nodeMatchesToRelation(plan.Pattern, plan.Bind, plan.Schema, matches), nil
}

func executeNodeLookupPlan(storage store.ReadStore, plan nodeLookupPlan) (Relation, error) {
	matches, err := scanMatchingNodes(storage, plan.Label, plan.Value)
	if err != nil {
		return Relation{}, err
	}
	return nodeMatchesToRelation(plan.Pattern, plan.Bind, plan.Schema, matches), nil
}

func executeNodeValueScanPlan(storage store.ReadStore, plan nodeValueScanPlan) (Relation, error) {
	matches, err := scanMatchingNodes(storage, "", plan.Value)
	if err != nil {
		return Relation{}, err
	}
	return nodeMatchesToRelation(plan.Pattern, plan.Bind, plan.Schema, matches), nil
}

func executeNodeRangePlan(storage store.ReadStore, plan nodeRangePlan) (Relation, error) {
	matches, err := storage.RangeNodes(plan.Label, plan.Comparison, plan.Value)
	if err != nil {
		return Relation{}, err
	}
	return nodeMatchesToRelation(plan.Pattern, plan.Bind, plan.Schema, matches), nil
}

func executeEdgeScanPlan(storage store.ReadStore, plan edgeScanPlan) (Relation, error) {
	matches, err := scanMatchingEdges(storage, plan.Edge.Label)
	if err != nil {
		return Relation{}, err
	}
	return edgeMatchesToRelation(plan.Pattern, plan.Edge, plan.Schema, emptyBinding(), matches), nil
}

func executeEdgeLookupPlan(storage store.ReadStore, plan edgeLookupPlan) (Relation, error) {
	from, found, err := resolveNodeExprRef(storage, plan.Edge.From, nil)
	if err != nil {
		return Relation{}, err
	}
	if !found {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	to, found, err := resolveNodeExprRef(storage, plan.Edge.To, nil)
	if err != nil {
		return Relation{}, err
	}
	if !found {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	fromID, ok := PhysicalNodeID(from)
	if !ok {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	toID, ok := PhysicalNodeID(to)
	if !ok {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	match, found, err := storage.LookupEdge(plan.Edge.Label, fromID, toID)
	if err != nil {
		return Relation{}, err
	}
	if !found {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	matches, err := singletonProducer(match)
	if err != nil {
		return Relation{}, err
	}
	return edgeMatchesToRelation(plan.Pattern, plan.Edge, plan.Schema, emptyBinding(), matches), nil
}

func executeEdgeExpandPlan(storage store.ReadStore, plan edgeExpandPlan) (Relation, error) {
	var inputRows stream.Producer[Binding]
	if plan.Input != nil {
		input, err := Execute(storage, plan.Input)
		if err != nil {
			return Relation{}, err
		}
		inputRows = input.Bindings.Rows
	} else {
		p, err := singletonProducer(emptyBinding())
		if err != nil {
			return Relation{}, err
		}
		inputRows = p
	}
	if inputRows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		err := inputRows.ForEach(func(inputRow Binding) error {
			anchor, found, err := resolveEdgeExpandAnchor(storage, plan.Edge, plan.Direction, inputRow)
			if err != nil {
				return err
			}
			if !found {
				return nil
			}
			anchorID, ok, err := traversalNodeID(storage, anchor)
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			var matches stream.Producer[store.Edge]
			switch plan.Direction {
			case edgeExpandOut:
				matches, err = storage.ExpandOut(plan.Edge.Label, anchorID)
			case edgeExpandIn:
				matches, err = storage.ExpandIn(plan.Edge.Label, anchorID)
			default:
				return fmt.Errorf("granitedb: unsupported edge expand direction %d", plan.Direction)
			}
			if err != nil {
				return err
			}
			errr := matches.ForEach(func(match store.Edge) error {
				binding, ok := bindEdgeMatch(inputRow, plan.Edge, match)
				if !ok {
					return nil
				}
				_, err := rows.Write(binding)
				return err
			})
			return errr
		})

		if err != nil {
			panic(err)
		}
	}()
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeNestedLoopJoinPlan(storage store.ReadStore, plan nestedLoopJoinPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := joinBindingRows(left.Bindings.Rows, right.Bindings.Rows)
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeLeftOuterNestedLoopJoinPlan(storage store.ReadStore, plan leftOuterNestedLoopJoinPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := leftJoinBindingRows(left.Bindings.Rows, right.Bindings.Rows)
	if rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeAntiNestedLoopJoinPlan(storage store.ReadStore, plan antiNestedLoopJoinPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := antiJoinBindingRows(left.Bindings.Rows, right.Bindings.Rows)
	if rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeUnionPlan(storage store.ReadStore, plan unionPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := concatBindingRows(left.Bindings.Rows, right.Bindings.Rows)
	if rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeDiffPlan(storage store.ReadStore, plan diffPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := diffBindingRows(left.Bindings.Rows, right.Bindings.Rows, plan.Schema)
	if rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeIntersectPlan(storage store.ReadStore, plan intersectPlan) (Relation, error) {
	left, err := Execute(storage, plan.Left)
	if err != nil {
		return Relation{}, err
	}
	right, err := Execute(storage, plan.Right)
	if err != nil {
		return Relation{}, err
	}

	rows := intersectBindingRows(left.Bindings.Rows, right.Bindings.Rows, plan.Schema)
	if rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeFilterPlan(storage store.ReadStore, plan filterPlan) (Relation, error) {
	input, err := Execute(storage, plan.Input)
	if err != nil {
		return Relation{}, err
	}
	if input.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	f := stream.NewFilter(func(binding Binding) bool {
		keep, _ := evaluatePredicate(plan.Predicate, binding)
		return keep
	})
	rows := input.Bindings.Rows
	rows.Pipe(f)

	return relationWithRows(plan.Pattern, plan.Schema, f), nil
}

func executeProjectionPlan(storage store.ReadStore, plan projectionPlan) (Relation, error) {
	input, err := Execute(storage, plan.Input)
	if err != nil {
		return Relation{}, err
	}
	if input.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	rows := stream.NewTransformer(func(binding Binding) Binding {
		return projectBinding(binding, plan.Vars)
	})
	input.Bindings.Rows.Pipe(rows)
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeRenamePlan(storage store.ReadStore, plan renamePlan) (Relation, error) {
	input, err := Execute(storage, plan.Input)
	if err != nil {
		return Relation{}, err
	}
	if input.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	rows := stream.NewTransformer(func(binding Binding) Binding {
		return renameBinding(binding, plan.Old, plan.New)
	})
	input.Bindings.Rows.Pipe(rows)
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executeDistinctPlan(storage store.ReadStore, plan distinctPlan) (Relation, error) {
	input, err := Execute(storage, plan.Input)
	if err != nil {
		return Relation{}, err
	}
	if input.Bindings.Rows == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	rows := distinctBindingRows(input.Bindings.Rows, plan.Schema)
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func projectBinding(binding Binding, vars []query.Var) Binding {
	projected := emptyBinding()
	for _, name := range vars {
		if node, ok := binding.Nodes[name]; ok {
			projected.Nodes[name] = node
			continue
		}
		if edge, ok := binding.Edges[name]; ok {
			projected.Edges[name] = edge
			continue
		}
		if path, ok := binding.Paths[name]; ok {
			projected.Paths[name] = clonePathRef(path)
		}
	}
	return projected
}

func renameBinding(binding Binding, oldName, newName query.Var) Binding {
	renamed := cloneBinding(binding)
	if node, ok := renamed.Nodes[oldName]; ok {
		delete(renamed.Nodes, oldName)
		renamed.Nodes[newName] = node
		return renamed
	}
	if edge, ok := renamed.Edges[oldName]; ok {
		delete(renamed.Edges, oldName)
		renamed.Edges[newName] = edge
		return renamed
	}
	if path, ok := renamed.Paths[oldName]; ok {
		delete(renamed.Paths, oldName)
		renamed.Paths[newName] = clonePathRef(path)
	}
	return renamed
}

func emptyRelation(pattern query.Pattern, schema []query.VarDecl) Relation {
	return Relation{
		Pattern: pattern,
		Bindings: BindingTable{
			Schema: cloneSchema(schema),
		},
	}
}

func relationWithRows(pattern query.Pattern, schema []query.VarDecl, rows stream.Producer[Binding]) Relation {
	return Relation{
		Pattern: pattern,
		Bindings: BindingTable{
			Schema: cloneSchema(schema),
			Rows:   rows,
		},
	}
}

func singletonProducer[T any](value T) (stream.Producer[T], error) {
	rows := stream.NewChanneledInput[T](1)
	if _, err := rows.Write(value); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	return rows, nil
}

func nodeMatchesToRelation(pattern query.Pattern, bind query.Var, schema []query.VarDecl, matches stream.Producer[store.Node]) Relation {
	if matches == nil {
		return emptyRelation(pattern, schema)
	}
	rows := stream.NewTransformer(func(match store.Node) Binding {
		binding := emptyBinding()
		if bind != "" {
			binding.Nodes[bind] = nodeRefFromStore(match)
		}
		return binding
	})
	matches.Pipe(rows)
	return relationWithRows(pattern, schema, rows)
}

func edgeMatchesToRelation(pattern query.Pattern, edge query.EdgePattern, schema []query.VarDecl, base Binding, matches stream.Producer[store.Edge]) Relation {
	filtered := stream.NewFilter(func(match store.Edge) bool {
		_, ok := bindEdgeMatch(base, edge, match)
		return ok
	})
	matches.Pipe(filtered)

	rows := stream.NewTransformer(func(match store.Edge) Binding {
		binding, _ := bindEdgeMatch(base, edge, match)
		return binding
	})
	filtered.Pipe(rows)
	return relationWithRows(pattern, schema, rows)
}

func bindEdgeMatch(base Binding, edge query.EdgePattern, match store.Edge) (Binding, bool) {
	bound := cloneBinding(base)
	ref := edgeRefFromStore(match)
	if !bindMatchedNode(edge.From, ref.From, bound) {
		return Binding{}, false
	}
	if !bindMatchedNode(edge.To, ref.To, bound) {
		return Binding{}, false
	}
	if edge.As != "" {
		bound.Edges[edge.As] = ref
	}
	return bound, true
}

func resolveEdgeExpandAnchor(storage store.ReadStore, edge query.EdgePattern, direction edgeExpandDirection, binding Binding) (NodeRef, bool, error) {
	switch direction {
	case edgeExpandOut:
		return resolveNodeExprRef(storage, edge.From, &binding)
	case edgeExpandIn:
		return resolveNodeExprRef(storage, edge.To, &binding)
	default:
		return NodeRef{}, false, fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
}
