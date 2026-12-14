package store

import (
	"github.com/relspeek-com/granitedb/query"

	"github.com/DanielSvub/stream"
)

// NodeID is the internal storage identifier for a node.
type NodeID = uint64
type EdgeID = uint64

// Node is an ID-bearing node read from storage.
type Node struct {
	ID    NodeID
	Label query.Label
	Value query.Value
}

// Edge is an ID-bearing edge read from storage.
type Edge struct {
	ID    EdgeID
	From  Node
	Label query.Label
	To    Node
}

// NodeInput is the storage input payload for a node insert.
type NodeInput struct {
	Label query.Label
	Value query.Value
}

// NodePatch changes either field of an existing node. An empty Label and a nil
// Value preserve the corresponding current field.
type NodePatch struct {
	ID    NodeID
	Label query.Label
	Value query.Value
}

// EdgeInput is the storage input payload for an edge insert.
type EdgeInput struct {
	From  NodeID
	To    NodeID
	Label query.Label
}

// SchemaMutationResult describes the effect of a schema mutation that may remove data.
type SchemaMutationResult struct {
	NodesDeleted      uint64
	EdgesDeleted      uint64
	NodeLabelsRemoved uint64
	EdgeLabelsRemoved uint64
}

// ReadStore is the application-owned contract that read-only graph stores must implement.
type ReadStore interface {
	// Schema returns a snapshot of the store schema.
	Schema() (query.Schema, error)

	// AllNodes returns every node currently stored.
	AllNodes() (stream.Producer[Node], error)

	// AllEdges returns every edge currently stored.
	AllEdges() (stream.Producer[Edge], error)

	// ScanNodes returns every node with the given label.
	ScanNodes(label query.Label) (stream.Producer[Node], error)

	// LookupNode returns the exact node identified by (label, value), if it exists.
	LookupNode(label query.Label, value query.Value) (Node, bool, error)

	// RangeNodes returns every node with the given label satisfying comparison to value.
	RangeNodes(label query.Label, comparison query.ValueComparison, value query.Value) (stream.Producer[Node], error)

	// ScanEdges returns every edge with the given label.
	ScanEdges(label query.Label) (stream.Producer[Edge], error)

	// LookupEdge returns the exact edge identified by (label, from, to), if it exists.
	LookupEdge(label query.Label, from, to NodeID) (Edge, bool, error)

	// ExpandOut returns all outgoing edges with the given label from the bound node.
	ExpandOut(label query.Label, from NodeID) (stream.Producer[Edge], error)

	// ExpandIn returns all incoming edges with the given label to the bound node.
	ExpandIn(label query.Label, to NodeID) (stream.Producer[Edge], error)
}

// WriteStore is the application-owned contract that read-write graph stores must implement.
type WriteStore interface {
	// RegisterNodeLabel registers a node label and the Value type of its values.
	RegisterNodeLabel(label query.Label, valueType query.ValueType) error

	// RegisterEdgeLabel registers an edge label.
	RegisterEdgeLabel(label query.Label) error

	// UnregisterNodeLabel removes an unused node label from the schema.
	UnregisterNodeLabel(label query.Label) error

	// UnregisterEdgeLabel removes an unused edge label from the schema.
	UnregisterEdgeLabel(label query.Label) error

	// UnregisterNodeLabelCascade removes a node label and all nodes with that label.
	// Incident edges are deleted before nodes so dangling edges are never left behind.
	UnregisterNodeLabelCascade(label query.Label) (SchemaMutationResult, error)

	// UnregisterEdgeLabelCascade removes an edge label and all edges with that label.
	UnregisterEdgeLabelCascade(label query.Label) (SchemaMutationResult, error)

	// AddNodes stores nodes identified by (label, value).
	// Returns one ID per input, preserving order and deduplicating by label+value.
	AddNodes(nodes ...NodeInput) ([]NodeID, uint64, error)

	// PatchNodes applies partial changes to existing nodes while preserving their
	// IDs and incident edges. Patches are validated as one atomic batch.
	PatchNodes(patches ...NodePatch) (uint64, error)

	// AddEdges stores directed edges.
	// Returns one ID per input, preserving order.
	// Returns an error when any endpoint does not exist and deduplicates identical edges.
	AddEdges(edges ...EdgeInput) ([]EdgeID, uint64, error)

	// DetachDeleteNodes removes nodes by ID.
	// Returns the number of nodes actually deleted, which may be less than the number of IDs provided.
	// Returns sthe number of incident edges deleted.
	// Incident edges are deleted before nodes so dangling edges are never left behind.
	DetachDeleteNodes(ids ...NodeID) (uint64, uint64, error)

	// DeleteNodes removes nodes by ID.
	// Returns the number of nodes actually deleted, which may be less than the number of IDs provided.
	// If there is any incident edge to a node, the deletion fails and returns an error.
	DeleteNodes(ids ...NodeID) (uint64, error)

	// DeleteEdges removes edges by ID.
	// Returns the number of edges actually deleted, which may be less than the number of IDs provided.
	DeleteEdges(ids ...EdgeID) (uint64, error)
}

// RWStore is interface combining interfaces of ReadStore and WriteStore
type RWStore interface {
	ReadStore
	WriteStore
}

type WriteStoreGuard interface {
	RWStore
	Commit() error
	Rollback() error
}

// IDWriteStoreGuard stages inserts with caller-supplied identifiers.
// Implementations must preserve IDs, tolerate repeated identical inserts,
// and advance allocation counters past restored IDs without moving them backwards.
// Conflicting payloads for the same ID must fail instead of overwriting data.
// Recovery preserves distinct IDs even when they temporarily share a logical key;
// subsequent WAL deletes may remove an earlier incarnation of that key.
type IDWriteStoreGuard interface {
	WriteStoreGuard
	AddNodesWithIDs(ids []NodeID, nodes ...NodeInput) error
	AddEdgesWithIDs(ids []EdgeID, edges ...EdgeInput) error
}

type ReadStoreGuard interface {
	ReadStore
	Close() error
}

type PersistentStore interface {
	Read() (ReadStoreGuard, error)
	Write() (WriteStoreGuard, error)
	Consolidate() error
}
