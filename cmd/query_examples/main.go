package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type queryExample struct {
	name        string
	description string
	query       query.Query
}

func main() {
	outputDir := flag.String("out", ".", "directory for generated example files")
	flag.Parse()

	if err := run(*outputDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(outputDir string) error {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	if err := cleanupGeneratedFiles(outputDir); err != nil {
		return err
	}
	if err := writePlanExamples(outputDir); err != nil {
		return err
	}
	if err := writeCycleOverlayExample(outputDir); err != nil {
		return err
	}
	return nil
}

func cleanupGeneratedFiles(outputDir string) error {
	matches, err := filepath.Glob(filepath.Join(outputDir, "query-example-*"))
	if err != nil {
		return err
	}
	for _, match := range matches {
		if err := os.Remove(match); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func writePlanExamples(outputDir string) error {
	person := query.Node().Label("Person")
	knows := query.Edge().Label("KNOWS")

	examples := []queryExample{
		{
			name:        "implicit-join-chain",
			description: "Three connected KNOWS edges with implicit joins through shared node variables.",
			query: query.Match(query.Merge(
				knows.From(person.Bind("person")).To(person.Bind("friend")).Bind("knows1"),
				knows.From(person.Bind("friend")).To(person.Bind("friendOfFriend")).Bind("knows2"),
				knows.From(person.Bind("friendOfFriend")).To(person.Bind("friendOfFriend2")).Bind("knows3"),
			)),
		},
		{
			name:        "disconnected-components",
			description: "A disconnected bound node beside a literal-anchored edge leaf.",
			query: query.Match(query.Merge(
				person.Bind("isolated"),
				knows.From(person.Value(query.Val("alice"))).To(person.Bind("friend")).Bind("knows"),
				person.Value(query.Val("carol")),
			)),
		},
		{
			name:        "mixed-literal-and-bound-edges",
			description: "A bound friend variable shared across literal and non-literal edge predicates.",
			query: query.Match(query.Merge(
				knows.From(person.Value(query.Val("alice"))).To(person.Bind("friend")).Bind("knows1"),
				knows.From(person.Bind("friend")).To(person.Value(query.Val("carol"))).Bind("knows2"),
				knows.From(person.Bind("friend")).To(person.Bind("coworker")).Bind("knows3"),
			)),
		},
		{
			name:        "explicit-join-tree",
			description: "Two separate match branches combined with an explicit join.",
			query: query.Match(query.Merge(
				knows.From(person.Bind("person")).To(person.Bind("friend")).Bind("knows1"),
			)).Join(query.Match(query.Merge(
				person.Bind("person"),
				knows.From(person.Bind("friend")).To(person.Bind("friendOfFriend")).Bind("knows2"),
			))),
		},
		{
			name:        "filter-over-join",
			description: "A selection predicate applied above a disconnected join.",
			query: query.Match(query.Merge(
				person.Bind("isolated"),
				knows.From(person.Bind("from")).To(person.Bind("to")).Bind("knows"),
			)).Filter(query.Var("isolated").Value().Eq(query.Var("to").Value())),
		},
		{
			name:        "cycle-around-known-value",
			description: "A four-edge cycle anchored on a known Person value.",
			query:       query.Match(cycleAroundKnownValueQuery()),
		},
	}

	session := granitedb.NewSession(memstore.New())
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		return err
	}

	for _, example := range examples {
		planText, err := query.ExplainPlan(example.query)
		if err != nil {
			return fmt.Errorf("explain plan %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("query-example-%s-plan.txt", example.name)), []byte(planText), 0o644); err != nil {
			return err
		}

		queryDiagram, err := granitedb.RenderQueryMermaidWithDescription(example.query, example.description)
		if err != nil {
			return fmt.Errorf("query diagram %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("query-example-%s-query.mmd", example.name)), []byte(queryDiagram), 0o644); err != nil {
			return err
		}

		logicalDiagram, err := session.RenderLogicalPlanMermaid(example.query)
		if err != nil {
			return fmt.Errorf("logical plan %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("query-example-%s-logical-plan.mmd", example.name)), []byte(logicalDiagram), 0o644); err != nil {
			return err
		}
	}

	return nil
}

func writeCycleOverlayExample(outputDir string) error {
	store, err := seedCycleStore()
	if err != nil {
		return err
	}

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	q := query.Match(cycleAroundKnownValueQuery())

	relation, err := session.Query(q)
	if err != nil {
		return fmt.Errorf("run cycle overlay example: %w", err)
	}

	storeDiagram, err := granitedb.RenderStoreMermaid(store)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "query-example-cycle-store.mmd"), []byte(storeDiagram), 0o644); err != nil {
		return err
	}

	logicalDiagram, err := session.RenderLogicalPlanMermaid(q)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "query-example-cycle-logical-plan.mmd"), []byte(logicalDiagram), 0o644); err != nil {
		return err
	}

	physicalDiagram, err := session.RenderPhysicalPlanMermaid(q)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "query-example-cycle-physical-plan.mmd"), []byte(physicalDiagram), 0o644); err != nil {
		return err
	}

	queryDiagram, err := granitedb.RenderQueryMermaidWithDescription(q, "Cycle example used for store overlay rendering.")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "query-example-cycle-query.mmd"), []byte(queryDiagram), 0o644); err != nil {
		return err
	}

	overlays, err := granitedb.RenderStoreOverlayRowsMermaid(store, relation)
	if err != nil {
		return err
	}
	sort.Strings(overlays)
	for i, overlay := range overlays {
		path := filepath.Join(outputDir, fmt.Sprintf("query-example-cycle-overlay-%02d.mmd", i+1))
		if err := os.WriteFile(path, []byte(overlay), 0o644); err != nil {
			return err
		}
	}

	return nil
}

func cycleAroundKnownValueQuery() query.Pattern {
	return query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("d")).Label("KNOWS").To(query.Node().Label("Person").Bind("a")).Bind("da"),
		query.Edge().From(query.Node().Label("Person").Bind("a")).Label("KNOWS").To(query.Node().Label("Person").Bind("b")).Bind("ab"),
		query.Edge().From(query.Node().Label("Person").Bind("b")).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("c"))).Bind("bc"),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("c"))).Label("KNOWS").To(query.Node().Label("Person").Bind("d")).Bind("cd"),
	)
}

func seedCycleStore() (store.PersistentStore, error) {
	s := memstore.New()
	if err := s.RegisterNodeLabel("Person", query.TypeString); err != nil {
		return nil, err
	}
	if err := s.RegisterEdgeLabel("KNOWS"); err != nil {
		return nil, err
	}
	ids, _, err := s.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("a")},
		store.NodeInput{Label: "Person", Value: query.Val("b")},
		store.NodeInput{Label: "Person", Value: query.Val("c")},
		store.NodeInput{Label: "Person", Value: query.Val("d")},
		store.NodeInput{Label: "Person", Value: query.Val("e")},
		store.NodeInput{Label: "Person", Value: query.Val("f")},
	)
	if err != nil {
		return nil, err
	}

	_, _, err = s.AddEdges(
		store.EdgeInput{From: ids[0], To: ids[1], Label: "KNOWS"},
		store.EdgeInput{From: ids[1], To: ids[2], Label: "KNOWS"},
		store.EdgeInput{From: ids[2], To: ids[3], Label: "KNOWS"},
		store.EdgeInput{From: ids[3], To: ids[0], Label: "KNOWS"},
		store.EdgeInput{From: ids[4], To: ids[5], Label: "KNOWS"},
		store.EdgeInput{From: ids[5], To: ids[2], Label: "KNOWS"},
		store.EdgeInput{From: ids[3], To: ids[4], Label: "KNOWS"},
	)
	if err != nil {
		return nil, err
	}

	return s, nil
}
