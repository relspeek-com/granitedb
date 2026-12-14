package execution

import (
	"fmt"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	"github.com/DanielSvub/stream"
)

type pathMatch struct {
	From NodeRef
	To   NodeRef
	Path PathRef
}

type pathState struct {
	Node      NodeRef
	Edges     []EdgeRef
	UsedEdges map[EdgeRefID]struct{}
}

type pathRepeatFrame struct {
	State pathState
	Count int
}

func executePathScanPlan(storage store.ReadStore, plan pathScanPlan) (Relation, error) {
	starts, err := pathStartNodes(storage, plan.PathEdge.From, emptyBinding())
	if err != nil {
		return Relation{}, err
	}
	if starts == nil {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	return pathStartsToRelation(storage, plan.Pattern, plan.PathEdge, plan.Schema, emptyBinding(), starts, edgeExpandOut), nil
}

func executePathLookupPlan(storage store.ReadStore, plan pathLookupPlan) (Relation, error) {
	from, found, err := resolveNodeExprRef(storage, plan.PathEdge.From, nil)
	if err != nil {
		return Relation{}, err
	}
	if !found {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}
	to, found, err := resolveNodeExprRef(storage, plan.PathEdge.To, nil)
	if err != nil {
		return Relation{}, err
	}
	if !found {
		return emptyRelation(plan.Pattern, plan.Schema), nil
	}

	base := emptyBinding()
	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		matches, err := enumeratePathMatches(storage, plan.PathEdge, base, from, edgeExpandOut)
		if err != nil {
			panic(err)
		}
		for _, match := range matches {
			if !compatibleNodeRefs(match.To, to) {
				continue
			}
			binding, ok := bindPathMatch(base, plan.PathEdge, match)
			if !ok {
				continue
			}
			if _, err := rows.Write(binding); err != nil {
				panic(err)
			}
		}
	}()
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func executePathExpandPlan(storage store.ReadStore, plan pathExpandPlan) (Relation, error) {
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
			anchor, found, err := resolvePathExpandAnchor(storage, plan.PathEdge, plan.Direction, inputRow)
			if err != nil {
				return err
			}
			if !found {
				return nil
			}
			matches, err := enumeratePathMatches(storage, plan.PathEdge, inputRow, anchor, plan.Direction)
			if err != nil {
				return err
			}
			for _, match := range matches {
				binding, ok := bindPathMatch(inputRow, plan.PathEdge, match)
				if !ok {
					continue
				}
				if _, err := rows.Write(binding); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			panic(err)
		}
	}()
	return relationWithRows(plan.Pattern, plan.Schema, rows), nil
}

func pathStartsToRelation(storage store.ReadStore, pattern query.Pattern, pathEdge query.PathEdge, schema []query.VarDecl, base Binding, starts stream.Producer[store.Node], direction edgeExpandDirection) Relation {
	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		err := starts.ForEach(func(start store.Node) error {
			startRef := nodeRefFromStore(start)
			matches, err := enumeratePathMatches(storage, pathEdge, base, startRef, direction)
			if err != nil {
				return err
			}
			for _, match := range matches {
				binding, ok := bindPathMatch(base, pathEdge, match)
				if !ok {
					continue
				}
				if _, err := rows.Write(binding); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			panic(err)
		}
	}()
	return relationWithRows(pattern, schema, rows)
}

func enumeratePathMatches(storage store.ReadStore, pathEdge query.PathEdge, base Binding, anchor NodeRef, direction edgeExpandDirection) ([]pathMatch, error) {
	initial := pathState{
		Node:      anchor,
		UsedEdges: map[EdgeRefID]struct{}{},
	}
	states, err := enumeratePathExpr(storage, pathEdge.Path, initial, direction, pathEdge.Options.Traversal)
	if err != nil {
		return nil, err
	}
	matches := make([]pathMatch, 0, len(states))
	for _, state := range states {
		var match pathMatch
		switch direction {
		case edgeExpandOut:
			match = pathMatch{From: anchor, To: state.Node, Path: PathRef{Edges: append([]EdgeRef(nil), state.Edges...)}}
		case edgeExpandIn:
			match = pathMatch{From: state.Node, To: anchor, Path: PathRef{Edges: append([]EdgeRef(nil), state.Edges...)}}
		default:
			return nil, fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
		}
		if pathMatchCompatibleWithBase(pathEdge, base, match) {
			matches = append(matches, match)
		}
	}
	return matches, nil
}

func pathMatchCompatibleWithBase(pathEdge query.PathEdge, base Binding, match pathMatch) bool {
	binding := cloneBinding(base)
	return bindMatchedNode(pathEdge.From, match.From, binding) && bindMatchedNode(pathEdge.To, match.To, binding)
}

func enumeratePathExpr(storage store.ReadStore, path query.PathExpr, state pathState, direction edgeExpandDirection, traversal query.PathTraversalType) ([]pathState, error) {
	switch typed := path.(type) {
	case query.EdgeStep:
		return enumeratePathStep(storage, typed.Label, "", state, direction)
	case query.Through:
		return enumeratePathStep(storage, typed.EdgeLabel, typed.NodeLabel, state, direction)
	case query.PathSeq:
		return enumeratePathSeq(storage, typed.Steps, state, direction, traversal)
	case query.PathAlt:
		return enumeratePathAlt(storage, typed.Options, state, direction, traversal)
	case query.PathRepeat:
		return enumeratePathRepeat(storage, typed.Inner, typed.Min, typed.Max, state, direction, traversal)
	default:
		return nil, fmt.Errorf("granitedb: unsupported path expression %T", path)
	}
}

func enumeratePathStep(storage store.ReadStore, edgeLabel, nodeLabel query.Label, state pathState, direction edgeExpandDirection) ([]pathState, error) {
	nodeID, ok, err := traversalNodeID(storage, state.Node)
	if !ok {
		return nil, nil
	}

	var edges stream.Producer[store.Edge]
	switch {
	case edgeLabel == "":
		edges, err = storage.AllEdges()
	case direction == edgeExpandOut:
		edges, err = storage.ExpandOut(edgeLabel, nodeID)
	case direction == edgeExpandIn:
		edges, err = storage.ExpandIn(edgeLabel, nodeID)
	default:
		return nil, fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
	if err != nil {
		return nil, err
	}

	matches := make([]pathState, 0)
	err = edges.ForEach(func(edge store.Edge) error {
		if direction == edgeExpandOut && edge.From.ID != nodeID {
			return nil
		}
		if direction == edgeExpandIn && edge.To.ID != nodeID {
			return nil
		}
		ref := edgeRefFromStore(edge)
		if _, used := state.UsedEdges[ref.ID]; used {
			return nil
		}

		var nextNode NodeRef
		var nextEdges []EdgeRef
		switch direction {
		case edgeExpandOut:
			nextNode = ref.To
			nextEdges = append(append([]EdgeRef(nil), state.Edges...), ref)
		case edgeExpandIn:
			nextNode = ref.From
			nextEdges = append([]EdgeRef{ref}, state.Edges...)
		default:
			return fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
		}
		if !pathStepThroughNode(ref, nodeLabel) {
			return nil
		}

		nextUsed := cloneUsedEdges(state.UsedEdges)
		nextUsed[ref.ID] = struct{}{}
		matches = append(matches, pathState{
			Node:      nextNode,
			Edges:     nextEdges,
			UsedEdges: nextUsed,
		})
		return nil
	})
	return matches, err
}

func pathStepThroughNode(edge EdgeRef, nodeLabel query.Label) bool {
	return nodeLabel == "" || edge.To.Label == nodeLabel
}

func enumeratePathSeq(storage store.ReadStore, steps []query.PathExpr, state pathState, direction edgeExpandDirection, traversal query.PathTraversalType) ([]pathState, error) {
	states := []pathState{state}
	indexes, err := pathSeqIndexes(steps, direction)
	if err != nil {
		return nil, err
	}
	for _, index := range indexes {
		next := make([]pathState, 0)
		for _, current := range states {
			matches, err := enumeratePathExpr(storage, steps[index], current, direction, traversal)
			if err != nil {
				return nil, err
			}
			next = append(next, matches...)
		}
		states = next
		if len(states) == 0 {
			return nil, nil
		}
	}
	return states, nil
}

func pathSeqIndexes(steps []query.PathExpr, direction edgeExpandDirection) ([]int, error) {
	indexes := make([]int, 0, len(steps))
	switch direction {
	case edgeExpandOut:
		for i := range steps {
			indexes = append(indexes, i)
		}
	case edgeExpandIn:
		for i := len(steps) - 1; i >= 0; i-- {
			indexes = append(indexes, i)
		}
	default:
		return nil, fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
	return indexes, nil
}

func enumeratePathAlt(storage store.ReadStore, options []query.PathExpr, state pathState, direction edgeExpandDirection, traversal query.PathTraversalType) ([]pathState, error) {
	matches := make([]pathState, 0)
	for _, option := range options {
		optionMatches, err := enumeratePathExpr(storage, option, state, direction, traversal)
		if err != nil {
			return nil, err
		}
		matches = append(matches, optionMatches...)
	}
	return matches, nil
}

func enumeratePathRepeat(storage store.ReadStore, inner query.PathExpr, min, max int, state pathState, direction edgeExpandDirection, traversal query.PathTraversalType) ([]pathState, error) {
	matches := make([]pathState, 0)
	frames := []pathRepeatFrame{{State: state}}

	for len(frames) != 0 {
		frame, err := popPathRepeatFrame(&frames, traversal)
		if err != nil {
			return nil, err
		}
		if frame.Count >= min {
			matches = append(matches, frame.State)
		}
		if max != -1 && frame.Count >= max {
			continue
		}

		nextStates, err := enumeratePathExpr(storage, inner, frame.State, direction, traversal)
		if err != nil {
			return nil, err
		}
		for _, next := range nextStates {
			frames = append(frames, pathRepeatFrame{State: next, Count: frame.Count + 1})
		}
	}
	return matches, nil
}

func popPathRepeatFrame(frames *[]pathRepeatFrame, traversal query.PathTraversalType) (pathRepeatFrame, error) {
	switch traversal {
	case query.PathTraversalBFS:
		frame := (*frames)[0]
		*frames = (*frames)[1:]
		return frame, nil
	case query.PathTraversalDFS:
		last := len(*frames) - 1
		frame := (*frames)[last]
		*frames = (*frames)[:last]
		return frame, nil
	default:
		return pathRepeatFrame{}, fmt.Errorf("granitedb: unsupported path traversal type %d", traversal)
	}
}

func pathStartNodes(storage store.ReadStore, node query.NodeExpr, base Binding) (stream.Producer[store.Node], error) {
	switch typed := node.(type) {
	case query.NodeConst:
		return scanMatchingNodes(storage, typed.Label, typed.Value)
	case query.NodeBoundConst:
		if existing, ok := base.Nodes[typed.Bind]; ok {
			if !nodeSatisfies(existing, typed.Label, typed.Value) {
				return nil, nil
			}
			return singletonStoreNode(existing)
		}
		return scanMatchingNodes(storage, typed.Label, typed.Value)
	case query.NodeVar:
		if existing, ok := base.Nodes[typed.Bind]; ok {
			if typed.Label != "" && existing.Label != typed.Label {
				return nil, nil
			}
			return singletonStoreNode(existing)
		}
		return scanMatchingNodes(storage, typed.Label, nil)
	case query.NodeAnon:
		return storage.AllNodes()
	default:
		return nil, fmt.Errorf("granitedb: unsupported path start node expression %T", node)
	}
}

func singletonNodeLookup(storage store.ReadStore, label query.Label, value query.Value) (stream.Producer[store.Node], error) {
	node, found, err := storage.LookupNode(label, value)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return singletonProducer(node)
}

func singletonStoreNode(ref NodeRef) (stream.Producer[store.Node], error) {
	nodeID, ok := PhysicalNodeID(ref)
	if !ok {
		return nil, nil
	}
	return singletonProducer(store.Node{ID: nodeID, Label: ref.Label, Value: ref.Value})
}

func bindPathMatch(base Binding, pathEdge query.PathEdge, match pathMatch) (Binding, bool) {
	bound := cloneBinding(base)
	if !bindMatchedNode(pathEdge.From, match.From, bound) {
		return Binding{}, false
	}
	if !bindMatchedNode(pathEdge.To, match.To, bound) {
		return Binding{}, false
	}
	if pathEdge.As != "" {
		existing, ok := bound.Paths[pathEdge.As]
		if ok {
			return bound, compatiblePathRefs(existing, match.Path)
		}
		bound.Paths[pathEdge.As] = clonePathRef(match.Path)
	}
	return bound, true
}

func resolvePathExpandAnchor(storage store.ReadStore, pathEdge query.PathEdge, direction edgeExpandDirection, binding Binding) (NodeRef, bool, error) {
	switch direction {
	case edgeExpandOut:
		return resolveNodeExprRef(storage, pathEdge.From, &binding)
	case edgeExpandIn:
		return resolveNodeExprRef(storage, pathEdge.To, &binding)
	default:
		return NodeRef{}, false, fmt.Errorf("granitedb: unsupported edge expand direction %d", direction)
	}
}

func cloneUsedEdges(src map[EdgeRefID]struct{}) map[EdgeRefID]struct{} {
	cloned := make(map[EdgeRefID]struct{}, len(src))
	for id := range src {
		cloned[id] = struct{}{}
	}
	return cloned
}
