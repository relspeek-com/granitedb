package store

import "errors"

var (
	ErrUnknownNodeLabel      = errors.New("store: unknown node label")
	ErrUnknownEdgeLabel      = errors.New("store: unknown edge label")
	ErrNodeLabelTypeConflict = errors.New("store: node label type conflict")
	ErrNodeValueTypeMismatch = errors.New("store: node value type mismatch")
	ErrLabelInUse            = errors.New("store: label in use")
)
