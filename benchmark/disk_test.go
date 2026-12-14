package benchmark

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDiskUsageDelta(t *testing.T) {
	before := DiskUsage{ReadBytes: 4096, WriteBytes: 8192, ReadBlocks: 8, WriteBlocks: 16, CancelledWriteBytes: 1024}
	after := DiskUsage{ReadBytes: 8192, WriteBytes: 24576, ReadBlocks: 16, WriteBlocks: 48, CancelledWriteBytes: 2048}
	want := DiskUsage{ReadBytes: 4096, WriteBytes: 16384, ReadBlocks: 8, WriteBlocks: 32, CancelledWriteBytes: 1024}
	if got, ok := diskUsageDelta(before, after); !ok || got != want {
		t.Fatalf("disk delta = %+v, %v; want %+v, true", got, ok, want)
	}
	for _, invalid := range []DiskUsage{
		{ReadBytes: 4095, WriteBytes: 24576, ReadBlocks: 16, WriteBlocks: 48, CancelledWriteBytes: 2048},
		{ReadBytes: 8192, WriteBytes: 8191, ReadBlocks: 16, WriteBlocks: 48, CancelledWriteBytes: 2048},
		{ReadBytes: 8192, WriteBytes: 24576, ReadBlocks: 7, WriteBlocks: 48, CancelledWriteBytes: 2048},
		{ReadBytes: 8192, WriteBytes: 24576, ReadBlocks: 16, WriteBlocks: 15, CancelledWriteBytes: 2048},
		{ReadBytes: 8192, WriteBytes: 24576, ReadBlocks: 16, WriteBlocks: 48, CancelledWriteBytes: 1023},
	} {
		if _, ok := diskUsageDelta(before, invalid); ok {
			t.Fatalf("accepted decreasing disk counter: %+v", invalid)
		}
	}
}

func TestStepDiskStatsExcludeFailuresAndUnavailableSamples(t *testing.T) {
	runs := []RunResult{
		{Index: 0, Steps: []StepDuration{{Name: StepExecute, Duration: time.Millisecond, Resources: ResourceUsage{Disk: &DiskUsage{}}}}},
		{Index: 1, Error: "failed", Steps: []StepDuration{{Name: StepExecute, Resources: ResourceUsage{Disk: &DiskUsage{ReadBytes: 999999}}}}},
		{Index: 2, Steps: []StepDuration{{Name: StepExecute, Duration: 3 * time.Millisecond, Resources: ResourceUsage{Disk: &DiskUsage{
			ReadBytes: 8192, WriteBytes: 16384, ReadBlocks: 16, WriteBlocks: 32, CancelledWriteBytes: 4096,
		}}}}},
		{Index: 3, Steps: []StepDuration{{Name: StepExecute, Duration: 2 * time.Millisecond}}},
	}
	stats := aggregateStepStats(runs, map[int]struct{}{1: {}})
	if len(stats) != 1 || stats[0].Resources.Samples != 3 {
		t.Fatalf("unexpected stage stats: %+v", stats)
	}
	disk := stats[0].Resources.Disk
	if disk == nil || disk.Samples != 2 || disk.ReadBytes.Mean != 4096 || disk.WriteBytes.Median != 8192 ||
		disk.ReadBlocks.Mean != 8 || disk.WriteBlocks.Max != 32 || disk.CancelledWriteBytes.Mean != 2048 {
		t.Fatalf("incorrect disk stats: %+v", disk)
	}
	if empty := aggregateResourceUsages([]ResourceUsage{{}}); empty.Disk != nil {
		t.Fatalf("unavailable disk metrics should not be zero samples: %+v", empty.Disk)
	}
}

func TestDiskJSONDistinguishesZeroFromUnavailable(t *testing.T) {
	for _, tc := range []struct {
		usage    ResourceUsage
		wantDisk bool
	}{
		{ResourceUsage{}, false},
		{ResourceUsage{Disk: &DiskUsage{}}, true},
	} {
		payload, err := json.Marshal(tc.usage)
		if err != nil {
			t.Fatal(err)
		}
		if hasDisk := strings.Contains(string(payload), `"disk"`); hasDisk != tc.wantDisk {
			t.Fatalf("disk availability encoded incorrectly: %s", payload)
		}
		var decoded ResourceUsage
		if err := json.Unmarshal(payload, &decoded); err != nil {
			t.Fatal(err)
		}
		if (decoded.Disk != nil) != tc.wantDisk {
			t.Fatalf("disk availability lost in JSON: %s", payload)
		}
	}
}
