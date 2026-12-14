# Query Algebra for GraniteDB

[Documentation](../README.md) · [Fluent API](fluent-api.md) · [Runnable example](../../example_test.go)

Use this reference for operator semantics. Some sections describe proposed
extensions. For current Go syntax, start with the [Fluent API](fluent-api.md).

This document specifies the query algebra for GraniteDB — a composable, algebraic foundation for graph pattern matching, data retrieval, graph transformation, and data modification.

## 1. Design Philosophy

The algebra is built on four principles:

1. **graph.Relation as the carrier.** Every query produces a `graph.Relation` — a pattern (subgraph shape) paired with a binding table (variable assignments). From a relation, concrete subgraphs can be reconstructed. This makes the result of every query a first-class value that bridges graph pattern matching, relational algebra, and graph mutations.

2. **Closed composition.** Every query operator takes queries and produces a query. This enables arbitrary nesting and rewriting of query plans, which is the prerequisite for algebraic optimization.

3. **Patterns as the primitive.** The fundamental building block is a *pattern* — a small directed graph with holes (variables). Evaluating a pattern produces bindings; paired with the pattern itself, this forms a `graph.Relation`.

4. **Mutations as set operations.** Insert is set union, deletion is set difference, transformation is match-and-replace. Mutations consume and produce the same pattern vocabulary, giving a complete data manipulation language from one set of building blocks.

## 2. Graph Model Recap

GraniteDB stores a typed directed graph `G = (V, E)` where:

- Each node `v ∈ V` is uniquely identified by `(Label, Value)`.
- `Label` determines the Go type of `Value`.
- There is at most one node for each `(Label, Value)` pair.
- Each directed edge `e ∈ E` has exactly one `Label` and connects a source node to a target node.

The concrete Go representation of a materialized node identity and edge used in public query results lives in package `graph`:

```go
type Node struct {
    Label query.Label
    Value query.Value
}

type Edge struct {
    From  Node
    Label query.Label
    To    Node
}

type Path = []Edge
```

### Value Types

Node values are not `any` — they must implement the closed `Value` interface. This guarantees that every value can be serialized/deserialized over a byte channel and that runtime type dispatch is over a known, finite set.

```go
type ValueType int

const (
    TypeString  ValueType = iota
    TypeInt64
    TypeFloat64
    TypeBool
)

type Value interface {
    isValue()       // sealed — only Lit[T] implements this
    Type() ValueType
}

type Supported interface {
    string | int64 | float64 | bool
}

type Lit[T Supported] struct {
    V T
}

func Val[T Supported](v T) Lit[T] { return Lit[T]{V: v} }
```

`Val()` is the constructor — Go infers the type parameter: `Val("alice")` returns `Lit[string]`, `Val(int64(30))` returns `Lit[int64]`.

An `Expr` is a typed entity reference or field access, a `Lit[T]` literal created via `Val()`, or a composed expression (`Eq`, `And`, `ExprBuilder`, ...). `Var("name")` directly references a binding: use `.Value()` for a node value, `.Label()` for a node or edge label, and `.From()` / `.To()` for edge endpoints. `Expr` values are used as both operands and predicates throughout the query algebra.

Label determines which `ValueType` a node carries. For example, all `Person` nodes may have `Lit[string]` values, while all `Age` nodes use `Lit[int64]`. This mapping is declared at schema registration time for stored nodes. Virtual `Map` output infers value types from literals and source bindings instead.

## 3. Patterns

A **pattern** is a small directed graph where some nodes are *variables* (holes), some are *constants* (specific nodes), and some are *anonymous* (traversal anchors with no identity). Patterns are the leaves of the query algebra tree and also appear in mutations.

### Node References

A node in a pattern is created with the fluent node builder:

| Constructor | Meaning |
|---|---|
| `Node().Label("Person").Bind("p")` | Matches any `Person` node; binds its node identity to `p` |
| `Node().Label("Person").Value(Val("Alice"))` | Matches exactly the node `(Person, "Alice")` |
| `Node()` | Matches any node without a binding |
| `Node().Bind("p")` | Matches any node and binds its full identity |
| `Node().Value(Val("alice"))` | Matches this typed value across all labels |
| `Node().Value(Val("alice")).Label("Person").Bind("p")` | Matches a concrete node and binds it |

Pass a typed `Value` to `Node().Value(...)`, typically via `Val(...)`. The internal representation below is shown only to explain storage and binding semantics; it is not the recommended construction surface:

```go
type NodeVar struct {
    Label Label
    Bind  Var   // variable that receives the matched graph.Node
}
```

`Node().Bind(...)` binds the matched `graph.Node` (label and value). Use `GetValue()` and `GetLabel()` to read its fields in expressions.

```go
Node().Label("Person").Bind("p")
Node().Label("Person").Value(Val("alice"))
Node()
```

**Variable consistency rule:** explicit labels for the same binding must agree. An omitted label is a wildcard and can be combined with an explicit label on another occurrence. Reusing a binding name also requires the same entity kind.

### Edges

Build relationship parts with these constructors:

| Constructor | Meaning |
|---|---|
| `Edge().From(from).Label("KNOWS").To(to)` | Matches a single directed edge with the given label |
| `Edge().From(from).Label("KNOWS").To(to).Bind("e")` | Same, and binds the matched edge to variable `e` as a `graph.Edge` |
| `Path().From(from).To(to).Via(path)` | Matches a multi-hop path constrained by a `PathExpr` |
| `Path().From(from).To(to).Via(path).Bind("p")` | Same, and binds the matched path to variable `p` as a `graph.Path` (`[]graph.Edge`) |

### Structure

The constructors above compile down to the internal structs below. These are reference material, not the recommended API surface; user code should keep using `Edge().Bind(...)`, `Path().Bind(...)`, and `Merge(...)`.

```go
type EdgePattern struct {
    From  NodeExpr
    Label Label
    To    NodeExpr
    As    Var  // empty = unnamed; non-empty = bind matched edge
}

type PathEdge struct {
    From NodeExpr
    To   NodeExpr
    Path PathExpr
    As   Var  // empty = unnamed; non-empty = bind matched path
}

type Pattern struct {
    Nodes     []NodeExpr  // isolated nodes (existence checks or full scans)
    Edges     []EdgePattern // single-hop directed edges
    PathEdges []PathEdge  // multi-hop path edges
}
```

Constructors:

| Constructor | Meaning |
|---|---|
| `Node().Label(label).Bind("p")` | Variable node — binds graph.Node to `p` |
| `Node().Label(label).Value(Val(v))` | Constant node — matches specific value `v` |
| `Node()` | Anonymous node |
| `Edge().From(from).Label(label).To(to)` | Unnamed edge |
| `Edge().From(from).Label(label).To(to).Bind("e")` | Edge bound to variable `e` |
| `Path().From(from).To(to).Via(path)` | Unnamed path edge |
| `Path().From(from).To(to).Via(path).Bind("p")` | Path edge bound to variable `p` |
| `Merge(parts...)` | Pattern from mixed nodes, edges, path edges, or nested patterns |

`Merge` is the common construction surface: it accepts isolated nodes, direct edges, path edges, and nested `Pattern` values, then flattens them into one `Pattern`.

Example — find friends of a specific person:

```go
Merge(
    Edge().From(Node().Label("Person").Value(Val("alice@example.com"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")),
)
```

Example — find two-hop path:

```go
Merge(
    Edge().From(Node().Label("Person").Value(Val("alice@example.com"))).Label("KNOWS").To(Node().Label("Person").Bind("mid")),
    Edge().From(Node().Label("Person").Bind("mid")).Label("WORKS_AT").To(Node().Label("Company").Bind("co")),
)
```

## 4. Query Algebra

### Carrier and Semantics

The **carrier set** is the set of all `Query` expressions. Each `Query`, when evaluated against a graph `G`, produces a `graph.Relation`. Its `Bindings` field is a `BindingTable` — a stream of rows where each row maps variables to their bound values (`graph.Node` for node variables, `graph.Edge` for edge variables, `graph.Path` for path variables). Duplicate rows are preserved unless `Distinct` is applied. From the `Pattern` plus each row, GraniteDB can reconstruct `graph.Node` endpoints and whole `graph.Subgraph` matches.

This makes the binding table isomorphic to a relation, and the query operators correspond to relational algebra operators.

### Operators

| Operator | Signature | Semantics |
|---|---|---|
| `Match` | `Pattern → Query` | For each homomorphism from pattern to G, emit a binding row |
| `Join` | `Query × Query → Query` | Natural join — equi-join on all shared variable names |
| `LeftJoin` | `Query × Query → Query` | Left outer join — unmatched left rows have nil right-side variables |
| `AntiJoin` | `Query × Query → Query` | Anti-join — left rows with no matching right row |
| `Union` | `Query × Query → Query` | Duplicate-preserving row union (same schema required) |
| `Intersect` | `Query × Query → Query` | Bag intersection; keep one left row for each matching right row (same schema required) |
| `Diff` | `Query × Query → Query` | Bag difference; each right row removes one matching left row (same schema required) |
| `Filter` | `Query × Expr → Query` | Filter rows by a boolean expression |
| `Project` | `Query × []Var → Query` | Keep only specified variables |
| `Rename` | `Query × Var × Var → Query` | Rename a variable in the output schema |
| `Distinct` | `Query → Query` | Remove duplicate rows |
| `Map` | `Query × []MapPart → Query` | Construct a virtual output graph from patterns, entity expressions, and contractions for each input row |

**Algebraic notation:** The operator names in the table above describe semantics. They are not additional free-function Go constructors.

**Go API:** Start every query with `Match(parts...)`, which returns a `QueryBuilder`. Continue with fluent methods such as `.Filter()`, `.Join()`, `.LeftJoin()`, `.AntiJoin()`, `.Union()`, `.Intersect()`, `.Diff()`, `.Project()`, `.Rename()`, `.Distinct()`, and `.Map()`. Mutation builders remain free functions such as `Insert()`, `InsertFrom()`, `Delete()`, and `Rewrite()`.

`Map` may create a node whose value is computed from input bindings. The node
must be bound in the output, and the computed-value form is restricted to
`Map` and the RHS of `Rewrite`; node values in `Match` remain literals. For
example, given `a` and `b` bound to `Salary` nodes:

```go
Match(
    Node().Label("Salary").Bind("a"),
    Node().Label("Salary").Bind("b"),
).Map(
    Node().Label("Salary").Value(Var("a").Value().Add(Var("b").Value())).Bind("total"),
)
```

`Add` is defined only for two operands of the same numeric value type:
`int64 + int64` or `float64 + float64`. The output type must be compatible with
the node label. Unknown bindings, field access on the wrong entity kind, and
incompatible types are rejected during query validation.

### Virtual mapping

`Map` evaluates output entity expressions once per input row. `WithValue` and
`WithLabel` return copies; the stored graph is unchanged. Mapping preserves row
multiplicity, so use `Distinct()` when duplicate output rows should be removed.
Virtual labels do not require registration. A label must still have one value type
within the resulting virtual graph. `InsertFrom(source)` inserts the source's
materialized graph only after checking all output labels and values against the
registered storage schema. `InsertFrom(source, pattern)` retains explicit output
pattern construction.

`GetValue`, `GetLabel`, `GetFrom`, and `GetTo` read fields. `Filter` consumes a boolean
expression. Comparing nodes compares their complete label/value identities.

### Pattern Decomposition

A multi-edge pattern can be decomposed into single-edge matches joined together:

```
Match(Merge(e1, e2, e3)) ≡ Join(Match(Merge(e1)), Join(Match(Merge(e2)), Match(Merge(e3))))
```

Variables with the same name create implicit join conditions. This equivalence allows the optimizer to choose the best join order.

### Algebraic Laws

The equations below are algebraic notation for optimizer rewrites, not literal Go snippets.

These equivalences hold for all queries A, B, C and all predicates p:

**Join laws:**
```
Join(A, B)          ≡ Join(B, A)                          -- commutativity
Join(A, Join(B, C)) ≡ Join(Join(A, B), C)                 -- associativity
```

**Filter pushdown:**
```
Filter(Join(A, B), p) ≡ Join(Filter(A, p), B)             -- when vars(p) ⊆ vars(A)
```

**Project pushdown:**
```
Project(Join(A, B), W) ≡ Join(Project(A, W∩vars(A)), Project(B, W∩vars(B)))
                                                           -- when shared vars ⊆ W
```

**Union / Intersect / Diff laws:**
```
Union(A, Union(B,C))≡ Union(Union(A,B), C)                 -- associativity, ignoring stream grouping
Filter(Union(A,B),p)≡ Union(Filter(A,p), Filter(B,p))     -- distributivity
Filter(Intersect(A,B),p) ≡ Intersect(Filter(A,p), Filter(B,p))
                                                               -- distributivity
Filter(Diff(A,B),p) ≡ Diff(Filter(A,p), Filter(B,p))       -- distributivity
```

`Union` preserves duplicates and streams the left input before the right input in the Go runtime. `Intersect` preserves left-row order for retained rows and emits each row at most as many times as it appears on the right. `Diff` preserves left-row multiplicity, subtracting only as many matching occurrences as the right side produces. Use `Distinct(Union(A,B))`, `Distinct(Intersect(A,B))`, or `Distinct(Diff(A,B))` when set semantics are required.

**Identity elements:**
These are mathematical identities; the current planner rejects an empty `Match` pattern.

```
Join(A, Match(∅))   ≡ A                                    -- empty pattern = universal
Union(A, ∅)         ≡ A                                    -- empty table
Intersect(A, ∅)     ≡ ∅
Diff(A, ∅)          ≡ A
```

These laws form the rewriting system for the query optimizer.

## 5. Path Expressions

Path expressions constrain the structure of multi-hop paths between two nodes.

| Expression | Notation | Meaning |
|---|---|---|
| `EdgeStep` | `Step("KNOWS")` | Single edge with given label |
| `Through` | `Thru("KNOWS", "Person")` | Edge + constraint that target node has given label |
| `PathSeq` | `Seq(a, b)` | Concatenation: a then b |
| `PathAlt` | `Alt(a, b)` | Alternation: a or b |
| `PathRepeat` | `Star(a)`, `Plus(a)`, `Times(a, 2, 5)` | Repetition: 0+, 1+, or bounded |

Path expressions form a regular language over the graph's edge/node labels. This means path matching can be compiled to finite automata for efficient evaluation.

### Examples

Find all people reachable from Alice via one or more KNOWS edges:

```go
Merge(Path().From(Node().Label("Person").Value(Val("alice"))).To(Node().Label("Person").Bind("reachable")).Via(Plus(Step("KNOWS"))))
```

Find companies reachable through chains of KNOWS (between Persons) then WORKS_AT:

```go
Merge(Path().From(Node().Label("Person").Value(Val("alice"))).To(Node().Label("Company").Bind("co")).Via(Seq(
        Star(Thru("KNOWS", "Person")),
        Step("WORKS_AT"),
    )))
```

Find nodes reachable by either KNOWS or FOLLOWS edges (up to 5 hops):

```go
Merge(Path().From(Node().Label("Person").Value(Val("alice"))).To(Node().Label("Person").Bind("reached")).Via(Times(Alt(Step("KNOWS"), Step("FOLLOWS")), 1, 5)))
```

## 6. Expressions and Predicates

`Expr` is the single unified type for all value and boolean expressions. It covers:
- `Var` — a bound variable reference
- `Lit[T]` — a typed literal created via `Val()`
- Composed expressions: `Eq`, `Neq`, `Lt`, `Lte`, `Gt`, `Gte`, `And`, `Or`, `Not`, `ExprBuilder`

The `.Filter(expr)` query-builder step takes an `Expr`. `Val(true)` and `Val(false)` are valid `Expr` values usable directly as boolean constants.

Each comparison `Expr` takes two `Expr` values, allowing arbitrary nesting — the right-hand side of a comparison can itself be a composed expression. Expressions are built using a **fluent builder** starting from a `Var` or `Lit[T]`:

```go
Node().Bind("age").GetValue().Gt(Val(int64(30)))          // age > 30
Node().Bind("a").GetValue().Eq(Node().Bind("b").GetValue())                  // a == b
Val(int64(0)).Lte(Node().Bind("score").GetValue())        // 0 ≤ score
```

**Scalar comparison methods** (available on `ExprBuilder` and `Lit[T]`, each returns `ExprBuilder`; node references additionally support identity `Eq` and `Neq`):

| Method | Meaning |
|---|---|
| `.Eq(right)` | left == right |
| `.Neq(right)` | left != right |
| `.Lt(right)` | left < right |
| `.Lte(right)` | left ≤ right |
| `.Gt(right)` | left > right |
| `.Gte(right)` | left ≥ right |

**Boolean combinators** (methods on `ExprBuilder`, return `ExprBuilder`):

| Method / Function | Meaning |
|---|---|
| `.And(other)` | Conjunction |
| `.Or(other)` | Disjunction |
| `.Not()` | Negation |
| `All(p1, p2, ...)` | n-ary conjunction; `All()` ≡ `Val(true)` |
| `Any(p1, p2, ...)` | n-ary disjunction; `Any()` ≡ `Val(false)` |

`Val(true)` and `Val(false)` are first-class `Expr` values — boolean literal constants serving as the identity elements of `And` and `Or` respectively.

`ExprBuilder` implements `Expr` directly — it can be used anywhere an `Expr` is expected without an explicit conversion.

Example — filter friends that are older than the querying person:

```go
Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")),
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("age").To(Node().Label("Age").Bind("myAge")),
    Edge().From(Node().Label("Person").Bind("friend")).Label("age").To(Node().Label("Age").Bind("friendAge")),
)).Filter(Node().Bind("friendAge").GetValue().Gt(Node().Bind("myAge").GetValue()))
```

Example — filter friends by a constant age threshold:

```go
Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")),
    Edge().From(Node().Label("Person").Bind("friend")).Label("age").To(Node().Label("Age").Bind("a")),
)).Filter(Node().Bind("a").GetValue().Gt(Val(int64(30))))
```

Example — compound predicate with `All`:

```go
pred := All(
    Node().Bind("active").GetValue().Eq(Val(true)),
    Node().Bind("age").GetValue().Gt(Val(int64(18))),
    Node().Bind("score").GetValue().Gte(Val(int64(50))),
)

q := Match(Merge(
    Node().Label("Person").Bind("person"),
    Node().Label("Active").Bind("active"),
    Node().Label("Age").Bind("age"),
    Node().Label("Score").Bind("score"),
)).Filter(pred)
```

## 7. Mutations

Mutations modify the graph state. They are expressed through the same pattern vocabulary as queries, making the data manipulation language a natural extension of the query language.

### 7.1 Insert — Set Union

```
G := G ∪ pattern
```

Add concrete nodes and edges to the graph. All node references must be constructed with `Node().Value(Val(...))`.

```go
Insert(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
))
```

### 7.2 InsertFrom — Parameterized Insert

For each binding from a query, instantiate a pattern and insert it. Analogous to `INSERT INTO ... SELECT ...` in SQL.

```go
// For each friend of alice, create a RECOMMENDED edge to a product
InsertFrom(
    Match(Merge(
        Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("f")),
    )),
    Merge(
        Edge().From(Node().Label("Person").Bind("f")).Label("RECOMMENDED").To(Node().Label("Product").Value(Val("widget-x"))),
    ),
)
```

### 7.3 Delete — Set Difference

```
G := G \ matched_elements
```

Evaluate a query, then remove nodes bound to the target variables. Calling `Delete(query, true, vars...)` also removes incident edges (analogous to Cypher's `DETACH DELETE`).

```go
// Delete all inactive users and their edges
Delete(
    Match(Merge(
        Edge().From(Node().Label("Person").Bind("p")).Label("status").To(Node().Label("Status").Value(Val("inactive"))),
    )).Filter(Val(true)),
    true,
    Var("p"),
)
```

### 7.4 Rewrite — Graph Transformation

Match LHS, then replace with RHS. Variables shared between LHS and RHS are preserved (anchors). LHS-only edges are deleted, and LHS-only nodes are deleted together with their remaining incident edges; RHS-only elements are created.

```go
// Rename KNOWS edges to COLLEAGUE
Rewrite(
    Merge(Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS").To(Node().Label("Person").Bind("b"))),
    Merge(Edge().From(Node().Label("Person").Bind("a")).Label("COLLEAGUE").To(Node().Label("Person").Bind("b"))),
)
```

Since `a` and `b` appear in both LHS and RHS, the nodes are preserved. The KNOWS edge (LHS-only) is deleted and the COLLEAGUE edge (RHS-only) is created.

The RHS also accepts the entity transformations used by `Map`. Transforming a
bound node preserves its storage identity and all edges outside the matched
subgraph. If its resulting `(label, value)` already exists, Rewrite contracts
the two nodes and redirects the source node's incident edges.

```go
p := Node().Label("Person").Value(Val("alice")).Bind("p")

Rewrite(
    Merge(p),
    Node().Bind("p").WithLabel("User"),
)
```

Use an unconstrained binding expression on the RHS (`Node().Bind("p")`): the
constraints belong to the LHS match.

The RHS may also construct a new node from a computed scalar expression. This
uses the same validation and evaluation rules as `Map`:

```go
Rewrite(
    Merge(
        Node().Label("Salary").Value(Val(int64(1))).Bind("a"),
        Node().Label("Salary").Value(Val(int64(2))).Bind("b"),
    ),
    Node().Label("Salary").Value(Var("a").Value().Add(Var("b").Value())).Bind("total"),
)
```

More complex example — collapse a 2-hop path into a direct edge:

```go
// Turn Person-KNOWS->Person-KNOWS->Person into Person-KNOWS_TRANSITIVE->Person
// while preserving the intermediate node as an anchor.
Rewrite(
    Merge(
        Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS").To(Node().Label("Person").Bind("mid")),
        Edge().From(Node().Label("Person").Bind("mid")).Label("KNOWS").To(Node().Label("Person").Bind("b")),
    ),
    Merge(
        Node().Label("Person").Bind("mid"),
        Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS_TRANSITIVE").To(Node().Label("Person").Bind("b")),
    ),
)
```

Variable `mid` is preserved here because it appears in both LHS and RHS, even though the RHS keeps it only as an isolated node. Under the current Rewrite semantics, variables that appear only in LHS are deleted together with their remaining incident edges. Keep a variable in RHS when you want to preserve that node while replacing only the surrounding structure.

An edge binding can likewise be carried unchanged into RHS. The carried edge and
both of its endpoints remain in the graph, even when one endpoint is otherwise
not mentioned by RHS:

```go
a := Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS").To(Node().Label("Person").Bind("b"))
carried := Edge().Bind("kept")

Rewrite(
    Merge(a, carried.From(Node().Label("Person").Bind("a")).Label("WORKS_AT").To(Node().Label("Company").Bind("company"))),
    Merge(Node().Label("Person").Bind("a"), carried),
)
```

In RHS, a bound edge must be written as `Edge().Bind("kept")` without an
explicit label or endpoints. To change an edge, omit its binding from RHS and
construct the replacement edge explicitly.

### 7.5 Contract — Virtual or Persistent Subgraph Collapse

`Contract` is a `MapPart`. It replaces two or more bound nodes with a concrete
node; edges in the result graph are redirected to that node and duplicate edges
are deduplicated. Used in `Map`, it creates only a virtual result. Used in a
`Rewrite` RHS, the same contraction is persisted and also redirects external
stored edges.

```go
members := Match(Merge(
    Edge().From(Node().Label("Person").Bind("member")).Label("MEMBER_OF").To(Node().Label("Department").Bind("dept")),
))

// Virtual summary graph.
members.Map(Contract("member", "dept").Into("DeptGroup", Val("engineering-collapsed")))

// Persist the same contraction.
Rewrite(
    Merge(Edge().From(Node().Label("Person").Bind("member")).Label("MEMBER_OF").To(Node().Label("Department").Bind("dept"))),
    Contract("member", "dept").Into("DeptGroup", Val("engineering-collapsed")),
)
```

This is the operation the user described as "replace a specific subgraph with a node."

## 8. Binding Tables and graph.Relation

A `BindingTable` is the relational component of a query result. It is isomorphic to a relation.

```go
type VarKind int

const (
    VarKindNode VarKind = iota // variable binds a graph.Node from Node().Bind(...)
    VarKindEdge                // variable binds a graph.Edge from Edge().Bind(...)
    VarKindPath                // variable binds a graph.Path from Path().Bind(...)
)

type VarDecl struct {
    Name  Var
    Kind  VarKind
    Label Label  // node label for VarKindNode; edge label for VarKindEdge; unused for VarKindPath
}

// graph.Binding
type Binding map[query.Var]any  // graph.Node | graph.Edge | graph.Path | nil

// graph.BindingTable
type BindingTable struct {
    Schema []query.VarDecl
    Rows   chan Binding
}
```

What each `Binding` value holds depending on kind:

| `VarKind` | Go type in `Binding` | How to obtain |
|---|---|---|
| `VarKindNode` | `graph.Node` (label and typed value) | a `Node().Label(label).Bind("x")` in the pattern |
| `VarKindEdge` | `graph.Edge` | `Edge().Bind("e")` |
| `VarKindPath` | `graph.Path` (`[]graph.Edge`) | `Path().Bind("p")` |
| unbound (LeftJoin) | `nil` | unmatched optional side |

Each node binding already contains its full identity. `VarDecl.Label` records a statically known label constraint; an empty label means the result can contain nodes of different labels.

Example — match with both node and edge binding:

```go
Match(Merge(Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("f")).Bind("e")))
```

```
Schema: [{Name: "f", Kind: VarKindNode, Label: "Person"},
         {Name: "e", Kind: VarKindEdge, Label: "KNOWS"}]
Rows:
    {"f": graph.Node{Label: "Person", Value: Val("bob")},   "e": graph.Edge{From: graph.Node{Label: "Person", Value: Val("alice")}, Label: "KNOWS", To: graph.Node{Label: "Person", Value: Val("bob")}}}
    {"f": graph.Node{Label: "Person", Value: Val("carol")}, "e": graph.Edge{From: graph.Node{Label: "Person", Value: Val("alice")}, Label: "KNOWS", To: graph.Node{Label: "Person", Value: Val("carol")}}}
```

### graph.Relation — The Carrier

A `graph.Relation` pairs a `Pattern` with a `BindingTable`. It is the semantic result of evaluating any query:

```go
// graph.Relation
type Relation struct {
    Pattern  query.Pattern
    Bindings BindingTable
}
```

The Pattern describes the *shape* of matched subgraphs. The BindingTable provides the variable assignments. Together they represent a **set of subgraphs**:

```
Subgraphs(gr) = { Substitute(gr.Pattern, row) | row ∈ gr.Bindings.Rows }
```

For each row in the binding table, substitute variables in the pattern to obtain a concrete subgraph (a `graph.Subgraph` with fully materialized `graph.Node`s and `graph.Edge`s).

**Why graph.Relation?**

1. **Subgraph reconstruction.** A flat binding table loses structural information — you know *what* matched but not *how*. The pattern preserves the shape, enabling full subgraph reconstruction from bindings.

2. **Schema = Structure.** The pattern is a richer schema than a flat list of variable declarations: it captures topology (which edges connect which nodes), not just column names and types.

3. **Bridge to mutations.** A relation directly describes subgraphs to insert (`G := G ∪ Materialize(gr)`) or delete (`G := G \ Materialize(gr)`). This makes mutations a natural extension of queries rather than a separate language.

4. **Relational isomorphism.** `(Pattern, BindingTable) ≅ (Schema, Relation)`. All relational algebra optimizations (join reordering, predicate pushdown, projection pushdown) apply directly.

**Pattern evolution through operators:**

| Operator | Pattern Transformation |
|---|---|
| `Match(P)` | P itself |
| `A.Join(B)` | Merge of A.Pattern and B.Pattern (shared variables link them) |
| `A.LeftJoin(B)` | Merge (B side may be unbound) |
| `A.AntiJoin(B)` | A.Pattern only (B is a filter) |
| `A.Filter(pred)` | A.Pattern unchanged |
| `A.Project(vars)` | A.Pattern restricted to `vars` |
| `A.Union(B)` | A.Pattern (must be compatible with B.Pattern) |
| `A.Intersect(B)` | A.Pattern |
| `A.Diff(B)` | A.Pattern |
| `A.Rename(old, to)` | A.Pattern with variable renamed |
| `A.Distinct()` | A.Pattern unchanged |
| `A.Map(parts...)` | Shape inferred from output patterns and entity expressions |

**Example — reconstructing subgraphs:**

Query:
```go
q := Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")),
))
```

Result `graph.Relation`:
```
Pattern:  (Person:Val("alice")) -[KNOWS]-> (Person:?friend)
Bindings: [{friend: graph.Node{Label: "Person", Value: Val("bob")}},
           {friend: graph.Node{Label: "Person", Value: Val("carol")}}]
```

Reconstructed concrete subgraphs:
```
(Person:Val("alice")) -[KNOWS]-> (Person:Val("bob"))
(Person:Val("alice")) -[KNOWS]-> (Person:Val("carol"))
```

**Connection to mutations:**

A `graph.Relation` makes mutations algebraic. `InsertFrom` evaluates a source query to get a relation, then uses a target pattern with the same bindings to create new subgraphs:

```go
// Source query produces graph.Relation:
//   Pattern:  (Person:Val("alice")) -[KNOWS]-> (Person:?f)
//   Bindings: [{f: Val("bob")}, {f: Val("carol")}]
//
// InsertFrom uses the Bindings with a different Pattern:
//   (Person:?f) -[RECOMMENDED]-> (Product:Val("widget-x"))
//
// Materialized inserts:
//   (Person:Val("bob"))   -[RECOMMENDED]-> (Product:Val("widget-x"))
//   (Person:Val("carol")) -[RECOMMENDED]-> (Product:Val("widget-x"))
InsertFrom(
    Match(Merge(
        Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("f")),
    )),
    Merge(
        Edge().From(Node().Label("Person").Bind("f")).Label("RECOMMENDED").To(Node().Label("Product").Value(Val("widget-x"))),
    ),
)
```

Similarly, `Rewrite` matches LHS to get a relation, preserves shared LHS/RHS variables as anchors, deletes LHS-only edges and LHS-only nodes together with their remaining incident edges, and inserts only RHS-only elements using the same bindings — a graph-level analog of relational assignment over preserved anchors plus local delete-and-insert.

## 9. Complete Examples

### 9.1 Social Network Query

Find friends-of-friends who work at a specific company, excluding direct friends:

```go
// Direct friends of Alice
directFriends := Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("df")),
))

// Friends of friends who work at Acme
fof := Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("mid")),
    Edge().From(Node().Label("Person").Bind("mid")).Label("KNOWS").To(Node().Label("Person").Bind("fof")),
)).Join(Match(Merge(
    Edge().From(Node().Label("Person").Bind("fof")).Label("WORKS_AT").To(Node().Label("Company").Value(Val("Acme"))),
)))

// Rename "df" to "fof" for set difference
renamed := directFriends.Rename(Var("df"), Var("fof"))

// FoF minus direct friends
result := fof.Diff(renamed).Project(Var("fof"))
```

### 9.2 Path Reachability

Find all companies reachable from Alice through a chain of KNOWS and WORKS_AT:

```go
q := Match(Merge(Path().From(Node().Label("Person").Value(Val("alice"))).To(Node().Label("Company").Bind("co")).Via(Seq(Star(Thru("KNOWS", "Person")), Step("WORKS_AT")))))
```

### 9.3 Virtual View (Map)

Present `FOLLOWS` edges as `SUBSCRIBES` without touching the graph:

```go
// Read-only: FOLLOWS edges appear as SUBSCRIBES in the result graph.Relation.
// graph.Relation.Pattern = (Person:?a) -[SUBSCRIBES]-> (Person:?b)
// No write to G.
Match(Merge(Edge().From(Node().Label("Person").Bind("a")).Label("FOLLOWS").To(Node().Label("Person").Bind("b")))).Map(
    Merge(Edge().From(Node().Label("Person").Bind("a")).Label("SUBSCRIBES").To(Node().Label("Person").Bind("b"))),
)
```

Anonymous node — match any incoming `KNOWS` edge to Alice, expose only the source:

```go
// Match any person who knows Alice and bind the source
Match(Merge(Edge().From(Node().Label("Person").Bind("who")).Label("KNOWS").To(Node().Label("Person").Value(Val("alice")))))
// vs. anonymous intermediate node in a two-hop:
Match(Merge(
    Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node()),
    Edge().From(Node()).Label("KNOWS").To(Node().Label("Person").Bind("fof")),
))
// Note: two unconstrained Node() occurrences in one pattern are independent — they may match
// different nodes. Reuse the same Node().Label(label).Bind("x") in both positions if
// they must be the same node.
```

`Map` results are virtual. Their labels need not exist in the stored schema.
`InsertFrom(mappedQuery)` materializes the output only after checking all node
and edge labels and node value types against the registered schema. The entire
batch is validated before the first write. `Map` itself never registers labels.

### 9.4 Data Migration (Rewrite)

Move all FOLLOWS edges to SUBSCRIBES (graph modification):

```go
Rewrite(
    Merge(Edge().From(Node().Label("Person").Bind("a")).Label("FOLLOWS").To(Node().Label("Person").Bind("b"))),
    Merge(Edge().From(Node().Label("Person").Bind("a")).Label("SUBSCRIBES").To(Node().Label("Person").Bind("b"))),
)
```

### 9.5 Graph Summarization (Contract MapPart)

Collapse each department into a summary node:

```go
Match(Merge(
    Edge().From(Node().Label("Person").Bind("p")).Label("MEMBER_OF").To(Node().Label("Department").Bind("d")),
)).Map(Contract("p", "d").Into("Summary", Val("dept-summary")))
```

## 10. Mutations as Relational Algebra

The correspondence between graph mutations and relational set operations:

The left column uses the current Go API names; the middle column is algebraic shorthand.

| Graph Mutation | Relational Analogy | Set Operation |
|---|---|---|
| `Insert(pattern)` | `R := R ∪ tuples(pattern)` | Union of node/edge relations |
| `Delete(query, detach, vars...)` | `R := R \ π(query)` | Difference on matched node/edge relations |
| `InsertFrom(query, pattern)` | `INSERT INTO R SELECT ...` | Union with projected/transformed query |
| `Rewrite(lhs, rhs)` | `R := anchors(match(lhs), rhs) ∪ rhs_only(rhs) \ lhs_only(lhs)` | Anchored delete and union |

This parallel means that all optimization techniques from relational databases (view maintenance, incremental updates, transaction isolation) have natural analogs in this algebra.

## 11. Typing and Validation

Before execution, validation checks these invariants:

1. Explicit labels and entity kinds for a shared binding must agree. Omitted labels are wildcards.
2. `Union`, `Intersect`, and `Diff` require compatible binding names, kinds, and label declarations.
3. Matching labelled literals and inserting materialized nodes must respect registered value types. `Map` may create virtual labels and infers their types from expressions.
4. Referenced bindings must exist in the input. Typed references must have the declared node, edge, or path kind.
5. `Filter` requires a boolean expression. Logical operators require boolean operands.
6. Scalar equality is type-exact. Ordering requires a known matching string, integer, or float type. Label equalities in conjunctions and preceding filters can narrow a wildcard node's value type.
7. `Insert` requires concrete nodes with a label and value. `InsertFrom` validates the complete materialized output before any writes.
8. `Map` emits only its requested output parts. Source references must exist; concrete output nodes may introduce new bindings. Use `WithValue`, `WithLabel`, `WithFrom`, and `WithTo` for changes, rather than matching constraints on references.
9. Each label has one value type within a virtual output graph. Different labels can carry equal values without being the same node.
10. Anonymous `Node()` occurrences are independent. Reuse `Node().Bind("p")` when positions must refer to the same node.
11. `Path().Via(expr)` specifies a traversal; omitted endpoints are wildcards. A bound path can be passed through `Map(Path().Bind("route"))`.

## 12. Future Extensions

These are possible future algebraic operators, not current Go API.

- **Aggregations:** a future group-by operator for count, sum, min, max, avg.
- **Subqueries:** Nest a query inside a predicate (EXISTS, scalar subquery).
- **Computed expressions:** a future extend/add-derived-column operator.
- **Graph comparison:** Compute graph isomorphism or subgraph containment as a query.
- **Recursive queries:** Fixed-point operator for transitive closure beyond regular paths.
