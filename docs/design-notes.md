# GraniteDB design notes

[Documentation](README.md) · [Current package layout](../CONTRIBUTING.md#where-changes-belong)

These historical notes include early storage designs and proposed interfaces.
See the [Fluent API](queries/fluent-api.md) for current Go examples.

# Roadmap
1. Architecture
2. Indexes + persistence
3. Graph Form implementation
4. BAPI implementation
5. Query frontend GraphQL, Cypher 

# Architecture
A homogeneous architecture based on the existence of indexes - values are stored in a separate database. For now, we use our own modified RamCollection implementation, with the option to switch the implementation in the future by further developing the driver.
Everything is serializable/deserializable, i.e., it is possible to achieve De(Se(X)) = X.

Serialization and deserialization are governed by Golang Confy: a configuration structure that describes the whole object. Each deserialization must accept exactly one configuration argument. The configuration must capture all states required to reconstruct the original object with full functionality preserved. Any intentional violation of this rule must be explicitly and strictly documented.

# Convertibility Notes
We define convertibility as a pair of mappings `(F, G)` between models, where `F` is export and `G` is import. A conversion is lossless on domain `D` iff `G(F(x)) = x` for all `x ∈ D`.

`RDF <-> GraniteDB`:
- `RDF -> GraniteDB` is direct for triples that fit the atomic constraints.
- Subject and object become (or reference) canonical entities identified by `(label, value)`.
- Predicate maps to a single edge label.
- This mapping is lossless when RDF terms are representable in GraniteDB typed values and label rules.

`LPG -> GraniteDB`:
- Node labels/properties must be normalized to the GraniteDB atom form (`1 label + 1 typed value`).
- Edge properties are not native in GraniteDB Form and must be reified (modeled as explicit nodes/edges).
- Multi-label nodes must be decomposed or projected to one canonical label.
- Therefore, generic LPG import is conditionally lossless; it is lossless only after normalization to GraniteDB constraints.

`GraniteDB -> RDF/LPG`:
- `GraniteDB -> RDF` is naturally expressible as triples and typically lossless.
- `GraniteDB -> LPG` is lossless for structure, while richer LPG property bags are an optional extension on export, not a native source feature.

Operational implication: convertibility quality is determined by normalization policy. The stricter and explicit the policy, the more predictable round-trips and query behavior become.


# RDF
RDF (Resource Description Framework) is a graph data model for describing resources and their relationships in a machine-readable way. It represents data as simple facts and is designed for interoperability across systems.

Basic formal definition: let `I` be the set of IRIs, `B` the set of blank nodes, and `L` the set of literals. An RDF triple is a tuple `(s, p, o)` such that `s ∈ I ∪ B`, `p ∈ I`, and `o ∈ I ∪ B ∪ L`. An RDF graph is a finite set of such triples.
Note: this representation can be viewed as a directed graph, where `s` is the source node, `o` is the target node (or literal value), and `p` labels the directed edge.


# LPG
LPG (Labeled Property Graph) models data as nodes and directed relationships, where both can carry labels/types and properties. In practice (e.g., Neo4j), querying is based on pattern matching in Cypher.

Basic formal definition: an LPG can be represented as `G = (V, E, src, dst, lv, le, pv, pe)`, where `V` is the set of nodes, `E` is the set of directed edges, `src,dst: E -> V` map each edge to source and target node, `lv`/`le` assign labels to nodes/edges, and `pv`/`pe` assign property maps.

Neo4j / Cypher examples:

```cypher
CREATE (a:Person {id: "u1", name: "Alice"})
CREATE (b:Person {id: "u2", name: "Bob"})
CREATE (a)-[:KNOWS {since: 2024}]->(b);
```

```cypher
MATCH (p:Person)-[:KNOWS]->(q:Person)
RETURN p.name, q.name;
```

Cycles are natural in LPG and can be queried directly:

```cypher
MATCH p = (n:Person)-[:KNOWS*1..5]->(n)
RETURN p LIMIT 10;
```

Note: LPG querying is strongly pattern-matching oriented. A practical downside is local `JSON`-like properties on nodes/edges: schema control and cross-node consistency are weaker than in globally normalized models.

# The GraniteDB Form - GDBF
The GraniteDB Form is a hybrid of RDF and LPG. From RDF, we keep a strict atomic structure: each node has exactly one label and exactly one value, with value types strongly defined by Go types. Each edge has exactly one label and no additional local payload.

Conceptually, this can be seen as a typed directed graph `G = (V, E, src, dst, lv, vv, le)`, where:
- `lv: V -> Label` assigns exactly one label to each node,
- `vv: V -> Value` assigns exactly one typed value to each node,
- `le: E -> Label` assigns exactly one label to each edge.

The query goal is LPG-like pattern matching inspired by Cypher. The target is to deliver a well-defined subset of Cypher over this form.

A unique property of this form is non-redundancy in the `Label x Value` space: the model can enforce a canonical node identity per `(label, value)` pair.

Practical consequences:
- strong deduplication of semantically identical atoms, which reduces storage and merge complexity,
- deterministic identity and easier indexing (`label`, `value`) for lookup-heavy workloads,
- cleaner schema governance than JSON-style local properties,
- less flexibility for ad-hoc per-node/per-edge attributes, which must be modeled explicitly as additional nodes/edges.

Schema outlook: in the future, schemas can be modeled similarly to deterministic finite automata (DFA), where each automaton can represent a model of an object in a broader sense. At the current level, `Label x Value` atoms are called **entities** - indivisible concepts in this form.


# Indexes
The indexing layer is based on Gonatus (`https://pkg.go.dev/github.com/DanielSvub/gonatus`), mainly the `collection.RamCollection` module, and then adapted for GraniteDB.

Gonatus collection model (core idea):
- `RamCollection` stores rows in memory as `map[CId][]any` with an auto-increment record id (`CId`).
- Schema is explicit (`SchemaConf`): field names, typed field descriptors (`FieldConf[T]`), and bound index definitions.
- Indexes are per-column and typed. Query execution tries a matching index first; otherwise it falls back to primary scan logic.

Supported index/search styles in Gonatus:
- `FullmatchIndexConf[T]`: exact match lookups (`value == query`), implemented via value-to-id sets.
- `PrefixIndexConf[...]`: prefix-oriented matching, implemented with trie-based structures for prefix traversal.
- Query composition with boolean operators (`AND`, `OR`, implication) and `FilterArgument` for sort/skip/limit.

Usage example (schema + indexes + insert):

```go
rmc := collection.NewRamCollection(collection.RamCollectionConf{
  SchemaConf: collection.SchemaConf{
    Name:         "UserAccount",
    FieldsNaming: []string{"email", "status"},
    Fields: []collection.FielderConf{
      collection.FieldConf[string]{},
      collection.FieldConf[string]{},
    },
    Indexes: [][]collection.IndexerConf{
      {
        collection.FullmatchIndexConf[string]{Name: "email"},
        collection.FullmatchIndexConf[string]{Name: "status"},
      },
    },
  },
})

_, _ = rmc.AddRecord(collection.RecordConf{
  Cols: []collection.FielderConf{
    collection.FieldConf[string]{Value: "alice@example.com"},
    collection.FieldConf[string]{Value: "active"},
  },
})
```

Usage example (query):

```go
q := collection.FilterArgument{
  Limit: collection.NO_LIMIT,
  QueryConf: collection.QueryAndConf{
    QueryContextConf: collection.QueryContextConf{
      Context: []collection.QueryConf{
        collection.QueryAtomConf{
          Name: "email",
          Value: "alice@example.com",
          MatchType: collection.FullmatchIndexConf[string]{},
        },
        collection.QueryAtomConf{
          Name: "status",
          Value: "active",
          MatchType: collection.FullmatchIndexConf[string]{},
        },
      },
    },
  },
}
stream, _ := rmc.Filter(q)
_ = stream
```

Important implementation note from Gonatus:
- `Commit()` in upstream `RamCollection` is currently a no-op (placeholder for future persistence).

GraniteDB-specific extension:
- For GraniteDB, this component is modified and extended with persistence.
- Current persistence is inspired by a Redis-style append log with periodic consolidation/compaction.
- Future direction includes a mapped index and broader use of persistent data structures.

# SQL-like to GDBF Convertibility Notes
Relational tables are mapped row-by-row into GDBF with explicit structural rules.

Mapping rules:
- Each row primary key creates one record node; the node label is the table name.
- Each non-key column is mapped to a relation from the record node to an entity node derived from the column value.
- The relation label is the column name.
- Each foreign key is mapped to an edge between record nodes identified by referenced primary keys.
- Domain-specific normalization (for example, canonical phone entities) is configurable.

Round-trip criterion:
- Let `F: RDB -> GDBF` and `G: GDBF -> RDB`.
- The conversion is lossless on schema `S` iff `G(F(db)) = db` for every database instance `db` conforming to `S`.

Conditions for lossless `RDB -> GDBF -> RDB`:
- Primary key and foreign key constraints are preserved.
- Nullability and scalar type domains are preserved.
- Composite keys are represented by a deterministic encoding/decoding rule.
- Column-to-edge label mapping is stable and invertible.
- Normalization/configuration rules are versioned and fixed for the full round-trip.

Consequence: with these conditions, GDBF can serve as an intermediate canonical form for migrating SQL databases to graph-native processing without data loss.

Example (single table: user accounts):

```sql
CREATE TABLE user_account (
  user_id BIGINT PRIMARY KEY,
  email VARCHAR(320) NOT NULL UNIQUE,
  phone VARCHAR(32),
  status VARCHAR(32) NOT NULL
);
```

Example row:
- `(user_id=101, email='alice@example.com', phone='+420777111222', status='active')`

Example row as Markdown table:

| user_id | email             | phone         | status |
|---------|-------------------|---------------|--------|
| 101     | alice@example.com | +420777111222 | active |

Illustrative GDBF projection:
- record node: `(UserAccount, 101)`
- entity nodes: `(Email, 'alice@example.com')`, `(Phone, '+420777111222')`, `(Status, 'active')`
- edges: `(:UserAccount{101})-[:email]->(:Email{'alice@example.com'})`, `-[:phone]->(:Phone{'+420777111222'})`, `-[:status]->(:Status{'active'})`

PlantUML sketch:

```puml
@startuml
skinparam linetype ortho

rectangle "UserAccount:101" as UA101
rectangle "Email:alice@example.com" as E1
rectangle "Phone:+420777111222" as P1
rectangle "Status:active" as S1

UA101 --> E1 : email
UA101 --> P1 : phone
UA101 --> S1 : status
@enduml
```

# Graph Store
Target direction: a sparse-matrix-oriented graph store with disk-friendly persistence and a compute path that starts with CPU SIMD (SSE/AVX) and can later move to GPU execution.

Design candidates:
- CSR/CSC sparse adjacency (core): compact memory layout, cache-friendly scans, and good fit for vectorized kernels.
- Edge-list + compressed blocks (write path): append-friendly ingest, then periodic compaction into CSR/CSC snapshots.
- Memory-mapped segments (`mmap`): fast startup, low-copy reads, and direct paging by the OS.

CSR/CSC primer (detailed):
- We represent the graph as a sparse adjacency matrix `A` of size `|V| x |V|`, where `A[i,j] = 1` (or edge-id/weight) if edge `i -> j` exists.
- Because most graphs are sparse, we store only non-zero entries.

`CSR` (Compressed Sparse Row), optimized for outgoing neighbors:
- `row_ptr` (length `|V|+1`): boundaries of each source-node row in edge arrays.
- `col_idx` (length `|E|`): target node id for each stored edge.
- `val` (optional, length `|E|`): payload (weight, edge-id, timestamp pointer, etc.).
- Out-neighbors of node `u` are in slice:
  - `start = row_ptr[u]`
  - `end = row_ptr[u+1]`
  - neighbors are `col_idx[start:end]`

`CSC` (Compressed Sparse Column), optimized for incoming neighbors:
- `col_ptr` (length `|V|+1`): boundaries of each target-node column in edge arrays.
- `row_idx` (length `|E|`): source node id for each stored edge.
- `val` (optional): same semantics as in CSR.
- In-neighbors of node `v` are in slice:
  - `start = col_ptr[v]`
  - `end = col_ptr[v+1]`
  - neighbors are `row_idx[start:end]`

Small example:
- Nodes: `0=A, 1=B, 2=C, 3=D`
- Edges: `A->B`, `A->D`, `B->C`, `C->A` i.e. `(0,1), (0,3), (1,2), (2,0)`

CSR encoding:
- `row_ptr = [0, 2, 3, 4, 4]`
- `col_idx = [1, 3, 2, 0]`
- Interpretation:
  - node `0`: `col_idx[0:2] = [1,3]`
  - node `1`: `col_idx[2:3] = [2]`
  - node `2`: `col_idx[3:4] = [0]`
  - node `3`: `col_idx[4:4] = []`

CSC encoding (same graph):
- `col_ptr = [0, 1, 2, 3, 4]`
- `row_idx = [2, 0, 1, 0]`
- Interpretation:
  - incoming to node `0`: `row_idx[0:1] = [2]`
  - incoming to node `1`: `row_idx[1:2] = [0]`
  - incoming to node `2`: `row_idx[2:3] = [1]`
  - incoming to node `3`: `row_idx[3:4] = [0]`

Why keep both:
- CSR is fast for traversals like `MATCH (u)-[:R]->(x)`.
- CSC is fast for reverse traversals like `MATCH (x)-[:R]->(v)` when `v` is bound.
- Keeping both avoids frequent transpose operations and improves planner choices.

Recommended hybrid architecture:
- Write model: append-only edge/event log (WAL style), plus in-memory delta structures.
- Read model: immutable snapshot segments in CSR/CSC per edge-label partition.
- Merge model: background consolidation from log+delta into new immutable segments (copy-on-write swap).
- Addressing model: stable integer IDs for entities and labels; dictionary layers map external values to IDs.

Why sparse matrices fit GDBF:
- GDBF is canonical and non-redundant in `Label x Value`, which naturally stabilizes vertex identity.
- One-label edges allow clean partitioning by relation type (one sparse matrix per edge label, or block-partitioned super-matrix).
- Pattern matching can be compiled to sparse operations (filtered neighbor expansion, intersections, path joins).

CPU compute path now (superscalar/SIMD):
- Implement hot kernels for set intersection, frontier expansion, and bitmap filtering using SSE first, with AVX2/AVX-512 fallback/upgrade.
- Keep data columnar and aligned (ID arrays, offsets, bitsets) to maximize vector load/store efficiency.
- Use branch-reduced loops and cardinality-aware operator selection (merge/intersect/bitset strategies).

GPU-ready path later:
- Preserve contiguous buffers and stable ID spaces so kernels can be offloaded without remapping semantics.
- Introduce optional device-side CSR mirrors for heavy traversals and analytics.
- Keep query planner operator boundaries explicit to choose CPU vs GPU per stage.

Practical constraints and trade-offs:
- `mmap` helps read performance and restart time, but requires strict binary format versioning and crash-safe segment commit protocol.
- Small random writes are expensive on immutable sparse snapshots, so WAL + compaction is required.
- Multi-version snapshots improve consistency and rollback, at the cost of temporary storage overhead.

Minimal phased implementation:
1. `v0`: in-memory CSR/CSC + WAL append + periodic full snapshot.
2. `v1`: segmented `mmap` snapshots + incremental compaction + SIMD kernels (SSE baseline).
3. `v2`: label-partitioned planner + adaptive operators (bitset/intersection strategy).
4. `v3`: optional GPU execution for selected operators.

Octree/Adaptive-Octree inspired option (Voxen-style):
- Inspired by Voxen (`https://github.com/mafiosso/voxen`), adaptive octrees can be used as a hierarchical partitioning/index layer, not as a full replacement for graph adjacency storage.
- In Voxen terms, adaptive subdivision compresses uniform regions and keeps detail only where needed. For graph storage, an analogous idea is to subdivide ID-space or embedding-space into sparse blocks with variable resolution.

Where this helps in GraniteDB:
- Hierarchical pruning for long pattern matches: skip entire blocks that cannot satisfy label/value constraints.
- Better locality on disk and in memory: contiguous block payloads map well to `mmap` and SIMD scans.
- Natural support for mixed density: dense hot regions can use compact block bitmaps; sparse regions keep lightweight edge lists.

Where it does not help by itself:
- Graphs are not inherently geometric; without a good ordering (Morton/Hilbert or learned embedding), octree partitions may be arbitrary.
- Cross-block traversals can become expensive if the partitioning does not preserve query locality.
- Pattern matching still needs fast adjacency kernels, so CSR/CSC (or block-CSR/CSC) remains the execution backbone.

Recommended hybrid:
- Layer 1 (execution): CSR/CSC per edge-label partition for core traversal operators.
- Layer 2 (spatial/hierarchical index): adaptive octree over partition keys (for example `(label_id, src_id, dst_id)` ordering or embedding buckets).
- Layer 3 (persistence): immutable block segments + WAL/delta + background compaction.

Pragmatic plan:
1. Start with block-CSR/CSC and deterministic block IDs.
2. Add coarse octree partition metadata for pruning only.
3. Measure pattern workloads; promote high-gain regions to finer adaptive splits.
4. Keep planner cost-based: use octree pruning only when estimated selectivity is strong.

# BAPI
Proposed BAPI (for querying graph data in RDBF/GDBF form) should follow the same serialization discipline as the rest of GraniteDB: every request/plan/result is a typed `Conf` object with deterministic `Serialize/Deserialize`.

Core principles:
- One request in, one typed response stream out.
- `Deserialize(conf)` must be sufficient to reconstruct executable query state.
- Query planning must be index-first (`RamCollection`-style fullmatch/prefix where applicable), then graph traversal.
- All API messages are versioned and round-trippable.

Cypher-oriented object model (AST):

```go
type BAPIRequestConf struct {
  Version string
  TraceID string
  Query   CypherQueryConf
  Options QueryOptionsConf
}

type CypherQueryConf struct {
  Clauses []ClauseConf // ordered pipeline, like Cypher
}

type QueryOptionsConf struct {
  ReadTs      uint64
  Consistency string // "snapshot" | "latest"
  TimeoutMs   int
  Explain     bool
}

type ClauseConf interface{}

type MatchClauseConf struct {
  Optional bool
  Patterns []PatternConf
  Where    ExprConf // optional
}

type WithClauseConf struct {
  Items   []ProjectionConf
  Where   ExprConf // optional
  OrderBy []SortItemConf
  Skip    int
  Limit   int
}

type ReturnClauseConf struct {
  Distinct bool
  Items    []ProjectionConf
  OrderBy  []SortItemConf
  Skip     int
  Limit    int
}

type UnwindClauseConf struct {
  List ExprConf
  As   string
}

type UnionClauseConf struct {
  All   bool
  Right CypherQueryConf
}
```

Supported v0 clauses (Cypher-inspired):
- `MATCH` and `OPTIONAL MATCH`
- `WHERE` (boolean expressions, property predicates, label/type checks)
- `WITH` (projection and pipeline shaping)
- `UNWIND`
- `RETURN`, `ORDER BY`, `SKIP`, `LIMIT`
- `UNION` and `UNION ALL`
- `EXPLAIN`

Explicitly out of v0 scope:
- Aggregations (`count`, `sum`, grouping semantics)
- `FOREACH` and mutation clauses (`CREATE`, `MERGE`, `DELETE`, `SET`)
- Subqueries and procedure calls

Execution pipeline (AST-driven):
1. `Deserialize(BAPIRequestConf)` and validate version/schema.
2. Parse/validate clause sequence and variable scopes (`WITH` boundaries included).
3. Normalize literals to canonical entity IDs (`Label x Value` identity).
4. Build logical plan from clauses, then physical plan:
   - index seek (`fullmatch/prefix`) for selective predicates,
   - CSR/CSC traversal operators for pattern expansions,
   - joins/intersections across bound variables,
   - sort/pagination operators.
5. Execute as stream and emit deterministic metadata (`plan`, `stats`, `cursor`).

Proposed service contract:

```go
type GraphQueryService interface {
  Query(BAPIRequestConf) (BAPIResultStream, error)
  Explain(BAPIRequestConf) (BAPIPlanConf, error)
}
```

Result and explain shape:
- `BAPIResultRowConf`: projected variables + typed values.
- `BAPIResultMetaConf`: elapsed time, scanned nodes/edges, index hits, snapshot id.
- `BAPIPlanConf`: logical operators and chosen physical operators (index seek, expand, intersect, sort, limit).

Persistence/alignment with index layer:
- Request/plan/result envelopes are append-loggable (same persistence philosophy as index WAL + consolidation).
- Cursor state is serializable, allowing resumable pagination and deterministic replay.
- Planner decisions should be reproducible from serialized input + snapshot id.

This gives a Cypher-shaped, strict, and testable BAPI baseline consistent with GraniteDB serialization rules and index-driven execution.

Minimal usage example (`main.go` style):

```go
package main

import (
  "fmt"
)

func main() {
  // Assume svc is provided by GraniteDB runtime.
  var svc GraphQueryService

  // Cypher-like query pipeline:
  // MATCH (p:Person)-[:KNOWS]->(f:Person)-[:WORKS_AT]->(c:Company)
  // WHERE p.email = "alice@example.com" AND c.name = "Acme"
  // WITH f, c
  // RETURN f, c ORDER BY f.value LIMIT 100
  req := BAPIRequestConf{
    Version: "v0",
    TraceID: "demo-001",
    Query: CypherQueryConf{
      Clauses: []ClauseConf{
        MatchClauseConf{
          Optional: false,
          Patterns: []PatternConf{
            {
              Atoms: []PatternAtomConf{
                {FromVar: "p", EdgeLabel: "KNOWS", ToVar: "f"},
                {FromVar: "f", EdgeLabel: "WORKS_AT", ToVar: "c"},
              },
            },
          },
          Where: ExprAnd(
            ExprEq(Prop("p", "email"), Lit("alice@example.com")),
            ExprEq(Prop("c", "name"), Lit("Acme")),
          ),
        },
        WithClauseConf{
          Items: []ProjectionConf{
            {Expr: Var("f"), As: "f"},
            {Expr: Var("c"), As: "c"},
          },
        },
        ReturnClauseConf{
          Items: []ProjectionConf{
            {Expr: Var("f"), As: "f"},
            {Expr: Var("c"), As: "c"},
          },
          OrderBy: []SortItemConf{{Expr: Prop("f", "value"), Desc: false}},
          Limit:   100,
        },
      },
    },
    Options: QueryOptionsConf{
      Consistency: "snapshot",
      TimeoutMs:   500,
      Explain:     false,
    },
  }

  stream, err := svc.Query(req)
  if err != nil {
    panic(err)
  }

  for !stream.Closed() {
    row, err := stream.ReadOne()
    if err != nil {
      panic(err)
    }
    fmt.Printf("friend=%v company=%v\n", row["f"], row["c"])
  }

  // Optional plan inspection
  plan, err := svc.Explain(req)
  if err != nil {
    panic(err)
  }
  fmt.Printf("plan operators: %v\n", plan.Operators)
}
```

Expected planner behavior for this query:
- Use fullmatch index for `p.email = "alice@example.com"` to get a small start set.
- Expand `KNOWS` from `p` via CSR partitions.
- Expand `WORKS_AT` from `f`.
- Apply `c.name = "Acme"` (index-first if available, otherwise post-filter).
- Apply `WITH` scope boundary.
- Project, sort, and stream rows with `LIMIT/SKIP`.
