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

type investorExample struct {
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

	store, err := seedInvestorStore()
	if err != nil {
		return err
	}
	session := granitedb.NewSession(store)
	for _, label := range []string{"Founder", "Startup", "Fund", "Market"} {
		session.RegisterLabel(label, query.TypeString)
	}

	graphDiagram, err := granitedb.RenderStoreMermaid(store)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "graph.mmd"), []byte(graphDiagram), 0o644); err != nil {
		return err
	}

	examples := []investorExample{
		{name: "hospital-backed-founders", description: "Find founders building hospital-focused startups that already have investor backing.", query: hospitalBackedFoundersQuery()},
		{name: "north-capital-portfolio", description: "Show which founders and startups belong to North Capital's portfolio.", query: northCapitalPortfolioQuery()},
		{name: "shared-hospital-market", description: "Find pairs of founders whose startups both sell into hospitals.", query: sharedHospitalMarketQuery()},
	}

	for _, example := range examples {
		logicalPlanDiagram, err := session.RenderLogicalPlanMermaid(example.query)
		if err != nil {
			return fmt.Errorf("plan %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-logical-plan.mmd", example.name)), []byte(logicalPlanDiagram), 0o644); err != nil {
			return err
		}

		physicalPlanDiagram, err := session.RenderPhysicalPlanMermaid(example.query)
		if err != nil {
			return fmt.Errorf("plan %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-physical-plan.mmd", example.name)), []byte(physicalPlanDiagram), 0o644); err != nil {
			return err
		}

		relation, err := session.Query(example.query)
		if err != nil {
			return fmt.Errorf("run %s: %w", example.name, err)
		}
		queryDiagram, err := granitedb.RenderQueryMermaidWithDescription(example.query, example.description)
		if err != nil {
			return fmt.Errorf("query diagram %s: %w", example.name, err)
		}
		if err := os.WriteFile(filepath.Join(outputDir, fmt.Sprintf("%s-query.mmd", example.name)), []byte(queryDiagram), 0o644); err != nil {
			return err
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

func seedInvestorStore() (store.PersistentStore, error) {
	s := memstore.New()
	for _, label := range []query.Label{"Founder", "Startup", "Fund", "Market"} {
		if err := s.RegisterNodeLabel(label, query.TypeString); err != nil {
			return nil, err
		}
	}
	for _, label := range []query.Label{"FOUNDED", "INVESTED_IN", "SELLS_TO", "PARTNERS_WITH"} {
		if err := s.RegisterEdgeLabel(label); err != nil {
			return nil, err
		}
	}
	nodeIDs, _, err := s.AddNodes(
		store.NodeInput{Label: "Founder", Value: query.Val("Alice Kim")},
		store.NodeInput{Label: "Founder", Value: query.Val("Tomas Reed")},
		store.NodeInput{Label: "Founder", Value: query.Val("Nina Patel")},
		store.NodeInput{Label: "Founder", Value: query.Val("Omar Diaz")},
		store.NodeInput{Label: "Startup", Value: query.Val("MediScan")},
		store.NodeInput{Label: "Startup", Value: query.Val("CareSync")},
		store.NodeInput{Label: "Startup", Value: query.Val("LedgerLoop")},
		store.NodeInput{Label: "Startup", Value: query.Val("FarmRoute")},
		store.NodeInput{Label: "Fund", Value: query.Val("North Capital")},
		store.NodeInput{Label: "Fund", Value: query.Val("River Ventures")},
		store.NodeInput{Label: "Market", Value: query.Val("Hospitals")},
		store.NodeInput{Label: "Market", Value: query.Val("Banks")},
		store.NodeInput{Label: "Market", Value: query.Val("Farms")},
	)
	if err != nil {
		return nil, err
	}

	_, _, err = s.AddEdges(
		store.EdgeInput{From: nodeIDs[0], To: nodeIDs[4], Label: "FOUNDED"},
		store.EdgeInput{From: nodeIDs[1], To: nodeIDs[5], Label: "FOUNDED"},
		store.EdgeInput{From: nodeIDs[2], To: nodeIDs[6], Label: "FOUNDED"},
		store.EdgeInput{From: nodeIDs[3], To: nodeIDs[7], Label: "FOUNDED"},
		store.EdgeInput{From: nodeIDs[8], To: nodeIDs[4], Label: "INVESTED_IN"},
		store.EdgeInput{From: nodeIDs[8], To: nodeIDs[5], Label: "INVESTED_IN"},
		store.EdgeInput{From: nodeIDs[9], To: nodeIDs[6], Label: "INVESTED_IN"},
		store.EdgeInput{From: nodeIDs[9], To: nodeIDs[7], Label: "INVESTED_IN"},
		store.EdgeInput{From: nodeIDs[4], To: nodeIDs[10], Label: "SELLS_TO"},
		store.EdgeInput{From: nodeIDs[5], To: nodeIDs[10], Label: "SELLS_TO"},
		store.EdgeInput{From: nodeIDs[6], To: nodeIDs[11], Label: "SELLS_TO"},
		store.EdgeInput{From: nodeIDs[7], To: nodeIDs[12], Label: "SELLS_TO"},
		store.EdgeInput{From: nodeIDs[4], To: nodeIDs[5], Label: "PARTNERS_WITH"},
		store.EdgeInput{From: nodeIDs[6], To: nodeIDs[7], Label: "PARTNERS_WITH"},
	)
	if err != nil {
		return nil, err
	}

	return s, nil
}

func hospitalBackedFoundersQuery() query.Query {
	return query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Founder").Bind("founder")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startup")).Bind("founded"),
		query.Edge().From(query.Node().Label("Fund").Bind("fund")).Label("INVESTED_IN").To(query.Node().Label("Startup").Bind("startup")).Bind("investment"),
		query.Edge().From(query.Node().Label("Startup").Bind("startup")).Label("SELLS_TO").To(query.Node().Label("Market").Value(query.Val("Hospitals"))).Bind("marketAccess"),
	))
}

func northCapitalPortfolioQuery() query.QueryBuilder {
	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Founder").Bind("founder")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startup")).Bind("founded"),
	))
	right := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Fund").Value(query.Val("North Capital"))).Label("INVESTED_IN").To(query.Node().Label("Startup").Bind("startup")).Bind("investment"),
	))
	return left.Join(right)
}

func sharedHospitalMarketQuery() query.Query {
	left := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Founder").Bind("founderA")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startupA")).Bind("foundedA"),
		query.Edge().From(query.Node().Label("Startup").Bind("startupA")).Label("SELLS_TO").To(query.Node().Label("Market").Bind("market")).Bind("sellsA"),
	))
	right := query.Match(query.Merge(
		query.Edge().From(query.Node().Label("Founder").Bind("founderB")).Label("FOUNDED").To(query.Node().Label("Startup").Bind("startupB")).Bind("foundedB"),
		query.Edge().From(query.Node().Label("Startup").Bind("startupB")).Label("SELLS_TO").To(query.Node().Label("Market").Bind("market")).Bind("sellsB"),
	))
	return left.Join(right).Filter(
		query.Node().Bind("founderA").GetValue().Lt(query.Node().Bind("founderB").GetValue()).And(
			query.Node().Bind("market").GetValue().Eq(query.Val("Hospitals")),
		),
	)
}
