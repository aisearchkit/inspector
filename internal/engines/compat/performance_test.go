package compat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestPerformanceSamplesParsesNodeStatsCounters(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/_nodes/stats/os,jvm,thread_pool,fs,indices", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{"n1":{"name":"data-1","os":{"cpu":{"percent":73}},"jvm":{"mem":{"heap_used_percent":82,"heap_used_in_bytes":820,"heap_max_in_bytes":1000},"gc":{"collectors":{"young":{"collection_count":12,"collection_time_in_millis":345},"old":{"collection_count":2,"collection_time_in_millis":90}}}},"indices":{"search":{"query_total":100,"query_time_in_millis":250},"indexing":{"index_total":50,"index_time_in_millis":125}},"thread_pool":{"write":{"queue":4,"active":3,"rejected":21},"search":{"queue":2,"active":1,"rejected":9}},"fs":{"total":{"available_in_bytes":500},"io_stats":{"total":{"read_operations":10,"read_kilobytes":20,"write_operations":5,"write_kilobytes":8}}}}}}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := New(domain.Cluster{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := client.PerformanceSamples(context.Background(), 7, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d samples", len(rows))
	}
	got := rows[0]
	if got.CPUPercent != 73 || got.HeapUsedPercent != 82 || got.HeapUsedBytes != 820 || got.HeapMaxBytes != 1000 {
		t.Fatalf("bad cpu/heap metrics: %+v", got)
	}
	if got.ThreadPoolRejected["write"] != 21 || got.ThreadPoolRejected["search"] != 9 {
		t.Fatalf("lost per-pool counters: %+v", got.ThreadPoolRejected)
	}
	if got.SearchQueryTotal["all"] != 100 || got.SearchQueryTimeMillis["all"] != 250 || got.IndexingTotal["all"] != 50 || got.IndexingTimeMillis["all"] != 125 {
		t.Fatalf("bad request latency counters: %+v", got)
	}
	if got.GCCount["young"] != 12 || got.GCTimeMillis["old"] != 90 {
		t.Fatalf("bad GC counters: %+v %+v", got.GCCount, got.GCTimeMillis)
	}
	if !got.FSIOAvailable || !got.FSAvailable || got.FSReadBytes != 20*1024 || got.FSWriteBytes != 8*1024 || got.FSAvailableBytes != 500 {
		t.Fatalf("bad filesystem counters: %+v", got)
	}
}

func TestPerformanceSamplesDoesNotInventMissingCPU(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{"n1":{"name":"data-1","os":{"cpu":{}},"jvm":{"mem":{"heap_used_percent":50}},"thread_pool":{},"fs":{"total":{}}}}}`))
	}))
	defer server.Close()
	client, err := New(domain.Cluster{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := client.PerformanceSamples(context.Background(), 1, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].CPUPercent != -1 || rows[0].HeapUsedPercent != 50 || rows[0].FSIOAvailable || rows[0].FSAvailable {
		t.Fatalf("missing CPU metric was represented as a value: %+v", rows)
	}
}
