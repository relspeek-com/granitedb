package datasetGenerator

import (
	"math/rand"

	"github.com/relspeek-com/granitedb/query"
)

type dataset struct {
	nodeLabels []NodeLabelSpec
	edgeLabels []query.Label
	nodes      []GeneratedNode
	edges      []GeneratedEdge
}

type GeneratedNode struct {
	Label query.Label
	Value query.Value
}

type GeneratedEdge struct {
	From  int
	To    int
	Label query.Label
}

type emitEdgeFunc func(GeneratedEdge) error

func GenerateDataset(cfg Config) (dataset, error) {
	ncfg, err := normaliseConfig(cfg)
	if err != nil {
		return dataset{}, err
	}
	return generateDataset(ncfg)
}

func generateDataset(ncfg normalisedConfig) (dataset, error) {
	r := rand.New(rand.NewSource(ncfg.Seed))
	nodes := generateNodes(ncfg, r)
	edges, err := generateEdges(ncfg, r, nodes)
	if err != nil {
		return dataset{}, err
	}

	return dataset{
		nodeLabels: ncfg.NodeLabels,
		edgeLabels: edgeLabels(ncfg.EdgeLabels),
		nodes:      nodes,
		edges:      edges,
	}, nil
}

func generateNodes(ncfg normalisedConfig, r *rand.Rand) []GeneratedNode {
	seen := map[nodeKey]struct{}{}
	nodes := make([]GeneratedNode, 0, ncfg.NumNodes)
	for i := 0; i < ncfg.NumNodes; {
		spec := pickNodeLabel(ncfg.NodeLabels, r)
		node := GeneratedNode{
			Label: spec.Label,
			Value: generateNodeValue(spec, i, r),
		}

		if appendUniqueNode(&nodes, seen, node) {
			i++
		}
	}
	return nodes
}

func pickNodeLabel(labels []NodeLabelSpec, r *rand.Rand) NodeLabelSpec {
	if len(labels) == 0 {
		return NodeLabelSpec{Label: "Node", ValueType: query.TypeString}
	}
	return labels[r.Intn(len(labels))]
}

func generateEdges(ncfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode) ([]GeneratedEdge, error) {
	edges := make([]GeneratedEdge, 0, ncfg.NumEdges)
	emit := func(edge GeneratedEdge) error {
		edges = append(edges, edge)
		return nil
	}
	err := ncfg.Shape.generateEdges(ncfg, r, nodes, emit)
	return edges, err
}

func pickEdgeLabel(labels []string, r *rand.Rand) query.Label {
	if len(labels) == 0 {
		return query.Label("RELATED_TO")
	}
	return query.Label(labels[r.Intn(len(labels))])
}

func edgeLabels(labels []string) []query.Label {
	out := make([]query.Label, 0, len(labels))
	for _, label := range labels {
		out = append(out, query.Label(label))
	}
	return out
}

type nodeKey struct {
	Label     query.Label
	ValueType query.ValueType
	Value     any
}

func appendUniqueNode(nodes *[]GeneratedNode, seen map[nodeKey]struct{}, node GeneratedNode) bool {
	key := keyForNode(node)
	if _, exists := seen[key]; exists {
		return false
	}
	seen[key] = struct{}{}
	*nodes = append(*nodes, node)
	return true
}

func keyForNode(node GeneratedNode) nodeKey {
	return nodeKey{
		Label:     node.Label,
		ValueType: node.Value.Type(),
		Value:     query.ToQueryValue(node.Value),
	}
}
