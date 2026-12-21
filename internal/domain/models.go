package domain

import (
	"encoding/json"
	"time"
)

type Cluster struct {
	ID                 int64     `json:"id"`
	Name               string    `json:"name"`
	Endpoint           string    `json:"endpoint"`
	AuthType           string    `json:"auth_type"`
	Username           string    `json:"-"`
	Password           string    `json:"-"`
	APIKey             string    `json:"-"`
	InsecureSkipVerify bool      `json:"insecure_skip_verify"`
	Version            string    `json:"version,omitempty"`
	Distribution       string    `json:"distribution,omitempty"`
	Engine             string    `json:"engine,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}
type DevtoolsEntry struct {
	ID         int64     `json:"id"`
	ClusterID  int64     `json:"cluster_id"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	Body       string    `json:"body"`
	StatusCode int       `json:"status_code"`
	DurationMS int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}
type OperationAudit struct {
	ID           int64     `json:"id"`
	ClusterID    int64     `json:"cluster_id"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	Body         string    `json:"body"`
	ResponseBody string    `json:"response_body,omitempty"`
	StatusCode   int       `json:"status_code"`
	DurationMS   int64     `json:"duration_ms"`
	Outcome      string    `json:"outcome"`
	Error        string    `json:"error,omitempty"`
	Confirmed    bool      `json:"confirmed"`
	CreatedAt    time.Time `json:"created_at"`
}
type Inspection struct {
	ID           int64           `json:"id"`
	ClusterID    int64           `json:"cluster_id"`
	Status       string          `json:"status"`
	FindingCount int             `json:"finding_count"`
	Findings     json.RawMessage `json:"findings"`
	CreatedAt    time.Time       `json:"created_at"`
}

// PerformanceSample is a timestamped node-level observation. Counter maps retain
// their native per-pool/per-collector identity so resets can be detected safely.
type PerformanceSample struct {
	ClusterID             int64            `json:"cluster_id"`
	NodeID                string           `json:"node_id"`
	NodeName              string           `json:"node_name"`
	ObservedAt            time.Time        `json:"observed_at"`
	CPUPercent            float64          `json:"cpu_percent"`
	HeapUsedPercent       float64          `json:"heap_used_percent"`
	HeapUsedBytes         int64            `json:"heap_used_bytes"`
	HeapMaxBytes          int64            `json:"heap_max_bytes"`
	GCCount               map[string]int64 `json:"gc_count"`
	GCTimeMillis          map[string]int64 `json:"gc_time_millis"`
	SearchQueryTotal      map[string]int64 `json:"search_query_total"`
	SearchQueryTimeMillis map[string]int64 `json:"search_query_time_millis"`
	IndexingTotal         map[string]int64 `json:"indexing_total"`
	IndexingTimeMillis    map[string]int64 `json:"indexing_time_millis"`
	ThreadPoolQueue       map[string]int64 `json:"thread_pool_queue"`
	ThreadPoolActive      map[string]int64 `json:"thread_pool_active"`
	ThreadPoolRejected    map[string]int64 `json:"thread_pool_rejected"`
	FSReadOperations      int64            `json:"fs_read_operations"`
	FSReadBytes           int64            `json:"fs_read_bytes"`
	FSWriteOperations     int64            `json:"fs_write_operations"`
	FSWriteBytes          int64            `json:"fs_write_bytes"`
	FSAvailableBytes      int64            `json:"fs_available_bytes"`
	FSIOAvailable         bool             `json:"fs_io_available"`
	FSAvailable           bool             `json:"fs_available"`
}

type PerformanceThreadPoolTrend struct {
	Name              string  `json:"name"`
	Queue             int64   `json:"queue"`
	QueueAvailable    bool    `json:"queue_available"`
	Active            int64   `json:"active"`
	ActiveAvailable   bool    `json:"active_available"`
	RejectedAvailable bool    `json:"rejected_available"`
	RejectedDelta     int64   `json:"rejected_delta"`
	RejectedPerSecond float64 `json:"rejected_per_second"`
	AverageQueue      float64 `json:"average_queue"`
	PeakQueue         int64   `json:"peak_queue"`
	CounterReset      bool    `json:"counter_reset"`
}

type PerformanceNodeTrend struct {
	ObservedSamples            int                          `json:"observed_samples"`
	ExpectedSamples            int                          `json:"expected_samples"`
	SampleCoveragePercent      float64                      `json:"sample_coverage_percent"`
	GapCount                   int                          `json:"gap_count"`
	NodeID                     string                       `json:"node_id"`
	NodeName                   string                       `json:"node_name"`
	Samples                    []PerformanceSample          `json:"samples"`
	CPUAvailable               bool                         `json:"cpu_available"`
	HeapAvailable              bool                         `json:"heap_available"`
	CPUAveragePercent          float64                      `json:"cpu_average_percent"`
	CPUPeakPercent             float64                      `json:"cpu_peak_percent"`
	CPUChangePP                float64                      `json:"cpu_change_pp"`
	HeapAveragePercent         float64                      `json:"heap_average_percent"`
	HeapPeakPercent            float64                      `json:"heap_peak_percent"`
	HeapChangePP               float64                      `json:"heap_change_pp"`
	ThreadPools                []PerformanceThreadPoolTrend `json:"thread_pools"`
	RejectedDelta              int64                        `json:"rejected_delta"`
	RejectedPerSecond          float64                      `json:"rejected_per_second"`
	FSReadBytesDelta           int64                        `json:"fs_read_bytes_delta"`
	FSWriteBytesDelta          int64                        `json:"fs_write_bytes_delta"`
	FSReadOperationsDelta      int64                        `json:"fs_read_operations_delta"`
	FSWriteOperationsDelta     int64                        `json:"fs_write_operations_delta"`
	GCCountDelta               int64                        `json:"gc_count_delta"`
	GCTimeDeltaMillis          int64                        `json:"gc_time_delta_millis"`
	SearchQueryCountDelta      int64                        `json:"search_query_count_delta"`
	SearchQueryTimeDeltaMillis int64                        `json:"search_query_time_delta_millis"`
	SearchAvgLatencyMillis     float64                      `json:"search_avg_latency_millis"`
	IndexingCountDelta         int64                        `json:"indexing_count_delta"`
	IndexingTimeDeltaMillis    int64                        `json:"indexing_time_delta_millis"`
	IndexingAvgLatencyMillis   float64                      `json:"indexing_avg_latency_millis"`
	GCAvailable                bool                         `json:"gc_available"`
	ThreadPoolAvailable        bool                         `json:"thread_pool_available"`
	FSIOAvailable              bool                         `json:"fs_io_available"`
	CounterReset               bool                         `json:"counter_reset"`
}
type PerformanceFinding struct {
	MessageCode    string             `json:"message_code,omitempty"`
	MessageParams  map[string]any     `json:"message_params,omitempty"`
	Code           string             `json:"code"`
	Severity       DiagnosticSeverity `json:"severity"`
	NodeID         string             `json:"node_id"`
	NodeName       string             `json:"node_name"`
	Summary        string             `json:"summary"`
	Recommendation string             `json:"recommendation"`
	ObservedAt     time.Time          `json:"observed_at"`
}
type PerformanceResponse struct {
	ClusterID       int64                  `json:"cluster_id"`
	Range           string                 `json:"range"`
	RetentionMinute int                    `json:"retention_minutes"`
	HotWindowMinute int                    `json:"hot_window_minutes"`
	GeneratedAt     time.Time              `json:"generated_at"`
	Trends          []PerformanceNodeTrend `json:"trends"`
	Findings        []PerformanceFinding   `json:"findings"`
}
