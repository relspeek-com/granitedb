package datasetGenerator

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"math/rand"
)

func (shape ChainConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}

	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	chainEdges := min(cfg.NumEdges, max(0, len(nodes)-1))
	emitted := 0

	for from := 0; from < chainEdges && emitted < cfg.NumEdges; from++ {
		edge := GeneratedEdge{
			From:  from,
			To:    from + 1,
			Label: pickEdgeLabel(cfg.EdgeLabels, r),
		}
		if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, edge, emit); err != nil {
			return err
		}
	}

	return generateRandomExtraEdges(cfg, r, nodes, cfg.NumEdges-emitted, seen, emit)
}

func (shape TreeConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}
	if shape.Branching <= 0 {
		return fmt.Errorf("TreeBranching must be > 0")
	}

	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	treeEdges := min(cfg.NumEdges, max(0, len(nodes)-1))
	emitted := 0

	for child := 1; child <= treeEdges && emitted < cfg.NumEdges; child++ {
		parent := (child - 1) / shape.Branching
		edge := GeneratedEdge{
			From:  parent,
			To:    child,
			Label: pickEdgeLabel(cfg.EdgeLabels, r),
		}
		if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, edge, emit); err != nil {
			return err
		}
	}

	return generateRandomExtraEdges(cfg, r, nodes, cfg.NumEdges-emitted, seen, emit)
}

func (shape HubConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}
	hubs := shape.HubCount
	if hubs <= 0 {
		return fmt.Errorf("HubCount must be > 0")
	}

	hubCount := min(hubs, len(nodes))
	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	emitted := 0

	for hub := 0; hub < hubCount && emitted < cfg.NumEdges; hub++ {
		for to := hubCount; to < len(nodes) && emitted < cfg.NumEdges; to++ {
			if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, GeneratedEdge{
				From:  hub,
				To:    to,
				Label: pickEdgeLabel(cfg.EdgeLabels, r),
			}, emit); err != nil {
				return err
			}
		}
	}

	for from := hubCount; from < len(nodes) && emitted < cfg.NumEdges; from++ {
		for hub := 0; hub < hubCount && emitted < cfg.NumEdges; hub++ {
			if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, GeneratedEdge{
				From:  from,
				To:    hub,
				Label: pickEdgeLabel(cfg.EdgeLabels, r),
			}, emit); err != nil {
				return err
			}
		}
	}

	return generateRandomExtraEdges(cfg, r, nodes, cfg.NumEdges-emitted, seen, emit)
}

func (shape DenseConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}

	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	return generateRandomExtraEdges(cfg, r, nodes, cfg.NumEdges, seen, emit)
}

func (shape CompleteConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}

	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	emitted := 0
	for from := range nodes {
		for to := range nodes {
			if !cfg.AllowSelfLoops && from == to {
				continue
			}
			for _, label := range cfg.EdgeLabels {
				if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, GeneratedEdge{
					From:  from,
					To:    to,
					Label: query.Label(label),
				}, emit); err != nil {
					return err
				}
				if emitted == cfg.NumEdges {
					return nil
				}
			}
		}
	}

	return fmt.Errorf("complete graph generated %d edges, requested %d", emitted, cfg.NumEdges)
}

func (shape ComponentsConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	if len(nodes) == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}
	componentsCount := shape.ComponentCount
	if componentsCount <= 0 {
		return fmt.Errorf("ComponentCount must be > 0")
	}

	components := splitComponents(len(nodes), componentsCount)
	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	emitted := 0

	for _, component := range components {
		for from := component.Start; from < component.End-1 && emitted < cfg.NumEdges; from++ {
			if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, GeneratedEdge{
				From:  from,
				To:    from + 1,
				Label: pickEdgeLabel(cfg.EdgeLabels, r),
			}, emit); err != nil {
				return err
			}
		}
	}

	return generateRandomComponentExtraEdges(cfg, r, components, cfg.NumEdges-emitted, seen, emit)
}

func (shape RandomConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	if cfg.NumEdges == 0 {
		return nil
	}
	nodeCount := len(nodes)
	if nodeCount == 0 {
		return fmt.Errorf("cannot generate edges without nodes")
	}
	if nodeCount == 1 && !cfg.AllowSelfLoops {
		return fmt.Errorf("cannot generate edges for one node when self loops are disabled")
	}

	seen := make(map[edgeKey]struct{}, cfg.NumEdges)
	for emitted := 0; emitted < cfg.NumEdges; {
		from := r.Intn(nodeCount)
		to := r.Intn(nodeCount)
		for !cfg.AllowSelfLoops && from == to {
			to = r.Intn(nodeCount)
		}
		if err := emitCountedUniqueEdge(seen, &emitted, cfg.NumEdges, GeneratedEdge{
			From:  from,
			To:    to,
			Label: pickEdgeLabel(cfg.EdgeLabels, r),
		}, emit); err != nil {
			return err
		}
	}
	return nil
}

func (shape SparseConfig) generateEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, emit emitEdgeFunc) error {
	return RandomConfig{}.generateEdges(cfg, r, nodes, emit)
}

type edgeKey struct {
	From  int
	To    int
	Label query.Label
}

func emitUniqueEdge(seen map[edgeKey]struct{}, edge GeneratedEdge, emit emitEdgeFunc) error {
	key := edgeKey{From: edge.From, To: edge.To, Label: edge.Label}
	if _, ok := seen[key]; ok {
		return nil
	}
	seen[key] = struct{}{}
	return emit(edge)
}

func emitCountedUniqueEdge(seen map[edgeKey]struct{}, emitted *int, limit int, edge GeneratedEdge, emit emitEdgeFunc) error {
	if *emitted == limit {
		return nil
	}
	before := len(seen)
	if err := emitUniqueEdge(seen, edge, emit); err != nil {
		return err
	}
	if len(seen) > before {
		(*emitted)++
	}
	return nil
}

func generateRandomExtraEdges(cfg normalisedConfig, r *rand.Rand, nodes []GeneratedNode, count int, seen map[edgeKey]struct{}, emit emitEdgeFunc) error {
	if count == 0 {
		return nil
	}

	candidates := randomEdgeCandidates(cfg, nodes, seen)
	if count > len(candidates) {
		return fmt.Errorf("requested %d extra edges, only %d unique edges are available", count, len(candidates))
	}

	r.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	for i := 0; i < count; i++ {
		if err := emitUniqueEdge(seen, candidates[i], emit); err != nil {
			return err
		}
	}
	return nil
}

func randomEdgeCandidates(cfg normalisedConfig, nodes []GeneratedNode, seen map[edgeKey]struct{}) []GeneratedEdge {
	candidates := make([]GeneratedEdge, 0, maxUniqueEdges(len(nodes), len(cfg.EdgeLabels), cfg.AllowSelfLoops)-len(seen))
	for from := range nodes {
		for to := range nodes {
			if !cfg.AllowSelfLoops && from == to {
				continue
			}
			for _, label := range cfg.EdgeLabels {
				edge := GeneratedEdge{
					From:  from,
					To:    to,
					Label: query.Label(label),
				}
				if _, ok := seen[edgeKey{From: edge.From, To: edge.To, Label: edge.Label}]; ok {
					continue
				}
				candidates = append(candidates, edge)
			}
		}
	}
	return candidates
}

type componentRange struct {
	Start int
	End   int
}

func splitComponents(nodeCount int, componentCount int) []componentRange {
	if nodeCount <= 0 || componentCount <= 0 {
		return nil
	}

	components := make([]componentRange, 0, componentCount)
	baseSize := nodeCount / componentCount
	remainder := nodeCount % componentCount
	start := 0

	for i := 0; i < componentCount; i++ {
		size := baseSize
		if i < remainder {
			size++
		}
		end := start + size
		components = append(components, componentRange{Start: start, End: end})
		start = end
	}
	return components
}

func generateRandomComponentExtraEdges(cfg normalisedConfig, r *rand.Rand, components []componentRange, count int, seen map[edgeKey]struct{}, emit emitEdgeFunc) error {
	if count == 0 {
		return nil
	}

	candidates := componentEdgeCandidates(cfg, components, seen)
	if count > len(candidates) {
		return fmt.Errorf("requested %d component extra edges, only %d unique edges are available", count, len(candidates))
	}

	r.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	for i := 0; i < count; i++ {
		if err := emitUniqueEdge(seen, candidates[i], emit); err != nil {
			return err
		}
	}
	return nil
}

func componentEdgeCandidates(cfg normalisedConfig, components []componentRange, seen map[edgeKey]struct{}) []GeneratedEdge {
	candidates := make([]GeneratedEdge, 0)
	for _, component := range components {
		for from := component.Start; from < component.End; from++ {
			for to := component.Start; to < component.End; to++ {
				if !cfg.AllowSelfLoops && from == to {
					continue
				}
				for _, label := range cfg.EdgeLabels {
					edge := GeneratedEdge{
						From:  from,
						To:    to,
						Label: query.Label(label),
					}
					if _, ok := seen[edgeKey{From: edge.From, To: edge.To, Label: edge.Label}]; ok {
						continue
					}
					candidates = append(candidates, edge)
				}
			}
		}
	}
	return candidates
}
