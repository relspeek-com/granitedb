package memstore

import "github.com/relspeek-com/granitedb/store"

var _ store.PersistentStore = (*Store)(nil)

type guard struct {
	*Store
}

func (s *Store) Read() (store.ReadStoreGuard, error) {
	return guard{Store: s}, nil
}

func (s *Store) Write() (store.WriteStoreGuard, error) {
	return guard{Store: s}, nil
}

func (s *Store) Consolidate() error {
	return nil
}

func (g guard) Close() error {
	return nil
}

func (g guard) Commit() error {
	return nil
}

func (g guard) Rollback() error {
	return nil
}
