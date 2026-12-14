package main

import (
	"encoding/json"
	"fmt"
	"github.com/relspeek-com/granitedb/benchmark"
	datasetgenerator "github.com/relspeek-com/granitedb/datasetGenerator"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Set a profile filename here to capture it alongside the normal metrics.
const (
	resultPath      = "result.json"
	cpuProfilePath  = ""
	heapProfilePath = ""
)

type consoleReporter struct {
	heapProfilePath string
	profileErr      error
	caseIndex       int
	totalCases      int
}

func (r *consoleReporter) CaseStarted(spec benchmark.CaseSpec, index, total int) {
	r.caseIndex, r.totalCases = index, total
	fmt.Printf("[%d/%d] loading case %q nodes=%d edges=%d shape=%s\n",
		index, total, spec.Name, spec.Dataset.NumNodes, spec.Dataset.NumEdges, shapeName(spec))
}

func (*consoleReporter) DatasetProgress(spec benchmark.CaseSpec, event datasetgenerator.ProgressEvent) {
	switch event.Stage {
	case datasetgenerator.ProgressGenerateDataset:
		fmt.Printf("      generated dataset records=%d/%d in %s\n",
			event.Done, event.Total, event.Duration.Round(time.Millisecond))
	case datasetgenerator.ProgressRegisterSchema:
		fmt.Printf("      registered schema labels=%d in %s\n",
			event.Done, event.Duration.Round(time.Millisecond))
	case datasetgenerator.ProgressLoadNodes, datasetgenerator.ProgressLoadEdges:
		if shouldPrintLoadProgress(event) {
			fmt.Printf("      %s %d/%d %.1f%% created=%d batches=%d elapsed=%s rate=%.0f/s\n",
				event.Stage,
				event.Done,
				event.Total,
				progressPercent(event),
				event.Created,
				event.Batches,
				event.Duration.Round(time.Millisecond),
				progressRate(event),
			)
		}
	}
}

func shouldPrintLoadProgress(event datasetgenerator.ProgressEvent) bool {
	if event.Batches == 1 || event.Done == event.Total {
		return true
	}
	const recordInterval = 10_000
	return event.Done%recordInterval == 0
}

func progressPercent(event datasetgenerator.ProgressEvent) float64 {
	if event.Total == 0 {
		return 100
	}
	return float64(event.Done) / float64(event.Total) * 100
}

func progressRate(event datasetgenerator.ProgressEvent) float64 {
	seconds := event.Duration.Seconds()
	if seconds <= 0 {
		return 0
	}
	return float64(event.Done) / seconds
}

func (*consoleReporter) CaseLoaded(spec benchmark.CaseSpec, duration time.Duration) {
	fmt.Printf("      loaded %q in %s\n", spec.Name, duration.Round(time.Millisecond))
}

func (*consoleReporter) QueryStarted(caseSpec benchmark.CaseSpec, query benchmark.QuerySpec, index, total int) {
	fmt.Printf("      query [%d/%d] %s\n", index, total, query.Name)
}

func (*consoleReporter) RunFinished(caseSpec benchmark.CaseSpec, query benchmark.QuerySpec, run benchmark.RunResult) {
	if run.Error != "" {
		fmt.Printf("        run %02d failed after %s: %s\n", run.Index+1, run.StepDuration(benchmark.StepTotal), run.Error)
	} else {
		fmt.Printf("        run %02d rows=%d\n", run.Index+1, run.Rows)
	}
	fmt.Printf("          %-15s %12s %12s %12s %10s %6s %12s %12s %12s %10s %10s\n",
		"step", "wall", "cpu", "allocated(B)", "allocs", "gc", "gc_pause",
		"disk_read(B)", "disk_write(B)", "read_blk", "write_blk")
	for _, step := range run.Steps {
		cpu := "unavailable"
		if step.Resources.CPU != nil {
			cpu = step.Resources.CPU.TotalTime.String()
		}
		read, written, readBlocks, writeBlocks := "unavailable", "unavailable", "unavailable", "unavailable"
		if disk := step.Resources.Disk; disk != nil {
			read = fmt.Sprint(disk.ReadBytes)
			written = fmt.Sprint(disk.WriteBytes)
			readBlocks = fmt.Sprint(disk.ReadBlocks)
			writeBlocks = fmt.Sprint(disk.WriteBlocks)
		}
		fmt.Printf("          %-15s %12s %12s %12d %10d %6d %12s %12s %12s %10s %10s\n",
			step.Name, step.Duration, cpu, step.Resources.AllocatedBytes,
			step.Resources.Allocations, step.Resources.GCCycles, step.Resources.GCPause,
			read, written, readBlocks, writeBlocks)
	}
}

func (r *consoleReporter) CaseFinished(result benchmark.CaseResult) {
	fmt.Printf("      finished case %q loaded_heap=%.2fMiB", result.Name,
		float64(result.MemoryAfterLoad.HeapAllocBytes)/(1024*1024))
	if result.ProcessPeakRSSBytes != nil {
		fmt.Printf(" process_peak_rss=%.2fMiB", float64(*result.ProcessPeakRSSBytes)/(1024*1024))
	}
	if disk := result.LoadResources.Disk; disk != nil {
		fmt.Printf(" load_disk_read=%dB load_disk_write=%dB", disk.ReadBytes, disk.WriteBytes)
	}
	fmt.Println()
	// CaseFinished runs before store cleanup, so a post-GC profile retains the
	// loaded graph. Each case gets its own profile in a multi-case suite.
	if err := writeHeapProfile(caseProfilePath(r.heapProfilePath, r.caseIndex, r.totalCases)); err != nil && r.profileErr == nil {
		r.profileErr = err
	}
}

func shapeName(spec benchmark.CaseSpec) string {
	if spec.Dataset.Shape == nil {
		return "random"
	}
	return string(spec.Dataset.Shape.Shape())
}

func writeJSON(path string, result benchmark.Result) error {
	payload, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o644)
}

func startCPUProfile(path string) (func(), error) {
	if path == "" {
		return func() {}, nil
	}

	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		_ = file.Close()
		return nil, err
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			pprof.StopCPUProfile()
			_ = file.Close()
			fmt.Printf("wrote CPU profile %s\n", path)
		})
	}, nil
}

func writeHeapProfile(path string) error {
	if path == "" {
		return nil
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	runtime.GC()
	if err := pprof.WriteHeapProfile(file); err != nil {
		return err
	}
	fmt.Printf("wrote memory profile %s\n", path)
	return nil
}

func stopProfileOnSignal(stopCPUProfile func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-signals
		fmt.Printf("\nreceived %s, stopping profile\n", sig)
		stopCPUProfile()
		os.Exit(128 + int(sig.(syscall.Signal)))
	}()
}

func main() {
	queryOptions := benchmark.DefaultQueries()
	config := benchmark.Config{
		Runs: 10,
		Cases: []benchmark.CaseSpec{{
			Name: "target benchmark",
			Dataset: datasetgenerator.Config{
				NumNodes: 3_000_000,
				NumEdges: 35_000_000,
				Seed:     datasetgenerator.DefaultSeed,
				Shape:    datasetgenerator.RandomConfig{},
			},
			Queries: queryOptions,
		}},
	}
	if err := runBenchmark(config); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func caseProfilePath(path string, index, total int) string {
	if path == "" || total <= 1 {
		return path
	}
	ext := filepath.Ext(path)
	return fmt.Sprintf("%s.case-%d%s", strings.TrimSuffix(path, ext), index, ext)
}
