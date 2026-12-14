package query

import (
	"reflect"
	"strings"
	"testing"
)

func indexOfLineContaining(lines []string, needle string) int {
	for i, line := range lines {
		if strings.Contains(line, needle) {
			return i
		}
	}
	return -1
}

func logSkippedPlanExample(t *testing.T, name string, q Query) {
	t.Helper()

	planText, err := ExplainPlan(q)
	if err != nil {
		t.Fatalf("expected plan explanation for %s to succeed, got %v", name, err)
	}
	t.Logf("%s:\n%s", name, planText)
	t.Skip("exploratory plan example; run with -v when comparing heuristics")
}

func TestExplainPlan_DisconnectedPattern_PrefersLiteralLeaf(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(
		Node().Label("Person").Bind("isolated"),
		Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Value(Val("bob"))),
	)))
	if err != nil {
		t.Fatalf("expected plan explanation to succeed, got %v", err)
	}

	lines := strings.Split(strings.TrimSpace(planText), "\n")
	if len(lines) < 5 {
		t.Fatalf("expected multi-line plan output, got %q", planText)
	}
	edgeIndex := indexOfLineContaining(lines, "MatchEdge")
	nodeIndex := indexOfLineContaining(lines, "MatchBoundNode")
	if edgeIndex == -1 {
		t.Fatalf("expected plan to contain MatchEdge leaf, got %q", planText)
	}
	if nodeIndex == -1 {
		t.Fatalf("expected plan to contain MatchBoundNode leaf, got %q", planText)
	}
	if edgeIndex >= nodeIndex {
		t.Fatalf("expected heuristic to place const edge leaf before disconnected bound node, got %q", planText)
	}
	if !strings.Contains(planText, "shared=[]") {
		t.Fatalf("expected disconnected join to show no shared vars, got %q", planText)
	}
}

func TestExplainPlan_ConnectedEdges_ShowsSharedJoinVariable(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows1"),
		Edge().From(Node().Label("Person").Bind("friend")).Label("KNOWS").To(Node().Label("Person").Bind("friendOfFriend")).Bind("knows2"),
	)))
	if err != nil {
		t.Fatalf("expected plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "shared=[friend]") {
		t.Fatalf("expected connected join to show shared variable, got %q", planText)
	}
	if !strings.Contains(planText, "bind=knows1") || !strings.Contains(planText, "bind=knows2") {
		t.Fatalf("expected plan to render both edge leaves, got %q", planText)
	}
}

func TestPlan_PathPattern_ProducesPathLeaf(t *testing.T) {
	pathEdge := Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Plus(Step("KNOWS"))).Bind("path")

	plan, err := Plan(Match(Merge(pathEdge)))
	if err != nil {
		t.Fatalf("expected path plan to succeed, got %v", err)
	}
	pathPlan, ok := plan.(MatchPathPlan)
	if !ok {
		t.Fatalf("expected MatchPathPlan, got %T", plan)
	}
	if pathPlan.PathEdge != pathEdge.build() {
		t.Fatalf("expected planned path edge %#v, got %#v", pathEdge, pathPlan.PathEdge)
	}
	wantSchema := []VarDecl{
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("path"), Kind: VarKindPath},
	}
	if got := pathPlan.Schema; !reflect.DeepEqual(got, wantSchema) {
		t.Fatalf("expected schema %#v, got %#v", wantSchema, got)
	}
}

func TestPlan_Project_UsesRequestedSchemaOrderAndDeduplicatesVars(t *testing.T) {
	plan, err := Plan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person", "friend"))
	if err != nil {
		t.Fatalf("expected project plan to succeed, got %v", err)
	}

	project, ok := plan.(ProjectPlan)
	if !ok {
		t.Fatalf("expected ProjectPlan, got %T", plan)
	}
	wantVars := []Var{"friend", "person"}
	if !reflect.DeepEqual(project.Vars, wantVars) {
		t.Fatalf("expected vars %#v, got %#v", wantVars, project.Vars)
	}
	wantSchema := []VarDecl{
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(project.Schema, wantSchema) {
		t.Fatalf("expected schema %#v, got %#v", wantSchema, project.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("friend"),
		Node().Label("Person").Bind("person"),
	)
	if !reflect.DeepEqual(project.Pattern, wantPattern) {
		t.Fatalf("expected pattern %#v, got %#v", wantPattern, project.Pattern)
	}
}

func TestPlan_Distinct_PreservesInputPatternAndSchema(t *testing.T) {
	plan, err := Plan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person").Distinct())
	if err != nil {
		t.Fatalf("expected distinct planning to succeed, got %v", err)
	}

	distinct, ok := plan.(DistinctPlan)
	if !ok {
		t.Fatalf("expected DistinctPlan, got %T", plan)
	}
	wantSchema := []VarDecl{
		{Name: Var("friend"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
	}
	if !reflect.DeepEqual(distinct.Schema, wantSchema) {
		t.Fatalf("expected schema %#v, got %#v", wantSchema, distinct.Schema)
	}
	wantPattern := Merge(
		Node().Label("Person").Bind("friend"),
		Node().Label("Person").Bind("person"),
	)
	if !reflect.DeepEqual(distinct.Pattern, wantPattern) {
		t.Fatalf("expected pattern %#v, got %#v", wantPattern, distinct.Pattern)
	}
}

func TestExplainPlan_Distinct_RendersLogicalNode(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(Node().Label("Person").Bind("person"))).Distinct())
	if err != nil {
		t.Fatalf("expected distinct plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Distinct") {
		t.Fatalf("expected plan explanation to contain Distinct, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[person:node(Person)]") {
		t.Fatalf("expected plan explanation to include distinct schema, got %q", planText)
	}
}

func TestPlan_Rename_PreservesSchemaOrderAndRenamesPattern(t *testing.T) {
	pathEdge := Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Plus(Step("KNOWS"))).Bind("path")
	plan, err := Plan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
		pathEdge,
	)).Rename("friend", "colleague"))
	if err != nil {
		t.Fatalf("expected rename plan to succeed, got %v", err)
	}

	rename, ok := plan.(RenamePlan)
	if !ok {
		t.Fatalf("expected RenamePlan, got %T", plan)
	}
	if rename.Old != "friend" || rename.New != "colleague" {
		t.Fatalf("expected friend -> colleague rename, got %#v", rename)
	}
	wantSchema := []VarDecl{
		{Name: Var("person"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("colleague"), Kind: VarKindNode, Label: Label("Person")},
		{Name: Var("knows"), Kind: VarKindEdge, Label: Label("KNOWS")},
		{Name: Var("path"), Kind: VarKindPath},
	}
	if !reflect.DeepEqual(rename.Schema, wantSchema) {
		t.Fatalf("expected schema %#v, got %#v", wantSchema, rename.Schema)
	}
	wantPattern := Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("colleague")).Bind("knows"),
		Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("colleague")).Via(Plus(Step("KNOWS"))).Bind("path"),
	)
	if !reflect.DeepEqual(rename.Pattern, wantPattern) {
		t.Fatalf("expected pattern %#v, got %#v", wantPattern, rename.Pattern)
	}
}

func TestPlan_Rename_EdgeAndPathBindings(t *testing.T) {
	pathEdge := Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Plus(Step("KNOWS"))).Bind("path")

	edgePlan, err := Plan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Rename("knows", "relationship"))
	if err != nil {
		t.Fatalf("expected edge rename plan to succeed, got %v", err)
	}
	if got, want := edgePlan.(RenamePlan).Pattern, Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("relationship"),
	); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected edge-renamed pattern %#v, got %#v", want, got)
	}

	pathPlan, err := Plan(Match(Merge(pathEdge)).Rename("path", "route"))
	if err != nil {
		t.Fatalf("expected path rename plan to succeed, got %v", err)
	}
	if got, want := pathPlan.(RenamePlan).Pattern, Merge(
		Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Plus(Step("KNOWS"))).Bind("route"),
	); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected path-renamed pattern %#v, got %#v", want, got)
	}
}

func TestExplainPlan_Project_RendersRequestedSchema(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Project("friend", "person"))
	if err != nil {
		t.Fatalf("expected project plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Project") {
		t.Fatalf("expected plan to contain Project, got %q", planText)
	}
	if !strings.Contains(planText, "vars=[friend, person]") {
		t.Fatalf("expected projected vars in plan, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[friend:node(Person), person:node(Person)]") {
		t.Fatalf("expected requested-order schema in plan, got %q", planText)
	}
}

func TestExplainPlan_Rename_RendersRenamedSchema(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
	)).Rename("friend", "colleague"))
	if err != nil {
		t.Fatalf("expected rename plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "Rename") {
		t.Fatalf("expected plan to contain Rename, got %q", planText)
	}
	if !strings.Contains(planText, "rename=friend -> colleague") {
		t.Fatalf("expected rename details in plan, got %q", planText)
	}
	if !strings.Contains(planText, "schema=[person:node(Person), colleague:node(Person), knows:edge(KNOWS)]") {
		t.Fatalf("expected renamed schema in plan, got %q", planText)
	}
}

func TestExplainPlan_PathPattern_RendersPathLeaf(t *testing.T) {
	planText, err := ExplainPlan(Match(Merge(
		Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Plus(Step("KNOWS"))).Bind("path").WithTraversal(PathTraversalBFS),
	)))
	if err != nil {
		t.Fatalf("expected path plan explanation to succeed, got %v", err)
	}
	if !strings.Contains(planText, "MatchPath") {
		t.Fatalf("expected plan to contain MatchPath leaf, got %q", planText)
	}
	if !strings.Contains(planText, "bind=path") || !strings.Contains(planText, "traversal=bfs") {
		t.Fatalf("expected path details in plan, got %q", planText)
	}
}

func TestExplainPlan_PathPattern_RejectsUnsupportedTraversal(t *testing.T) {
	_, err := ExplainPlan(Match(Merge(
		Path().From(Node().Label("Person").Bind("person")).To(Node().Label("Person").Bind("friend")).Via(Step("KNOWS")).WithTraversal(PathTraversalType(99)),
	)))
	if err == nil {
		t.Fatal("expected unsupported traversal error")
	}
	if !strings.Contains(err.Error(), "unsupported path traversal type 99") {
		t.Fatalf("expected unsupported traversal error, got %q", err)
	}
}

func TestExplainPlan_Example_ImplicitJoinChain(t *testing.T) {
	logSkippedPlanExample(t, "implicit join chain", Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows1"),
		Edge().From(Node().Label("Person").Bind("friend")).Label("KNOWS").To(Node().Label("Person").Bind("friendOfFriend")).Bind("knows2"),
		Edge().From(Node().Label("Person").Bind("friendOfFriend")).Label("KNOWS").To(Node().Label("Person").Bind("friendOfFriend2")).Bind("knows3"),
	)))
}

func TestExplainPlan_Example_DisconnectedComponents(t *testing.T) {
	logSkippedPlanExample(t, "disconnected components", Match(Merge(
		Node().Label("Person").Bind("isolated"),
		Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows"),
		Node().Label("Person").Value(Val("carol")),
	)))
}

func TestExplainPlan_Example_MixedLiteralAndBoundEdges(t *testing.T) {
	logSkippedPlanExample(t, "mixed literal and bound edges", Match(Merge(
		Edge().From(Node().Label("Person").Value(Val("alice"))).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows1"),
		Edge().From(Node().Label("Person").Bind("friend")).Label("KNOWS").To(Node().Label("Person").Value(Val("carol"))).Bind("knows2"),
		Edge().From(Node().Label("Person").Bind("friend")).Label("KNOWS").To(Node().Label("Person").Bind("coworker")).Bind("knows3"),
	)))
}

func TestExplainPlan_Example_ExplicitJoinTree(t *testing.T) {
	left := Match(Merge(
		Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("knows1"),
	))
	right := Match(Merge(
		Node().Label("Person").Bind("person"),
		Edge().From(Node().Label("Person").Bind("friend")).Label("KNOWS").To(Node().Label("Person").Bind("friendOfFriend")).Bind("knows2"),
	))
	logSkippedPlanExample(t, "explicit join tree", left.Join(right))
}

func TestExplainPlan_Example_FilterOverJoin(t *testing.T) {
	logSkippedPlanExample(t, "filter over join", Match(Merge(
		Node().Label("Person").Bind("isolated"),
		Edge().From(Node().Label("Person").Bind("from")).Label("KNOWS").To(Node().Label("Person").Bind("to")).Bind("knows"),
	)).Filter(Node().Bind("isolated").GetValue().Eq(Node().Bind("to").GetValue())))
}

func TestExplainPlan_Example_CycleAroundKnownValue(t *testing.T) {
	logSkippedPlanExample(t, "cycle around known value", Match(Merge(
		Edge().From(Node().Label("Person").Bind("d")).Label("KNOWS").To(Node().Label("Person").Bind("a")).Bind("da"),
		Edge().From(Node().Label("Person").Bind("a")).Label("KNOWS").To(Node().Label("Person").Bind("b")).Bind("ab"),
		Edge().From(Node().Label("Person").Bind("b")).Label("KNOWS").To(Node().Label("Person").Value(Val("c"))).Bind("bc"),
		Edge().From(Node().Label("Person").Value(Val("c"))).Label("KNOWS").To(Node().Label("Person").Bind("d")).Bind("cd"),
	)))
}
