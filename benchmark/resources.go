package benchmark

import (
	"math"
	"runtime"
	"sort"
	"time"
)

// Environment records settings needed to compare benchmark results.
type Environment struct {
	GoVersion  string `json:"goVersion"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	CPUModel   string `json:"cpuModel,omitempty"`
	NumCPU     int    `json:"numCpu"`
	GOMAXPROCS int    `json:"gomaxprocs"`
}

func CurrentEnvironment() Environment {
	return Environment{
		GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		CPUModel: cpuModel(), NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
	}
}

// CPUUsage includes all process threads, including background GC work.
type CPUUsage struct {
	UserTime   time.Duration `json:"userTime"`
	SystemTime time.Duration `json:"systemTime"`
	TotalTime  time.Duration `json:"totalTime"`
}

// DiskUsage records process-wide storage I/O, including approximate 512-byte
// block counts. These are not application read/write syscalls or device IOPS.
// WriteBytes is accounted when pages are dirtied; CancelledWriteBytes records
// writeback cancelled by truncation/deletion and is not subtracted from it.
type DiskUsage struct {
	ReadBytes           uint64 `json:"readBytes"`
	WriteBytes          uint64 `json:"writeBytes"`
	ReadBlocks          uint64 `json:"readBlocks"`
	WriteBlocks         uint64 `json:"writeBlocks"`
	CancelledWriteBytes uint64 `json:"cancelledWriteBytes"`
}

// ResourceUsage contains process-wide counter deltas, including work done by
// background goroutines. CPU and disk are omitted when unavailable.
type ResourceUsage struct {
	CPU            *CPUUsage     `json:"cpu,omitempty"`
	Disk           *DiskUsage    `json:"disk,omitempty"`
	AllocatedBytes uint64        `json:"allocatedBytes"`
	Allocations    uint64        `json:"allocations"`
	GCCycles       uint32        `json:"gcCycles"`
	GCPause        time.Duration `json:"gcPause"`
}

// MemorySnapshot is process memory, not memory attributed solely to the store.
// Case snapshots are collected after GC, outside timed operations.
type MemorySnapshot struct {
	HeapAllocBytes uint64  `json:"heapAllocBytes"`
	HeapInUseBytes uint64  `json:"heapInUseBytes"`
	RSSBytes       *uint64 `json:"rssBytes,omitempty"`
}

// NumberStats summarizes byte and object counts. Raw counters remain integers
// in ResourceUsage; aggregate values use floating point for fractional means.
type NumberStats struct {
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Mean     float64 `json:"mean"`
	Median   float64 `json:"median"`
	StdDev   float64 `json:"stdDev"`
	Variance float64 `json:"variance"`
}

type CPUStats struct {
	Samples    int   `json:"samples"`
	UserTime   Stats `json:"userTime"`
	SystemTime Stats `json:"systemTime"`
	TotalTime  Stats `json:"totalTime"`
}

type DiskStats struct {
	Samples             int         `json:"samples"`
	ReadBytes           NumberStats `json:"readBytes"`
	WriteBytes          NumberStats `json:"writeBytes"`
	ReadBlocks          NumberStats `json:"readBlocks"`
	WriteBlocks         NumberStats `json:"writeBlocks"`
	CancelledWriteBytes NumberStats `json:"cancelledWriteBytes"`
}

type ResourceStats struct {
	Samples        int         `json:"samples"`
	CPU            *CPUStats   `json:"cpu,omitempty"`
	Disk           *DiskStats  `json:"disk,omitempty"`
	AllocatedBytes NumberStats `json:"allocatedBytes"`
	Allocations    NumberStats `json:"allocations"`
	GCCycles       NumberStats `json:"gcCycles"`
	GCPause        Stats       `json:"gcPause"`
}

type resourceSnapshot struct {
	memory        runtime.MemStats
	cpu           CPUUsage
	cpuAvailable  bool
	disk          DiskUsage
	diskAvailable bool
}

func startResourceMeasurement() resourceSnapshot {
	var snapshot resourceSnapshot
	// Collect disk first so reading /proc does not inflate stage CPU or heap
	// metrics. Storage counters exclude the collector's cached /proc reads.
	snapshot.disk, snapshot.diskAvailable = processDiskUsage()
	runtime.ReadMemStats(&snapshot.memory)
	snapshot.cpu, snapshot.cpuAvailable = processCPUUsage()
	return snapshot
}

func (before resourceSnapshot) finish() ResourceUsage {
	// Read CPU first so neither ReadMemStats call is charged to CPU time.
	cpu, cpuAvailable := processCPUUsage()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	disk, diskAvailable := processDiskUsage()
	usage := ResourceUsage{
		AllocatedBytes: memory.TotalAlloc - before.memory.TotalAlloc,
		Allocations:    memory.Mallocs - before.memory.Mallocs,
		GCCycles:       memory.NumGC - before.memory.NumGC,
		GCPause:        time.Duration(memory.PauseTotalNs - before.memory.PauseTotalNs),
	}
	if before.cpuAvailable && cpuAvailable {
		user := cpu.UserTime - before.cpu.UserTime
		system := cpu.SystemTime - before.cpu.SystemTime
		usage.CPU = &CPUUsage{UserTime: user, SystemTime: system, TotalTime: user + system}
	}
	if before.diskAvailable && diskAvailable {
		if delta, ok := diskUsageDelta(before.disk, disk); ok {
			usage.Disk = &delta
		}
	}
	return usage
}

func diskUsageDelta(before, after DiskUsage) (DiskUsage, bool) {
	// Reject inconsistent snapshots rather than wrapping unsigned counters.
	if after.ReadBytes < before.ReadBytes || after.WriteBytes < before.WriteBytes ||
		after.ReadBlocks < before.ReadBlocks || after.WriteBlocks < before.WriteBlocks ||
		after.CancelledWriteBytes < before.CancelledWriteBytes {
		return DiskUsage{}, false
	}
	return DiskUsage{
		ReadBytes:           after.ReadBytes - before.ReadBytes,
		WriteBytes:          after.WriteBytes - before.WriteBytes,
		ReadBlocks:          after.ReadBlocks - before.ReadBlocks,
		WriteBlocks:         after.WriteBlocks - before.WriteBlocks,
		CancelledWriteBytes: after.CancelledWriteBytes - before.CancelledWriteBytes,
	}, true
}

func readMemorySnapshot() MemorySnapshot {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return MemorySnapshot{
		HeapAllocBytes: memory.HeapAlloc, HeapInUseBytes: memory.HeapInuse,
		RSSBytes: processRSSBytes(),
	}
}

func aggregateResourceStats(runs []RunResult, errored map[int]struct{}) ResourceStats {
	usages := make([]ResourceUsage, 0, len(runs))
	for _, run := range runs {
		if _, skip := errored[run.Index]; skip {
			continue
		}
		usages = append(usages, run.Resources)
	}
	return aggregateResourceUsages(usages)
}

func aggregateResourceUsages(usages []ResourceUsage) ResourceStats {
	var allocated, allocations, cycles []float64
	var readBytes, writeBytes, readBlocks, writeBlocks, cancelled []float64
	var pauses, user, system, total []time.Duration
	for _, r := range usages {
		allocated = append(allocated, float64(r.AllocatedBytes))
		allocations = append(allocations, float64(r.Allocations))
		cycles = append(cycles, float64(r.GCCycles))
		pauses = append(pauses, r.GCPause)
		if r.CPU != nil {
			user = append(user, r.CPU.UserTime)
			system = append(system, r.CPU.SystemTime)
			total = append(total, r.CPU.TotalTime)
		}
		if r.Disk != nil {
			readBytes = append(readBytes, float64(r.Disk.ReadBytes))
			writeBytes = append(writeBytes, float64(r.Disk.WriteBytes))
			readBlocks = append(readBlocks, float64(r.Disk.ReadBlocks))
			writeBlocks = append(writeBlocks, float64(r.Disk.WriteBlocks))
			cancelled = append(cancelled, float64(r.Disk.CancelledWriteBytes))
		}
	}
	stats := ResourceStats{
		Samples: len(allocated), AllocatedBytes: numberStats(allocated),
		Allocations: numberStats(allocations), GCCycles: numberStats(cycles),
		GCPause: durationStats(pauses),
	}
	if len(total) > 0 {
		stats.CPU = &CPUStats{
			Samples: len(total), UserTime: durationStats(user),
			SystemTime: durationStats(system), TotalTime: durationStats(total),
		}
	}
	if len(readBytes) > 0 {
		stats.Disk = &DiskStats{
			Samples: len(readBytes), ReadBytes: numberStats(readBytes), WriteBytes: numberStats(writeBytes),
			ReadBlocks: numberStats(readBlocks), WriteBlocks: numberStats(writeBlocks),
			CancelledWriteBytes: numberStats(cancelled),
		}
	}
	return stats
}

func numberStats(values []float64) NumberStats {
	if len(values) == 0 {
		return NumberStats{}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	var sum float64
	for _, value := range sorted {
		sum += value
	}
	mean := sum / float64(len(sorted))
	var variance float64
	for _, value := range sorted {
		delta := value - mean
		variance += delta * delta
	}
	variance /= float64(len(sorted))
	mid := len(sorted) / 2
	median := sorted[mid]
	if len(sorted)%2 == 0 {
		median = (sorted[mid-1] + sorted[mid]) / 2
	}
	return NumberStats{
		Min: sorted[0], Max: sorted[len(sorted)-1], Mean: mean, Median: median,
		StdDev: math.Sqrt(variance), Variance: variance,
	}
}
