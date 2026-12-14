package datasetGenerator

import (
	"testing"

	"github.com/relspeek-com/granitedb/query"
)

func TestGenerateDataset_EdgesAreUniqueForAllShapes(t *testing.T) {
	tests := []struct {
		name  string
		shape ShapeConfig
	}{
		{name: "random", shape: RandomConfig{}},
		{name: "sparse", shape: SparseConfig{}},
		{name: "dense", shape: DenseConfig{}},
		{name: "chain", shape: ChainConfig{}},
		{name: "tree", shape: TreeConfig{Branching: 2}},
		{name: "hub", shape: HubConfig{HubCount: 2}},
		{name: "complete", shape: CompleteConfig{}},
		{name: "components", shape: ComponentsConfig{ComponentCount: 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataset, err := GenerateDataset(Config{
				NumNodes:       5,
				NumEdges:       8,
				Seed:           42,
				AllowSelfLoops: false,
				NodeLabels: []NodeLabelSpec{
					{Label: "Node", ValueType: query.TypeString},
				},
				EdgeLabels: []string{"RELATED_TO"},
				Shape:      tt.shape,
			})
			if err != nil {
				t.Fatalf("GenerateDataset: %v", err)
			}
			if len(dataset.edges) != 8 {
				t.Fatalf("expected 8 edges, got %d", len(dataset.edges))
			}

			seen := make(map[edgeKey]struct{}, len(dataset.edges))
			for _, edge := range dataset.edges {
				if edge.From == edge.To {
					t.Fatalf("unexpected self loop: %#v", edge)
				}
				key := edgeKey{From: edge.From, To: edge.To, Label: edge.Label}
				if _, exists := seen[key]; exists {
					t.Fatalf("duplicate generated edge: %#v", edge)
				}
				seen[key] = struct{}{}
			}
		})
	}
}
