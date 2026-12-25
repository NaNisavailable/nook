package host

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

type Stats struct {
	Available   bool    `json:"available"`
	CPUPct      float64 `json:"cpu_pct"`
	MemPct      float64 `json:"mem_pct"`
	MemUsedGB   float64 `json:"mem_used_gb"`
	MemTotalGB  float64 `json:"mem_total_gb"`
	DiskPct     float64 `json:"disk_pct"`
	DiskUsedGB  float64 `json:"disk_used_gb"`
	DiskTotalGB float64 `json:"disk_total_gb"`
	UpdatedAt   string  `json:"updated_at"`
}

type Poller struct {
	diskPath string
	interval time.Duration
	mu       sync.RWMutex
	stats    Stats
}

func NewPoller(diskPath string, interval time.Duration) *Poller {
	if diskPath == "" {
		diskPath = "/"
	}
	if interval <= 0 {
		interval = 3 * time.Second
	}
	if os.Getenv("HOST_PROC") == "" {
		if _, err := os.Stat("/host/proc/stat"); err == nil {
			_ = os.Setenv("HOST_PROC", "/host/proc")
		}
	}
	return &Poller{
		diskPath: diskPath,
		interval: interval,
	}
}

func (p *Poller) Start(ctx context.Context) {
	go func() {
		p.collect(ctx)
		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.collect(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (p *Poller) collect(ctx context.Context) {
	tickCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var st Stats
	okAny := false

	if cpuPcts, err := cpu.PercentWithContext(tickCtx, 0, false); err == nil && len(cpuPcts) > 0 {
		st.CPUPct = round1(cpuPcts[0])
		okAny = true
	}
	if vm, err := mem.VirtualMemoryWithContext(tickCtx); err == nil && vm != nil {
		st.MemPct = round1(vm.UsedPercent)
		st.MemUsedGB = round1(float64(vm.Used) / (1024 * 1024 * 1024))
		st.MemTotalGB = round1(float64(vm.Total) / (1024 * 1024 * 1024))
		okAny = true
	}
	if du, err := disk.UsageWithContext(tickCtx, p.diskPath); err == nil && du != nil {
		st.DiskPct = round1(du.UsedPercent)
		st.DiskUsedGB = round1(float64(du.Used) / (1024 * 1024 * 1024))
		st.DiskTotalGB = round1(float64(du.Total) / (1024 * 1024 * 1024))
		okAny = true
	}

	st.Available = okAny
	st.UpdatedAt = time.Now().Format("15:04:05")

	p.mu.Lock()
	p.stats = st
	p.mu.Unlock()
}

func (p *Poller) Get() Stats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.stats
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
