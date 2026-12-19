// Package engine contains stable, vendor-neutral contracts shared by engine adapters and application services.
package engine

type Overview struct {
	Name               string  `json:"name"`
	Version            string  `json:"version"`
	Distribution       string  `json:"distribution"`
	Engine             string  `json:"engine"`
	Status             string  `json:"status"`
	Nodes              int     `json:"nodes"`
	DataNodes          int     `json:"data_nodes"`
	Indices            int     `json:"indices"`
	Shards             int     `json:"shards"`
	ActiveShards       int     `json:"active_shards"`
	RelocatingShards   int     `json:"relocating_shards"`
	InitializingShards int     `json:"initializing_shards"`
	UnassignedShards   int     `json:"unassigned_shards"`
	HeapPercent        float64 `json:"heap_percent"`
	DiskPercent        float64 `json:"disk_percent"`
	Docs               int64   `json:"docs"`
	StoreBytes         int64   `json:"store_bytes"`
	ThreadPoolQueue    int64   `json:"thread_pool_queue"`
	ThreadPoolActive   int64   `json:"thread_pool_active"`
	ThreadPoolRejected int64   `json:"thread_pool_rejected"`
}

type Index struct {
	Name              string `json:"name"`
	Health            string `json:"health"`
	Status            string `json:"status"`
	Primaries         int    `json:"primaries"`
	Replicas          int    `json:"replicas"`
	Docs              int64  `json:"docs"`
	DeletedDocs       int64  `json:"deleted_docs"`
	StoreBytes        int64  `json:"store_bytes"`
	PrimaryStoreBytes int64  `json:"primary_store_bytes"`
	FieldCount        int    `json:"field_count"`
}

type FieldNode struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"`
	Type     string      `json:"type,omitempty"`
	Children []FieldNode `json:"children,omitempty"`
}

type IndexDetail struct {
	Name       string         `json:"name"`
	FieldCount int            `json:"field_count"`
	FieldTypes map[string]int `json:"field_types"`
	Fields     []FieldNode    `json:"fields"`
	Mapping    map[string]any `json:"mapping"`
	Settings   map[string]any `json:"settings"`
	Aliases    map[string]any `json:"aliases"`
	Stats      map[string]any `json:"stats"`
}

type Shard struct {
	Index            string `json:"index"`
	Shard            string `json:"shard"`
	Primary          string `json:"primary"`
	State            string `json:"state"`
	Docs             string `json:"docs"`
	Store            string `json:"store"`
	IP               string `json:"ip"`
	Node             string `json:"node"`
	UnassignedReason string `json:"unassigned_reason"`
}

type Recovery struct {
	Index           string `json:"index"`
	Shard           string `json:"shard"`
	Stage           string `json:"stage"`
	Type            string `json:"type"`
	SourceNode      string `json:"source_node"`
	TargetNode      string `json:"target_node"`
	FilesPercent    string `json:"files_percent"`
	BytesPercent    string `json:"bytes_percent"`
	TranslogPercent string `json:"translog_percent"`
}

type AllocationExplain struct {
	Index               string           `json:"index"`
	Shard               int              `json:"shard"`
	Primary             bool             `json:"primary"`
	CurrentState        string           `json:"current_state"`
	UnassignedInfo      map[string]any   `json:"unassigned_info"`
	NodeDecisions       []map[string]any `json:"node_allocation_decisions"`
	CanAllocate         string           `json:"can_allocate"`
	AllocateExplanation string           `json:"allocate_explanation"`
}

type Explorer struct {
	Nodes           []Node         `json:"nodes"`
	Shards          []Shard        `json:"shards"`
	Recoveries      []Recovery     `json:"recoveries"`
	ClusterSettings map[string]any `json:"cluster_settings"`
}

type Node struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Roles              []string `json:"roles"`
	HeapPercent        float64  `json:"heap_percent"`
	CPUPercent         float64  `json:"cpu_percent"`
	DiskPercent        float64  `json:"disk_percent"`
	ThreadPoolQueue    int64    `json:"thread_pool_queue"`
	ThreadPoolActive   int64    `json:"thread_pool_active"`
	ThreadPoolRejected int64    `json:"thread_pool_rejected"`
	UptimeMillis       int64    `json:"uptime_millis"`
}
