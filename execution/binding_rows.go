package execution

import (
	"fmt"
	"github.com/DanielSvub/stream"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

func resolveNodeExprRef(storage store.ReadStore, node query.NodeExpr, binding *Binding) (NodeRef, bool, error) {
	switch typed := node.(type) {
	case query.NodeConst:
		match, found, err := storage.LookupNode(typed.Label, typed.Value)
		if err != nil || !found {
			return NodeRef{}, found, err
		}
		return nodeRefFromStore(match), true, nil
	case query.NodeBoundConst:
		if binding != nil {
			existing, ok := binding.Nodes[typed.Bind]
			if ok {
				if !nodeSatisfies(existing, typed.Label, typed.Value) {
					return NodeRef{}, false, nil
				}
				return existing, true, nil
			}
		}
		match, found, err := storage.LookupNode(typed.Label, typed.Value)
		if err != nil || !found {
			return NodeRef{}, found, err
		}
		return nodeRefFromStore(match), true, nil
	case query.NodeVar:
		if binding == nil {
			return NodeRef{}, false, fmt.Errorf("granitedb: missing binding row for variable %q", typed.Bind)
		}
		ref, ok := binding.Nodes[typed.Bind]
		if !ok {
			return NodeRef{}, false, fmt.Errorf("granitedb: missing binding for variable %q", typed.Bind)
		}
		if typed.Label != "" && ref.Label != typed.Label {
			return NodeRef{}, false, nil
		}
		return ref, true, nil
	default:
		return NodeRef{}, false, fmt.Errorf("granitedb: unsupported node expression %T", node)
	}
}

func joinBindingRows(leftRows, rightRows stream.Producer[Binding]) stream.Producer[Binding] {
	if leftRows == nil || rightRows == nil {
		return nil
	}
	right, err := rightRows.Collect()
	if err != nil {
		return nil
	}

	out := stream.NewChanneledInput[Binding](1)
	go func() {
		defer out.Close()

		err := leftRows.ForEach(func(r Binding) error {
			for _, l := range right {
				merged, ok := mergeRows(l, r)
				if !ok {
					continue
				}
				if _, err := out.Write(merged); err != nil {
					panic(err) //TODO: fix error handling here
				}
			}
			return nil
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()

	return out
}

func leftJoinBindingRows(leftRows, rightRows stream.Producer[Binding]) stream.Producer[Binding] {
	if leftRows == nil {
		return nil
	}
	if rightRows == nil {
		return leftRows
	}
	right, err := rightRows.Collect()
	if err != nil {
		return nil
	}

	out := stream.NewChanneledInput[Binding](1)
	go func() {
		defer out.Close()

		err := leftRows.ForEach(func(left Binding) error {
			matched := false
			for _, rightRow := range right {
				merged, ok := mergeRows(left, rightRow)
				if !ok {
					continue
				}
				matched = true
				if _, err := out.Write(merged); err != nil {
					panic(err) //TODO: fix error handling here
				}
			}
			if matched {
				return nil
			}
			_, err := out.Write(left)
			return err
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()

	return out
}

func antiJoinBindingRows(leftRows, rightRows stream.Producer[Binding]) stream.Producer[Binding] {
	if leftRows == nil {
		return nil
	}
	if rightRows == nil {
		return leftRows
	}
	right, err := rightRows.Collect()
	if err != nil {
		return nil
	}

	out := stream.NewChanneledInput[Binding](1)
	go func() {
		defer out.Close()

		err := leftRows.ForEach(func(left Binding) error {
			for _, rightRow := range right {
				if _, ok := mergeRows(left, rightRow); ok {
					return nil
				}
			}
			_, err := out.Write(left)
			return err
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()

	return out
}

func concatBindingRows(leftRows, rightRows stream.Producer[Binding]) stream.Producer[Binding] {
	if leftRows == nil && rightRows == nil {
		return nil
	}

	out := stream.NewChanneledInput[Binding](1)
	go func() {
		defer out.Close()

		for _, rows := range []stream.Producer[Binding]{leftRows, rightRows} {
			if rows == nil {
				continue
			}
			err := rows.ForEach(func(row Binding) error {
				_, err := out.Write(row)
				return err
			})
			if err != nil {
				panic(err) //TODO: fix error handling here
			}
		}
	}()

	return out
}

func bindMatchedNode(expr query.NodeExpr, node NodeRef, binding Binding) bool {
	switch typed := expr.(type) {
	case query.NodeVar:
		if typed.Label != "" && node.Label != typed.Label {
			return false
		}
		existing, ok := binding.Nodes[typed.Bind]
		if ok {
			return compatibleNodeRefs(existing, node)
		}
		binding.Nodes[typed.Bind] = node
		return true
	case query.NodeConst:
		return nodeSatisfies(node, typed.Label, typed.Value)
	case query.NodeBoundConst:
		if !nodeSatisfies(node, typed.Label, typed.Value) {
			return false
		}
		existing, ok := binding.Nodes[typed.Bind]
		if ok {
			return compatibleNodeRefs(existing, node)
		}
		binding.Nodes[typed.Bind] = node
		return true
	case query.NodeAnon:
		return true
	default:
		panic("granitedb: unsupported node expression in edge execution")
	}
}
