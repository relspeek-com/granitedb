package indexedStore

import (
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"

	collection "github.com/relspeek-com/granitedb-indexes"
)

func TestCompositeLookupReadsLegacyLookupKeyFiles(t *testing.T) {
	for _, consolidated := range []bool{false, true} {
		t.Run(fmt.Sprintf("consolidated=%v", consolidated), func(t *testing.T) {
			dir := t.TempDir()
			s, err := New(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.registerNodeLabel("Person", query.TypeString); err != nil {
				t.Fatal(err)
			}
			if err := s.registerEdgeLabel("LINK"); err != nil {
				t.Fatal(err)
			}
			nodeSpec, _, _ := s.nodeLabelSpec("Person")
			edgeSpec, _, _ := s.edgeLabelSpec("LINK")

			// Write the old four-/five-column formats, using collection IDs
			// distinct from graph IDs. The old lookupKey is always the last field.
			nodesConf := nodeConf[string]("NodeString", filepath.Join(dir, "NodeString.bin"))
			nodesConf.FieldsNaming = append(nodesConf.FieldsNaming, "lookupKey")
			nodesConf.Fields = append(nodesConf.Fields, collection.FieldConf[string]{})
			nodesConf.Indexes = [][]collection.IndexerConf{{
				collection.FullmatchIndexConf[store.NodeID]{Name: "id"},
				collection.FullmatchIndexConf[Label]{Name: "label"},
				collection.FullmatchIndexConf[string]{Name: "value"},
				collection.FullmatchIndexConf[string]{Name: "lookupKey"},
			}}
			nodes := collection.NewRamCollection(nodesConf)
			edges := collection.NewRamCollection(collection.RamCollectionConf{
				SchemaConf: collection.SchemaConf{
					Name: "Edge", FieldsNaming: []string{"id", "fromId", "toId", "label", "lookupKey"},
					Fields: []collection.FielderConf{
						collection.FieldConf[store.EdgeID]{}, collection.FieldConf[store.NodeID]{},
						collection.FieldConf[store.NodeID]{}, collection.FieldConf[Label]{}, collection.FieldConf[string]{},
					},
					Indexes: [][]collection.IndexerConf{{
						collection.FullmatchIndexConf[store.EdgeID]{Name: "id"},
						collection.FullmatchIndexConf[Label]{Name: "label"},
						collection.FullmatchIndexConf[store.NodeID]{Name: "fromId"},
						collection.FullmatchIndexConf[store.NodeID]{Name: "toId"},
						collection.FullmatchIndexConf[string]{Name: "lookupKey"},
					}},
				},
				CommitFile: filepath.Join(dir, "Edge.bin"),
			})
			if nodes == nil || edges == nil {
				t.Fatal("initialize legacy collections")
			}
			for i, value := range []string{"alice", "bob"} {
				id := store.NodeID(10 + i*10)
				key := append(binary.BigEndian.AppendUint16(nil, nodeSpec.labelKey), value...)
				if _, err := nodes.AddRecord(collection.RecordConf{Cols: []collection.FielderConf{
					collection.FieldConf[store.NodeID]{Value: id}, collection.FieldConf[Label]{Value: nodeSpec.labelKey},
					collection.FieldConf[string]{Value: value}, collection.FieldConf[string]{Value: string(key)},
				}}); err != nil {
					t.Fatal(err)
				}
				if err := s.putIdType(idTypeFromValues(id, query.TypeString)); err != nil {
					t.Fatal(err)
				}
			}
			key := binary.BigEndian.AppendUint64(nil, 10)
			key = binary.BigEndian.AppendUint64(key, 20)
			key = binary.BigEndian.AppendUint16(key, edgeSpec.labelKey)
			if _, err := edges.AddRecord(collection.RecordConf{Cols: []collection.FielderConf{
				collection.FieldConf[store.EdgeID]{Value: 70}, collection.FieldConf[store.NodeID]{Value: 10},
				collection.FieldConf[store.NodeID]{Value: 20}, collection.FieldConf[Label]{Value: edgeSpec.labelKey},
				collection.FieldConf[string]{Value: string(key)},
			}}); err != nil {
				t.Fatal(err)
			}
			for name, value := range map[query.Label]uint64{"lastNodeId": 21, "lastEdgeId": 71} {
				if err := s.putCounter(name, value); err != nil {
					t.Fatal(err)
				}
			}
			for _, commit := range []func() error{nodes.Commit, edges.Commit, s.commit} {
				if err := commit(); err != nil {
					t.Fatal(err)
				}
			}
			if consolidated {
				for _, col := range []collection.Collection{nodes, edges} {
					if err := col.Consolidate(); err != nil {
						t.Fatal(err)
					}
				}
			}

			reopened, err := New(dir)
			if err != nil {
				t.Fatal(err)
			}
			node, found, err := reopened.LookupNode("Person", query.Val("alice"))
			if err != nil || !found || node.ID != 10 {
				t.Fatalf("legacy node: node=%+v found=%v err=%v", node, found, err)
			}
			edge, found, err := reopened.LookupEdge("LINK", 10, 20)
			if err != nil || !found || edge.ID != 70 {
				t.Fatalf("legacy edge: edge=%+v found=%v err=%v", edge, found, err)
			}
			w, err := reopened.Write()
			if err != nil {
				t.Fatal(err)
			}
			defer w.Rollback()
			ids, _, err := w.AddNodes(store.NodeInput{Label: "Person", Value: query.Val("carol")})
			if err != nil || len(ids) != 1 || ids[0] != 21 {
				t.Fatalf("append node: ids=%v err=%v", ids, err)
			}
			if _, _, err := w.AddEdges(store.EdgeInput{Label: "LINK", From: 20, To: ids[0]}); err != nil {
				t.Fatal(err)
			}
			if err := w.Commit(); err != nil {
				t.Fatal(err)
			}
			reopened, err = New(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []struct{ id, from, to uint64 }{{70, 10, 20}, {71, 20, 21}} {
				edge, found, err := reopened.LookupEdge("LINK", want.from, want.to)
				if err != nil || !found || edge.ID != want.id {
					t.Fatalf("mixed-format edge: edge=%+v found=%v err=%v", edge, found, err)
				}
			}
		})
	}
}

func TestCompositeLookupIndexesSurviveReopen(t *testing.T) {
	t.Run("direct", func(t *testing.T) { testCompositeLookupIndexesSurviveReopen(t, false) })
	t.Run("write guard", func(t *testing.T) { testCompositeLookupIndexesSurviveReopen(t, true) })
}

func testCompositeLookupIndexesSurviveReopen(t *testing.T, buffered bool) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	inputs := []store.NodeInput{
		{Label: "Text", Value: query.Val("a\x00b")},
		{Label: "OtherText", Value: query.Val("a\x00b")},
		{Label: "Integer", Value: query.Val(int64(-42))},
		{Label: "Float", Value: query.Val(1.5)},
		{Label: "Boolean", Value: query.Val(true)},
	}
	for _, input := range inputs {
		if err := s.registerNodeLabel(input.Label, input.Value.Type()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.registerEdgeLabel("LINK"); err != nil {
		t.Fatal(err)
	}
	addNodes, addEdges, commit := s.addNodes, s.addEdges, s.commit
	if buffered {
		w, err := s.Write()
		if err != nil {
			t.Fatal(err)
		}
		defer w.Rollback()
		addNodes, addEdges, commit = w.AddNodes, w.AddEdges, w.Commit
	}
	nodeIDs, _, err := addNodes(inputs...)
	if err != nil {
		t.Fatal(err)
	}
	edgeIDs, _, err := addEdges(store.EdgeInput{Label: "LINK", From: nodeIDs[0], To: nodeIDs[1]})
	if err != nil {
		t.Fatal(err)
	}
	if err := commit(); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, s *IndexedStore) {
		t.Helper()
		for i, input := range inputs {
			node, found, err := s.LookupNode(input.Label, input.Value)
			if err != nil || !found || node.ID != nodeIDs[i] {
				t.Fatalf("LookupNode(%q): node=%+v found=%v err=%v", input.Label, node, found, err)
			}
			spec, ok, err := s.nodeLabelSpec(input.Label)
			if err != nil || !ok {
				t.Fatalf("node label %q: found=%v err=%v", input.Label, ok, err)
			}
			var filter collection.FilterArgument
			switch value := input.Value.(type) {
			case query.Lit[string]:
				filter = nodeFilterArgumentForNode(spec.labelKey, value.V, 2)
			case query.Lit[int64]:
				filter = nodeFilterArgumentForNode(spec.labelKey, value.V, 2)
			case query.Lit[float64]:
				filter = nodeFilterArgumentForNode(spec.labelKey, value.V, 2)
			case query.Lit[bool]:
				filter = nodeFilterArgumentForNode(spec.labelKey, value.V, 2)
			}
			col, err := s.nodeCollectionForValue(input.Value)
			if err != nil {
				t.Fatal(err)
			}
			assertCompositeLookupRecord(t, col, filter, nodeIDs[i], 3)
		}
		spec, ok, err := s.edgeLabelSpec("LINK")
		if err != nil || !ok {
			t.Fatalf("edge label: found=%v err=%v", ok, err)
		}
		assertCompositeLookupRecord(t, s.edges, edgeFilterArgumentForEdge(nodeIDs[0], nodeIDs[1], spec.labelKey, 2), edgeIDs[0], 4)
		edge, found, err := s.LookupEdge("LINK", nodeIDs[0], nodeIDs[1])
		if err != nil || !found || edge.ID != edgeIDs[0] {
			t.Fatalf("LookupEdge: edge=%+v found=%v err=%v", edge, found, err)
		}
	}
	t.Run("before reopen", func(t *testing.T) { check(t, s) })
	reopened, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("after reopen", func(t *testing.T) { check(t, reopened) })
}

func TestNodeCompositeLookupReadWriteAndDedup(t *testing.T) {
	cases := []struct {
		name  string
		value query.Value
		other query.Value
	}{
		{name: "string", value: query.Val("a\x00b"), other: query.Val("a")},
		{name: "int64", value: query.Val(int64(-42)), other: query.Val(int64(42))},
		{name: "float64", value: query.Val(-1.5), other: query.Val(1.5)},
		{name: "bool", value: query.Val(false), other: query.Val(true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestIndexedStore(t)
			for _, label := range []string{"Value", "Other"} {
				if err := s.registerNodeLabel(label, tc.value.Type()); err != nil {
					t.Fatal(err)
				}
			}
			input := store.NodeInput{Label: "Value", Value: tc.value}
			ids, _, err := s.addNodes(input, store.NodeInput{Label: "Other", Value: tc.value})
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Read()
			if err != nil {
				t.Fatal(err)
			}
			func() {
				defer r.Close()
				for i, label := range []string{"Value", "Other"} {
					node, found, err := r.LookupNode(label, tc.value)
					if err != nil || !found || node.ID != ids[i] {
						t.Fatalf("LookupNode(%q): node=%+v found=%v err=%v", label, node, found, err)
					}
				}
				if _, found, err := r.LookupNode("Value", tc.other); err != nil || found {
					t.Fatalf("missing node: found=%v err=%v", found, err)
				}
			}()
			w, err := s.Write()
			if err != nil {
				t.Fatal(err)
			}
			defer w.Rollback()
			node, found, err := w.LookupNode(input.Label, input.Value)
			if err != nil || !found || node.ID != ids[0] {
				t.Fatalf("write lookup: node=%+v found=%v err=%v", node, found, err)
			}
			added, count, err := w.AddNodes(input, input)
			if err != nil || count != 0 || len(added) != 2 || added[0] != ids[0] || added[1] != ids[0] {
				t.Fatalf("duplicate insert: ids=%v count=%d err=%v", added, count, err)
			}
			if _, err := w.DeleteNodes(ids[0]); err != nil {
				t.Fatal(err)
			}
			if _, found, err := w.LookupNode(input.Label, input.Value); err != nil || found {
				t.Fatalf("deleted node: found=%v err=%v", found, err)
			}
			added, count, err = w.AddNodes(input)
			if err != nil || count != 1 || len(added) != 1 || added[0] == ids[0] {
				t.Fatalf("reinsert: ids=%v count=%d err=%v", added, count, err)
			}
			node, found, err = w.LookupNode(input.Label, input.Value)
			if err != nil || !found || node.ID != added[0] {
				t.Fatalf("buffered lookup: node=%+v found=%v err=%v", node, found, err)
			}
		})
	}
}

func TestNodeCompositeLookupFloatEquality(t *testing.T) {
	s := newTestIndexedStore(t)
	if err := s.registerNodeLabel("Float", query.TypeFloat64); err != nil {
		t.Fatal(err)
	}
	negativeZero := math.Copysign(0, -1)
	ids, _, err := s.addNodes(
		store.NodeInput{Label: "Float", Value: query.Val(negativeZero)},
		store.NodeInput{Label: "Float", Value: query.Val(math.NaN())},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, zero := range []float64{0, negativeZero} {
		node, found, err := s.LookupNode("Float", query.Val(zero))
		if err != nil || !found || node.ID != ids[0] {
			t.Fatalf("zero lookup: node=%+v found=%v err=%v", node, found, err)
		}
	}
	if _, found, err := s.LookupNode("Float", query.Val(math.NaN())); err != nil || found {
		t.Fatalf("NaN lookup: found=%v err=%v", found, err)
	}
}

func TestNodeCompositeLookupRejectsDuplicateRecords(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)
	input := store.NodeInput{Label: "Person", Value: query.Val("alice")}
	if _, _, err := s.addNodes(input, input, input); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LookupNode(input.Label, input.Value); err == nil {
		t.Fatal("expected duplicate records to be reported")
	}
}

func TestEdgeCompositeLookupReadWriteAndDedup(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)
	if err := s.registerEdgeLabel("LIKES"); err != nil {
		t.Fatal(err)
	}
	nodes, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
		store.NodeInput{Label: "Person", Value: query.Val("carol")},
	)
	if err != nil {
		t.Fatal(err)
	}
	inputs := []store.EdgeInput{
		{Label: "KNOWS", From: nodes[0], To: nodes[1]},
		{Label: "LIKES", From: nodes[0], To: nodes[1]},
		{Label: "KNOWS", From: nodes[1], To: nodes[0]},
		{Label: "KNOWS", From: nodes[0], To: nodes[2]},
		{Label: "KNOWS", From: nodes[2], To: nodes[1]},
	}
	ids, _, err := s.addEdges(inputs...)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer r.Close()
		for i, input := range inputs {
			edge, found, err := r.LookupEdge(input.Label, input.From, input.To)
			if err != nil || !found || edge.ID != ids[i] || edge.From.ID != input.From || edge.To.ID != input.To || edge.Label != input.Label {
				t.Fatalf("lookup %+v: edge=%+v found=%v err=%v", input, edge, found, err)
			}
		}
		if _, found, err := r.LookupEdge("KNOWS", nodes[1], nodes[2]); err != nil || found {
			t.Fatalf("missing edge: found=%v err=%v", found, err)
		}
	}()
	w, err := s.Write()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Rollback()
	input := inputs[0]
	edge, found, err := w.LookupEdge(input.Label, input.From, input.To)
	if err != nil || !found || edge.ID != ids[0] {
		t.Fatalf("write lookup: edge=%+v found=%v err=%v", edge, found, err)
	}
	added, count, err := w.AddEdges(input, input)
	if err != nil || count != 0 || len(added) != 2 || added[0] != ids[0] || added[1] != ids[0] {
		t.Fatalf("duplicate insert: ids=%v count=%d err=%v", added, count, err)
	}
	if _, err := w.DeleteEdges(ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, found, err := w.LookupEdge(input.Label, input.From, input.To); err != nil || found {
		t.Fatalf("deleted edge: found=%v err=%v", found, err)
	}
	added, count, err = w.AddEdges(input)
	if err != nil || count != 1 || len(added) != 1 || added[0] == ids[0] {
		t.Fatalf("reinsert: ids=%v count=%d err=%v", added, count, err)
	}
	edge, found, err = w.LookupEdge(input.Label, input.From, input.To)
	if err != nil || !found || edge.ID != added[0] {
		t.Fatalf("buffered lookup: edge=%+v found=%v err=%v", edge, found, err)
	}
	if err := w.Rollback(); err != nil {
		t.Fatal(err)
	}
	edge, found, err = s.LookupEdge(input.Label, input.From, input.To)
	if err != nil || !found || edge.ID != ids[0] {
		t.Fatalf("lookup after rollback: edge=%+v found=%v err=%v", edge, found, err)
	}
}

func TestEdgeCompositeLookupRejectsDuplicateRecords(t *testing.T) {
	s := newTestIndexedStore(t)
	registerIndexedTestSchema(t, s)
	nodes, _, err := s.addNodes(
		store.NodeInput{Label: "Person", Value: query.Val("alice")},
		store.NodeInput{Label: "Person", Value: query.Val("bob")},
	)
	if err != nil {
		t.Fatal(err)
	}
	input := store.EdgeInput{Label: "KNOWS", From: nodes[0], To: nodes[1]}
	if _, _, err := s.addEdges(input, input, input); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LookupEdge(input.Label, input.From, input.To); err == nil {
		t.Fatal("expected duplicate records to be reported")
	}
}

func TestEdgeCompositeLookupWideTuple(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.registerNodeLabel("Integer", query.TypeInt64); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= 256; i++ {
		if err := s.registerEdgeLabel(query.Label(fmt.Sprintf("Edge%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	spec, found, err := s.edgeLabelSpec("Edge256")
	if err != nil || !found || spec.labelKey != 256 {
		t.Fatalf("edge label: spec=%+v found=%v err=%v", spec, found, err)
	}
	w, err := s.Write()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Rollback()
	if err := w.(store.IDWriteStoreGuard).AddNodesWithIDs([]store.NodeID{1_000_000, 20_000_000},
		store.NodeInput{Label: "Integer", Value: query.Val(int64(-42))},
		store.NodeInput{Label: "Integer", Value: query.Val(int64(math.MaxInt64))},
	); err != nil {
		t.Fatal(err)
	}
	ids, _, err := w.AddEdges(store.EdgeInput{Label: "Edge256", From: 1_000_000, To: 20_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	edge, found, err := reopened.LookupEdge("Edge256", 1_000_000, 20_000_000)
	if err != nil || !found || edge.ID != ids[0] {
		t.Fatalf("wide tuple: edge=%+v found=%v err=%v", edge, found, err)
	}
	if _, found, err := reopened.LookupEdge("Edge256", 20_000_000, 1_000_000); err != nil || found {
		t.Fatalf("reversed tuple: found=%v err=%v", found, err)
	}
}

func assertCompositeLookupRecord(t *testing.T, col collection.Collection, filter collection.FilterArgument, wantID uint64, wantCols int) {
	t.Helper()
	rows, err := col.Filter(filter)
	if err != nil {
		t.Fatal(err)
	}
	records, err := rows.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	if got := records[0].Cols[0].(collection.FieldConf[uint64]).Value; got != wantID {
		t.Fatalf("got ID %d, want %d", got, wantID)
	}
	if got := len(records[0].Cols); got != wantCols {
		t.Fatalf("got %d columns, want %d without a lookupKey column", got, wantCols)
	}
}
