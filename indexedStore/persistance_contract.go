package indexedStore

import (
	"errors"
	"fmt"
	"github.com/relspeek-com/granitedb/store"
)

func (s *IndexedStore) Consolidate() error {
	var err error

	err = errors.Join(err, wrapCommitError("node labels", s.nodeLabels.Consolidate()))
	err = errors.Join(err, wrapCommitError("edge labels", s.edgeLabels.Consolidate()))
	err = errors.Join(err, wrapCommitError("node id types", s.nodeIdTypes.Consolidate()))
	err = errors.Join(err, wrapCommitError("counters", s.counters.Consolidate()))

	err = errors.Join(err, wrapCommitError("string nodes", s.nodesStr.Consolidate()))
	err = errors.Join(err, wrapCommitError("int nodes", s.nodesInt.Consolidate()))
	err = errors.Join(err, wrapCommitError("float nodes", s.nodesFloat.Consolidate()))
	err = errors.Join(err, wrapCommitError("bool nodes", s.nodesBool.Consolidate()))
	err = errors.Join(err, wrapCommitError("edges", s.edges.Consolidate()))

	return err
}

func wrapCommitError(scope string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", scope, err)
}

func (s *IndexedStore) Read() (store.ReadStoreGuard, error) {
	s.mu.RLock()
	return newReadGuard(s), nil
}

func (s *IndexedStore) Close() error {
	s.mu.RUnlock()
	return nil
}

func (s *IndexedStore) Write() (store.WriteStoreGuard, error) {
	s.mu.Lock()
	return newWriteGuard(s), nil
}

func (s *IndexedStore) commit() error {
	var err error

	err = errors.Join(err, wrapCommitError("node labels", s.nodeLabels.Commit()))
	err = errors.Join(err, wrapCommitError("edge labels", s.edgeLabels.Commit()))
	err = errors.Join(err, wrapCommitError("node id types", s.nodeIdTypes.Commit()))
	err = errors.Join(err, wrapCommitError("counters", s.counters.Commit()))

	err = errors.Join(err, wrapCommitError("string nodes", s.nodesStr.Commit()))
	err = errors.Join(err, wrapCommitError("int nodes", s.nodesInt.Commit()))
	err = errors.Join(err, wrapCommitError("float nodes", s.nodesFloat.Commit()))
	err = errors.Join(err, wrapCommitError("bool nodes", s.nodesBool.Commit()))
	err = errors.Join(err, wrapCommitError("edges", s.edges.Commit()))

	return err
}
