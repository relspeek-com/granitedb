# GraniteDB

<img src="docs/assets/logo.png" alt="GraniteDB logo" width="400">

GraniteDB is an experimental graph database you embed in a Go application.
Build graph patterns in Go, combine them with joins and filters, and use the
results to read or rewrite the graph. You can run queries in memory without
starting a server.

## A first query

Who is two hops away from Alice? Start with two directed edges.

```text
Alice ──KNOWS──▶ Bob ──KNOWS──▶ Carol
```

Describe both edges with the same `friend` binding. GraniteDB matches them
only when the first edge ends at the node where the second begins.

```go
person := query.Node().Label("Person")
knows := query.Edge().Label("KNOWS")
alice := person.Value(query.Val("Alice"))
friend := person.Bind("friend")
q := query.Match(
	knows.From(alice).To(friend),
	knows.From(friend).To(person.Bind("other")),
)
```

The match binds `friend` to Bob and `other` to Carol. The
[complete Go example](example_test.go) registers the labels, inserts the graph,
runs the query and checks the output `Carol via Bob`.

Run the example with **Go 1.25.0 or later**:

```sh
git clone https://github.com/relspeek-com/granitedb.git
cd granitedb
go test -v -run '^ExampleSession_Query$' .
```

A passing test prints `PASS`. To explore edge direction, change the second
pattern to `knows.From(person.Bind("other")).To(friend)` and the expected
output to `// Output: Alice via Bob`. Alice is the only person with an edge to Bob.

## How the graph works

- **Nodes** have one label and one value. The pair identifies the node.
  `Person("Alice")` and `Account("Alice")` are different nodes.
- **Types** belong to node labels. Each label accepts one of `string`, `int64`,
  `float64` or `bool`.
- **Edges** connect two existing nodes in one direction and carry one label.
  To attach data to a relationship, model it as a node with its own edges.
- **Results** pair a pattern with rows of named nodes, edges or paths.
  Read `result.Bindings.Rows` until the channel closes so the session can
  release the store reader.

## Documentation

Use the [documentation guide](docs/README.md) to find Go examples and the
corresponding query semantics side by side.

- [Fluent API](docs/queries/fluent-api.md) and [query algebra](docs/queries/algebra.md)
- [Storage and recovery](docs/storage.md), [datasets](datasetGenerator/README.md) and [benchmarks](docs/benchmarks.md)
- [Contributing](CONTRIBUTING.md)

## Related projects

| Repository | Purpose |
| --- | --- |
| `granitedb` (this repository) | Embed the database in Go and build graph queries. |
| [`granitedb-indexes`](https://github.com/relspeek-com/granitedb-indexes) | Store typed rows, build indexes and replay changes from disk. |
| [`granitedb-server`](https://github.com/relspeek-com/granitedb-server) | Access GraniteDB over HTTP from a separate process. |

The [indexed store](indexedStore/) connects GraniteDB to the standalone
`granitedb-indexes` engine. Go resolves its current module path from
[go.mod](go.mod). You only need this repository to run the example.

## Project status

GraniteDB is experimental. The Go API and on-disk formats may change.
An open-source license has not yet been selected.


## License

GraniteDB is dual-licensed:

- **Open source:** [GNU Affero General Public License v3.0 only](LICENSING.md) (AGPL-3.0-only) – free to use, modify and share, including commercially, as long as you comply with the AGPL.
- **Commercial:** for proprietary applications, embedding, white-label use or managed services without the AGPL obligations, a commercial license is available from Relspeek – see [COMMERCIAL-LICENSE.md](COMMERCIAL-LICENSE.md).

Official paid support and SLA are provided by Relspeek: **support@relspeek.eu**.

Details and FAQ: [LICENSING.md](LICENSING.md) · Contributing (CLA required): [CONTRIBUTING.md](CONTRIBUTING.md) · Trademarks: [TRADEMARKS.md](TRADEMARKS.md)

Copyright © 2024-2026 Relspeek and GraniteDB contributors.
