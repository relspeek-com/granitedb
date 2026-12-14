package query

import "testing"

func TestBuildersArePersistentAndOrderIndependent(t *testing.T) {
	base := Node().Bind("p")
	first := base.Label("Person").Value(Val("alice"))
	second := base.Value(Val("alice")).Label("Account").Label("Person")
	if first != second {
		t.Fatalf("setter order differs: %#v %#v", first, second)
	}
	if base.label != "" || base.value != nil {
		t.Fatal("base builder was mutated")
	}
	steps := []PathExpr{Step("KNOWS")}
	sequence := Seq(steps...)
	path := Path().Via(sequence)
	steps[0] = Step("OTHER")
	sequence.Steps[0] = Step("CHANGED")
	built := path.build()
	if built.Path.(PathSeq).Steps[0].(EdgeStep).Label != "KNOWS" {
		t.Fatal("path shares mutable state")
	}
	pattern := Merge(path)
	built.Path.(PathSeq).Steps[0] = Step("CHANGED_AGAIN")
	if pattern.PathEdges[0].Path.(PathSeq).Steps[0].(EdgeStep).Label != "KNOWS" {
		t.Fatal("built paths share mutable state")
	}
}

func TestEdgeAndPathBuildersCanBranchFromSharedComponents(t *testing.T) {
	person := Node().Label("Person")
	knows := Edge().Label("KNOWS")

	alice := person.Value(Val("alice"))
	bob := person.Value(Val("bob"))
	fromAlice := knows.From(alice)
	toBob := knows.To(bob)
	aliceKnowsBob := fromAlice.To(bob).Bind("knows")

	if person.label != "Person" || person.value != nil || person.bound {
		t.Fatalf("person base was mutated: %#v", person)
	}
	if knows.label != "KNOWS" || knows.from != nil || knows.to != nil || knows.bind != "" {
		t.Fatalf("edge base was mutated: %#v", knows)
	}
	if fromAlice.to != nil || toBob.from != nil {
		t.Fatalf("edge branches leaked constraints: from=%#v to=%#v", fromAlice, toBob)
	}

	edge := aliceKnowsBob.build()
	if edge.Label != "KNOWS" || edge.As != "knows" || edge.From != alice.build() || edge.To != bob.build() {
		t.Fatalf("unexpected composed edge: %#v", edge)
	}

	route := Path().From(alice).Via(Plus(Step("KNOWS")))
	toBobRoute := route.To(bob).Bind("route")
	toCarolRoute := route.To(person.Value(Val("carol"))).Bind("route")
	if route.to != nil || route.bind != "" {
		t.Fatalf("path base was mutated: %#v", route)
	}
	if toBobRoute.build().To != bob.build() || toCarolRoute.build().To != person.Value(Val("carol")).build() {
		t.Fatalf("path branches did not retain independent endpoints: %#v %#v", toBobRoute, toCarolRoute)
	}
}
