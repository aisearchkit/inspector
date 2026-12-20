// Package runtimeprofile exposes a bounded, low-overhead snapshot of the Inspect process.
package runtimeprofile

import (
	"runtime"
	"runtime/metrics"
	"time"
)

type Snapshot struct {
	Timestamp       time.Time `json:"timestamp"`
	GoVersion       string    `json:"go_version"`
	GOOS            string    `json:"goos"`
	GOARCH          string    `json:"goarch"`
	Compiler        string    `json:"compiler"`
	NumCPU          int       `json:"num_cpu"`
	Goroutines      int       `json:"goroutines"`
	GOMAXPROCS      int       `json:"gomaxprocs"`
	CGOCalls        int64     `json:"cgo_calls"`
	HeapAllocBytes  uint64    `json:"heap_alloc_bytes"`
	HeapInuseBytes  uint64    `json:"heap_inuse_bytes"`
	HeapSysBytes    uint64    `json:"heap_sys_bytes"`
	StackInuseBytes uint64    `json:"stack_inuse_bytes"`
	StackSysBytes   uint64    `json:"stack_sys_bytes"`
	SysBytes        uint64    `json:"sys_bytes"`
	TotalAllocBytes uint64    `json:"total_alloc_bytes"`
	Mallocs         uint64    `json:"mallocs"`
	Frees           uint64    `json:"frees"`
	NumGC           uint32    `json:"num_gc"`
	LastGCAt        time.Time `json:"last_gc_at,omitempty"`
	GCCPUFraction   float64   `json:"gc_cpu_fraction"`
	ProcessCPU      float64   `json:"process_cpu_seconds"`
	ProcessRSSBytes uint64    `json:"process_rss_bytes"`
}

// Read returns a point-in-time snapshot. It does not force a garbage collection.
func Read() Snapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	cpu := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}}
	metrics.Read(cpu)
	var cpuSeconds float64
	if cpu[0].Value.Kind() == metrics.KindFloat64 {
		cpuSeconds = cpu[0].Value.Float64()
	}
	lastGC := time.Time{}
	if mem.LastGC > 0 {
		lastGC = time.Unix(0, int64(mem.LastGC)).UTC()
	}
	return Snapshot{
		Timestamp: time.Now().UTC(), GoVersion: runtime.Version(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Compiler: runtime.Compiler, NumCPU: runtime.NumCPU(), Goroutines: runtime.NumGoroutine(),
		GOMAXPROCS: runtime.GOMAXPROCS(0), CGOCalls: runtime.NumCgoCall(),
		HeapAllocBytes: mem.HeapAlloc, HeapInuseBytes: mem.HeapInuse, HeapSysBytes: mem.HeapSys,
		StackInuseBytes: mem.StackInuse, StackSysBytes: mem.StackSys, SysBytes: mem.Sys,
		TotalAllocBytes: mem.TotalAlloc, Mallocs: mem.Mallocs, Frees: mem.Frees, NumGC: mem.NumGC,
		LastGCAt: lastGC, GCCPUFraction: mem.GCCPUFraction, ProcessCPU: cpuSeconds,
		ProcessRSSBytes: processRSSBytes(),
	}
}
