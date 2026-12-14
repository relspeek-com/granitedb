package query

import (
	"testing"
)

var (
	_ func(NodeBuilder, Expr) NodeBuilder = NodeBuilder.Value
	_ NodeExpr                            = Node().Label("Person").Bind("person")
	_ NodeExpr                            = Node().Label("Person").Value(Val("alice"))
	_ NodeExpr                            = Node()
	_ PatternExpr                         = Node().Label("Person").Bind("person")
	_ PatternExpr                         = Node().Label("Person").Value(Val("alice"))
	_ PatternExpr                         = Node()
	_ PatternExpr                         = Edge().From(Node()).Label("KNOWS").To(Node()).Bind("edge")
	_ PatternExpr                         = Path().From(Node()).To(Node()).Via(Step("KNOWS")).Bind("path")
	_ Query                               = Match(Merge(Node().Label("Person").Bind("person")))
	_ Expr                                = Var("node").Value()
	_ Expr                                = Var("node").Label()
	_ NodeSource                          = Var("edge").From()
	_ NodeSource                          = Var("edge").To()
	_ Mutation                            = Insert(Merge(
		Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
	))
)

func TestPublicConstructionSurface(t *testing.T) {
	person := Node().Label("Person").Bind("person")
	friend := Node().Label("Person").Bind("friend")
	company := Node().Label("Company").Value(Val("Acme"))

	pattern := Merge(
		person,
		Edge().From(person).Label("KNOWS").To(friend).Bind("knows"),
		Path().From(friend).To(company).Via(Step("WORKS_AT")).Bind("employment"),
	)

	shape := Merge(Node().Label("Person").Bind("colleague"))
	query := Match(pattern).
		Filter(Node().Bind("person").GetValue().Neq(Val("alice"))).
		Intersect(Match(pattern)).
		Project(Var("person"), Var("friend")).
		Rename(Var("friend"), Var("colleague")).
		Distinct().
		Map(shape)

	mutation := InsertFrom(
		query,
		Merge(
			Edge().From(Node().Label("Person").Bind("colleague")).Label("WORKS_AT").To(Node().Label("Company").Value(Val("Acme"))),
		),
	)

	if _, ok := any(query).(QueryBuilder); !ok {
		t.Fatalf("Match(...).Filter(...).Intersect(...).Project(...).Rename(...).Distinct().Map(...) should remain a QueryBuilder")
	}
	if _, ok := any(mutation).(InsertFromMutation); !ok {
		t.Fatalf("InsertFrom(...) should remain constructible from the public surface")
	}
}
