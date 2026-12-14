package datasetGenerator

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"math/rand"
	"strings"
)

type GraphShape string

const defaultBatchSize = 10_000
const DefaultSeed = int64(69674242064)

const (
	GRAPH_SHAPE_SPARSE     GraphShape = "sparse"
	GRAPH_SHAPE_DENSE      GraphShape = "dense"
	GRAPH_SHAPE_RANDOM     GraphShape = "random"
	GRAPH_SHAPE_CHAIN      GraphShape = "chain"
	GRAPH_SHAPE_TREE       GraphShape = "tree"
	GRAPH_SHAPE_HUB        GraphShape = "hub"
	GRAPH_SHAPE_COMPLETE   GraphShape = "complete"
	GRAPH_SHAPE_COMPONENTS GraphShape = "components"
)

type Config struct {
	NumNodes   int
	NumEdges   int
	Seed       int64
	NodeLabels []NodeLabelSpec
	EdgeLabels []string

	AllowSelfLoops bool

	Shape    ShapeConfig
	Progress ProgressFunc
}

type ShapeConfig interface {
	Shape() GraphShape
	generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error
}

type TreeConfig struct {
	Branching int
}
type HubConfig struct {
	HubCount int
}
type ComponentsConfig struct {
	ComponentCount int
}
type SparseConfig struct{}
type DenseConfig struct{}
type RandomConfig struct{}
type CompleteConfig struct{}
type ChainConfig struct{}

func (c TreeConfig) Shape() GraphShape       { return GRAPH_SHAPE_TREE }
func (c HubConfig) Shape() GraphShape        { return GRAPH_SHAPE_HUB }
func (c ComponentsConfig) Shape() GraphShape { return GRAPH_SHAPE_COMPONENTS }
func (c SparseConfig) Shape() GraphShape     { return GRAPH_SHAPE_SPARSE }
func (c DenseConfig) Shape() GraphShape      { return GRAPH_SHAPE_DENSE }
func (c RandomConfig) Shape() GraphShape     { return GRAPH_SHAPE_RANDOM }
func (c CompleteConfig) Shape() GraphShape   { return GRAPH_SHAPE_COMPLETE }
func (c ChainConfig) Shape() GraphShape      { return GRAPH_SHAPE_CHAIN }

type NodeLabelSpec struct {
	Label     query.Label
	ValueType query.ValueType
}

type normalisedConfig struct {
	Config
	BatchSize int
}

func normaliseConfig(cfg Config) (normalisedConfig, error) {
	if cfg.NumEdges < 0 {
		return normalisedConfig{}, fmt.Errorf("NumEdges must be >= 0")
	}

	if cfg.Seed == 0 {
		cfg.Seed = DefaultSeed
	}
	if cfg.Shape == nil {
		cfg.Shape = RandomConfig{}
	}

	normalizedShape, err := normalizeShapeConfig(cfg.Shape, cfg.NumNodes)
	if err != nil {
		return normalisedConfig{}, err
	}
	cfg.Shape = normalizedShape

	if err := validateGraphShape(cfg.Shape.Shape()); err != nil {
		return normalisedConfig{}, err
	}
	if len(cfg.NodeLabels) == 0 {
		cfg.NodeLabels = []NodeLabelSpec{{Label: "Node", ValueType: query.TypeString}}
	}
	if len(cfg.EdgeLabels) == 0 {
		cfg.EdgeLabels = []string{"RELATED_TO"}
	}
	normalizedNodeLabels, err := normalizeNodeLabels(cfg.NodeLabels)
	if err != nil {
		return normalisedConfig{}, err
	}
	cfg.NodeLabels = normalizedNodeLabels

	if err := validateNodeCount(cfg); err != nil {
		return normalisedConfig{}, err
	}

	normalizedEdgeLabels, err := normalizeEdgeLabels(cfg.EdgeLabels)
	if err != nil {
		return normalisedConfig{}, err
	}
	cfg.EdgeLabels = normalizedEdgeLabels

	if err := validateEdgeCount(cfg); err != nil {
		return normalisedConfig{}, err
	}

	return normalisedConfig{
		Config:    cfg,
		BatchSize: defaultBatchSize,
	}, nil
}

func normalizeShapeConfig(shape ShapeConfig, nodeCount int) (ShapeConfig, error) {
	switch typed := shape.(type) {
	case RandomConfig, SparseConfig, ChainConfig, DenseConfig, CompleteConfig:
		return shape, nil
	case TreeConfig:
		if typed.Branching < 0 {
			return nil, fmt.Errorf("Branching must be >= 0")
		}
		if typed.Branching == 0 {
			typed.Branching = 2
		}
		return typed, nil
	case HubConfig:
		if typed.HubCount < 0 {
			return nil, fmt.Errorf("HubCount must be >= 0")
		}
		if typed.HubCount == 0 {
			typed.HubCount = 1
		}
		return typed, nil
	case ComponentsConfig:
		if typed.ComponentCount < 0 {
			return nil, fmt.Errorf("ComponentCount must be >= 0")
		}
		if typed.ComponentCount == 0 && nodeCount > 0 {
			typed.ComponentCount = min(2, nodeCount)
		}
		if typed.ComponentCount > nodeCount {
			return nil, fmt.Errorf("ComponentCount=%d must not exceed NumNodes=%d", typed.ComponentCount, nodeCount)
		}
		return typed, nil
	default:
		return nil, fmt.Errorf("unsupported shape config %T", shape)
	}
}

func validateGraphShape(shape GraphShape) error {
	switch shape {
	case GRAPH_SHAPE_SPARSE,
		GRAPH_SHAPE_DENSE,
		GRAPH_SHAPE_RANDOM,
		GRAPH_SHAPE_CHAIN,
		GRAPH_SHAPE_TREE,
		GRAPH_SHAPE_HUB,
		GRAPH_SHAPE_COMPLETE,
		GRAPH_SHAPE_COMPONENTS:
		return nil
	default:
		return fmt.Errorf("unknown graph shape %q", shape)
	}
}

func normalizeNodeLabels(labels []NodeLabelSpec) ([]NodeLabelSpec, error) {
	out := make([]NodeLabelSpec, 0, len(labels))
	seen := make(map[query.Label]query.ValueType, len(labels))
	for i, spec := range labels {
		label := query.Label(strings.TrimSpace(string(spec.Label)))
		if label == "" {
			return nil, fmt.Errorf("NodeLabels[%d].Label must not be empty", i)
		}
		if !isSupportedValueType(spec.ValueType) {
			return nil, fmt.Errorf("NodeLabels[%d].ValueType is unsupported: %d", i, spec.ValueType)
		}
		if previous, ok := seen[label]; ok {
			if previous != spec.ValueType {
				return nil, fmt.Errorf("node label %q has conflicting value types", label)
			}
			continue
		}
		seen[label] = spec.ValueType
		out = append(out, NodeLabelSpec{
			Label:     label,
			ValueType: spec.ValueType,
		})
	}
	return out, nil
}

func normalizeEdgeLabels(labels []string) ([]string, error) {
	out := make([]string, 0, len(labels))
	seen := make(map[string]struct{}, len(labels))
	for i, raw := range labels {
		label := strings.TrimSpace(raw)
		if label == "" {
			return nil, fmt.Errorf("EdgeLabels[%d] must not be empty", i)
		}
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		out = append(out, label)
	}
	return out, nil
}

func isSupportedValueType(valueType query.ValueType) bool {
	switch valueType {
	case query.TypeString, query.TypeInt64, query.TypeFloat64, query.TypeBool:
		return true
	default:
		return false
	}
}

func validateNodeCount(cfg Config) error {
	if cfg.NumNodes < 0 {
		return fmt.Errorf("NumNodes must be >= 0")
	}

	maxNodes := maxUniqueNodes(cfg.NumNodes, cfg.NodeLabels)
	if cfg.NumNodes > maxNodes {
		return fmt.Errorf("NumNodes=%d exceeds maximum unique nodes=%d for configured NodeLabels", cfg.NumNodes, maxNodes)
	}
	return nil
}

func maxUniqueNodes(nodeCount int, labels []NodeLabelSpec) int {
	total := 0
	for _, spec := range labels {
		if spec.ValueType != query.TypeBool {
			return nodeCount
		}
		total += 2
		if total >= nodeCount {
			return nodeCount
		}
	}
	return total
}

func validateEdgeCount(cfg Config) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if cfg.NumNodes == 0 {
		return fmt.Errorf("NumEdges must be 0 when NumNodes is 0")
	}
	if cfg.NumNodes == 1 && !cfg.AllowSelfLoops {
		return fmt.Errorf("cannot generate edges for one node when self loops are disabled")
	}

	maxEdges := maxUniqueEdges(cfg.NumNodes, len(cfg.EdgeLabels), cfg.AllowSelfLoops)
	if cfg.Shape.Shape() == GRAPH_SHAPE_COMPONENTS {
		maxEdges = maxComponentEdges(cfg.NumNodes, componentCount(cfg.Shape), len(cfg.EdgeLabels), cfg.AllowSelfLoops)
	}
	if cfg.NumEdges > maxEdges {
		return fmt.Errorf("NumEdges=%d exceeds maximum unique edges=%d for NumNodes=%d, EdgeLabels=%d, AllowSelfLoops=%v", cfg.NumEdges, maxEdges, cfg.NumNodes, len(cfg.EdgeLabels), cfg.AllowSelfLoops)
	}
	return nil
}

func componentCount(shape ShapeConfig) int {
	if typed, ok := shape.(ComponentsConfig); ok {
		return typed.ComponentCount
	}
	return 0
}

func maxComponentEdges(nodeCount int, componentCount int, edgeLabelCount int, allowSelfLoops bool) int {
	total := 0
	for _, component := range splitComponents(nodeCount, componentCount) {
		total += maxUniqueEdges(component.End-component.Start, edgeLabelCount, allowSelfLoops)
	}
	return total
}

func maxUniqueEdges(nodeCount int, edgeLabelCount int, allowSelfLoops bool) int {
	if nodeCount <= 0 || edgeLabelCount <= 0 {
		return 0
	}
	perLabel := nodeCount * nodeCount
	if !allowSelfLoops {
		perLabel = nodeCount * (nodeCount - 1)
	}
	return perLabel * edgeLabelCount
}
