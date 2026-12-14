// Package granitedb provides the session-oriented entry point to GraniteDB.
//
// Use Session to register labels, evaluate query.Query values, and apply
// query.Mutation values against a graph.
package granitedb

import (
	"errors"

	"github.com/relspeek-com/granitedb/execution"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

// MutationResult describes the effect of a mutation on the graph.
type MutationResult struct {
	NodesCreated int
	NodesDeleted int
	EdgesCreated int
	EdgesDeleted int
}

// Session is the entry point for querying and mutating a GraniteDB graph.
//
// A Session maintains a label schema and provides methods to evaluate
// queries (returning graph.Relations) and apply mutations.
//
// Usage:
//
//	store := memstore.New()
//	s := granitedb.NewSession(store)
//	_ = s.RegisterNodeLabel("Person", query.TypeString)
//	_ = s.RegisterNodeLabel("Company", query.TypeString)
//	_ = s.RegisterEdgeLabel("KNOWS")
//
//	// Insert data
//	s.Mutate(query.Insert(query.Merge(
//	    query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("bob"))),
//	)))
//
//	// Query data — result is a graph.Relation
//	result, _ := s.Query(query.Match(query.Merge(
//	    query.Edge().From(query.Node().Label("Person").Value(query.Val("alice"))).Label("KNOWS").To(query.Node().Label("Person").Bind("friend")),
//	)))
//	// result.Pattern describes the subgraph shape
//	// Node variables bind graph.Node values containing Label and Value
//	// Edge variables bind graph.Edge; path variables bind graph.Path
type Session struct {
	store store.PersistentStore
}

// NewSession creates a new session backed by the given graph store.
func NewSession(store store.PersistentStore) *Session {
	return &Session{store: store}
}

// Schema returns the store-backed schema snapshot.
func (s *Session) Schema() (query.Schema, error) {
	reader, err := s.store.Read()
	if err != nil {
		return query.Schema{}, err
	}
	defer reader.Close()
	return reader.Schema()
}

// RegisterLabel registers a node label and the Value type of its values.
func (s *Session) RegisterLabel(name string, valueType query.ValueType) error {
	return s.RegisterNodeLabel(query.Label(name), valueType)
}

// RegisterNodeLabel registers a node label and the Value type of its values.
func (s *Session) RegisterNodeLabel(label query.Label, valueType query.ValueType) error {
	return s.withWrite(func(writer store.WriteStoreGuard) error {
		return writer.RegisterNodeLabel(label, valueType)
	})
}

// RegisterEdgeLabel registers an edge label.
func (s *Session) RegisterEdgeLabel(label query.Label) error {
	return s.withWrite(func(writer store.WriteStoreGuard) error {
		return writer.RegisterEdgeLabel(label)
	})
}

// UnregisterNodeLabel removes an unused node label from the schema.
func (s *Session) UnregisterNodeLabel(label query.Label) error {
	return s.withWrite(func(writer store.WriteStoreGuard) error {
		return writer.UnregisterNodeLabel(label)
	})
}

// UnregisterEdgeLabel removes an unused edge label from the schema.
func (s *Session) UnregisterEdgeLabel(label query.Label) error {
	return s.withWrite(func(writer store.WriteStoreGuard) error {
		return writer.UnregisterEdgeLabel(label)
	})
}

// UnregisterNodeLabelCascade removes a node label and all nodes with that label.
func (s *Session) UnregisterNodeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	var result store.SchemaMutationResult
	err := s.withWrite(func(writer store.WriteStoreGuard) error {
		var err error
		result, err = writer.UnregisterNodeLabelCascade(label)
		return err
	})
	return result, err
}

// UnregisterEdgeLabelCascade removes an edge label and all edges with that label.
func (s *Session) UnregisterEdgeLabelCascade(label query.Label) (store.SchemaMutationResult, error) {
	var result store.SchemaMutationResult
	err := s.withWrite(func(writer store.WriteStoreGuard) error {
		var err error
		result, err = writer.UnregisterEdgeLabelCascade(label)
		return err
	})
	return result, err
}

func optimizedLogicalPlan(q query.Query, storage store.ReadStore) (query.LogicalPlan, error) {
	schema, err := storage.Schema()
	if err != nil {
		return nil, err
	}
	if err := query.Validate(q, schema); err != nil {
		return nil, err
	}
	logical, err := query.Plan(q)
	if err != nil {
		return nil, err
	}
	return query.Optimize(logical)
}

func executeQuery(q query.Query, storage store.ReadStore) (execution.Relation, error) {
	optimized, err := optimizedLogicalPlan(q, storage)
	if err != nil {
		return execution.Relation{}, err
	}
	physical, err := execution.Plan(optimized)
	if err != nil {
		return execution.Relation{}, err
	}
	return execution.Execute(storage, physical)
}

func (s *Session) query(reader store.ReadStoreGuard, q query.Query) (execution.Relation, error) {
	relation, err := executeQuery(q, reader)
	if err != nil {
		return execution.Relation{}, errors.Join(err, reader.Close())
	}
	return relation, nil
}

// Query evaluates a query expression and returns a graph.Relation.
func (s *Session) Query(q query.Query) (graph.Relation, error) {
	reader, err := s.store.Read()
	if err != nil {
		return graph.Relation{}, err
	}
	relation, err := s.query(reader, q)
	if err != nil {
		return graph.Relation{}, err
	}
	return relationFromExecution(relation, reader.Close), nil
}

func relationFromExecution(rel execution.Relation, onDone func() error) graph.Relation {
	rows := make(chan graph.Binding)
	out := graph.Relation{
		Pattern: rel.Pattern,
		Bindings: graph.BindingTable{
			Schema: rel.Bindings.Schema,
			Rows:   rows,
		},
	}
	if rel.Bindings.Rows == nil {
		if onDone != nil {
			_ = onDone()
		}
		close(rows)
		return out
	}

	go func() {
		defer func() {
			if onDone != nil {
				_ = onDone()
			}
			close(rows)
		}()
		rel.Bindings.Rows.ForEach(func(row execution.Binding) error {
			rows <- graphBindingWithSchema(row, rel.Bindings.Schema)
			return nil
		})
	}()
	return out
}

func graphBindingWithSchema(row execution.Binding, schema []query.VarDecl) graph.Binding {
	binding := row.GraphBinding()
	for _, decl := range schema {
		if _, ok := binding[decl.Name]; ok {
			continue
		}
		binding[decl.Name] = nil
	}
	return binding
}

// Mutate applies a mutation to the graph.
func (s *Session) Mutate(m query.Mutation) (MutationResult, error) {
	return s.mutate(m)
}

func (s *Session) withWrite(fn func(store.WriteStoreGuard) error) error {
	writer, err := s.store.Write()
	if err != nil {
		return err
	}
	if err := fn(writer); err != nil {
		return rollbackWrite(writer, err)
	}
	return writer.Commit()
}

func rollbackWrite(writer store.WriteStoreGuard, cause error) error {
	return errors.Join(cause, writer.Rollback())
}
