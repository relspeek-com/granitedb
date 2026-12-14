package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/relspeek-com/granitedb"
	datasetgenerator "github.com/relspeek-com/granitedb/datasetGenerator"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
)

type datasetExample struct {
	Name   string
	Config datasetgenerator.Config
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

	for _, example := range datasetExamples() {
		if err := writeShapeMermaid(outputDir, example); err != nil {
			return err
		}
	}
	return nil
}

func datasetExamples() []datasetExample {
	baseLabels := []datasetgenerator.NodeLabelSpec{
		{Label: "Person", ValueType: query.TypeString},
	}
	baseEdges := []string{"FRIENDS_WITH"}

	return []datasetExample{
		{
			Name: "random",
			Config: datasetgenerator.Config{
				NumNodes:   6,
				NumEdges:   8,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.RandomConfig{},
			},
		},
		{
			Name: "sparse",
			Config: datasetgenerator.Config{
				NumNodes:   6,
				NumEdges:   5,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.SparseConfig{},
			},
		},
		{
			Name: "dense",
			Config: datasetgenerator.Config{
				NumNodes:   6,
				NumEdges:   16,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.DenseConfig{},
			},
		},
		{
			Name: "chain",
			Config: datasetgenerator.Config{
				NumNodes:   6,
				NumEdges:   8,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.ChainConfig{},
			},
		},
		{
			Name: "tree",
			Config: datasetgenerator.Config{
				NumNodes:   7,
				NumEdges:   8,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.TreeConfig{Branching: 2},
			},
		},
		{
			Name: "hub",
			Config: datasetgenerator.Config{
				NumNodes:   7,
				NumEdges:   10,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.HubConfig{HubCount: 1},
			},
		},
		{
			Name: "complete",
			Config: datasetgenerator.Config{
				NumNodes:   5,
				NumEdges:   5 * (5 - 1),
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.CompleteConfig{},
			},
		},
		{
			Name: "components",
			Config: datasetgenerator.Config{
				NumNodes:   9,
				NumEdges:   9,
				Seed:       42,
				NodeLabels: baseLabels,
				EdgeLabels: baseEdges,
				Shape:      datasetgenerator.ComponentsConfig{ComponentCount: 3},
			},
		},
	}
}

func writeShapeMermaid(outputDir string, example datasetExample) error {
	store := memstore.New()
	session := granitedb.NewSession(store)

	dataset, err := datasetgenerator.GenerateDataset(example.Config)
	if err != nil {
		return fmt.Errorf("generate %s dataset: %w", example.Name, err)
	}

	result, err := datasetgenerator.LoadDataset(session, dataset)
	if err != nil {
		return fmt.Errorf("load %s dataset: %w", example.Name, err)
	}

	diagram, err := granitedb.RenderStoreMermaid(store)
	if err != nil {
		return fmt.Errorf("render %s Mermaid: %w", example.Name, err)
	}

	outputPath := filepath.Join(outputDir, fmt.Sprintf("dataset-%s-store.mmd", example.Name))
	if err := os.WriteFile(outputPath, []byte(diagram), 0o644); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n", outputPath)
	fmt.Printf("%s: created nodes=%d edges=%d\n", example.Name, result.NodesCreated, result.EdgesCreated)
	return nil
}
