// Package graph contains materialized graph values used for presentation and
// public query output.
package graph

import "github.com/relspeek-com/granitedb/query"

// Binding maps query variable names to their materialized runtime values.
type Binding map[query.Var]any

// Relation is the public, channel-backed result of evaluating a graph query.
type Relation struct {
	Pattern  query.Pattern
	Bindings BindingTable
}

// BindingTable is the public streaming table of query result bindings.
type BindingTable struct {
	Schema []query.VarDecl
	Rows   <-chan Binding
}

// Node is the public value identity of a materialized graph node.
type Node struct {
	Label query.Label
	Value query.Value
}

// Edge is the public value identity of a materialized graph edge.
type Edge struct {
	From  Node
	Label query.Label
	To    Node
}

// Path is the public value of a matched path.
type Path = []Edge

// Subgraph is a fully materialized graph fragment.
type Subgraph struct {
	Nodes []Node
	Edges []Edge
}
