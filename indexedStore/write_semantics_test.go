package indexedStore

import (
	"reflect"
	"testing"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

func newTestIndexedStore(t *testing.T) *IndexedStore {
	t.Helper()

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func registerIndexedTestSchema(t *testing.T, s *IndexedStore) {
	t.Helper()

	if err := s.registerNodeLabel("Person", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(Person): %v", err)
	}
	if err := s.registerEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}
}

func TestDeleteNodesIsIdempotentForWALReplay(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	ids, _, err := s.addNodes(store.NodeInput{
		Label: "Person",
		Value: query.Val("alice"),
	})
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}

	deleted, err := s.deleteNodes(ids[0])
	if err != nil {
		t.Fatalf("first DeleteNodes: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("first DeleteNodes deleted %d nodes, want 1", deleted)
	}

	// A crash after the inner store commit but before the WAL checkpoint replays
	// the same delete against an already deleted node.
	deleted, err = s.deleteNodes(ids[0])
	if err != nil {
		t.Fatalf("replayed DeleteNodes: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("replayed DeleteNodes deleted %d nodes, want 0", deleted)
	}
}

func TestIndexedStoreAddNodesBlindlyInsertsInputs(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	ids, inserted, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if len(ids) != 3 {
		t.Fatalf("expected one id per input, got %d", len(ids))
	}
	if inserted != 3 {
		t.Fatalf("expected blind insert count 3, got %d", inserted)
	}
	if ids[0] == ids[1] {
		t.Fatalf("expected duplicate node input to get a new id in blind add path, got %d", ids[0])
	}

	_, inserted, err = s.addNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	if err != nil {
		t.Fatalf("AddNodes duplicate: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected blind duplicate insert count 1, got %d", inserted)
	}
}

func TestIndexedStoreAddEdgesBlindlyInsertsInputs(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	nodeIDs, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}

	edgeIDs, inserted, err := s.addEdges(
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"},
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"},
	)
	if err != nil {
		t.Fatalf("AddEdges: %v", err)
	}
	if len(edgeIDs) != 2 {
		t.Fatalf("expected one id per input, got %d", len(edgeIDs))
	}
	if inserted != 2 {
		t.Fatalf("expected blind insert count 2, got %d", inserted)
	}
	if edgeIDs[0] == edgeIDs[1] {
		t.Fatalf("expected duplicate edge input to get a new id in blind add path, got %d", edgeIDs[0])
	}

	_, inserted, err = s.addEdges(store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"})
	if err != nil {
		t.Fatalf("AddEdges duplicate: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected blind duplicate insert count 1, got %d", inserted)
	}
}

func TestWriteGuardAddNodesValidatesBatchBeforeMutation(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	w, _ := s.Write()
	_, _, err := w.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Unknown", Value: query.Val("bob")},
	)
	if err == nil {
		t.Fatal("expected AddNodes to reject unknown label")
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	nodes, err := s.AllNodes()
	if err != nil {
		t.Fatalf("AllNodes: %v", err)
	}
	got, err := nodes.Collect()
	if err != nil {
		t.Fatalf("collect nodes: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected failed batch not to insert nodes, got %d", len(got))
	}
}

func TestWriteGuardAddEdgesValidatesBatchBeforeMutation(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	nodeIDs, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}

	w, _ := s.Write()
	_, _, err = w.AddEdges(
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"},
		store.EdgeInput{From: nodeIDs[1], To: nodeIDs[0], Label: "UNKNOWN"},
	)
	if err == nil {
		t.Fatal("expected AddEdges to reject unknown label")
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	edges, err := s.AllEdges()
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	got, err := edges.Collect()
	if err != nil {
		t.Fatalf("collect edges: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected failed batch not to insert edges, got %d", len(got))
	}
}

func TestWriteGuardPatchNodesChangesLabelWithoutChangingValueOrEdges(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)
	if err := s.registerNodeLabel("User", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(User): %v", err)
	}

	w, err := s.Write()
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	ids, _, err := w.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if _, _, err := w.AddEdges(store.EdgeInput{From: ids[0], To: ids[1], Label: "KNOWS"}); err != nil {
		t.Fatalf("AddEdges: %v", err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("seed commit: %v", err)
	}

	w, err = s.Write()
	if err != nil {
		t.Fatalf("Write patch: %v", err)
	}
	updated, err := w.PatchNodes(store.NodePatch{ID: ids[0], Label: "User"})
	if err != nil {
		t.Fatalf("PatchNodes: %v", err)
	}
	if updated != 1 {
		t.Fatalf("expected one patched node, got %d", updated)
	}
	if _, found, err := w.LookupNode("Person", query.Val("alice")); err != nil || found {
		t.Fatalf("expected old identity to be hidden, found=%v err=%v", found, err)
	}
	patched, found, err := w.LookupNode("User", query.Val("alice"))
	if err != nil || !found || patched.ID != ids[0] {
		t.Fatalf("expected preserved ID %d after patch, got %#v found=%v err=%v", ids[0], patched, found, err)
	}
	edges, err := w.AllEdges()
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	visibleEdges, err := edges.Collect()
	if err != nil {
		t.Fatalf("collect edges: %v", err)
	}
	if len(visibleEdges) != 1 || visibleEdges[0].From != patched {
		t.Fatalf("expected edge endpoint to reflect patch, got %#v", visibleEdges)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("patch commit: %v", err)
	}

	edges, err = s.AllEdges()
	if err != nil {
		t.Fatalf("AllEdges after commit: %v", err)
	}
	visibleEdges, err = edges.Collect()
	if err != nil {
		t.Fatalf("collect edges after commit: %v", err)
	}
	if len(visibleEdges) != 1 || visibleEdges[0].From.ID != ids[0] || visibleEdges[0].From.Label != "User" {
		t.Fatalf("expected persisted patched endpoint, got %#v", visibleEdges)
	}
}

func TestWriteGuardPatchNodesRebuildsLookupKeyForEveryValueType(t *testing.T) {
	cases := []struct {
		name  string
		value query.Value
	}{
		{name: "string", value: query.Val("alice")},
		{name: "int64", value: query.Val(int64(42))},
		{name: "float64", value: query.Val(1.5)},
		{name: "bool", value: query.Val(true)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestIndexedStore(t)
			if err := s.registerNodeLabel("Before", tc.value.Type()); err != nil {
				t.Fatalf("register Before label: %v", err)
			}
			if err := s.registerNodeLabel("After", tc.value.Type()); err != nil {
				t.Fatalf("register After label: %v", err)
			}

			w, err := s.Write()
			if err != nil {
				t.Fatalf("open insert write guard: %v", err)
			}
			ids, _, err := w.AddNodes(store.NodeInput{Label: "Before", Value: tc.value})
			if err != nil {
				t.Fatalf("insert node: %v", err)
			}
			if err := w.Commit(); err != nil {
				t.Fatalf("commit insert: %v", err)
			}

			w, err = s.Write()
			if err != nil {
				t.Fatalf("open patch write guard: %v", err)
			}
			if _, err := w.PatchNodes(store.NodePatch{ID: ids[0], Label: "After"}); err != nil {
				t.Fatalf("patch node: %v", err)
			}
			if err := w.Commit(); err != nil {
				t.Fatalf("commit patch: %v", err)
			}

			node, found, err := s.LookupNode("After", tc.value)
			if err != nil || !found || node.ID != ids[0] {
				t.Fatalf("lookup patched node: node=%+v found=%v err=%v", node, found, err)
			}
		})
	}
}

func TestWriteGuardLookupEdgeReflectsPatchedEndpoints(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)
	if err := s.registerNodeLabel("User", query.TypeString); err != nil {
		t.Fatalf("RegisterNodeLabel(User): %v", err)
	}

	w, err := s.Write()
	if err != nil {
		t.Fatalf("Write seed: %v", err)
	}
	ids, _, err := w.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if _, _, err := w.AddEdges(store.EdgeInput{From: ids[0], To: ids[1], Label: "KNOWS"}); err != nil {
		t.Fatalf("AddEdges: %v", err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("seed commit: %v", err)
	}

	w, err = s.Write()
	if err != nil {
		t.Fatalf("Write patch: %v", err)
	}
	defer w.Rollback()
	if _, err := w.PatchNodes(store.NodePatch{ID: ids[0], Label: "User"}); err != nil {
		t.Fatalf("PatchNodes: %v", err)
	}

	edge, found, err := w.LookupEdge("KNOWS", ids[0], ids[1])
	if err != nil {
		t.Fatalf("LookupEdge: %v", err)
	}
	if !found {
		t.Fatal("expected edge to remain visible after endpoint patch")
	}
	if edge.From.ID != ids[0] || edge.From.Label != "User" || !valuesEqual(edge.From.Value, query.Val("alice")) {
		t.Fatalf("expected LookupEdge to return patched source endpoint, got %#v", edge.From)
	}
}

func TestWriteGuardPatchNodesSwapsNodeIdentities(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	w, err := s.Write()
	if err != nil {
		t.Fatalf("Write seed: %v", err)
	}
	ids, _, err := w.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("seed commit: %v", err)
	}

	w, err = s.Write()
	if err != nil {
		t.Fatalf("Write patch: %v", err)
	}
	if _, err := w.PatchNodes(
		store.NodePatch{ID: ids[0], Value: query.Val("bob")},
		store.NodePatch{ID: ids[1], Value: query.Val("alice")},
	); err != nil {
		t.Fatalf("PatchNodes: %v", err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("patch commit: %v", err)
	}

	alice, found, err := s.LookupNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("LookupNode(alice): %v", err)
	}
	if !found || alice.ID != ids[1] {
		t.Fatalf("expected alice to move to %d, got %#v, found=%v", ids[1], alice, found)
	}
	bob, found, err := s.LookupNode("Person", query.Val("bob"))
	if err != nil {
		t.Fatalf("LookupNode(bob): %v", err)
	}
	if !found || bob.ID != ids[0] {
		t.Fatalf("expected bob to move to %d, got %#v, found=%v", ids[0], bob, found)
	}
}

func TestWriteGuardAddNodesAfterDeletingStoredNodeAppendsNewNode(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	ids, _, err := s.addNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}

	w, _ := s.Write()
	if _, err := w.DeleteNodes(ids[0]); err != nil {
		t.Fatalf("DeleteNodes: %v", err)
	}

	addedIDs, inserted, err := w.AddNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	if err != nil {
		t.Fatalf("AddNodes after delete: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected 1 inserted node in write view, got %d", inserted)
	}
	if len(addedIDs) != 1 {
		t.Fatalf("expected AddNodes to append a new node after delete, old=%d got=%v", ids[0], addedIDs)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	node, ok, err := s.LookupNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("LookupNode: %v", err)
	}
	if !ok || node.ID != addedIDs[0] {
		t.Fatalf("expected committed node %d to be visible, got node=%+v ok=%v", addedIDs[0], node, ok)
	}
}

func TestWriteGuardAddNodesAfterDeletingBufferedNodeAppendsNewNode(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	w, _ := s.Write()
	ids, _, err := w.AddNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if _, err := w.DeleteNodes(ids[0]); err != nil {
		t.Fatalf("DeleteNodes: %v", err)
	}

	addedIDs, inserted, err := w.AddNodes(store.NodeInput{Label: "Person", Value: query.Val("alice")})
	if err != nil {
		t.Fatalf("AddNodes after delete: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected 1 inserted node in write view, got %d", inserted)
	}
	if len(addedIDs) != 1 || addedIDs[0] == ids[0] {
		t.Fatalf("expected AddNodes to append a new buffered node after delete, old=%d got=%v", ids[0], addedIDs)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	node, ok, err := s.LookupNode("Person", query.Val("alice"))
	if err != nil {
		t.Fatalf("LookupNode: %v", err)
	}
	if !ok || node.ID != addedIDs[0] {
		t.Fatalf("expected committed node %d to be visible, got node=%+v ok=%v", addedIDs[0], node, ok)
	}
}

func TestWriteGuardAddEdgesAfterDeletingStoredEdgeAppendsNewEdge(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	nodeIDs, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	edgeIDs, _, err := s.addEdges(store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"})
	if err != nil {
		t.Fatalf("AddEdges: %v", err)
	}

	w, _ := s.Write()
	if _, err := w.DeleteEdges(edgeIDs[0]); err != nil {
		t.Fatalf("DeleteEdges: %v", err)
	}
	addedIDs, inserted, err := w.AddEdges(store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"})
	if err != nil {
		t.Fatalf("AddEdges after delete: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected 1 inserted edge in write view, got %d", inserted)
	}
	if len(addedIDs) != 1 || addedIDs[0] == edgeIDs[0] {
		t.Fatalf("expected AddEdges to append a new edge after delete, old=%d got=%v", edgeIDs[0], addedIDs)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	edge, ok, err := s.LookupEdge("KNOWS", nodeIDs[0], nodeIDs[1])
	if err != nil {
		t.Fatalf("LookupEdge: %v", err)
	}
	if !ok || edge.ID != addedIDs[0] {
		t.Fatalf("expected committed edge %d to be visible, got edge=%+v ok=%v", addedIDs[0], edge, ok)
	}
}

func TestWriteGuardAddEdgesAfterDeletingBufferedEdgeAppendsNewEdge(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)

	nodeIDs, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}

	w, _ := s.Write()
	edgeIDs, _, err := w.AddEdges(store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"})
	if err != nil {
		t.Fatalf("AddEdges: %v", err)
	}
	if _, err := w.DeleteEdges(edgeIDs[0]); err != nil {
		t.Fatalf("DeleteEdges: %v", err)
	}
	addedIDs, inserted, err := w.AddEdges(store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "KNOWS"})
	if err != nil {
		t.Fatalf("AddEdges after delete: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected 1 inserted edge in write view, got %d", inserted)
	}
	if len(addedIDs) != 1 || addedIDs[0] == edgeIDs[0] {
		t.Fatalf("expected AddEdges to append a new buffered edge after delete, old=%d got=%v", edgeIDs[0], addedIDs)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	edge, ok, err := s.LookupEdge("KNOWS", nodeIDs[0], nodeIDs[1])
	if err != nil {
		t.Fatalf("LookupEdge: %v", err)
	}
	if !ok || edge.ID != addedIDs[0] {
		t.Fatalf("expected committed edge %d to be visible, got edge=%+v ok=%v", addedIDs[0], edge, ok)
	}
}

func TestWriteGuardSchemaMutationsAreIdempotent(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, w store.WriteStoreGuard)
	}{
		{
			name: "register node label",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				if err := w.RegisterNodeLabel("Employee", query.TypeString); err != nil {
					t.Fatalf("first RegisterNodeLabel: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first RegisterNodeLabel: %v", err)
				}

				if err := w.RegisterNodeLabel("Employee", query.TypeString); err != nil {
					t.Fatalf("second RegisterNodeLabel: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
		{
			name: "register edge label",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				if err := w.RegisterEdgeLabel("REPORTS_TO"); err != nil {
					t.Fatalf("first RegisterEdgeLabel: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first RegisterEdgeLabel: %v", err)
				}

				if err := w.RegisterEdgeLabel("REPORTS_TO"); err != nil {
					t.Fatalf("second RegisterEdgeLabel: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
		{
			name: "unregister node label",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				if err := w.RegisterNodeLabel("Employee", query.TypeString); err != nil {
					t.Fatalf("RegisterNodeLabel: %v", err)
				}
				if err := w.UnregisterNodeLabel("Employee"); err != nil {
					t.Fatalf("first UnregisterNodeLabel: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first UnregisterNodeLabel: %v", err)
				}

				if err := w.UnregisterNodeLabel("Employee"); err != nil {
					t.Fatalf("second UnregisterNodeLabel: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
		{
			name: "unregister edge label",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				if err := w.RegisterEdgeLabel("REPORTS_TO"); err != nil {
					t.Fatalf("RegisterEdgeLabel: %v", err)
				}
				if err := w.UnregisterEdgeLabel("REPORTS_TO"); err != nil {
					t.Fatalf("first UnregisterEdgeLabel: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first UnregisterEdgeLabel: %v", err)
				}

				if err := w.UnregisterEdgeLabel("REPORTS_TO"); err != nil {
					t.Fatalf("second UnregisterEdgeLabel: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
		{
			name: "unregister node label cascade",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				if err := w.RegisterNodeLabel("Employee", query.TypeString); err != nil {
					t.Fatalf("RegisterNodeLabel: %v", err)
				}
				ids, _, err := w.AddNodes(store.NodeInput{Label: "Employee", Value: query.Val("alice")})
				if err != nil {
					t.Fatalf("AddNodes: %v", err)
				}
				if _, _, err := w.AddEdges(store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[0]}); err != nil {
					t.Fatalf("AddEdges: %v", err)
				}

				if _, err := w.UnregisterNodeLabelCascade("Employee"); err != nil {
					t.Fatalf("first UnregisterNodeLabelCascade: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first UnregisterNodeLabelCascade: %v", err)
				}

				if _, err := w.UnregisterNodeLabelCascade("Employee"); err != nil {
					t.Fatalf("second UnregisterNodeLabelCascade: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
		{
			name: "unregister edge label cascade",
			run: func(t *testing.T, w store.WriteStoreGuard) {
				t.Helper()
				ids, _, err := w.AddNodes(
					store.NodeInput{Label: "Person", Value: query.Val("alice")},
					store.NodeInput{Label: "Person", Value: query.Val("bob")},
				)
				if err != nil {
					t.Fatalf("AddNodes: %v", err)
				}
				if _, _, err := w.AddEdges(store.EdgeInput{Label: "KNOWS", From: ids[0], To: ids[1]}); err != nil {
					t.Fatalf("AddEdges: %v", err)
				}

				if _, err := w.UnregisterEdgeLabelCascade("KNOWS"); err != nil {
					t.Fatalf("first UnregisterEdgeLabelCascade: %v", err)
				}
				schemaAfterFirst, err := w.Schema()
				if err != nil {
					t.Fatalf("Schema after first UnregisterEdgeLabelCascade: %v", err)
				}

				if _, err := w.UnregisterEdgeLabelCascade("KNOWS"); err != nil {
					t.Fatalf("second UnregisterEdgeLabelCascade: %v", err)
				}
				assertSameWriteGuardSchema(t, w, schemaAfterFirst)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestIndexedStore(t)
			registerIndexedTestSchema(t, s)

			guard, err := s.Write()
			if err != nil {
				t.Fatalf("Write: %v", err)
			}
			w := guard.(*WriteGuard)
			defer w.Rollback()

			tt.run(t, w)
		})
	}
}

func assertSameWriteGuardSchema(t *testing.T, w store.WriteStoreGuard, want query.Schema) {
	t.Helper()

	got, err := w.Schema()
	if err != nil {
		t.Fatalf("Schema after second mutation: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("schema changed after second mutation: got %#v want %#v", got, want)
	}
}
