# Benchmarking GraniteDB

[Documentation](README.md)

The [default configuration](../cmd/benchmark/main.go) generates 3 million nodes
and 35 million edges and runs each query 10 times. For a first run on a laptop,
reduce `NumNodes`, `NumEdges`, and `Runs` before starting the benchmark.

Run from the repository root. The runner writes `result.json` in the current directory:

```sh
go run ./cmd/benchmark
```

## Metrics

Every timed stage (`build_query`, `validate`, `optimize`, `execute`,
`materialize`, etc.) includes elapsed time, allocated bytes, allocation counts,
GC cycles and GC pause time in the console table and JSON. The JSON contains raw
measurements under each run's `steps[].resources` and aggregate statistics beside
the timing statistics in `stepStats[].resourceStats`. On Linux it also includes process
user/system/total CPU time, resident memory (RSS), peak RSS, and the CPU model.
Disk metrics on Linux include storage bytes read/written, approximate 512-byte
block counts, and cancelled write bytes. They appear under each stage/run's
`resources.disk` and each case's `loadResources.disk`, with aggregates under
`resourceStats.disk`.
Unavailable OS metrics are omitted. Go version, OS, architecture, logical CPU
count and `GOMAXPROCS` are recorded with the results. Durations are in nanoseconds,
memory sizes are in bytes, and variances use the corresponding squared units.
Aggregate statistics exclude failed runs; each failed run retains its raw metrics.

## Configuration

Configure the benchmark directly in `cmd/benchmark/main.go`: edit `queryOptions`
to choose queries, `config.Runs` to change repeats, and each case's `Dataset` to
change graph size or shape. `queryOptions` uses the existing `benchmark.QuerySpec`
type; for example:

```go
queryOptions := []benchmark.QuerySpec{
    benchmark.DefaultQueries()[0], // node_scan
    benchmark.BoundedPathQuery(3),
}
```

Set `config.Cases` to `benchmark.DefaultCases()` to use the standard dataset suite.
Benchmark settings are defined in Go; there are no command-line configuration flags.

## Interpreting results

CPU and allocation counters are sampled around each timed stage, from query
building through result collection and closing the reader. They are process-wide,
so background work, including GC and concurrent stream processing, contributes
to whichever stage is being measured. Run and `total` counters use continuous
whole-query snapshots, including asynchronous work between stages. The total
duration is end-to-end wall time (`finished - started`). Whole-query counters and
time include instrumentation overhead; individual stage durations exclude resource
collection, and disk sampling is outside each stage's CPU/allocation snapshots.
Very short stages can report zero CPU time due to accounting resolution. Sampling
can affect scheduling and GC, so compare results collected with this runner.

Disk reads satisfied from the page cache and in-memory queries can report zero
storage activity. Writes are accounted when pages become dirty, so they do not
measure durable write completion; cancelled writeback is reported separately.
The sampler reads `/proc/self/io`, whose reads do not count as storage activity.
Block counts are 512-byte accounting units, not device IOPS. These are process-wide
counters, not filesystem capacity or per-file sizes. See the
[Linux I/O accounting documentation](https://docs.kernel.org/filesystems/proc.html#proc-pid-io-display-the-io-accounting-fields)
and [kernel block accounting](https://github.com/torvalds/linux/blob/master/include/linux/task_io_accounting_ops.h).

Each case also records load CPU/allocation/GC counters and memory snapshots before
and after loading. A GC runs before each memory snapshot, outside the measured load
and query windows, to clear temporary data. These snapshots describe the entire
process with the store alive; they are not exact store-only memory measurements.
No GC is forced between query runs.

Peak RSS is the process lifetime high-water mark up to the end of the case. Later
cases can inherit an earlier case's peak RSS. For comparable peaks, configure one
case at a time and run the benchmark separately for each dataset.

## Profiling

For diagnostics, set `cpuProfilePath` and/or `heapProfilePath` in
`cmd/benchmark/main.go` to a filename such as `cpu.pprof` or `heap.pprof`. Empty
strings disable profiles. Profile separately when comparing timings, because
profiling adds overhead:

```sh
go run ./cmd/benchmark
go tool pprof cpu.pprof
go tool pprof heap.pprof
```

Heap profiles are captured after each case's queries, before releasing the loaded
store. Multi-case heap profiles use names such as `heap.case-1.pprof`. The CPU
profile covers the full benchmark, including loading and instrumentation.
