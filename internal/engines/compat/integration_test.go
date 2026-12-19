package compat

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// TestLiveEngineCompatibility runs the same read-only contract against real
// distributions when endpoints are supplied by the developer or CI runner.
// It deliberately skips absent targets; unit CI does not claim live certification.
func TestLiveEngineCompatibility(t *testing.T) {
	targets := []struct {
		name   string
		engine string
		prefix string
	}{
		{"elasticsearch", "elasticsearch", "INSPECTOR_TEST_ELASTICSEARCH"},
		{"opensearch", "opensearch", "INSPECTOR_TEST_OPENSEARCH"},
		{"easysearch", "easysearch", "INSPECTOR_TEST_EASYSEARCH"},
	}
	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			endpoint := strings.TrimSpace(os.Getenv(target.prefix + "_URL"))
			if endpoint == "" {
				t.Skip("live endpoint not configured")
			}
			cluster := domain.Cluster{
				Name: target.name, Endpoint: endpoint, Engine: target.engine,
				AuthType:           os.Getenv(target.prefix + "_AUTH_TYPE"),
				Username:           os.Getenv(target.prefix + "_USERNAME"),
				Password:           os.Getenv(target.prefix + "_PASSWORD"),
				APIKey:             os.Getenv(target.prefix + "_API_KEY"),
				InsecureSkipVerify: strings.EqualFold(os.Getenv(target.prefix+"_INSECURE_SKIP_VERIFY"), "true"),
			}
			if cluster.AuthType == "" {
				cluster.AuthType = "none"
			}
			client, err := New(cluster)
			if err != nil {
				t.Fatal(err)
			}
			defer client.HTTP.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()

			meta, err := client.Test(ctx)
			if err != nil {
				t.Fatalf("root endpoint: %v", err)
			}
			if meta["engine"] != target.engine {
				t.Fatalf("engine identity = %v, want %s", meta["engine"], target.engine)
			}
			if _, err := client.Overview(ctx); err != nil {
				t.Errorf("cluster overview: %v", err)
			}
			indices, err := client.Indices(ctx)
			if err != nil {
				t.Errorf("index inventory: %v", err)
			} else if len(indices) > 0 {
				if _, err := client.IndexDetail(ctx, indices[0].Name); err != nil {
					t.Errorf("index detail (%s): %v", indices[0].Name, err)
				}
			}
			explorer, err := client.Explorer(ctx)
			if err != nil {
				t.Errorf("shard/node/recovery/settings inventory: %v", err)
			} else {
				if _, err := client.Nodes(ctx); err != nil {
					t.Errorf("node metrics: %v", err)
				}
				for _, shard := range explorer.Shards {
					if !strings.EqualFold(shard.State, "UNASSIGNED") {
						continue
					}
					number, parseErr := strconv.Atoi(shard.Shard)
					if parseErr != nil {
						t.Errorf("invalid shard number %q", shard.Shard)
						break
					}
					if _, explainErr := client.AllocationExplain(ctx, shard.Index, number, strings.EqualFold(shard.Primary, "p")); explainErr != nil {
						t.Errorf("allocation explain: %v", explainErr)
					}
					break // one bounded read-only allocation explanation per cluster
				}
			}
			if _, err := client.PerformanceSamples(ctx, 1, time.Now().UTC()); err != nil {
				t.Errorf("performance samples: %v", err)
			}
			if status, _, _, err := client.Execute(ctx, "GET", "/_cluster/health", ""); err != nil {
				t.Errorf("DevTools read-only request: %v", err)
			} else if status < 200 || status >= 300 {
				t.Errorf("DevTools status = %d", status)
			}
			if t.Failed() {
				t.Logf("target %s responded with metadata: %v", target.name, fmt.Sprint(meta))
			}
		})
	}
}
