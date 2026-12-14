# GraniteDB Dataset Generator

`datasetGenerator` creates deterministic graph-shaped datasets for GraniteDB development, tests, and benchmarks.

The package is split into two steps:

1. Generate an in-memory `Dataset`.
2. Load that dataset into a `granitedb.Session`.

`GenerateInto` is available as a convenience wrapper when the caller does not need to inspect or reuse the generated dataset.

## Basic Usage

```go
store := memstore.New()
session := granitedb.NewSession(store)

result, err := datasetGenerator.GenerateInto(session, datasetGenerator.Config{
	NumNodes: 10_000,
	NumEdges: 50_000,
	Seed:     42,
	NodeLabels: []datasetGenerator.NodeLabelSpec{
		{Label: "Person", ValueType: query.TypeString},
	},
	EdgeLabels: []string{"FRIENDS_WITH"},
	Shape:      datasetGenerator.ChainConfig{},
})
if err != nil {
	return err
}
fmt.Println(result.NodesCreated, result.EdgesCreated)
```

## Generate Then Load

Use this form when tests need to inspect generated nodes and edges before loading them.

```go
dataset, err := datasetGenerator.GenerateDataset(datasetGenerator.Config{
	NumNodes: 100,
	NumEdges: 250,
	Seed:     42,
	Shape:    datasetGenerator.RandomConfig{},
})
if err != nil {
	return err
}

result, err := datasetGenerator.LoadDataset(session, dataset)
```

## Data Model

Generated nodes match GraniteDB's current node model:

```go
type GeneratedNode struct {
	Label query.Label
	Value query.Value
}
```

Generated edges reference nodes by index in `Dataset.Nodes`:

```go
type GeneratedEdge struct {
	From  int
	To    int
	Label query.Label
}
```

The loader turns edge indexes into concrete `query.Edge(...)` mutations by reading the referenced generated nodes. Every edge must reference a valid generated node index.

## Configuration

`Config` controls dataset size, schema, seed, and shape:

```go
type Config struct {
	NumNodes int
	NumEdges int
	Seed     int64

	NodeLabels []NodeLabelSpec
	EdgeLabels []string

	AllowSelfLoops bool

	Shape ShapeConfig
}
```

Defaults:

- `Seed`: `DefaultSeed`
- `Shape`: `RandomConfig{}`
- `NodeLabels`: one string node label named `Node`
- `EdgeLabels`: one edge label named `RELATED_TO`
- `HubConfig.HubCount`: `1` for hub graphs
- `TreeConfig.Branching`: `2` for tree graphs
- `ComponentsConfig.ComponentCount`: `2` for components graphs with at least two nodes

Shape-specific settings live on shape config structs:

```go
Shape: datasetGenerator.TreeConfig{Branching: 2}
Shape: datasetGenerator.HubConfig{HubCount: 3}
Shape: datasetGenerator.ComponentsConfig{ComponentCount: 4}
Shape: datasetGenerator.SparseConfig{}
```

Validation rejects configurations that cannot produce the requested number of unique records:

- `NumNodes` must be non-negative.
- `NumEdges` must be non-negative.
- bool-only node labels can produce only two unique values per label, so `NumNodes` cannot exceed that limit.
- `NumEdges` cannot exceed the maximum unique `(from, to, label)` combinations for the configured node count, edge labels, and self-loop setting.
- `ComponentsConfig` validates edge capacity inside components only, because it never creates cross-component edges.

## Exact Counts

For valid configurations, `GenerateDataset` creates exactly:

- `Config.NumNodes` unique generated nodes
- `Config.NumEdges` unique generated edges

Node identity is based on label, value type, and value. If a generated node candidate already exists, the generator retries the same node position until it creates a unique node.

Edge identity is based on `from`, `to`, and `label`. Every built-in shape tracks generated edge identities and retries or skips duplicates until the requested edge count is reached.

## Labels And Values

Node labels include a GraniteDB value type:

```go
type NodeLabelSpec struct {
	Label     query.Label
	ValueType query.ValueType
}
```

Supported value types:

- `query.TypeString`
- `query.TypeInt64`
- `query.TypeFloat64`
- `query.TypeBool`

String node values are generated deterministically. Some labels get more natural values:

- `Person`, `User`: name-like values such as `alan-turing-0`
- `Email`: email-like values such as `alan.turing0@mit.edu`
- other labels: label/index values such as `Node-0`

## Shapes

Shapes define how generated edge endpoints are chosen. Every shape must emit edges that reference valid indexes in `Dataset.Nodes`.

Current implementation status: `ChainConfig`, `TreeConfig`, `DenseConfig`, `HubConfig`, `CompleteConfig`, and `ComponentsConfig` have shape-specific behavior. `RandomConfig` and `SparseConfig` currently share random edge generation.

### Random

`RandomConfig` creates general-purpose random directed edges across the generated nodes.

Implemented behavior:

- choose random `from` and `to` node indexes
- choose edge labels from `Config.EdgeLabels`
- respect `AllowSelfLoops`
- emit `NumEdges` generated edge records
- avoid duplicate `(from, to, label)` edges

Use this for broad smoke tests and workloads where the graph structure itself is not important.

### Sparse

`SparseConfig` currently uses the same edge generation behavior as `RandomConfig`.

Implemented behavior:

- choose random `from` and `to` node indexes
- choose edge labels from `Config.EdgeLabels`
- respect `AllowSelfLoops`
- emit `NumEdges` generated edge records
- avoid duplicate `(from, to, label)` edges

Use this for low-density datasets by setting `NumEdges` low relative to `NumNodes`.

### Dense

`DenseConfig` creates a high-density graph.

Implemented behavior:

- generate many unique edges relative to node count
- cover a large portion of possible node pairs
- use shuffled candidate pairs for deterministic but well-distributed edges
- respect `AllowSelfLoops`
- avoid duplicate `(from, to, label)` edges

Use this for stress-testing scans, expansions, joins, and high-cardinality traversal paths.

### Chain

`ChainConfig` creates an adjacent-node backbone:

```text
0 -> 1 -> 2 -> 3 -> ...
```

Implemented behavior:

- emits `0 -> 1`, `1 -> 2`, `2 -> 3`, and so on first
- if `NumEdges` is greater than the backbone length, adds deterministic random extra edges
- chooses edge labels from `Config.EdgeLabels`
- avoids duplicating backbone edges when adding extras

Use this for path traversal tests and predictable visual inspection.

### Tree

`TreeConfig` creates parent-child relationships.

Implemented behavior:

- treat node `0` as the root
- connect every non-root node to one parent using breadth-first order
- use `TreeConfig.Branching` to control how many children each parent gets before moving to the next parent
- if more edges are requested than the tree backbone provides, add deterministic random extra edges
- avoid duplicate `(from, to, label)` edges

Use this for hierarchy-like data, recursive traversal tests, and path expansion checks.

### Hub

`HubConfig` creates highly connected hub nodes.

Implemented behavior:

- choose `HubConfig.HubCount` nodes as hubs
- connect hubs to non-hub nodes first
- connect non-hub nodes back to hubs if more edges are requested
- fill remaining edges with deterministic random edges
- avoid duplicate `(from, to, label)` edges

Use this for social graphs, influencer-style networks, star-shaped data, and expansion benchmarks with skewed degree distribution.

### Complete

`CompleteConfig` creates every possible directed edge up to `NumEdges`. To generate a fully complete directed graph with one edge label and no self-loops, set `NumEdges` to `NumNodes * (NumNodes - 1)`.

Implemented behavior:

- enumerate all valid `from`, `to`, and `label` combinations
- skip self-loops when `AllowSelfLoops` is false
- emit deterministic ordered edges
- stop after `NumEdges`
- return an error if `NumEdges` exceeds the possible unique edge count

Use this for small exhaustive test graphs where every node pair should be connected.

### Components

`ComponentsConfig` creates several disconnected components.

Implemented behavior:

- split generated nodes into `ComponentsConfig.ComponentCount` contiguous groups
- emit a chain backbone inside each component first
- add deterministic random extra edges only within the same component
- never emit edges between components
- respect `AllowSelfLoops`
- avoid duplicate `(from, to, label)` edges

Use this for disconnected graph rendering, path queries that should not cross components, and integration tests that need isolated subgraphs.

## Duplicate Edges

GraniteDB treats edges with the same `from`, `to`, and `label` as identical. The generator normalization rejects edge counts that exceed the maximum number of unique edges for the configured node count, edge labels, and self-loop setting.

All built-in shape implementations avoid duplicate `(from, to, label)` edges, so valid configurations generate exactly `NumEdges`. Because generated edge records are unique, loading the dataset through `LoadDataset` or `GenerateInto` should also create exactly `NumEdges` edges.

## Loading

`LoadDataset` registers schema labels before inserting data:

1. Register all dataset node labels.
2. Register all dataset edge labels.
3. Insert nodes in batches.
4. Insert edges in batches.

Loading uses the public session API:

```go
session.RegisterNodeLabel(...)
session.RegisterEdgeLabel(...)
session.Mutate(query.Insert(...))
```

It does not call store methods directly.
