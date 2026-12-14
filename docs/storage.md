# Storage and recovery

[Documentation](README.md)

A [session](../session.go) uses the [store interfaces](../store/) to read the
schema, execute queries and apply mutations. Use [memstore](../memstore/) for
an in-memory graph. The [indexed adapter](../indexedStore/) translates graph
operations into typed rows and index lookups in
[granitedb-indexes](https://github.com/relspeek-com/granitedb-indexes).

## Indexes and file compatibility

Node identity lookups use a composite index on `(label, value)`; edge identity
lookups use `(fromId, toId, label)`. Queries supply typed fullmatch atoms in an
`AND` context, which the collection resolves through its composite index. New
records omit the former trailing `lookupKey` column. The collection engine can read
the legacy trailing column and rebuild composite indexes from the original
fields; integration tests cover legacy logs, consolidated files, and appending
new records. Older GraniteDB versions cannot read the shorter new records.

## Crash recovery

[durableStore](../durableStore/) uses a write-ahead log (WAL). It records
assigned node and edge IDs in new WAL insert records and restores those exact
IDs during recovery. Replaying an identical insert does not
create another record, and restored IDs advance allocation counters. Custom
backends must stage writes until commit and implement `store.IDWriteStoreGuard`.
Every WAL insert must include one ID per input; recovery rejects inserts without IDs.
