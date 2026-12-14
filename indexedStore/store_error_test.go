package indexedStore

/*
import (
	collection "github.com/relspeek-com/granitedb-indexes"
	cerrors "github.com/relspeek-com/granitedb-indexes/errors"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/DanielSvub/stream"
)

type fakeProducer struct {
	records    []collection.RecordConf
	collectErr error
	closed     bool
}

func (p *fakeProducer) Closed() bool {
	return p.closed
}

func (p *fakeProducer) Close() {
	p.closed = true
}

func (p *fakeProducer) Read(dst []collection.RecordConf) (int, error) {
	if p.collectErr != nil {
		return 0, p.collectErr
	}
	if len(p.records) == 0 {
		return 0, io.EOF
	}
	n := copy(dst, p.records)
	p.records = p.records[n:]
	return n, nil
}

func (p *fakeProducer) Collect() ([]collection.RecordConf, error) {
	if p.collectErr != nil {
		return nil, p.collectErr
	}
	return p.records, nil
}

func (p *fakeProducer) ForEach(fn func(collection.RecordConf) error) error {
	if p.collectErr != nil {
		return p.collectErr
	}
	for _, rec := range p.records {
		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

func (p *fakeProducer) Get() (collection.RecordConf, bool, error) {
	if p.collectErr != nil {
		return collection.RecordConf{}, false, p.collectErr
	}
	if len(p.records) == 0 {
		return collection.RecordConf{}, false, nil
	}
	rec := p.records[0]
	p.records = p.records[1:]
	return rec, true, nil
}

func (p *fakeProducer) Pipe(c stream.Consumer[collection.RecordConf]) stream.Consumer[collection.RecordConf] {
	_ = c.SetSource(p)
	return c
}

type filterResponse struct {
	producer stream.Producer[collection.RecordConf]
	err      error
}

type fakeCollection struct {
	filterResponses []filterResponse
	addErrs         []error
	deleteErrs      []error
	deinterpretErrs []error
	deinterpretRecs []collection.RecordConf
	rows            map[collection.CId][]any
}

func (f *fakeCollection) Serialize() any {
	return nil
}

func (f *fakeCollection) Filter(collection.FilterArgument) (stream.Producer[collection.RecordConf], error) {
	if len(f.filterResponses) == 0 {
		return &fakeProducer{}, nil
	}
	resp := f.filterResponses[0]
	f.filterResponses = f.filterResponses[1:]
	if resp.producer == nil {
		resp.producer = &fakeProducer{}
	}
	return resp.producer, resp.err
}

func (f *fakeCollection) AddRecord(collection.RecordConf) (collection.CId, error) {
	if err := nextErr(&f.addErrs); err != nil {
		return 0, err
	}
	return 1, nil
}

func (f *fakeCollection) DeleteRecord(collection.RecordConf) error {
	return nextErr(&f.deleteErrs)
}

func (f *fakeCollection) DeleteByFilter(collection.FilterArgument) error {
	return nil
}

func (f *fakeCollection) EditRecord(collection.RecordConf) error {
	return nil
}

func (f *fakeCollection) Commit() error {
	return nil
}

func (f *fakeCollection) Consolidate() error {
	return nil
}

func (f *fakeCollection) MatchId(id collection.CId) (collection.RecordConf, error) {
	if f.rows == nil {
		f.rows = make(map[collection.CId][]any)
	}
	row, ok := f.rows[id]
	if !ok {
		return collection.RecordConf{}, cerrors.NewNotFoundError(f, cerrors.LevelWarning, "missing")
	}

	if err := nextErr(&f.deinterpretErrs); err != nil {
		return collection.RecordConf{}, err
	}
	if len(f.deinterpretRecs) > 0 {
		rec := f.deinterpretRecs[0]
		f.deinterpretRecs = f.deinterpretRecs[1:]
		rec.Id = id
		return rec, nil
	}

	switch len(row) {
	case 2:
		label, ok := row[0].(Label)
		if !ok {
			return collection.RecordConf{
				Cols: []collection.FielderConf{
					collection.FieldConf[string]{Value: "bad"},
					collection.FieldConf[string]{Value: "bad"},
				},
			}, nil
		}

		switch value := row[1].(type) {
		case string:
			return collection.RecordConf{
				Id: id,
				Cols: []collection.FielderConf{
					collection.FieldConf[Label]{Value: label},
					collection.FieldConf[string]{Value: value},
				},
			}, nil
		case int:
			return collection.RecordConf{
				Id: id,
				Cols: []collection.FielderConf{
					collection.FieldConf[Label]{Value: label},
					collection.FieldConf[int]{Value: value},
				},
			}, nil
		default:
			return collection.RecordConf{}, errors.New("unsupported fake node row")
		}
	case 3:
		out := collection.RecordConf{Id: id, Cols: make([]collection.FielderConf, 3)}
		switch v := row[0].(type) {
		case Id:
			out.Cols[0] = collection.FieldConf[Id]{Value: v}
		default:
			out.Cols[0] = collection.FieldConf[string]{Value: "bad"}
		}
		switch v := row[1].(type) {
		case Id:
			out.Cols[1] = collection.FieldConf[Id]{Value: v}
		default:
			out.Cols[1] = collection.FieldConf[string]{Value: "bad"}
		}
		switch v := row[2].(type) {
		case Label:
			out.Cols[2] = collection.FieldConf[Label]{Value: v}
		default:
			out.Cols[2] = collection.FieldConf[string]{Value: "bad"}
		}
		return out, nil
	default:
		return collection.RecordConf{}, errors.New("unsupported fake row")
	}
}

func nextErr(errs *[]error) error {
	if len(*errs) == 0 {
		return nil
	}
	err := (*errs)[0]
	*errs = (*errs)[1:]
	return err
}

func nodeRecordConf(id Id, label Label, value string) collection.RecordConf {
	return collection.RecordConf{
		Id: collection.CId(id),
		Cols: []collection.FielderConf{
			collection.FieldConf[Label]{Value: label},
			collection.FieldConf[string]{Value: value},
		},
	}
}

func edgeRecordConf(id Id, from Id, to Id, label Label) collection.RecordConf {
	return collection.RecordConf{
		Id: collection.CId(id),
		Cols: []collection.FielderConf{
			collection.FieldConf[Id]{Value: from},
			collection.FieldConf[Id]{Value: to},
			collection.FieldConf[Label]{Value: label},
		},
	}
}

func TestNewStorage_ErrorsOnBadCommitFiles(t *testing.T) {
	t.Run("NodeCommitFileInvalid", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "Node.bin"), 0o755); err != nil {
			t.Fatalf("mkdir Node.bin: %v", err)
		}
		st, err := NewStorage[string](dir)
		if err == nil {
			t.Fatalf("expected error, got nil")
		}
		if st != nil {
			t.Fatalf("expected nil storage on error")
		}
	})

	t.Run("EdgeCommitFileInvalid", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "Edge.bin"), 0o755); err != nil {
			t.Fatalf("mkdir Edge.bin: %v", err)
		}
		st, err := NewStorage[string](dir)
		if err == nil {
			t.Fatalf("expected error, got nil")
		}
		if st != nil {
			t.Fatalf("expected nil storage on error")
		}
	})
}

func TestStorage_Wrappers(t *testing.T) {
	st := newTestStorage(t)
	if st.Nodes() == nil {
		t.Fatalf("expected Nodes() to return collection")
	}
	if st.Edges() == nil {
		t.Fatalf("expected Edges() to return collection")
	}
	node1, err := st.AddNode(InputNode[string]{Label: 1, Value: "x"})
	if err != nil {
		t.Fatalf("AddNode error: %v", err)
	}
	node2, err := st.AddNode(InputNode[string]{Label: 2, Value: "y"})
	if err != nil {
		t.Fatalf("AddNode error: %v", err)
	}
	if _, err := st.AddEdge(InputEdge{From: node1, To: node2, Label: 3}); err != nil {
		t.Fatalf("AddEdge error: %v", err)
	}
}

func TestAddNodeRecord_Errors(t *testing.T) {
	t.Run("FilterError", func(t *testing.T) {
		nodes := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.AddNodeRecord(NodeRecord[string]{Label: 1, Value: "a"}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("CollectError", func(t *testing.T) {
		nodes := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{collectErr: errors.New("collect error")}}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.AddNodeRecord(NodeRecord[string]{Label: 1, Value: "a"}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("AddRecordError", func(t *testing.T) {
		nodes := &fakeCollection{addErrs: []error{errors.New("add error")}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.AddNodeRecord(NodeRecord[string]{Label: 1, Value: "a"}); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestAddEdgeRecord_ErrorsAndPanics(t *testing.T) {
	t.Run("FilterError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("CollectError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{collectErr: errors.New("collect error")}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("FromNodeDecodeError", func(t *testing.T) {
		nodes := &fakeCollection{
			rows:            map[collection.CId][]any{1: {Label(1), "x"}},
			deinterpretErrs: []error{errors.New("decode error")},
		}
		edges := &fakeCollection{}
		st := &Storage[string]{nodes: nodes, edges: edges}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("ToNodeDecodeError", func(t *testing.T) {
		nodes := &fakeCollection{
			rows: map[collection.CId][]any{
				1: {Label(1), "x"},
				2: {Label(2), "y"},
			},
			deinterpretErrs: []error{nil, errors.New("decode error")},
		}
		edges := &fakeCollection{}
		st := &Storage[string]{nodes: nodes, edges: edges}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("MissingFromNode", func(t *testing.T) {
		st := &Storage[string]{nodes: &fakeCollection{}, edges: &fakeCollection{}}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("MissingToNode", func(t *testing.T) {
		st := &Storage[string]{
			nodes: &fakeCollection{
				rows: map[collection.CId][]any{
					1: {Label(1), "x"},
				},
			},
			edges: &fakeCollection{},
		}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("AddRecordError", func(t *testing.T) {
		st := &Storage[string]{
			nodes: &fakeCollection{
				rows: map[collection.CId][]any{
					1: {Label(1), "x"},
					2: {Label(2), "y"},
				},
			},
			edges: &fakeCollection{addErrs: []error{errors.New("add error")}},
		}
		if _, err := st.AddEdgeRecord(EdgeRecord{From: 1, To: 2, Label: 3}); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestMatchNodes_Errors(t *testing.T) {
	t.Run("FilterError", func(t *testing.T) {
		nodes := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodes(nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("CollectError", func(t *testing.T) {
		nodes := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{collectErr: errors.New("collect error")}}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodes(nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidLabelType", func(t *testing.T) {
		bad := collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[string]{Value: "bad"},
			collection.FieldConf[string]{Value: "v"},
		}}
		nodes := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{bad}}}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodes(nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidValueType", func(t *testing.T) {
		bad := collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[Label]{Value: Label(1)},
			collection.FieldConf[int]{Value: 1},
		}}
		nodes := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{bad}}}}}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodes(nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestMatchNodeById_Errors(t *testing.T) {
	t.Run("DeinterpretError", func(t *testing.T) {
		nodes := &fakeCollection{
			rows:            map[collection.CId][]any{1: {Label(1), "x"}},
			deinterpretErrs: []error{errors.New("decode error")},
		}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodeById(1); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidLabelType", func(t *testing.T) {
		nodes := &fakeCollection{
			rows: map[collection.CId][]any{1: {Label(1), "x"}},
			deinterpretRecs: []collection.RecordConf{{
				Cols: []collection.FielderConf{
					collection.FieldConf[string]{Value: "bad"},
					collection.FieldConf[string]{Value: "x"},
				},
			}},
		}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodeById(1); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidValueType", func(t *testing.T) {
		nodes := &fakeCollection{
			rows: map[collection.CId][]any{1: {Label(1), "x"}},
			deinterpretRecs: []collection.RecordConf{{
				Cols: []collection.FielderConf{
					collection.FieldConf[Label]{Value: Label(1)},
					collection.FieldConf[int]{Value: 99},
				},
			}},
		}
		st := &Storage[string]{nodes: nodes, edges: &fakeCollection{}}
		if _, err := st.MatchNodeById(1); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestMatchEdges_Errors(t *testing.T) {
	t.Run("FilterError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdges(nil, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("CollectError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{collectErr: errors.New("collect error")}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdges(nil, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidFromType", func(t *testing.T) {
		bad := collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[string]{Value: "bad"},
			collection.FieldConf[Id]{Value: Id(2)},
			collection.FieldConf[Label]{Value: Label(3)},
		}}
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{bad}}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdges(nil, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidToType", func(t *testing.T) {
		bad := collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[Id]{Value: Id(1)},
			collection.FieldConf[string]{Value: "bad"},
			collection.FieldConf[Label]{Value: Label(3)},
		}}
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{bad}}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdges(nil, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidLabelType", func(t *testing.T) {
		bad := collection.RecordConf{Cols: []collection.FielderConf{
			collection.FieldConf[Id]{Value: Id(1)},
			collection.FieldConf[Id]{Value: Id(2)},
			collection.FieldConf[string]{Value: "bad"},
		}}
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{bad}}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdges(nil, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestMatchEdgeById_Errors(t *testing.T) {
	t.Run("DeinterpretError", func(t *testing.T) {
		edges := &fakeCollection{
			rows:            map[collection.CId][]any{1: {Id(1), Id(2), Label(3)}},
			deinterpretErrs: []error{errors.New("decode error")},
		}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdgeById(1); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("InvalidFieldType", func(t *testing.T) {
		edges := &fakeCollection{
			rows: map[collection.CId][]any{1: {Id(1), Id(2), Label(3)}},
			deinterpretRecs: []collection.RecordConf{{
				Cols: []collection.FielderConf{
					collection.FieldConf[string]{Value: "bad"},
					collection.FieldConf[Id]{Value: Id(2)},
					collection.FieldConf[Label]{Value: Label(3)},
				},
			}},
		}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.MatchEdgeById(1); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestMergeNodes_Error(t *testing.T) {
	st := &Storage[string]{
		nodes: &fakeCollection{addErrs: []error{errors.New("add error")}},
		edges: &fakeCollection{},
	}
	if err := st.MergeNodes([]InputNode[string]{{Label: 1, Value: "a"}}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestMergeEdges_Error(t *testing.T) {
	st := &Storage[string]{
		nodes: &fakeCollection{
			rows: map[collection.CId][]any{
				1: {Label(1), "x"},
				2: {Label(2), "y"},
			},
		},
		edges: &fakeCollection{addErrs: []error{errors.New("add error")}},
	}
	if err := st.MergeEdges([]InputEdge{{From: 1, To: 2, Label: 3}}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestDetachDelete_Errors(t *testing.T) {
	t.Run("EdgesFilterError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if err := st.DetachDelete([]Id{1}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("EdgesCollectError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{collectErr: errors.New("collect error")}}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if err := st.DetachDelete([]Id{1}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("EdgesDeleteError", func(t *testing.T) {
		edges := &fakeCollection{
			filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{edgeRecordConf(1, 1, 2, 3)}}}},
			deleteErrs:      []error{errors.New("delete error")},
		}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if err := st.DetachDelete([]Id{1}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("NodesDeleteError", func(t *testing.T) {
		nodes := &fakeCollection{
			rows:       map[collection.CId][]any{1: {Label(1), "x"}},
			deleteErrs: []error{errors.New("delete error")},
		}
		st := &Storage[string]{
			nodes: nodes,
			edges: &fakeCollection{filterResponses: []filterResponse{{producer: &fakeProducer{records: nil}}}},
		}
		if err := st.DetachDelete([]Id{1}); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestDeleteEdges_Errors(t *testing.T) {
	edges := &fakeCollection{
		rows:       map[collection.CId][]any{1: {Id(1), Id(2), Label(3)}},
		deleteErrs: []error{errors.New("delete error")},
	}
	st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
	if err := st.DeleteEdges([]Id{1}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestNeighbours_Errors(t *testing.T) {
	t.Run("MatchEdgesError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("filter error")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if _, err := st.OutNeighbours(NodeRecord[string]{Id: 1}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("MatchNodeError", func(t *testing.T) {
		st := &Storage[string]{
			nodes: &fakeCollection{
				rows:            map[collection.CId][]any{2: {Label(2), "y"}},
				deinterpretErrs: []error{errors.New("decode error")},
			},
			edges: &fakeCollection{
				filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{edgeRecordConf(1, 1, 2, 3)}}}},
			},
		}
		if _, err := st.OutNeighbours(NodeRecord[string]{Id: 1}); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("MissingNeighbor", func(t *testing.T) {
		st := &Storage[string]{
			nodes: &fakeCollection{},
			edges: &fakeCollection{
				filterResponses: []filterResponse{{producer: &fakeProducer{records: []collection.RecordConf{edgeRecordConf(1, 1, 2, 3)}}}},
			},
		}
		if _, err := st.OutNeighbours(NodeRecord[string]{Id: 1}); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestDepthFirstSearch_ErrorsAndVisited(t *testing.T) {
	t.Run("VisitError", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.DepthFirstSearch(start, func(*NodeRecord[string]) error {
			return errors.New("visit")
		}, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("NeighboursError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("edges")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if err := st.DepthFirstSearch(NodeRecord[string]{Id: 1}, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("AlreadyVisited", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[0], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.DepthFirstSearch(start, nil, nil); err != nil {
			t.Fatalf("DepthFirstSearch error: %v", err)
		}
	})

	t.Run("StopInNeighbor", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2, 3)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[2], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.DepthFirstSearch(start, nil, func(n *NodeRecord[string]) bool {
			return n.Id == ids[1]
		}); err != nil {
			t.Fatalf("DepthFirstSearch error: %v", err)
		}
	})
}

func TestBreathFirstSearch_ErrorsAndVisited(t *testing.T) {
	t.Run("VisitError", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.BreadthFirstSearch(start, func(*NodeRecord[string]) error {
			return errors.New("visit")
		}, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("NeighboursError", func(t *testing.T) {
		edges := &fakeCollection{filterResponses: []filterResponse{{err: errors.New("edges")}}}
		st := &Storage[string]{nodes: &fakeCollection{}, edges: edges}
		if err := st.BreadthFirstSearch(NodeRecord[string]{Id: 1}, nil, nil); err == nil {
			t.Fatalf("expected error")
		}
	})

	t.Run("VisitedSkips", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2, 3, 4)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[2], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[3], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[2], To: ids[3], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.BreadthFirstSearch(start, nil, nil); err != nil {
			t.Fatalf("BreathFirstSearch error: %v", err)
		}
	})

	t.Run("SkipsAlreadyVisitedNeighbor", func(t *testing.T) {
		st := newTestStorage(t)
		ids := seedNodes(t, st, 1, 2)
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[0], To: ids[1], Label: 1})
		_, _ = st.AddEdgeRecord(EdgeRecord{From: ids[1], To: ids[0], Label: 1})
		start, _ := st.MatchNodeById(ids[0])
		if err := st.BreadthFirstSearch(start, nil, nil); err != nil {
			t.Fatalf("BreathFirstSearch error: %v", err)
		}
	})
}
*/
