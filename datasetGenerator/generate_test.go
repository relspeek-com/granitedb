package datasetGenerator

import (
	"testing"

	"github.com/relspeek-com/granitedb/query"
)

func TestGenerateDataset_GeneratesExactUniqueNodeCount(t *testing.T) {
	dataset, err := GenerateDataset(Config{
		NumNodes: 4,
		Seed:     42,
		NodeLabels: []NodeLabelSpec{
			{Label: "Enabled", ValueType: query.TypeBool},
			{Label: "Verified", ValueType: query.TypeBool},
		},
	})
	if err != nil {
		t.Fatalf("GenerateDataset: %v", err)
	}
	if len(dataset.nodes) != 4 {
		t.Fatalf("expected 4 nodes, got %d", len(dataset.nodes))
	}

	seen := make(map[nodeKey]struct{}, len(dataset.nodes))
	for _, node := range dataset.nodes {
		key := keyForNode(node)
		if _, exists := seen[key]; exists {
			t.Fatalf("duplicate generated node: %#v", node)
		}
		seen[key] = struct{}{}
	}
}

func TestGenerateDataset_RejectsImpossibleUniqueNodeCount(t *testing.T) {
	_, err := GenerateDataset(Config{
		NumNodes: 3,
		NodeLabels: []NodeLabelSpec{
			{Label: "Enabled", ValueType: query.TypeBool},
		},
	})
	if err == nil {
		t.Fatal("expected impossible bool-only node config to fail")
	}
}
