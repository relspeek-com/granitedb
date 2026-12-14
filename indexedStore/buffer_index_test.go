package indexedStore

import (
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
	"reflect"
	"testing"
)

// Compare indexed lookups with the original ordered action replay after each
// append, then after deletion and reinsertion invalidate the append-only index.
func TestBufferAppendIndexMatchesActionReplay(t *testing.T) {
	var buffer Buffer
	nodes := []store.Node{
		{ID: 0, Label: "Person", Value: query.Val("alice")},
		{ID: 1, Label: "Person", Value: query.Val("bob")},
		{ID: 2, Label: "Group", Value: query.Val("alice")},
		{ID: 3, Label: "Count", Value: query.Val(int64(1))},
	}
	edges := []store.Edge{
		{ID: 0, Label: "KNOWS", From: nodes[0], To: nodes[1]},
		{ID: 1, Label: "KNOWS", From: nodes[1], To: nodes[0]},
		{ID: 2, Label: "FOLLOWS", From: nodes[0], To: nodes[1]},
	}
	actions := []action{
		addNodesAction{nodes: nodes[:1]},
		addNodesAction{nodes: nodes[1:3]},
		addNodesAction{nodes: nodes[3:]},
		addEdgesAction{edges: edges[:1]},
		addEdgesAction{edges: edges[1:]},
		// WAL recovery can temporarily restore different IDs with one key.
		addNodesAction{nodes: []store.Node{{ID: 4, Label: "Person", Value: query.Val("alice")}}},
		deleteEdgesAction{ids: []store.EdgeID{0}},
		deleteNodesAction{ids: []store.NodeID{0, 4}},
		addNodesAction{nodes: nodes[:1]},
		addEdgesAction{edges: edges[:1]},
	}
	for step, a := range actions {
		buffer.actions = append(buffer.actions, a)
		reference := Buffer{actions: buffer.actions, index: &bufferIndex{mixed: true}}
		for _, node := range nodes {
			got, found := buffer.nodeByID(node.ID)
			want, wantFound := reference.nodeByID(node.ID)
			if found != wantFound || !reflect.DeepEqual(got, want) {
				t.Fatalf("node ID lookup at step %d", step)
			}
			if buffer.nodeDeleted(node.ID) != reference.nodeDeleted(node.ID) {
				t.Fatalf("node delete at step %d", step)
			}
			for _, stored := range []bool{false, true} {
				got, visible, known := buffer.nodeStateByLabelValue(node.Label, node.Value, node, stored)
				want, wantVisible, wantKnown := reference.nodeStateByLabelValue(node.Label, node.Value, node, stored)
				if visible != wantVisible || known != wantKnown || !reflect.DeepEqual(got, want) {
					t.Fatalf("node key lookup at step %d", step)
				}
			}
		}
		for _, edge := range edges {
			got, found := buffer.edgeByID(edge.ID)
			want, wantFound := reference.edgeByID(edge.ID)
			if found != wantFound || !reflect.DeepEqual(got, want) {
				t.Fatalf("edge ID lookup at step %d", step)
			}
			if buffer.edgeDeleted(edge.ID) != reference.edgeDeleted(edge.ID) {
				t.Fatalf("edge delete at step %d", step)
			}
			for _, stored := range []bool{false, true} {
				got, visible, known := buffer.edgeStateByKey(edge.Label, edge.From.ID, edge.To.ID, edge, stored)
				want, wantVisible, wantKnown := reference.edgeStateByKey(edge.Label, edge.From.ID, edge.To.ID, edge, stored)
				if visible != wantVisible || known != wantKnown || !reflect.DeepEqual(got, want) {
					t.Fatalf("edge key lookup at step %d", step)
				}
			}
		}
	}
}
