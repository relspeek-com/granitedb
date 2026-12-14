//go:build !linux

package benchmark

// Go allocation and GC metrics remain available on every platform. Omit OS
// metrics where no collector is implemented rather than reporting false zeros.
func processCPUUsage() (CPUUsage, bool)   { return CPUUsage{}, false }
func processDiskUsage() (DiskUsage, bool) { return DiskUsage{}, false }
func processPeakRSSBytes() *uint64        { return nil }
func processRSSBytes() *uint64            { return nil }
func cpuModel() string                    { return "" }
