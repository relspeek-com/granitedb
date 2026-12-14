# Fluent query API

[Documentation](../README.md) · [Query algebra](algebra.md) · [Runnable example](../../example_test.go)

Examples omit the [query](../../query/) package prefix for brevity. In an
application, use `query.Match` for `Match`, for example. The [graph](../../graph/)
package defines the nodes, edges and paths returned in each row.

## Patterns and bindings

Builders are immutable values: a setter returns a copy, and setting the same
property again replaces its previous constraint. Setter order does not matter.

```go
p := Node().Bind("p")
alice := p.Value(Val("alice")).Label("Person")
q := Match(alice)
```

`p` still has no label or value constraint. `alice` matches one concrete node
and binds it as `p`. Its public binding is:

```go
graph.Binding{
    "p": graph.Node{Label: "Person", Value: Val("alice")},
}
```

Builders are also useful as reusable components. Branching from one does not
add constraints to the original or to its sibling branches:

```go
person := Node().Label("Person")
knows := Edge().Label("KNOWS")

alice := person.Value(Val("alice"))
bob := person.Value(Val("bob"))
aliceKnowsBob := knows.From(alice).To(bob).Bind("knows")
```

`person` still matches any `Person` and `knows` still matches any `KNOWS`
edge. This lets a query name its shared graph vocabulary once and specialize it
where it is used.

Node identity includes both label and value. `Person("alice")` and
`Account("alice")` are different nodes.

| Pattern | Constraint |
|---|---|
| `Node()` | Any node, no binding |
| `Node().Bind("p")` | Any node, bound as `p` |
| `Node().Label("Person")` | Any Person node |
| `Node().Value(Val("alice"))` | This typed value across all labels |
| `Node().Label("Person").Value(Val("alice"))` | One concrete node |
| `Edge()` | Any directed edge |
| `Edge().Label("KNOWS")` | Any KNOWS edge |
| `Edge().From(p)` | Any edge whose source binds as `p` |

An omitted constraint is a wildcard in a match. Stored nodes always have a
label and a value; partial matching does not create incomplete stored nodes.

`Merge` combines nodes, edges, paths, and nested patterns. It does not deduplicate
parts. Reusing a binding name joins those occurrences by entity identity.
Explicit labels for the same binding must agree.

```go
p := Node().Bind("p")
friend := Node().Bind("friend")
e := Edge().Bind("e")

q := Match(Merge(
    p.Label("Person"),
    e.From(p).To(friend).Label("KNOWS"),
))
```

`Match` also accepts individual parts directly, including `Match(p)`.

## Joining matches

To find people who know someone at Acme, build two queries that share the
`friend` binding. `Join` keeps pairs of rows where the same person is bound
to `friend`. Several friends may work at Acme, so project the person and
remove duplicate rows.

```go
person := Node().Label("Person")
friend := person.Bind("friend")
acme := Node().Label("Company").Value(Val("Acme"))

connections := Match(Edge().Label("KNOWS").From(person.Bind("p")).To(friend))
employees := Match(Edge().Label("WORKS_AT").From(friend).To(acme))
people := connections.Join(employees).Project(Var("p")).Distinct()
```

See the [operator table](algebra.md#operators) for outer joins, anti-joins
and set operations.

## Reading fields and filtering

Use `Var` to refer to an entity already bound by the input row. `Value` reads a
node value and `Label` reads a node or edge label. `From` and `To` read edge
endpoints as node expressions.

```go
p := Var("p")
e := Var("e")

people := Match(Node().Label("Person").Bind("p")).
    Filter(p.Value().Eq(Val("alice")))

relationships := Match(Edge().Bind("e")).
    Filter(e.Label().Eq(Val("KNOWS"))).
    Filter(e.From().GetLabel().Eq(Val("Person")))
```

The referenced binding must exist and have the right entity kind. For example,
`p.Value()` requires a node and `e.From()` requires an edge. These checks, as
well as any incompatible value or label type, are validation errors.

Equality compares typed values without implicit numeric conversions. Node `Eq`
and `Neq` compare full identities. Ordered scalar comparisons require a known
string, int64, or float64 type. A label predicate can establish that type:

```go
age := Var("age")
q := Match(Node().Bind("age")).
    Filter(age.Label().Eq(Val("Age"))).
    Filter(age.Value().Gt(Val(int64(18))))
```

`All`, `Any`, `And`, `Or`, and `Not` compose boolean expressions. Literals remain
explicit: use `Val("Person")` in an equality expression.

## Virtual output with Map

`Map` evaluates its requested output parts for each input row. It preserves row
multiplicity; use `Distinct()` to remove duplicate output rows.

```go
p := Node().Bind("p")
q := Match(p.Label("Person")).
    Map(p.WithLabel("Account").WithValue(Val("alice")))
```

`WithValue` and `WithLabel` produce modified node copies. Edge copies support
`WithLabel`, `WithFrom`, and `WithTo`. Source entities and stored data remain
unchanged.

```go
p := Node().Bind("p")
e := Edge().Bind("e")

q := Match(e.From(p).Label("KNOWS")).Map(
    p.WithValue(Val("alice")),
    e.WithFrom(p.WithValue(Val("alice"))).WithLabel("LIKES"),
)
```

All output expressions read the original input row. Changing a node does not
implicitly change an edge that refers to it; change the endpoint explicitly.
Bindings not included in the output are omitted. An expression preserves its
root binding name; use query `Rename` to rename an output binding.

Output patterns can also construct concrete entities:

```go
q := Match(Node().Label("Person").Bind("p")).Map(
    Node().Label("Category").Value(Val("customer")).Bind("category"),
)
```

### Computed output bindings

On the RHS of `Map`, `Node().Value(...)` also accepts an expression. Bind the
new node with `Bind`; use `Var` to read source bindings. This creates a virtual
node for every input row without changing the source entities:

```go
a := Var("a")
b := Var("b")

totals := Match(
    Node().Label("Salary").Bind("a"),
    Node().Label("Salary").Bind("b"),
).Map(
    Node().Label("Salary").Value(a.Value().Add(b.Value())).Bind("total"),
)
```

Computed values are valid only in output construction (`Map` and a `Rewrite`
RHS); `Match` node values must be literals. `Add` accepts two `int64` values or
two `float64` values—there is no implicit numeric conversion. The expression
result must also agree with the output label's known value type. `Value`,
`Label`, `From`, and `To` are checked against the binding schema before the
query runs.

New labels need no registration in `Map`. Each label must still have a single
value type within its virtual output graph. A new concrete node must specify
both its label and value; a source reference inherits them from its binding.
`Map(p.Label("Account"))` is not a label transformation; use `WithLabel`.

The current executor buffers mapped rows before returning them so materialization
and virtual type errors can be returned by `Session.Query`.

## Paths

`Path` has `From`, `To`, `Via`, `Bind`, and `WithTraversal`. A match requires an
explicit `Via` expression; endpoints may be omitted.

```go
route := Path().Bind("route")
q := Match(route.
    From(Node().Value(Val("alice"))).
    Via(Plus(Step("KNOWS"))))

pathsOnly := q.Map(route)
```

Use `Seq`, `Alt`, `Star`, `Plus`, and `Times` to compose path constraints.
`Step("")` matches any edge label. Path builders copy nested path expressions so
reusing a builder does not share mutable slices.

## Inserting mapped output

```go
p := Node().Bind("p")
virtual := Match(p.Label("Person")).Map(p.WithLabel("Account"))
mutation := InsertFrom(virtual)
```

`Map` does not register Account. `InsertFrom` requires every output node and edge
label to be registered and every node value to have the registered type. It
validates the complete materialized batch before its first write.

`InsertFrom(source, pattern)` is also available when the insertion shape is
specified separately. `Insert(Merge(...))` inserts a concrete pattern directly.

## Renamed API

| Previous API | Current API |
|---|---|
| `PatternOf(parts...)` | `Merge(parts...)` |
| `.Select(predicate)` | `.Filter(predicate)` |
| `.Construct(pattern)` | `.Map(parts...)` |
| `Node("Person")` | `Node().Label("Person")` |
| `EdgeBetween(from, label, to)` | `Edge().From(from).Label(label).To(to)` |
| `PathBetween(from, to, expr)` | `Path().From(from).To(to).Via(expr)` |
| Scalar binding reference | `Var("p").Value()` |

The old constructors and query methods have been removed. `Var` is also the
binding-name type for `Project`, `Rename`, and mutation targets. An
unconstrained `Node()` is an anonymous node builder.
