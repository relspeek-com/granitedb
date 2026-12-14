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

type pathExample struct {
	name        string
	description string
	query       query.Query
}

func main() {
	outputDir := flag.String("out", ".", "directory for generated Mermaid files")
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
	if err := cleanupGeneratedMermaid(outputDir); err != nil {
		return err
	}

	store, err := seedPathStore()
	if err != nil {
		return err
	}
	session := granitedb.NewSession(store)
	if err := session.RegisterLabel("Location", query.TypeString); err != nil {
		return err
	}
	for _, label := range []query.Label{"ROAD", "RAIL", "FLIGHT"} {
		if err := session.RegisterEdgeLabel(label); err != nil {
			return err
		}
	}

	graphDiagram, err := granitedb.RenderStoreMermaid(store)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "graph.mmd"), []byte(graphDiagram), 0o644); err != nil {
		return err
	}

	for _, example := range pathExamples() {
		if err := writePathExample(outputDir, session, store, example); err != nil {
			return err
		}
	}

	return nil
}

func cleanupGeneratedMermaid(outputDir string) error {
	matches, err := filepath.Glob(filepath.Join(outputDir, "*.mmd"))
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

func writePathExample(outputDir string, session *granitedb.Session, store store.PersistentStore, example pathExample) error {
	queryDiagram, err := granitedb.RenderQueryMermaidWithDescription(example.query, example.description)
	if err != nil {
		return fmt.Errorf("query diagram %s: %w", example.name, err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-query.mmd", example.name)), []byte(queryDiagram), 0o644); err != nil {
		return err
	}

	logicalPlanDiagram, err := session.RenderLogicalPlanMermaid(example.query)
	if err != nil {
		return fmt.Errorf("logical plan %s: %w", example.name, err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-logical-plan.mmd", example.name)), []byte(logicalPlanDiagram), 0o644); err != nil {
		return err
	}

	physicalPlanDiagram, err := session.RenderPhysicalPlanMermaid(example.query)
	if err != nil {
		return fmt.Errorf("physical plan %s: %w", example.name, err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-physical-plan.mmd", example.name)), []byte(physicalPlanDiagram), 0o644); err != nil {
		return err
	}

	relation, err := session.Query(example.query)
	if err != nil {
		return fmt.Errorf("run %s: %w", example.name, err)
	}
	diagrams, err := granitedb.RenderStoreOverlayRowsMermaid(store, relation)
	if err != nil {
		return fmt.Errorf("render %s: %w", example.name, err)
	}
	sort.Strings(diagrams)
	for rowIndex, diagram := range diagrams {
		fileName := fmt.Sprintf("%s-%02d.mmd", example.name, rowIndex+1)
		if err := os.WriteFile(filepath.Join(outputDir, fileName), []byte(diagram), 0o644); err != nil {
			return err
		}
	}

	return nil
}

func pathExamples() []pathExample {
	return []pathExample{
		{
			name:        "single-road-step",
			description: "Single directed ROAD step from Prague to each directly reachable location.",
			query: query.Match(query.Merge(
				query.Path().From(query.Node().Label("Location").Value(query.Val("Prague"))).To(query.Node().Label("Location").Bind("destination")).Via(query.Step("ROAD")).Bind("path"),
			)),
		},
		{
			name:        "road-then-rail-sequence",
			description: "A two-part path: first a ROAD step, then a RAIL step.",
			query: query.Match(query.Merge(
				query.Path().From(query.Node().Label("Location").Value(query.Val("Prague"))).To(query.Node().Label("Location").Bind("destination")).Via(query.Seq(query.Step("ROAD"), query.Step("RAIL"))).Bind("path"),
			)),
		},
		{
			name:        "road-or-flight-alternation",
			description: "Alternative one-step path using either ROAD or FLIGHT.",
			query: query.Match(query.Merge(
				query.Path().From(query.Node().Label("Location").Value(query.Val("Prague"))).To(query.Node().Label("Location").Bind("destination")).Via(query.Alt(query.Step("ROAD"), query.Step("FLIGHT"))).Bind("path"),
			)),
		},
		{
			name:        "bounded-road-repeat",
			description: "All ROAD-only paths from Prague to a destination within one to three steps.",
			query: query.Match(query.Merge(
				query.Path().From(query.Node().Label("Location").Value(query.Val("Prague"))).To(query.Node().Label("Location").Bind("destination")).Via(query.Times(query.Step("ROAD"), 1, 3)).Bind("path").WithTraversal(query.PathTraversalDFS),
			)),
		},
		{
			name:        "bfs-through-locations",
			description: "One-or-more ROAD steps constrained to pass through Location nodes, executed with BFS traversal.",
			query: query.Match(query.Merge(
				query.Path().From(query.Node().Label("Location").Value(query.Val("Prague"))).To(query.Node().Label("Location").Bind("destination")).Via(query.Plus(query.Thru("ROAD", "Location"))).Bind("path").WithTraversal(query.PathTraversalBFS),
			)),
		},
	}
}

func seedPathStore() (store.PersistentStore, error) {
	s := memstore.New()
	if err := s.RegisterNodeLabel("Location", query.TypeString); err != nil {
		return nil, err
	}
	for _, label := range []query.Label{"ROAD", "RAIL", "FLIGHT"} {
		if err := s.RegisterEdgeLabel(label); err != nil {
			return nil, err
		}
	}
	nodeIDs, _, err := s.AddNodes(
		store.NodeInput{Label: "Location", Value: query.Val("Prague")},
		store.NodeInput{Label: "Location", Value: query.Val("Brno")},
		store.NodeInput{Label: "Location", Value: query.Val("Ostrava")},
		store.NodeInput{Label: "Location", Value: query.Val("Vienna")},
		store.NodeInput{Label: "Location", Value: query.Val("Berlin")},
		store.NodeInput{Label: "Location", Value: query.Val("Munich")},
	)
	if err != nil {
		return nil, err
	}

	_, _, err = s.AddEdges(
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[1], Label: "ROAD"},
		store.EdgeInput{From: nodeIDs[1], To: nodeIDs[2], Label: "ROAD"},
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[3], Label: "ROAD"},
		store.EdgeInput{From: nodeIDs[3], To: nodeIDs[5], Label: "ROAD"},
		store.EdgeInput{From: nodeIDs[5], To: nodeIDs[4], Label: "ROAD"},
		store.EdgeInput{From: nodeIDs[1], To: nodeIDs[4], Label: "RAIL"},
		store.EdgeInput{From: nodeIDs[3], To: nodeIDs[4], Label: "RAIL"},
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[4], Label: "FLIGHT"},
		store.EdgeInput{From: nodeIDs[2], To: nodeIDs[0], Label: "FLIGHT"},
	)
	if err != nil {
		return nil, err
	}

	return s, nil
}
