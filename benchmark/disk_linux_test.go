package benchmark

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDiskUsage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  DiskUsage
		ok    bool
	}{
		{"valid", "rchar: 99999\nsyscr: 50\nread_bytes: 4096\nwrite_bytes: 8192\ncancelled_write_bytes: 1024\n", DiskUsage{
			ReadBytes: 4096, WriteBytes: 8192, ReadBlocks: 8, WriteBlocks: 16, CancelledWriteBytes: 1024,
		}, true},
		{"zero", "read_bytes: 0\nwrite_bytes: 0\ncancelled_write_bytes: 0", DiskUsage{}, true},
		{"reordered", "cancelled_write_bytes: 512\n write_bytes: 1024\nread_bytes: 512", DiskUsage{
			ReadBytes: 512, WriteBytes: 1024, ReadBlocks: 1, WriteBlocks: 2, CancelledWriteBytes: 512,
		}, true},
		{"missing", "read_bytes: 0\nwrite_bytes: 0", DiskUsage{}, false},
		{"negative", "read_bytes: -1\nwrite_bytes: 0\ncancelled_write_bytes: 0", DiskUsage{}, false},
		{"overflow", "read_bytes: 18446744073709551616\nwrite_bytes: 0\ncancelled_write_bytes: 0", DiskUsage{}, false},
		{"malformed", "read_bytes: bad\nwrite_bytes: 0\ncancelled_write_bytes: 0", DiskUsage{}, false},
		{"duplicate", "read_bytes: 0\nread_bytes: 1\nwrite_bytes: 0\ncancelled_write_bytes: 0", DiskUsage{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseDiskUsage([]byte(tc.input))
			if ok != tc.ok || (ok && got != tc.want) {
				t.Fatalf("parseDiskUsage = %+v, %v; want %+v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestTimedStageMeasuresDiskWrites(t *testing.T) {
	if _, available := processDiskUsage(); !available {
		t.Skip("process disk accounting is unavailable")
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "disk-metrics.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	payload := make([]byte, 128<<10)
	steps := &stepMeasurements{values: make(map[string]StepDuration)}
	before := startResourceMeasurement()
	if err := timed(steps, StepExecute, func() error {
		if _, err := file.Write(payload); err != nil {
			return err
		}
		return file.Sync()
	}); err != nil {
		t.Fatal(err)
	}
	total := before.finish().Disk
	stage := steps.values[StepExecute].Resources.Disk
	if stage == nil || total == nil {
		t.Fatal("disk counters missing from stage/whole-operation measurements")
	}
	if stage.WriteBytes > total.WriteBytes || stage.WriteBlocks > total.WriteBlocks {
		t.Fatalf("stage counters exceed continuous total: stage=%+v total=%+v", stage, total)
	}
	// tmpfs does not perform storage I/O. On storage-backed test directories,
	// writing and syncing a new file must be visible in the measured stage.
	if total.WriteBytes > 0 && stage.WriteBytes < uint64(len(payload)) {
		t.Fatalf("stage missed file writes: stage=%+v total=%+v", stage, total)
	}
	t.Logf("stage storage writes: %d bytes, %d blocks", stage.WriteBytes, stage.WriteBlocks)
}
