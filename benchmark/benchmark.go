package benchmark

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/relspeek-com/granitedb/datasetGenerator"
	"github.com/relspeek-com/granitedb/execution"
	"github.com/relspeek-com/granitedb/indexedStore"
	"github.com/relspeek-com/granitedb/memstore"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

const (
	StepBuildQuery   = "build_query"
	StepOpenRead     = "open_read"
	StepSchema       = "schema"
	StepValidate     = "validate"
	StepLogicalPlan  = "logical_plan"
	StepOptimize     = "optimize"
	StepPhysicalPlan = "physical_plan"
	StepExecute      = "execute"
	StepMaterialize  = "materialize"
	StepCloseRead    = "close_read"
	StepTotal        = "total"
)

var StepOrder = []string{
	StepBuildQuery,
	StepOpenRead,
	StepSchema,
	StepValidate,
	StepLogicalPlan,
	StepOptimize,
	StepPhysicalPlan,
	StepExecute,
	StepMaterialize,
	StepCloseRead,
	StepTotal,
}

type StoreFactory func(CaseSpec) (store.PersistentStore, func(), error)

type Reporter interface {
	CaseStarted(spec CaseSpec, index, total int)
	DatasetProgress(spec CaseSpec, event datasetGenerator.ProgressEvent)
	CaseLoaded(spec CaseSpec, duration time.Duration)
	QueryStarted(caseSpec CaseSpec, query QuerySpec, index, total int)
	RunFinished(caseSpec CaseSpec, query QuerySpec, run RunResult)
	CaseFinished(result CaseResult)
}

type Config struct {
	Runs int `json:"runs"`

	// NodeCount and EdgeCount are kept for a simple one-case CLI path.
	NodeCount int    `json:"nodeCount,omitempty"`
	EdgeCount int    `json:"edgeCount,omitempty"`
	WorkDir   string `json:"workDir,omitempty"`

	Cases        []CaseSpec   `json:"-"`
	StoreFactory StoreFactory `json:"-"`
	Reporter     Reporter     `json:"-"`
}

type CaseSpec struct {
	Name    string
	Dataset datasetGenerator.Config
	Queries []QuerySpec
}

type QuerySpec struct {
	Name  string
	Query query.Query
	Build func() query.Query
}

type Result struct {
	StartedAt   time.Time    `json:"startedAt"`
	FinishedAt  time.Time    `json:"finishedAt"`
	Environment Environment  `json:"environment"`
	Runs        int          `json:"runs"`
	Cases       []CaseResult `json:"cases"`
}

type CaseResult struct {
	Name             string         `json:"name"`
	Shape            string         `json:"shape"`
	NodeCount        int            `json:"nodeCount"`
	EdgeCount        int            `json:"edgeCount"`
	LoadDuration     time.Duration  `json:"loadDuration"`
	LoadResources    ResourceUsage  `json:"loadResources"`
	MemoryBeforeLoad MemorySnapshot `json:"memoryBeforeLoad"`
	MemoryAfterLoad  MemorySnapshot `json:"memoryAfterLoad"`
	// ProcessPeakRSSBytes is the process lifetime maximum, not a delta.
	// Use a fresh process for each case to compare case peaks.
	ProcessPeakRSSBytes *uint64       `json:"processPeakRssBytes,omitempty"`
	Queries             []QueryResult `json:"queries"`
}

type QueryResult struct {
	Name          string           `json:"name"`
	Runs          []RunResult      `json:"runs"`
	StepStats     []StepStats      `json:"stepStats"`
	RowStats      CountStats       `json:"rowStats"`
	ResourceStats ResourceStats    `json:"resourceStats"`
	Error         string           `json:"error,omitempty"`
	erroredRuns   map[int]struct{} `json:"-"`
}

type RunResult struct {
	Index     int            `json:"index"`
	Steps     []StepDuration `json:"steps"`
	Rows      int            `json:"rows"`
	Error     string         `json:"error,omitempty"`
	Started   time.Time      `json:"started"`
	Finished  time.Time      `json:"finished"`
	Resources ResourceUsage  `json:"resources"`
}

type StepDuration struct {
	Name      string        `json:"name"`
	Duration  time.Duration `json:"duration"`
	Resources ResourceUsage `json:"resources"`
}

type StepStats struct {
	Name      string        `json:"name"`
	Stats     Stats         `json:"stats"`
	Resources ResourceStats `json:"resourceStats"`
}

type Stats struct {
	Min        time.Duration `json:"min"`
	Max        time.Duration `json:"max"`
	Mean       time.Duration `json:"mean"`
	Median     time.Duration `json:"median"`
	StdDev     time.Duration `json:"stdDev"`
	VarianceNS float64       `json:"varianceNs2"`
}

func (r RunResult) StepDuration(name string) time.Duration {
	for _, step := range r.Steps {
		if step.Name == name {
			return step.Duration
		}
	}
	return 0
}

func (r QueryResult) StatsForStep(name string) (Stats, bool) {
	for _, step := range r.StepStats {
		if step.Name == name {
			return step.Stats, true
		}
	}
	return Stats{}, false
}

type CountStats struct {
	Min      int     `json:"min"`
	Max      int     `json:"max"`
	Mean     float64 `json:"mean"`
	Median   float64 `json:"median"`
	StdDev   float64 `json:"stdDev"`
	Variance float64 `json:"variance"`
}

func Run(cfg Config) (Result, error) {
	started := time.Now()
	runs := cfg.Runs
	if runs <= 0 {
		runs = 10
	}

	cases := cfg.Cases
	if len(cases) == 0 {
		cases = casesForConfig(cfg)
	}

	factory := cfg.StoreFactory
	if factory == nil {
		factory = indexedStoreFactory
	}

	out := Result{
		StartedAt:   started,
		Environment: CurrentEnvironment(),
		Runs:        runs,
		Cases:       make([]CaseResult, 0, len(cases)),
	}
	for i, spec := range cases {
		if cfg.Reporter != nil {
			cfg.Reporter.CaseStarted(spec, i+1, len(cases))
		}
		caseResult, err := runCase(spec, runs, factory, cfg.Reporter)
		if err != nil {
			return Result{}, err
		}
		out.Cases = append(out.Cases, caseResult)
	}
	out.FinishedAt = time.Now()
	return out, nil
}

func runCase(spec CaseSpec, runs int, factory StoreFactory, reporter Reporter) (CaseResult, error) {
	storage, cleanup, err := factory(spec)
	if err != nil {
		return CaseResult{}, err
	}
	if cleanup != nil {
		defer cleanup()
	}

	dataset := spec.Dataset
	if reporter != nil {
		dataset.Progress = func(event datasetGenerator.ProgressEvent) {
			reporter.DatasetProgress(spec, event)
		}
	}
	// Collect transient objects outside measured operations so these snapshots
	// describe retained memory while the store is still reachable.
	runtime.GC()
	memoryBeforeLoad := readMemorySnapshot()
	loadBefore := startResourceMeasurement()
	loadStart := time.Now()
	if _, err := datasetGenerator.GenerateIntoPersistentStore(storage, dataset); err != nil {
		return CaseResult{}, err
	}
	loadDuration := time.Since(loadStart)
	loadResources := loadBefore.finish()
	runtime.GC()
	memoryAfterLoad := readMemorySnapshot()
	if reporter != nil {
		reporter.CaseLoaded(spec, loadDuration)
	}

	queries := spec.Queries
	if len(queries) == 0 {
		queries = DefaultQueries()
	}

	result := CaseResult{
		Name:             spec.Name,
		Shape:            shapeName(spec.Dataset.Shape),
		NodeCount:        spec.Dataset.NumNodes,
		EdgeCount:        spec.Dataset.NumEdges,
		LoadDuration:     loadDuration,
		LoadResources:    loadResources,
		MemoryBeforeLoad: memoryBeforeLoad,
		MemoryAfterLoad:  memoryAfterLoad,
		Queries:          make([]QueryResult, 0, len(queries)),
	}
	for i, qspec := range queries {
		if reporter != nil {
			reporter.QueryStarted(spec, qspec, i+1, len(queries))
		}
		result.Queries = append(result.Queries, runQueryRepeated(storage, spec, qspec, runs, reporter))
	}
	result.ProcessPeakRSSBytes = processPeakRSSBytes()
	if reporter != nil {
		reporter.CaseFinished(result)
	}
	// Reporters may capture a heap profile; keep the loaded store alive through it.
	runtime.KeepAlive(storage)
	return result, nil
}

func runQueryRepeated(storage store.PersistentStore, caseSpec CaseSpec, spec QuerySpec, runs int, reporter Reporter) QueryResult {
	result := QueryResult{
		Name:        spec.Name,
		Runs:        make([]RunResult, 0, runs),
		erroredRuns: make(map[int]struct{}),
	}
	for i := 0; i < runs; i++ {
		run := runQueryOnce(storage, spec, i)
		if reporter != nil {
			reporter.RunFinished(caseSpec, spec, run)
		}
		if run.Error != "" {
			result.erroredRuns[i] = struct{}{}
			if result.Error == "" {
				result.Error = run.Error
			}
		}
		result.Runs = append(result.Runs, run)
	}
	result.StepStats = aggregateStepStats(result.Runs, result.erroredRuns)
	result.RowStats = aggregateRowStats(result.Runs, result.erroredRuns)
	result.ResourceStats = aggregateResourceStats(result.Runs, result.erroredRuns)
	return result
}

func runQueryOnce(storage store.PersistentStore, spec QuerySpec, index int) RunResult {
	steps := &stepMeasurements{values: make(map[string]StepDuration)}
	before := startResourceMeasurement()
	started := time.Now()
	finish := func(rows int, err error) RunResult {
		finished := time.Now()
		// Continuous totals include asynchronous work between stage snapshots.
		resources := before.finish()
		steps.values[StepTotal] = StepDuration{
			Name: StepTotal, Duration: finished.Sub(started),
			Resources: resources,
		}
		run := RunResult{
			Index:     index,
			Steps:     orderedStepDurations(steps.values),
			Rows:      rows,
			Started:   started,
			Finished:  finished,
			Resources: resources,
		}
		if err != nil {
			run.Error = err.Error()
		}
		return run
	}

	q, err := timedValue(steps, StepBuildQuery, func() (query.Query, error) {
		if spec.Build != nil {
			return spec.Build(), nil
		}
		if spec.Query == nil {
			return nil, fmt.Errorf("benchmark query %q has no query or builder", spec.Name)
		}
		return spec.Query, nil
	})
	if err != nil {
		return finish(0, err)
	}

	reader, err := timedValue(steps, StepOpenRead, storage.Read)
	if err != nil {
		return finish(0, err)
	}
	readerOpen := true
	closeReader := func() error {
		if !readerOpen {
			return nil
		}
		readerOpen = false
		return timed(steps, StepCloseRead, reader.Close)
	}
	defer func() {
		if readerOpen {
			_ = reader.Close()
		}
	}()

	schema, err := timedValue(steps, StepSchema, reader.Schema)
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	if err := timed(steps, StepValidate, func() error {
		return query.Validate(q, schema)
	}); err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}

	logical, err := timedValue(steps, StepLogicalPlan, func() (query.LogicalPlan, error) {
		return query.Plan(q)
	})
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	optimized, err := timedValue(steps, StepOptimize, func() (query.LogicalPlan, error) {
		return query.Optimize(logical)
	})
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	physical, err := timedValue(steps, StepPhysicalPlan, func() (execution.PhysicalPlan, error) {
		return execution.Plan(optimized)
	})
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	relation, err := timedValue(steps, StepExecute, func() (execution.Relation, error) {
		return execution.Execute(reader, physical)
	})
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	rows, err := timedValue(steps, StepMaterialize, func() (int, error) {
		if relation.Bindings.Rows == nil {
			return 0, nil
		}
		collected, err := relation.Bindings.Rows.Collect()
		if err != nil {
			return 0, err
		}
		return len(collected), nil
	})
	if err != nil {
		return finish(0, errors.Join(err, closeReader()))
	}
	if err := closeReader(); err != nil {
		return finish(rows, err)
	}
	return finish(rows, nil)
}

type stepMeasurements struct {
	values map[string]StepDuration
}

func timed(steps *stepMeasurements, name string, fn func() error) error {
	_, err := timedValue(steps, name, func() (struct{}, error) {
		return struct{}{}, fn()
	})
	return err
}

func timedValue[T any](steps *stepMeasurements, name string, fn func() (T, error)) (T, error) {
	before := startResourceMeasurement()
	start := time.Now()
	value, err := fn()
	duration := time.Since(start)
	resources := before.finish()
	steps.values[name] = StepDuration{Name: name, Duration: duration, Resources: resources}
	return value, err
}

func orderedStepDurations(steps map[string]StepDuration) []StepDuration {
	out := make([]StepDuration, 0, len(steps))
	seen := make(map[string]struct{}, len(steps))
	for _, name := range StepOrder {
		step, ok := steps[name]
		if !ok {
			continue
		}
		out = append(out, step)
		seen[name] = struct{}{}
	}
	extra := make([]string, 0)
	for name := range steps {
		if _, ok := seen[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		out = append(out, steps[name])
	}
	return out
}

func aggregateStepStats(runs []RunResult, errored map[int]struct{}) []StepStats {
	values := map[string][]time.Duration{}
	resources := map[string][]ResourceUsage{}
	for _, run := range runs {
		if _, skip := errored[run.Index]; skip {
			continue
		}
		for _, step := range run.Steps {
			values[step.Name] = append(values[step.Name], step.Duration)
			resources[step.Name] = append(resources[step.Name], step.Resources)
		}
	}
	out := make([]StepStats, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, name := range StepOrder {
		durations, ok := values[name]
		if !ok {
			continue
		}
		out = append(out, StepStats{Name: name, Stats: durationStats(durations), Resources: aggregateResourceUsages(resources[name])})
		seen[name] = struct{}{}
	}
	extra := make([]string, 0)
	for name := range values {
		if _, ok := seen[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		out = append(out, StepStats{Name: name, Stats: durationStats(values[name]), Resources: aggregateResourceUsages(resources[name])})
	}
	return out
}

func durationStats(values []time.Duration) Stats {
	if len(values) == 0 {
		return Stats{}
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var sum time.Duration
	for _, value := range sorted {
		sum += value
	}
	mean := sum / time.Duration(len(sorted))
	var varianceNS float64
	for _, value := range sorted {
		delta := float64(value.Nanoseconds() - mean.Nanoseconds())
		varianceNS += delta * delta
	}
	varianceNS /= float64(len(sorted))

	return Stats{
		Min:        sorted[0],
		Max:        sorted[len(sorted)-1],
		Mean:       mean,
		Median:     medianDuration(sorted),
		StdDev:     time.Duration(math.Round(math.Sqrt(varianceNS))),
		VarianceNS: varianceNS,
	}
}

func medianDuration(sorted []time.Duration) time.Duration {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func aggregateRowStats(runs []RunResult, errored map[int]struct{}) CountStats {
	values := make([]int, 0, len(runs))
	for _, run := range runs {
		if _, skip := errored[run.Index]; skip {
			continue
		}
		values = append(values, run.Rows)
	}
	return countStats(values)
}

func countStats(values []int) CountStats {
	if len(values) == 0 {
		return CountStats{}
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)

	sum := 0
	for _, value := range sorted {
		sum += value
	}
	mean := float64(sum) / float64(len(sorted))
	var variance float64
	for _, value := range sorted {
		delta := float64(value) - mean
		variance += delta * delta
	}
	variance /= float64(len(sorted))

	return CountStats{
		Min:      sorted[0],
		Max:      sorted[len(sorted)-1],
		Mean:     mean,
		Median:   medianInt(sorted),
		StdDev:   math.Sqrt(variance),
		Variance: variance,
	}
}

func medianInt(sorted []int) float64 {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return float64(sorted[mid])
	}
	return float64(sorted[mid-1]+sorted[mid]) / 2
}

func MemStoreFactory(CaseSpec) (store.PersistentStore, func(), error) {
	return memstore.New(), nil, nil
}

func indexedStoreFactory(CaseSpec) (store.PersistentStore, func(), error) {
	workDir, err := os.MkdirTemp("", "granitedb-indexed-benchmark-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = os.RemoveAll(workDir)
	}

	storage, err := indexedStore.New(workDir)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return storage, cleanup, nil
}

func casesForConfig(cfg Config) []CaseSpec {
	if cfg.NodeCount > 0 || cfg.EdgeCount > 0 {
		nodeCount := cfg.NodeCount
		if nodeCount <= 0 {
			nodeCount = 1000
		}
		edgeCount := cfg.EdgeCount
		if edgeCount <= 0 {
			edgeCount = nodeCount * 2
		}
		return []CaseSpec{{
			Name:    fmt.Sprintf("random_%d_nodes_%d_edges", nodeCount, edgeCount),
			Dataset: datasetConfig(nodeCount, edgeCount, datasetGenerator.RandomConfig{}),
			Queries: DefaultQueries(),
		}}
	}
	return DefaultCases()
}

func DefaultCases() []CaseSpec {
	return []CaseSpec{
		{
			Name:    "chain_1k",
			Dataset: datasetConfig(1000, 999, datasetGenerator.ChainConfig{}),
			Queries: DefaultQueries(),
		},
		{
			Name:    "random_5k",
			Dataset: datasetConfig(5000, 15000, datasetGenerator.RandomConfig{}),
			Queries: DefaultQueries(),
		},
		{
			Name:    "hub_5k",
			Dataset: datasetConfig(5000, 15000, datasetGenerator.HubConfig{HubCount: 8}),
			Queries: DefaultQueries(),
		},
		{
			Name:    "dense_2k",
			Dataset: datasetConfig(2000, 40000, datasetGenerator.DenseConfig{}),
			Queries: DefaultQueries(),
		},
	}
}

func datasetConfig(nodes, edges int, shape datasetGenerator.ShapeConfig) datasetGenerator.Config {
	return datasetGenerator.Config{
		NumNodes: nodes,
		NumEdges: edges,
		Seed:     datasetGenerator.DefaultSeed,
		NodeLabels: []datasetGenerator.NodeLabelSpec{
			{Label: "Node", ValueType: query.TypeString},
		},
		EdgeLabels: []string{"RELATED_TO"},
		Shape:      shape,
	}
}

func DefaultQueries() []QuerySpec {
	return []QuerySpec{
		{
			Name:  "node_scan",
			Query: query.Match(query.Merge(query.Node().Label("Node").Bind("n"))),
		},
		{
			Name: "bound_node_lookup",
			Query: query.Match(query.Merge(
				query.Node().Label("Node").Value(query.Val("Node-0")),
			)),
		},
		{
			Name: "edge_expand",
			Query: query.Match(query.Merge(
				query.Edge().From(query.Node().Label("Node").Bind("from")).Label("RELATED_TO").To(query.Node().Label("Node").Bind("to")).Bind("edge"),
			)),
		},
		{
			Name: "two_hop",
			Query: query.Match(query.Merge(
				query.Edge().From(query.Node().Label("Node").Value(query.Val("Node-0"))).Label("RELATED_TO").To(query.Node().Label("Node").Bind("mid")).Bind("edge1"),
				query.Edge().From(query.Node().Label("Node").Bind("mid")).Label("RELATED_TO").To(query.Node().Label("Node").Bind("to")).Bind("edge2"),
			)),
		},
	}
}

func BoundedPathQuery(maxDepth int) QuerySpec {
	if maxDepth < 1 {
		maxDepth = 1
	}
	return QuerySpec{
		Name: fmt.Sprintf("bounded_path_%d", maxDepth),
		Query: query.Match(query.Merge(
			query.Path().From(query.Node().Label("Node").Bind("from")).To(query.Node().Label("Node").Bind("to")).Via(
				query.Times(query.Step("RELATED_TO"), 1, maxDepth),
			).Bind("path").WithTraversal(query.PathTraversalBFS),
		)),
	}
}

func shapeName(shape datasetGenerator.ShapeConfig) string {
	if shape == nil {
		return string(datasetGenerator.GRAPH_SHAPE_RANDOM)
	}
	return string(shape.Shape())
}
