package datasetGenerator

import "time"

type ProgressStage string

const (
	ProgressGenerateDataset ProgressStage = "generate_dataset"
	ProgressRegisterSchema  ProgressStage = "register_schema"
	ProgressLoadNodes       ProgressStage = "load_nodes"
	ProgressLoadEdges       ProgressStage = "load_edges"
)

type ProgressEvent struct {
	Stage    ProgressStage
	Done     int
	Total    int
	Created  int
	Batches  int
	Duration time.Duration
}

type ProgressFunc func(ProgressEvent)

func emitProgress(progress ProgressFunc, event ProgressEvent) {
	if progress != nil {
		progress(event)
	}
}
