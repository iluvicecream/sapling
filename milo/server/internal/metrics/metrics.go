package metrics

import (
	"bufio"
	"bytes"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ServiceUsage holds CPU and RAM (RSS) usage for a single Milo service (or milo-server).
type ServiceUsage struct {
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	RAMBytes   uint64  `json:"ram_bytes"`
	Processes  int     `json:"processes"`
}

// Sample represents a point-in-time snapshot of resources consumed strictly by
// Milo services (milo-server + supervised service process groups) and Milo's data_dir.
type Sample struct {
	Timestamp         time.Time      `json:"timestamp"`
	CPUPercent        float64        `json:"cpu_percent"`
	CPUCores          int            `json:"cpu_cores"`
	RAMUsedBytes      uint64         `json:"ram_used_bytes"`
	RAMTotalBytes     uint64         `json:"ram_total_bytes"`
	RAMPercent        float64        `json:"ram_percent"`
	StorageUsedBytes  uint64         `json:"storage_used_bytes"`
	StorageTotalBytes uint64         `json:"storage_total_bytes"`
	StoragePercent    float64        `json:"storage_percent"`
	ProcessCount      int            `json:"process_count"`
	Services          []ServiceUsage `json:"services,omitempty"`
}

// Snapshot is returned by GET /api/metrics.
type Snapshot struct {
	Current Sample   `json:"current"`
	History []Sample `json:"history"`
}

// PIDProvider returns a map of running Milo service name -> leader PID (which is also its PGID).
type PIDProvider func() map[string]int

// Collector periodically samples CPU, RAM, and Storage used by Milo services
// into an in-memory ring buffer.
type Collector struct {
	mu           sync.RWMutex
	dataDir      string
	pidProvider  PIDProvider
	maxSamples   int
	history      []Sample
	stopCh       chan struct{}
	stopOnce     sync.Once
	hostRAMTotal uint64

	lastDataDirScan time.Time
	cachedDataBytes uint64
}

func NewCollector(dataDir string, pidProvider PIDProvider, maxSamples int) *Collector {
	if maxSamples <= 0 {
		maxSamples = 60
	}
	c := &Collector{
		dataDir:      dataDir,
		pidProvider:  pidProvider,
		maxSamples:   maxSamples,
		history:      make([]Sample, 0, maxSamples),
		stopCh:       make(chan struct{}),
		hostRAMTotal: detectHostRAMTotal(),
	}
	c.record(c.collect())
	return c
}

// Start begins background sampling at the given interval.
func (c *Collector) Start(interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				c.record(c.collect())
			}
		}
	}()
}

// Stop terminates background sampling.
func (c *Collector) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

// Snapshot returns the latest sample and the rolling history buffer.
func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	hist := make([]Sample, len(c.history))
	copy(hist, c.history)
	var cur Sample
	if len(hist) > 0 {
		cur = hist[len(hist)-1]
	}
	return Snapshot{
		Current: cur,
		History: hist,
	}
}

func (c *Collector) record(s Sample) {
	c.mu.Lock()
	if len(c.history) >= c.maxSamples {
		c.history = append(c.history[1:], s)
	} else {
		c.history = append(c.history, s)
	}
	c.mu.Unlock()
}

func (c *Collector) collect() Sample {
	cores := runtime.NumCPU()
	if cores <= 0 {
		cores = 1
	}

	servicePIDs := make(map[string]int)
	if c.pidProvider != nil {
		for name, pid := range c.pidProvider() {
			if pid > 0 {
				servicePIDs[name] = pid
			}
		}
	}

	cpuPct, ramBytes, procCount, perService := sampleMiloProcesses(os.Getpid(), servicePIDs, cores)

	var ramPct float64
	if c.hostRAMTotal > 0 {
		ramPct = round1(float64(ramBytes) * 100 / float64(c.hostRAMTotal))
	}

	miloStorageBytes := c.sampleDataDirSize()
	diskTotal := sampleDiskTotal(c.dataDir)
	var storagePct float64
	if diskTotal > 0 {
		storagePct = round2(float64(miloStorageBytes) * 100 / float64(diskTotal))
	}

	return Sample{
		Timestamp:         time.Now().UTC(),
		CPUPercent:        round1(clamp(cpuPct, 0, 100)),
		CPUCores:          cores,
		RAMUsedBytes:      ramBytes,
		RAMTotalBytes:     c.hostRAMTotal,
		RAMPercent:        clamp(ramPct, 0, 100),
		StorageUsedBytes:  miloStorageBytes,
		StorageTotalBytes: diskTotal,
		StoragePercent:    clamp(storagePct, 0, 100),
		ProcessCount:      procCount,
		Services:          perService,
	}
}

// sampleMiloProcesses sums %cpu and RSS for milo-server (selfPID) and every
// process belonging to a supervised Milo service's process group (PGID == leader PID).
func sampleMiloProcesses(selfPID int, servicePIDs map[string]int, cores int) (totalCPUPct float64, totalRAM uint64, procCount int, breakdown []ServiceUsage) {
	pgidToService := make(map[int]string, len(servicePIDs))
	for name, pid := range servicePIDs {
		pgidToService[pid] = name
	}

	out, err := exec.Command("ps", "-ax", "-o", "pid=,pgid=,%cpu=,rss=").Output()
	if err != nil {
		return 0, 0, 0, nil
	}

	byService := make(map[string]*ServiceUsage)
	add := func(name string, cpu float64, rssBytes uint64) {
		u, ok := byService[name]
		if !ok {
			u = &ServiceUsage{Name: name}
			byService[name] = u
		}
		u.CPUPercent += cpu
		u.RAMBytes += rssBytes
		u.Processes++
	}

	var rawCPU float64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		pgid, err2 := strconv.Atoi(fields[1])
		cpu, err3 := strconv.ParseFloat(fields[2], 64)
		rssKB, err4 := strconv.ParseUint(fields[3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}

		var owner string
		if pid == selfPID {
			owner = "milo-server"
		} else if name, ok := pgidToService[pgid]; ok {
			owner = name
		} else if name, ok := pgidToService[pid]; ok {
			owner = name
		} else {
			continue
		}

		rssBytes := rssKB * 1024
		rawCPU += cpu
		totalRAM += rssBytes
		procCount++
		add(owner, cpu/float64(cores), rssBytes)
	}

	breakdown = make([]ServiceUsage, 0, len(byService))
	for _, u := range byService {
		u.CPUPercent = round1(clamp(u.CPUPercent, 0, 100))
		breakdown = append(breakdown, *u)
	}
	sort.Slice(breakdown, func(i, j int) bool {
		if breakdown[i].RAMBytes != breakdown[j].RAMBytes {
			return breakdown[i].RAMBytes > breakdown[j].RAMBytes
		}
		return breakdown[i].Name < breakdown[j].Name
	})

	return rawCPU / float64(cores), totalRAM, procCount, breakdown
}

func (c *Collector) sampleDataDirSize() uint64 {
	if c.dataDir == "" {
		return 0
	}
	if time.Since(c.lastDataDirScan) < 10*time.Second && !c.lastDataDirScan.IsZero() {
		return c.cachedDataBytes
	}
	var total uint64
	_ = filepath.WalkDir(c.dataDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			total += uint64(info.Size())
		}
		return nil
	})
	c.cachedDataBytes = total
	c.lastDataDirScan = time.Now()
	return total
}

func detectHostRAMTotal() uint64 {
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
			total, _ := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
			return total
		}
	case "linux":
		if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
			sc := bufio.NewScanner(bytes.NewReader(raw))
			for sc.Scan() {
				fields := strings.Fields(sc.Text())
				if len(fields) >= 2 && fields[0] == "MemTotal:" {
					kb, _ := strconv.ParseUint(fields[1], 10, 64)
					return kb * 1024
				}
			}
		}
	}
	return 0
}

func sampleDiskTotal(path string) uint64 {
	if path == "" {
		path = "/"
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		if err := syscall.Statfs("/", &st); err != nil {
			return 0
		}
	}
	return st.Blocks * uint64(st.Bsize)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
