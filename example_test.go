package granitedb_test

import (
	"fmt"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/graph"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
)

// Find people Alice knows through one intermediary.
func ExampleSession_Query() {
	session := granitedb.NewSession(memstore.New())
	if err := session.RegisterNodeLabel("Person", query.TypeString); err != nil {
		panic(err)
	}
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		panic(err)
	}

	person := query.Node().Label("Person")
	knows := query.Edge().Label("KNOWS")
	alice := person.Value(query.Val("Alice"))
	bob := person.Value(query.Val("Bob"))
	carol := person.Value(query.Val("Carol"))

	_, err := session.Mutate(query.Insert(query.Merge(
		knows.From(alice).To(bob),
		knows.From(bob).To(carol),
	)))
	if err != nil {
		panic(err)
	}

	friend := person.Bind("friend")
	q := query.Match(
		knows.From(alice).To(friend),
		knows.From(friend).To(person.Bind("other")),
	)
	result, err := session.Query(q)
	if err != nil {
		panic(err)
	}

	for row := range result.Bindings.Rows {
		via := row["friend"].(graph.Node)
		other := row["other"].(graph.Node)
		fmt.Printf("%s via %s\n", query.ToQueryValue(other.Value), query.ToQueryValue(via.Value))
	}
	// Output: Carol via Bob
}
