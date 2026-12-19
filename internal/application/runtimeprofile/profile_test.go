package runtimeprofile

import (
	"testing"
	"time"
)

func TestReadReturnsLiveRuntimeSnapshot(t *testing.T) {
	before := time.Now().Add(-time.Second)
	snapshot := Read()
	if snapshot.Timestamp.Before(before) {
		t.Fatal("snapshot timestamp is stale")
	}
	if snapshot.GoVersion == "" || snapshot.GOMAXPROCS < 1 || snapshot.Goroutines < 1 {
		t.Fatalf("invalid runtime snapshot: %+v", snapshot)
	}
	if snapshot.HeapSysBytes < snapshot.HeapInuseBytes || snapshot.SysBytes < snapshot.HeapSysBytes {
		t.Fatalf("inconsistent memory counters: %+v", snapshot)
	}
}
