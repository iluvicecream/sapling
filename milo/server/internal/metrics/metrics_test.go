package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCollectorSnapshot(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "blob.bin"), make([]byte, 4096), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	c := NewCollector(tmp, func() map[string]int { return nil }, 10)
	defer c.Stop()

	snap := c.Snapshot()
	if len(snap.History) != 1 {
		t.Fatalf("expected 1 initial sample, got %d", len(snap.History))
	}
	if snap.Current.CPUCores <= 0 {
		t.Fatalf("expected positive cpu cores, got %d", snap.Current.CPUCores)
	}
	if snap.Current.ProcessCount < 1 {
		t.Fatalf("expected at least 1 process (self), got %d", snap.Current.ProcessCount)
	}
	if snap.Current.RAMUsedBytes == 0 {
		t.Fatalf("expected non-zero Milo RAM usage for current process")
	}
	if snap.Current.StorageUsedBytes < 4096 {
		t.Fatalf("expected Milo storage >= 4096 bytes, got %d", snap.Current.StorageUsedBytes)
	}

	c.Start(50 * time.Millisecond)
	time.Sleep(130 * time.Millisecond)
	snap2 := c.Snapshot()
	if len(snap2.History) < 2 {
		t.Fatalf("expected background sampling to append samples, got %d", len(snap2.History))
	}
}
