package execution

import (
	"github.com/relspeek-com/granitedb/query"

	"github.com/DanielSvub/stream"
)

// Relation is the execution-layer result. It mirrors graph.Relation, but rows
// carry execution refs instead of projected public values.
type Relation struct {
	Pattern  query.Pattern
	Bindings BindingTable
}

// BindingTable is a producer-backed table of execution bindings.
type BindingTable struct {
	Schema []query.VarDecl
	Rows   stream.Producer[Binding]
}

// Binding stores one execution row before public projection.
type Binding struct {
	Nodes map[query.Var]NodeRef
	Edges map[query.Var]EdgeRef
	Paths map[query.Var]PathRef
}
