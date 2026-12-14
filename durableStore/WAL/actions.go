package WAL

import (
	"encoding/json"

	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type Record struct {
	LSN  uint64
	Type ActionKind
	Raw  json.RawMessage
}

type ActionKind string

const (
	ActionAddNodes                   ActionKind = "ADD_NODES"
	ActionPatchNodes                 ActionKind = "PATCH_NODES"
	ActionAddEdges                   ActionKind = "ADD_EDGES"
	ActionRegisterNodeLabel          ActionKind = "REGISTER_NODE_LABEL"
	ActionRegisterEdgeLabel          ActionKind = "REGISTER_EDGE_LABEL"
	ActionUnregisterNodeLabel        ActionKind = "UNREGISTER_NODE_LABEL"
	ActionUnregisterEdgeLabel        ActionKind = "UNREGISTER_EDGE_LABEL"
	ActionUnregisterNodeLabelCascade ActionKind = "UNREGISTER_NODE_LABEL_CASCADE"
	ActionUnregisterEdgeLabelCascade ActionKind = "UNREGISTER_EDGE_LABEL_CASCADE"
	ActionDeleteNodes                ActionKind = "DELETE_NODES"
	ActionDeleteEdges                ActionKind = "DELETE_EDGES"
	ActionDetachDeleteNodes          ActionKind = "DETACH_DELETE_NODES"
	ActionBeginTransaction           ActionKind = "BEGIN_TRANSACTION"
	ActionCommitTransaction          ActionKind = "COMMIT_TRANSACTION"
)

type Action interface {
	ToBytes() ([]byte, error)
}

// WALActionHeader is the shared prefix for every action record in the WAL.
type ActionHeader struct {
	LSN  uint64     `json:"lsn"`
	Type ActionKind `json:"type"`
}

// WALNodeInput is a parse-friendly representation of a node insert payload.
// Value stays raw so the WAL parser does not need to know the concrete Go type up front.
type NodeInput struct {
	Label     query.Label     `json:"label"`
	ValueType query.ValueType `json:"value_type,omitempty"`
	Value     json.RawMessage `json:"value"`
}

// WALEdgeInput is a parse-friendly representation of an edge insert payload.
type EdgeInput struct {
	Label query.Label  `json:"label"`
	From  store.NodeID `json:"from"`
	To    store.NodeID `json:"to"`
}

type AddNodesAction struct {
	ActionHeader
	Nodes   []NodeInput    `json:"nodes"`
	NodeIDs []store.NodeID `json:"node_ids"`
}

type NodePatch struct {
	ID        store.NodeID    `json:"id"`
	Label     query.Label     `json:"label,omitempty"`
	HasValue  bool            `json:"has_value"`
	ValueType query.ValueType `json:"value_type,omitempty"`
	Value     json.RawMessage `json:"value,omitempty"`
}

type PatchNodesAction struct {
	ActionHeader
	Patches []NodePatch `json:"patches"`
}

type AddEdgesAction struct {
	ActionHeader
	Edges   []EdgeInput    `json:"edges"`
	EdgeIDs []store.EdgeID `json:"edge_ids"`
}

type RegisterNodeLabelAction struct {
	ActionHeader
	Label     query.Label     `json:"label"`
	ValueType query.ValueType `json:"value_type,omitempty"`
}

type RegisterEdgeLabelAction struct {
	ActionHeader
	Label query.Label `json:"label"`
}

type UnregisterNodeLabelAction struct {
	ActionHeader
	Label query.Label `json:"label"`
}

type UnregisterEdgeLabelAction struct {
	ActionHeader
	Label query.Label `json:"label"`
}

type UnregisterNodeLabelCascadeAction struct {
	ActionHeader
	Label query.Label `json:"label"`
}

type UnregisterEdgeLabelCascadeAction struct {
	ActionHeader
	Label query.Label `json:"label"`
}

type DeleteNodesAction struct {
	ActionHeader
	NodeIDs []store.NodeID `json:"node_ids"`
}

type DeleteEdgesAction struct {
	ActionHeader
	EdgeIDs []store.EdgeID `json:"edge_ids"`
}

type DetachDeleteNodesAction struct {
	ActionHeader
	NodeIDs []store.NodeID `json:"node_ids"`
}

type BeginTransactionAction struct {
	ActionHeader
}

type CommitTransactionAction struct {
	ActionHeader
}

func (a *AddNodesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *PatchNodesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *AddEdgesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *RegisterNodeLabelAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *RegisterEdgeLabelAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *UnregisterNodeLabelAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *UnregisterEdgeLabelAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *UnregisterNodeLabelCascadeAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *UnregisterEdgeLabelCascadeAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *DeleteNodesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *DeleteEdgesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *DetachDeleteNodesAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *BeginTransactionAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}

func (a *CommitTransactionAction) ToBytes() ([]byte, error) {
	return json.Marshal(a)
}
