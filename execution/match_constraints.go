package execution

import (
	"github.com/DanielSvub/stream"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"reflect"
)

func nodeSatisfies(node NodeRef, label query.Label, value query.Value) bool {
	return (label == "" || node.Label == label) && (value == nil || reflect.DeepEqual(node.Value, value))
}

func scanMatchingNodes(storage store.ReadStore, label query.Label, value query.Value) (stream.Producer[store.Node], error) {
	if value == nil {
		if label == "" {
			return storage.AllNodes()
		}
		return storage.ScanNodes(label)
	}
	if label != "" {
		return singletonNodeLookup(storage, label, value)
	}

	rows, err := storage.AllNodes()
	if err != nil || rows == nil {
		return rows, err
	}
	filtered := stream.NewFilter(func(node store.Node) bool { return reflect.DeepEqual(node.Value, value) })
	rows.Pipe(filtered)
	return filtered, nil
}

func scanMatchingEdges(storage store.ReadStore, label query.Label) (stream.Producer[store.Edge], error) {
	if label == "" {
		return storage.AllEdges()
	}
	return storage.ScanEdges(label)
}

// A virtual node may share its graph identity with a stored node. Traversal
// resolves that identity without treating synthetic execution IDs as store IDs.
func traversalNodeID(storage store.ReadStore, ref NodeRef) (store.NodeID, bool, error) {
	if id, ok := PhysicalNodeID(ref); ok {
		return id, true, nil
	}
	node, found, err := storage.LookupNode(ref.Label, ref.Value)
	return node.ID, found, err
}
