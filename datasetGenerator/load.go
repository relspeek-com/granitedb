package datasetGenerator

import (
	"fmt"
	"time"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

type batchResult struct {
	Created int
	Batches int
}

func GenerateInto(session *granitedb.Session, cfg Config) (granitedb.MutationResult, error) {
	ncfg, err := normaliseConfig(cfg)
	if err != nil {
		return granitedb.MutationResult{}, err
	}

	generateStart := time.Now()
	dataset, err := generateDataset(ncfg)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	emitProgress(ncfg.Progress, ProgressEvent{
		Stage:    ProgressGenerateDataset,
		Done:     len(dataset.nodes) + len(dataset.edges),
		Total:    ncfg.NumNodes + ncfg.NumEdges,
		Duration: time.Since(generateStart),
	})

	return loadDataset(session, dataset, ncfg.BatchSize, ncfg.Progress)
}

func GenerateIntoStore(storage store.WriteStore, cfg Config) (granitedb.MutationResult, error) {
	ncfg, dataset, err := generateDatasetWithProgress(cfg)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	return loadDatasetDirect(storage, dataset, ncfg.BatchSize, ncfg.Progress)
}

func GenerateIntoPersistentStore(storage store.PersistentStore, cfg Config) (granitedb.MutationResult, error) {
	ncfg, dataset, err := generateDatasetWithProgress(cfg)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	return loadDatasetDirectPersistent(storage, dataset, ncfg.BatchSize, ncfg.Progress)
}

func generateDatasetWithProgress(cfg Config) (normalisedConfig, dataset, error) {
	ncfg, err := normaliseConfig(cfg)
	if err != nil {
		return normalisedConfig{}, dataset{}, err
	}

	generateStart := time.Now()
	ds, err := generateDataset(ncfg)
	if err != nil {
		return normalisedConfig{}, dataset{}, err
	}
	emitProgress(ncfg.Progress, ProgressEvent{
		Stage:    ProgressGenerateDataset,
		Done:     len(ds.nodes) + len(ds.edges),
		Total:    ncfg.NumNodes + ncfg.NumEdges,
		Duration: time.Since(generateStart),
	})
	return ncfg, ds, nil
}

func LoadDataset(session *granitedb.Session, dataset dataset) (granitedb.MutationResult, error) {
	return loadDataset(session, dataset, defaultBatchSize, nil)
}

func loadDataset(session *granitedb.Session, dataset dataset, batchSize int, progress ProgressFunc) (granitedb.MutationResult, error) {
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	schemaStart := time.Now()
	if err := registerSchema(session, dataset); err != nil {
		return granitedb.MutationResult{}, err
	}
	emitProgress(progress, ProgressEvent{
		Stage:    ProgressRegisterSchema,
		Done:     len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Total:    len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Duration: time.Since(schemaStart),
	})

	nodes, err := loadNodes(session, dataset.nodes, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	edges, err := loadEdges(session, dataset.nodes, dataset.edges, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}

	return granitedb.MutationResult{
		NodesCreated: nodes.Created,
		EdgesCreated: edges.Created,
	}, nil
}

func loadDatasetDirect(storage store.WriteStore, dataset dataset, batchSize int, progress ProgressFunc) (granitedb.MutationResult, error) {
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	schemaStart := time.Now()
	if err := registerSchemaDirect(storage, dataset); err != nil {
		return granitedb.MutationResult{}, err
	}
	emitProgress(progress, ProgressEvent{
		Stage:    ProgressRegisterSchema,
		Done:     len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Total:    len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Duration: time.Since(schemaStart),
	})

	nodeIDs, nodes, err := loadNodesDirect(storage, dataset.nodes, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	edges, err := loadEdgesDirect(storage, nodeIDs, dataset.edges, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}

	return granitedb.MutationResult{
		NodesCreated: nodes.Created,
		EdgesCreated: edges.Created,
	}, nil
}

func loadDatasetDirectPersistent(storage store.PersistentStore, dataset dataset, batchSize int, progress ProgressFunc) (granitedb.MutationResult, error) {
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}

	schemaStart := time.Now()
	if err := withPersistentWriter(storage, func(writer store.WriteStoreGuard) error {
		return registerSchemaDirect(writer, dataset)
	}); err != nil {
		return granitedb.MutationResult{}, err
	}
	emitProgress(progress, ProgressEvent{
		Stage:    ProgressRegisterSchema,
		Done:     len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Total:    len(dataset.nodeLabels) + len(dataset.edgeLabels),
		Duration: time.Since(schemaStart),
	})

	nodeIDs, nodes, err := loadNodesDirectPersistent(storage, dataset.nodes, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}
	edges, err := loadEdgesDirectPersistent(storage, nodeIDs, dataset.edges, batchSize, progress)
	if err != nil {
		return granitedb.MutationResult{}, err
	}

	return granitedb.MutationResult{
		NodesCreated: nodes.Created,
		EdgesCreated: edges.Created,
	}, nil
}

func registerSchema(session *granitedb.Session, dataset dataset) error {
	nodeLabels, edgeLabels := schemaLabels(dataset)
	for label, valueType := range nodeLabels {
		if err := session.RegisterNodeLabel(label, valueType); err != nil {
			return err
		}
	}
	for label := range edgeLabels {
		if err := session.RegisterEdgeLabel(label); err != nil {
			return err
		}
	}
	return nil
}

func registerSchemaDirect(storage store.WriteStore, dataset dataset) error {
	nodeLabels, edgeLabels := schemaLabels(dataset)
	for label, valueType := range nodeLabels {
		if err := storage.RegisterNodeLabel(label, valueType); err != nil {
			return err
		}
	}
	for label := range edgeLabels {
		if err := storage.RegisterEdgeLabel(label); err != nil {
			return err
		}
	}
	return nil
}

func schemaLabels(dataset dataset) (map[query.Label]query.ValueType, map[query.Label]struct{}) {
	registeredNodes := make(map[query.Label]query.ValueType)
	for _, spec := range dataset.nodeLabels {
		registeredNodes[spec.Label] = spec.ValueType
	}
	for _, node := range dataset.nodes {
		registeredNodes[node.Label] = node.Value.Type()
	}

	registeredEdges := make(map[query.Label]struct{})
	for _, label := range dataset.edgeLabels {
		registeredEdges[label] = struct{}{}
	}
	for _, edge := range dataset.edges {
		registeredEdges[edge.Label] = struct{}{}
	}
	return registeredNodes, registeredEdges
}

func loadNodes(session *granitedb.Session, nodes []GeneratedNode, batchSize int, progress ProgressFunc) (batchResult, error) {
	result := batchResult{}
	stageStart := time.Now()
	for start := 0; start < len(nodes); start += batchSize {
		end := min(start+batchSize, len(nodes))
		mr, err := insertNodes(session, nodes[start:end])
		if err != nil {
			return result, err
		}
		result.Created += mr.NodesCreated
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadNodes,
			Done:     end,
			Total:    len(nodes),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return result, nil
}

func loadEdges(session *granitedb.Session, nodes []GeneratedNode, edges []GeneratedEdge, batchSize int, progress ProgressFunc) (batchResult, error) {
	result := batchResult{}
	stageStart := time.Now()
	for start := 0; start < len(edges); start += batchSize {
		end := min(start+batchSize, len(edges))
		mr, err := insertEdges(session, nodes, edges[start:end])
		if err != nil {
			return result, err
		}
		result.Created += mr.EdgesCreated
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadEdges,
			Done:     end,
			Total:    len(edges),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return result, nil
}

func insertNodes(session *granitedb.Session, nodes []GeneratedNode) (granitedb.MutationResult, error) {
	parts := make([]query.PatternExpr, 0, len(nodes))
	for _, node := range nodes {
		parts = append(parts, query.Node().Label(string(node.Label)).Value(node.Value))
	}
	return session.Mutate(query.Insert(query.Merge(parts...)))
}

func insertEdges(session *granitedb.Session, nodes []GeneratedNode, edges []GeneratedEdge) (granitedb.MutationResult, error) {
	parts := make([]query.PatternExpr, 0, len(edges))
	for _, edge := range edges {
		if edge.From < 0 || edge.From >= len(nodes) {
			return granitedb.MutationResult{}, fmt.Errorf("edge source index %d out of range", edge.From)
		}
		if edge.To < 0 || edge.To >= len(nodes) {
			return granitedb.MutationResult{}, fmt.Errorf("edge target index %d out of range", edge.To)
		}

		from := nodes[edge.From]
		to := nodes[edge.To]
		parts = append(parts, query.Edge().From(query.Node().Label(string(from.Label)).Value(from.Value)).Label(string(edge.Label)).To(query.Node().Label(string(to.Label)).Value(to.Value)))
	}
	return session.Mutate(query.Insert(query.Merge(parts...)))
}

func loadNodesDirect(storage store.WriteStore, nodes []GeneratedNode, batchSize int, progress ProgressFunc) ([]store.NodeID, batchResult, error) {
	result := batchResult{}
	nodeIDs := make([]store.NodeID, 0, len(nodes))
	stageStart := time.Now()
	for start := 0; start < len(nodes); start += batchSize {
		end := min(start+batchSize, len(nodes))
		ids, created, err := storage.AddNodes(nodeInputs(nodes[start:end])...)
		if err != nil {
			return nil, result, err
		}
		nodeIDs = append(nodeIDs, ids...)
		result.Created += int(created)
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadNodes,
			Done:     end,
			Total:    len(nodes),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return nodeIDs, result, nil
}

func loadNodesDirectPersistent(storage store.PersistentStore, nodes []GeneratedNode, batchSize int, progress ProgressFunc) ([]store.NodeID, batchResult, error) {
	result := batchResult{}
	nodeIDs := make([]store.NodeID, 0, len(nodes))
	stageStart := time.Now()
	for start := 0; start < len(nodes); start += batchSize {
		end := min(start+batchSize, len(nodes))
		var ids []store.NodeID
		var created uint64
		err := withPersistentWriter(storage, func(writer store.WriteStoreGuard) error {
			var err error
			ids, created, err = writer.AddNodes(nodeInputs(nodes[start:end])...)
			return err
		})
		if err != nil {
			return nil, result, err
		}
		nodeIDs = append(nodeIDs, ids...)
		result.Created += int(created)
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadNodes,
			Done:     end,
			Total:    len(nodes),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return nodeIDs, result, nil
}

func loadEdgesDirect(storage store.WriteStore, nodeIDs []store.NodeID, edges []GeneratedEdge, batchSize int, progress ProgressFunc) (batchResult, error) {
	result := batchResult{}
	stageStart := time.Now()
	for start := 0; start < len(edges); start += batchSize {
		end := min(start+batchSize, len(edges))
		inputs, err := edgeInputs(nodeIDs, edges[start:end])
		if err != nil {
			return result, err
		}
		_, created, err := storage.AddEdges(inputs...)
		if err != nil {
			return result, err
		}
		result.Created += int(created)
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadEdges,
			Done:     end,
			Total:    len(edges),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return result, nil
}

func loadEdgesDirectPersistent(storage store.PersistentStore, nodeIDs []store.NodeID, edges []GeneratedEdge, batchSize int, progress ProgressFunc) (batchResult, error) {
	result := batchResult{}
	stageStart := time.Now()
	for start := 0; start < len(edges); start += batchSize {
		end := min(start+batchSize, len(edges))
		var created uint64
		err := withPersistentWriter(storage, func(writer store.WriteStoreGuard) error {
			inputs, err := edgeInputs(nodeIDs, edges[start:end])
			if err != nil {
				return err
			}
			_, created, err = writer.AddEdges(inputs...)
			return err
		})
		if err != nil {
			return result, err
		}
		result.Created += int(created)
		result.Batches++
		emitProgress(progress, ProgressEvent{
			Stage:    ProgressLoadEdges,
			Done:     end,
			Total:    len(edges),
			Created:  result.Created,
			Batches:  result.Batches,
			Duration: time.Since(stageStart),
		})
	}
	return result, nil
}

func nodeInputs(nodes []GeneratedNode) []store.NodeInput {
	inputs := make([]store.NodeInput, 0, len(nodes))
	for _, node := range nodes {
		inputs = append(inputs, store.NodeInput{Label: node.Label, Value: node.Value})
	}
	return inputs
}

func edgeInputs(nodeIDs []store.NodeID, edges []GeneratedEdge) ([]store.EdgeInput, error) {
	inputs := make([]store.EdgeInput, 0, len(edges))
	for _, edge := range edges {
		if edge.From < 0 || edge.From >= len(nodeIDs) {
			return nil, fmt.Errorf("edge source index %d out of range", edge.From)
		}
		if edge.To < 0 || edge.To >= len(nodeIDs) {
			return nil, fmt.Errorf("edge target index %d out of range", edge.To)
		}
		inputs = append(inputs, store.EdgeInput{
			From:  nodeIDs[edge.From],
			To:    nodeIDs[edge.To],
			Label: edge.Label,
		})
	}
	return inputs, nil
}

func withPersistentWriter(storage store.PersistentStore, fn func(store.WriteStoreGuard) error) error {
	writer, err := storage.Write()
	if err != nil {
		return err
	}
	if err := fn(writer); err != nil {
		if aborter, ok := writer.(interface{ Abort() error }); ok {
			return fmt.Errorf("%w: abort write: %v", err, aborter.Abort())
		}
		return err
	}
	return writer.Commit()
}
