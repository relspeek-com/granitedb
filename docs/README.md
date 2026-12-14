# GraniteDB documentation

Start with the [two-hop query](../README.md#a-first-query) and its
[runnable Go example](../example_test.go). The example uses an in-memory
store and requires no server.

## Queries and mutations

The [Fluent API guide](queries/fluent-api.md) shows how to write Go queries.
The [query algebra](queries/algebra.md) explains what each operation does
to the graph pattern and the rows it returns.

| Task | Go examples | Semantics |
| --- | --- | --- |
| Match nodes and connect edges through a shared binding | [Patterns and bindings](queries/fluent-api.md#patterns-and-bindings) | [Patterns](queries/algebra.md#3-patterns) |
| Combine matches or remove duplicates | [Joining matches](queries/fluent-api.md#joining-matches) | [Joins and set operations](queries/algebra.md#operators) |
| Compare values or inspect edge endpoints | [Filtering](queries/fluent-api.md#reading-fields-and-filtering) | [Expressions and predicates](queries/algebra.md#6-expressions-and-predicates) |
| Follow a variable number of edges | [Paths](queries/fluent-api.md#paths) | [Path expressions](queries/algebra.md#5-path-expressions) |
| Transform results without writing to storage | [Map](queries/fluent-api.md#virtual-output-with-map) | [Virtual mapping](queries/algebra.md#virtual-mapping) |
| Persist a query result | [Inserting mapped output](queries/fluent-api.md#inserting-mapped-output) | [Mutations](queries/algebra.md#7-mutations) |

## Storage and performance

- [Storage and recovery](storage.md) covers store selection, file compatibility and write-ahead log replay.
- [Dataset generator](../datasetGenerator/README.md) describes graph shapes, labels and reproducible test data.
- [Benchmarks](benchmarks.md) explains how to size a run and interpret time, memory and I/O measurements.

## Development and design

- [Contributing](../CONTRIBUTING.md) maps the current packages and lists the development checks.
- [Design notes](design-notes.md) record early architecture ideas and comparisons with RDF, property graphs and relational models.
- [GraniteDB Server](https://github.com/relspeek-com/granitedb-server) documents the HTTP interface.
- [GraniteDB Indexes](https://github.com/relspeek-com/granitedb-indexes) documents the underlying collection engine.
