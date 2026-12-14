package benchmark

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func processDiskUsage() (DiskUsage, bool) {
	data, err := os.ReadFile("/proc/self/io")
	if err != nil {
		return DiskUsage{}, false
	}
	return parseDiskUsage(data)
}

func parseDiskUsage(data []byte) (DiskUsage, bool) {
	var disk DiskUsage
	var found uint8
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{'\n'})
		data = rest
		key, value, ok := bytes.Cut(line, []byte{':'})
		if !ok {
			continue
		}
		var target *uint64
		var bit uint8
		switch string(bytes.TrimSpace(key)) {
		case "read_bytes":
			target, bit = &disk.ReadBytes, 1
		case "write_bytes":
			target, bit = &disk.WriteBytes, 2
		case "cancelled_write_bytes":
			target, bit = &disk.CancelledWriteBytes, 4
		default:
			continue
		}
		parsed, err := strconv.ParseUint(string(bytes.TrimSpace(value)), 10, 64)
		if err != nil || found&bit != 0 {
			return DiskUsage{}, false
		}
		*target = parsed
		found |= bit
	}
	// Linux's task I/O accounting expresses block counts in 512-byte units.
	disk.ReadBlocks = disk.ReadBytes / 512
	disk.WriteBlocks = disk.WriteBytes / 512
	return disk, found == 7
}

func processCPUUsage() (CPUUsage, bool) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return CPUUsage{}, false
	}
	user := time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond
	system := time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond
	return CPUUsage{UserTime: user, SystemTime: system, TotalTime: user + system}, true
}

func processPeakRSSBytes() *uint64 {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return nil
	}
	// Linux reports ru_maxrss in KiB.
	peak := uint64(usage.Maxrss) * 1024
	return &peak
}

func processRSSBytes() *uint64 {
	data, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 {
		return nil
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return nil
	}
	rss := pages * uint64(os.Getpagesize())
	return &rss
}

func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && (strings.TrimSpace(key) == "model name" || strings.TrimSpace(key) == "Hardware") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
