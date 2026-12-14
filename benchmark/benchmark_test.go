package benchmark

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/relspeek-com/granitedb/datasetGenerator"
	"github.com/relspeek-com/granitedb/query"
)

func TestRunCollectsPerRunAndAggregateTimings(t *testing.T) {
	result, err := Run(Config{
		Runs: 3,
		Cases: []CaseSpec{
			{
				Name: "tiny_chain",
				Dataset: datasetGenerator.Config{
					NumNodes: 5,
					NumEdges: 4,
					Seed:     datasetGenerator.DefaultSeed,
					NodeLabels: []datasetGenerator.NodeLabelSpec{
						{Label: "Node", ValueType: query.TypeString},
					},
					EdgeLabels: []string{"RELATED_TO"},
					Shape:      datasetGenerator.ChainConfig{},
				},
				Queries: DefaultQueries(),
			},
		},
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if len(result.Cases) != 1 {
		t.Fatalf("expected 1 case, got %d", len(result.Cases))
	}
	if len(result.Cases[0].Queries) != len(DefaultQueries()) {
		t.Fatalf("expected %d query results, got %d", len(DefaultQueries()), len(result.Cases[0].Queries))
	}

	for _, queryResult := range result.Cases[0].Queries {
		if len(queryResult.Runs) != 3 {
			t.Fatalf("%s: expected 3 runs, got %d", queryResult.Name, len(queryResult.Runs))
		}
		for _, run := range queryResult.Runs {
			if run.Error != "" {
				t.Fatalf("%s run %d failed: %s", queryResult.Name, run.Index, run.Error)
			}
			for _, step := range []string{StepValidate, StepLogicalPlan, StepOptimize, StepPhysicalPlan, StepExecute, StepMaterialize, StepTotal} {
				if run.StepDuration(step) == 0 {
					t.Fatalf("%s run %d missing step %q", queryResult.Name, run.Index, step)
				}
			}
			var allocated, allocations uint64
			var stageDuration time.Duration
			for _, step := range run.Steps {
				if step.Name == StepTotal {
					if step.Resources.AllocatedBytes != run.Resources.AllocatedBytes {
						t.Fatalf("%s: total step and run have different memory metrics", queryResult.Name)
					}
					continue
				}
				allocated += step.Resources.AllocatedBytes
				allocations += step.Resources.Allocations
				stageDuration += step.Duration
				if runtime.GOOS == "linux" && step.Resources.CPU == nil {
					t.Fatalf("%s: step %s missing CPU metrics", queryResult.Name, step.Name)
				}
			}
			if allocated == 0 || allocated > run.Resources.AllocatedBytes || allocations > run.Resources.Allocations {
				t.Fatalf("%s: continuous totals missed measured stage allocations", queryResult.Name)
			}
			if total := run.StepDuration(StepTotal); total < stageDuration || total != run.Finished.Sub(run.Started) {
				t.Fatalf("%s: total %s is not end-to-end wall time (stages=%s, elapsed=%s)", queryResult.Name, total, stageDuration, run.Finished.Sub(run.Started))
			}
		}
		totalStats, ok := queryResult.StatsForStep(StepTotal)
		if !ok || totalStats.Median == 0 {
			t.Fatalf("%s: expected aggregate total median to be populated", queryResult.Name)
		}
		for _, step := range queryResult.StepStats {
			if step.Resources.Samples != 3 {
				t.Fatalf("%s: step %s missing aggregate resources", queryResult.Name, step.Name)
			}
			if runtime.GOOS == "linux" && (step.Resources.CPU == nil || step.Resources.CPU.Samples != 3) {
				t.Fatalf("%s: step %s missing aggregate CPU metrics", queryResult.Name, step.Name)
			}
		}
		if queryResult.Name == "node_scan" && queryResult.RowStats.Median != 5 {
			t.Fatalf("expected node_scan median row count 5, got %v", queryResult.RowStats.Median)
		}
	}
}

func TestTimedStageCapturesResourcesOnError(t *testing.T) {
	steps := &stepMeasurements{values: make(map[string]StepDuration)}
	wantErr := errors.New("stage failed")
	const size = 1 << 20
	var retained []byte
	started := time.Now()
	value, err := timedValue(steps, StepMaterialize, func() (int, error) {
		runtime.GC()
		retained = make([]byte, size)
		retained[0] = 1
		return 42, wantErr
	})
	elapsed := time.Since(started)
	runtime.KeepAlive(retained)
	if value != 42 || !errors.Is(err, wantErr) {
		t.Fatalf("timedValue lost its result: %d, %v", value, err)
	}
	step := steps.values[StepMaterialize]
	if step.Resources.AllocatedBytes < size || step.Resources.Allocations == 0 || step.Resources.GCCycles == 0 {
		t.Fatalf("stage missed allocation/GC activity: %+v", step.Resources)
	}
	if step.Duration <= 0 || step.Duration >= elapsed {
		t.Fatalf("invalid duration accounting: work=%s elapsed=%s", step.Duration, elapsed)
	}
}

func TestStepResourceStatsExcludeErroredRuns(t *testing.T) {
	runs := []RunResult{
		{Index: 0, Steps: []StepDuration{{Name: StepExecute, Duration: time.Millisecond, Resources: ResourceUsage{
			AllocatedBytes: 10, Allocations: 1, CPU: &CPUUsage{UserTime: 2, TotalTime: 2},
		}}}},
		{Index: 1, Error: "failed", Steps: []StepDuration{{Name: StepExecute, Duration: time.Hour, Resources: ResourceUsage{
			AllocatedBytes: 1000, Allocations: 100,
		}}}},
		{Index: 2, Steps: []StepDuration{{Name: StepExecute, Duration: 3 * time.Millisecond, Resources: ResourceUsage{
			AllocatedBytes: 30, Allocations: 3,
		}}}},
	}
	stats := aggregateStepStats(runs, map[int]struct{}{1: {}})
	if len(stats) != 1 || stats[0].Stats.Mean != 2*time.Millisecond {
		t.Fatalf("incorrect stage duration stats: %+v", stats)
	}
	r := stats[0].Resources
	if r.Samples != 2 || r.AllocatedBytes.Mean != 20 || r.Allocations.Mean != 2 {
		t.Fatalf("failed run affected stage resource stats: %+v", r)
	}
	if r.CPU == nil || r.CPU.Samples != 1 || r.CPU.TotalTime.Mean != 2 {
		t.Fatalf("missing CPU sample was counted as zero: %+v", r.CPU)
	}
}
