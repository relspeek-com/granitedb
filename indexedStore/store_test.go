package indexedStore

/*
import (
	"testing"
)

func newTestStorage(t *testing.T) *Storage[string] {
	t.Helper()
	st, err := NewStorage[string](t.TempDir())
	if err != nil {
		t.Fatalf("NewStorage error: %v", err)
	}
	return st
}

func seedNodes(t *testing.T, st *Storage[string], labels ...Label) []Id {
	t.Helper()
	ids := make([]Id, 0, len(labels))
	for _, label := range labels {
		cid, err := st.AddNodeRecord(NodeRecord[string]{Label: label, Value: "seed"})
		if err != nil {
			t.Fatalf("AddNodeRecord(seed) error: %v", err)
		}
		ids = append(ids, cid)
	}
	return ids
}

func TestAddNodeRecord_DedupByLabelValue(t *testing.T) {
	st := newTestStorage(t)

	cid1, err := st.AddNodeRecord(NodeRecord[string]{Label: 7, Value: "Moris"})
	if err != nil {
		t.Fatalf("AddNodeRecord #1 error: %v", err)
	}
	cid2, err := st.AddNodeRecord(NodeRecord[string]{Label: 7, Value: "Moris"})
	if err != nil {
		t.Fatalf("AddNodeRecord #2 error: %v", err)
	}
	if cid2 != cid1 {
		t.Fatalf("expected duplicate insert to return same CId, got %d and %d", cid1, cid2)
	}

	label := Label(7)
	value := "Moris"
	recs, err := st.MatchNodes(&label, &value)
	if err != nil {
		t.Fatalf("MatchNodes error: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 node record, got %d", len(recs))
	}
	if recs[0].Id != cid1 {
		t.Fatalf("expected stored node id %d, got %d", cid1, recs[0].Id)
	}
}

func TestAddEdgeRecord_DedupByFromToLabel(t *testing.T) {
	st := newTestStorage(t)

	ids := seedNodes(t, st, 1, 2)
	from := ids[0]
	to := ids[1]

	cid1, err := st.AddEdgeRecord(EdgeRecord{From: from, To: to, Label: 3})
	if err != nil {
		t.Fatalf("AddEdgeRecord #1 error: %v", err)
	}
	cid2, err := st.AddEdgeRecord(EdgeRecord{From: from, To: to, Label: 3})
	if err != nil {
		t.Fatalf("AddEdgeRecord #2 error: %v", err)
	}
	if cid2 != cid1 {
		t.Fatalf("expected duplicate insert to return same CId, got %d and %d", cid1, cid2)
	}

	label := Label(3)
	recs, err := st.MatchEdges(&label, &from, &to)
	if err != nil {
		t.Fatalf("MatchEdges error: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 edge record, got %d", len(recs))
	}
}

func TestAddEdgeRecord_ErrorsWhenMissingNodes(t *testing.T) {
	st := newTestStorage(t)

	if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
		t.Fatalf("expected error when adding edge with missing nodes")
	}
}

func TestMatchNodes_Filters(t *testing.T) {
	st := newTestStorage(t)

	_, _ = st.AddNodeRecord(NodeRecord[string]{Label: 1, Value: "a"})
	_, _ = st.AddNodeRecord(NodeRecord[string]{Label: 2, Value: "b"})
	_, _ = st.AddNodeRecord(NodeRecord[string]{Label: 3, Value: "a"})

	t.Run("All", func(t *testing.T) {
		all, err := st.MatchNodes(nil, nil)
		if err != nil {
			t.Fatalf("MatchNodes(all) error: %v", err)
		}
		if len(all) != 3 {
			t.Fatalf("expected 3 nodes, got %d", len(all))
		}
	})

	t.Run("ByLabel", func(t *testing.T) {
		label := Label(1)
		byLabel, err := st.MatchNodes(&label, nil)
		if err != nil {
			t.Fatalf("MatchNodes(label) error: %v", err)
		}
		if len(byLabel) != 1 {
			t.Fatalf("expected 1 node for label=1, got %d", len(byLabel))
		}
	})

	t.Run("ByValue", func(t *testing.T) {
		value := "a"
		byValue, err := st.MatchNodes(nil, &value)
		if err != nil {
			t.Fatalf("MatchNodes(value) error: %v", err)
		}
		if len(byValue) != 2 {
			t.Fatalf("expected 2 node for value=a, got %d", len(byValue))
		}
	})

	t.Run("ByLabelAndValue", func(t *testing.T) {
		label := Label(1)
		value := "a"
		byLabelValue, err := st.MatchNodes(&label, &value)
		if err != nil {
			t.Fatalf("MatchNodes(label+value) error: %v", err)
		}
		if len(byLabelValue) != 1 {
			t.Fatalf("expected 1 node for label=1 and value=a, got %d", len(byLabelValue))
		}
	})
}

func TestMatchEdges_Filters(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3)

	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[2], Label: 2})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[2], To: ids[0], Label: 3})

	t.Run("All", func(t *testing.T) {
		all, err := st.MatchEdges(nil, nil, nil)
		if err != nil {
			t.Fatalf("MatchEdges(all) error: %v", err)
		}
		if len(all) != 3 {
			t.Fatalf("expected 3 edges, got %d", len(all))
		}
	})

	t.Run("ByLabel", func(t *testing.T) {
		label := Label(1)
		byLabel, err := st.MatchEdges(&label, nil, nil)
		if err != nil {
			t.Fatalf("MatchEdges(label) error: %v", err)
		}
		if len(byLabel) != 1 {
			t.Fatalf("expected 1 edge for label=1, got %d", len(byLabel))
		}
	})

	t.Run("ByFrom", func(t *testing.T) {
		from := ids[0]
		byFrom, err := st.MatchEdges(nil, &from, nil)
		if err != nil {
			t.Fatalf("MatchEdges(from) error: %v", err)
		}
		if len(byFrom) != 1 {
			t.Fatalf("expected 1 edge for from=1, got %d", len(byFrom))
		}
	})

	t.Run("ByTo", func(t *testing.T) {
		to := ids[2]
		byTo, err := st.MatchEdges(nil, nil, &to)
		if err != nil {
			t.Fatalf("MatchEdges(to) error: %v", err)
		}
		if len(byTo) != 1 {
			t.Fatalf("expected 1 edge for to=3, got %d", len(byTo))
		}
	})

	t.Run("ByLabelAndFrom", func(t *testing.T) {
		label := Label(1)
		from := ids[0]
		byLabelFrom, err := st.MatchEdges(&label, &from, nil)
		if err != nil {
			t.Fatalf("MatchEdges(label+from) error: %v", err)
		}
		if len(byLabelFrom) != 1 {
			t.Fatalf("expected 1 edge for label=1 and from=1, got %d", len(byLabelFrom))
		}
	})

	t.Run("ByLabelAndFromAndTo", func(t *testing.T) {
		label := Label(2)
		from := ids[1]
		to := ids[2]
		byAll, err := st.MatchEdges(&label, &from, &to)
		if err != nil {
			t.Fatalf("MatchEdges(label+from+to) error: %v", err)
		}
		if len(byAll) != 1 {
			t.Fatalf("expected 1 edge for label=2 and from=2 and to=3, got %d", len(byAll))
		}
	})
}

func TestMatchById_NotFound(t *testing.T) {
	st := newTestStorage(t)

	if _, err := st.MatchNodeById(42); err == nil {
		t.Fatalf("expected MatchNodeById to fail for missing id")
	}

	if _, err := st.MatchEdgeById(42); err == nil {
		t.Fatalf("expected MatchEdgeById to fail for missing id")
	}
}

func TestMatchById_Found(t *testing.T) {
	st := newTestStorage(t)

	node1, _ := st.AddNodeRecord(NodeRecord[string]{Label: 1, Value: "x"})
	node2, _ := st.AddNodeRecord(NodeRecord[string]{Label: 2, Value: "y"})

	edgeId, err := st.AddEdgeRecord(EdgeRecord{From: node1, To: node2, Label: 5})
	if err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}

	nr, err := st.MatchNodeById(node1)
	if err != nil {
		t.Fatalf("MatchNodeById error: %v", err)
	}
	if nr.Id != node1 || nr.Label != 1 || nr.Value != "x" {
		t.Fatalf("unexpected node record: %+v", nr)
	}

	er, err := st.MatchEdgeById(edgeId)
	if err != nil {
		t.Fatalf("MatchEdgeById error: %v", err)
	}
	if er == nil || er.Id != edgeId || er.From != node1 || er.To != node2 || er.Label != 5 {
		t.Fatalf("unexpected edge record: %+v", er)
	}
	if edgeId == 0 {
		t.Fatalf("expected non-zero edge CId")
	}
}

func TestMergeNodes_DedupByLabelValue(t *testing.T) {
	st := newTestStorage(t)

	nodes := []InputNode[string]{
		{Label: 1, Value: "a"},
		{Label: 2, Value: "b"},
		{Label: 1, Value: "a"},
	}
	if err := st.MergeNodes(nodes); err != nil {
		t.Fatalf("MergeNodes error: %v", err)
	}

	all, err := st.MatchNodes(nil, nil)
	if err != nil {
		t.Fatalf("MatchNodes(all) error: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 nodes after dedup merge, got %d", len(all))
	}
}

func TestMergeEdges_DedupByFromToLabel(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3)

	edges := []InputEdge{
		{From: ids[0], To: ids[1], Label: 1},
		{From: ids[1], To: ids[2], Label: 2},
		{From: ids[0], To: ids[1], Label: 1},
	}
	if err := st.MergeEdges(edges); err != nil {
		t.Fatalf("MergeEdges error: %v", err)
	}

	all, err := st.MatchEdges(nil, nil, nil)
	if err != nil {
		t.Fatalf("MatchEdges(all) error: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 edges after dedup merge, got %d", len(all))
	}
}

func TestDetachDelete_RemovesNodesAndEdges(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3)

	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[2], Label: 2})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[2], Label: 3})

	if err := st.DetachDelete([]Id{ids[0]}); err != nil {
		t.Fatalf("DetachDelete error: %v", err)
	}

	if _, err := st.MatchNodeById(ids[0]); err == nil {
		t.Fatalf("expected deleted node lookup to fail")
	}

	nodes, err := st.MatchNodes(nil, nil)
	if err != nil {
		t.Fatalf("MatchNodes(all) error: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes after detach delete, got %d", len(nodes))
	}

	edges, err := st.MatchEdges(nil, nil, nil)
	if err != nil {
		t.Fatalf("MatchEdges(all) error: %v", err)
	}
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge after detach delete, got %d", len(edges))
	}
	if edges[0].From != ids[1] || edges[0].To != ids[2] {
		t.Fatalf("unexpected remaining edge: %+v", edges[0])
	}
}

func TestDetachDelete_SkipsMissingNodeIDs(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2)

	if err := st.DetachDelete([]Id{ids[0], 999}); err == nil {
		t.Fatalf("expected error when deleting missing node id")
	}
}

func TestDeleteEdges_RemovesOnlySpecified(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3)

	edge1, _ := st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	edge2, _ := st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[2], Label: 2})
	edge3, _ := st.AddEdgeRecord(EdgeRecord{From: ids[2], To: ids[0], Label: 3})

	if err := st.DeleteEdges([]Id{edge1, edge3}); err != nil {
		t.Fatalf("DeleteEdges error: %v", err)
	}

	edges, err := st.MatchEdges(nil, nil, nil)
	if err != nil {
		t.Fatalf("MatchEdges(all) error: %v", err)
	}
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge after delete, got %d", len(edges))
	}
	if edges[0].Id != edge2 {
		t.Fatalf("expected remaining edge id %d, got %d", edge2, edges[0].Id)
	}
	if edge1 == 0 || edge2 == 0 || edge3 == 0 {
		t.Fatalf("expected non-zero edge CIds")
	}
}

func TestDeleteEdges_SkipsMissingIDs(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2)

	edgeID, err := st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	if err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}

	if err := st.DeleteEdges([]Id{edgeID, 999}); err == nil {
		t.Fatalf("expected error when deleting missing edge id")
	}
}

func TestMatchById_NodeAndEdge(t *testing.T) {
	st := newTestStorage(t)

	nodeCid, err := st.AddNodeRecord(NodeRecord[string]{Label: 9, Value: "node"})
	if err != nil {
		t.Fatalf("AddNodeRecord error: %v", err)
	}
	node2, err := st.AddNodeRecord(NodeRecord[string]{Label: 8, Value: "node2"})
	if err != nil {
		t.Fatalf("AddNodeRecord error: %v", err)
	}
	nr, err := st.MatchNodeById(nodeCid)
	if err != nil {
		t.Fatalf("MatchNodeById error: %v", err)
	}
	if nr.Id != nodeCid || nr.Label != 9 || nr.Value != "node" {
		t.Fatalf("unexpected node record: %+v", nr)
	}

	edgeCid, err := st.AddEdgeRecord(EdgeRecord{From: nodeCid, To: node2, Label: 4})
	if err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}
	er, err := st.MatchEdgeById(edgeCid)
	if err != nil {
		t.Fatalf("MatchEdgeById error: %v", err)
	}
	if er == nil {
		t.Fatalf("expected edge record, got nil")
	}
	if er.Id != edgeCid || er.From != nodeCid || er.To != node2 || er.Label != 4 {
		t.Fatalf("unexpected edge record: %+v", er)
	}
	if nodeCid == 0 || edgeCid == 0 {
		t.Fatalf("expected non-zero CIds")
	}
}

func TestMergeAndDelete(t *testing.T) {
	st := newTestStorage(t)

	nodes := seedNodes(t, st, 1, 2, 3, 4)

	_, _ = st.AddEdgeRecord(EdgeRecord{From: nodes[0], To: nodes[1], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: nodes[1], To: nodes[2], Label: 2})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: nodes[2], To: nodes[0], Label: 3})

	if err := st.DetachDelete(nil); err != nil {
		t.Fatalf("DetachDelete(empty) error: %v", err)
	}

	remainingNodes, err := st.MatchNodes(nil, nil)
	if err != nil {
		t.Fatalf("MatchNodes error: %v", err)
	}
	if len(remainingNodes) != 4 {
		t.Fatalf("expected 4 nodes after no-op delete, got %d", len(remainingNodes))
	}

	remainingEdges, err := st.MatchEdges(nil, nil, nil)
	if err != nil {
		t.Fatalf("MatchEdges error: %v", err)
	}
	if len(remainingEdges) != 3 {
		t.Fatalf("expected 3 edges after no-op delete, got %d", len(remainingEdges))
	}

	cid, err := st.AddEdgeRecord(EdgeRecord{From: nodes[3], To: nodes[0], Label: 5})
	if err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}
	if err := st.DeleteEdges([]Id{cid}); err != nil {
		t.Fatalf("DeleteEdges error: %v", err)
	}
	edgesAfterDelete, err := st.MatchEdges(nil, nil, nil)
	if err != nil {
		t.Fatalf("MatchEdges error: %v", err)
	}
	if len(edgesAfterDelete) != 3 {
		t.Fatalf("expected 3 edges after DeleteEdges, got %d", len(edgesAfterDelete))
	}
	if cid == 0 {
		t.Fatalf("expected non-zero edge CId")
	}
}

func TestDeleteEdges_Empty(t *testing.T) {
	st := newTestStorage(t)

	if err := st.DeleteEdges(nil); err != nil {
		t.Fatalf("DeleteEdges(empty) error: %v", err)
	}
}

func TestNeighbours(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3)

	if _, err := st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1}); err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}
	if _, err := st.AddEdgeRecord(EdgeRecord{From: ids[2], To: ids[0], Label: 2}); err != nil {
		t.Fatalf("AddEdgeRecord error: %v", err)
	}

	n1, err := st.MatchNodeById(ids[0])
	if err != nil {
		t.Fatalf("MatchNodeById error: %v", err)
	}

	neighbors, err := st.OutNeighbours(n1)
	if err != nil {
		t.Fatalf("Neighbnours error: %v", err)
	}
	if len(neighbors) != 1 {
		t.Fatalf("expected 1 outgoing neighbor, got %d", len(neighbors))
	}
	for edge, node := range neighbors {
		if edge.From != ids[0] || edge.To != ids[1] {
			t.Fatalf("unexpected edge: %+v", edge)
		}
		if node.Id != ids[1] {
			t.Fatalf("unexpected neighbor node: %+v", node)
		}
	}
}

func TestDepthFirstSearch_VisitAll(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3, 4)

	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[2], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[3], Label: 1})

	start, _ := st.MatchNodeById(ids[0])

	visited := make(map[Id]bool)
	err := st.DepthFirstSearch(start, func(n *NodeRecord[string]) error {
		visited[n.Id] = true
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("DepthFirstSearch error: %v", err)
	}

	if len(visited) != 4 {
		t.Fatalf("expected 4 visited nodes, got %d", len(visited))
	}
	for _, id := range ids {
		if _, ok := visited[id]; !ok {
			t.Fatalf("missing visited node %d", id)
		}
	}
}

func TestDepthFirstSearch_Stop(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2)
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})

	start, _ := st.MatchNodeById(ids[0])

	visited := make(map[Id]bool)
	err := st.DepthFirstSearch(start, func(n *NodeRecord[string]) error {
		visited[n.Id] = true
		return nil
	}, func(n *NodeRecord[string]) bool {
		return n.Id == ids[0]
	})
	if err != nil {
		t.Fatalf("DepthFirstSearch error: %v", err)
	}
	if len(visited) != 1 {
		t.Fatalf("expected early stop after start, got %d visited", len(visited))
	}
}

func TestBreathFirstSearch_VisitAll(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2, 3, 4)

	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[2], Label: 1})
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[3], Label: 1})

	start, _ := st.MatchNodeById(ids[0])

	visited := make(map[Id]bool)
	err := st.BreadthFirstSearch(start, func(n *NodeRecord[string]) error {
		visited[n.Id] = true
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("BreathFirstSearch error: %v", err)
	}

	if len(visited) != 4 {
		t.Fatalf("expected 4 visited nodes, got %d", len(visited))
	}
	for _, id := range ids {
		if _, ok := visited[id]; !ok {
			t.Fatalf("missing visited node %d", id)
		}
	}
}

func TestBreathFirstSearch_Stop(t *testing.T) {
	st := newTestStorage(t)
	ids := seedNodes(t, st, 1, 2)
	_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})

	start, _ := st.MatchNodeById(ids[0])

	visited := make(map[Id]bool)
	err := st.BreadthFirstSearch(start, func(n *NodeRecord[string]) error {
		visited[n.Id] = true
		return nil
	}, func(n *NodeRecord[string]) bool {
		return n.Id == ids[0]
	})
	if err != nil {
		t.Fatalf("BreathFirstSearch error: %v", err)
	}
	if len(visited) != 1 {
		t.Fatalf("expected early stop after start, got %d visited", len(visited))
	}
}
*/
