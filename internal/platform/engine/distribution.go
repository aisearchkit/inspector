// Package engine defines product-neutral search-engine identity metadata.
package engine

import (
	"fmt"
	"strings"
)

type Distribution string

const (
	Elasticsearch Distribution = "elasticsearch"
	OpenSearch    Distribution = "opensearch"
	Easysearch    Distribution = "easysearch"
	Unknown       Distribution = "unknown"
)

type Descriptor struct {
	Distribution Distribution `json:"distribution"`
	Version      string       `json:"version,omitempty"`
	ProductName  string       `json:"product_name,omitempty"`
}

// Identify uses explicit product metadata first. It intentionally does not
// infer a vendor from version numbers because compatible forks share APIs and
// may use overlapping version schemes.
func Identify(info map[string]any) Descriptor {
	version, _ := info["version"].(map[string]any)
	versionNumber := stringValue(version, "number")
	candidates := []string{
		stringValue(version, "distribution"),
		stringValue(version, "build_flavor"),
		stringValue(version, "build_type"),
		stringValue(info, "tagline"),
	}
	if strings.EqualFold(stringValue(version, "build_flavor"), "oss") {
		return Descriptor{Distribution: Elasticsearch, Version: versionNumber, ProductName: "Elasticsearch OSS"}
	}
	for _, candidate := range candidates {
		value := strings.ToLower(candidate)
		switch {
		case strings.Contains(value, "easysearch"):
			return Descriptor{Distribution: Easysearch, Version: versionNumber, ProductName: "Easysearch"}
		case strings.Contains(value, "opensearch"):
			return Descriptor{Distribution: OpenSearch, Version: versionNumber, ProductName: "OpenSearch"}
		case strings.Contains(value, "elasticsearch"):
			return Descriptor{Distribution: Elasticsearch, Version: versionNumber, ProductName: "Elasticsearch"}
		}
	}
	// Elasticsearch-compatible endpoints historically omitted a product marker.
	// Keep compatibility while exposing the uncertainty in the descriptor.
	if versionNumber != "" {
		return Descriptor{Distribution: Elasticsearch, Version: versionNumber, ProductName: "Elasticsearch-compatible"}
	}
	return Descriptor{Distribution: Unknown, Version: "unknown", ProductName: "Unknown search engine"}
}

func stringValue(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return value
}

// Resolve applies an optional user-selected distribution override. This is
// necessary when a compatible product deliberately masks its identity (for
// example, Easysearch Elasticsearch API compatibility mode).
func Resolve(info map[string]any, override string) (Descriptor, error) {
	if override == "" || override == "auto" || override == "unknown" {
		return Identify(info), nil
	}
	distribution := Distribution(strings.ToLower(strings.TrimSpace(override)))
	switch distribution {
	case Elasticsearch:
		return Descriptor{Distribution: Elasticsearch, Version: versionNumber(info), ProductName: "Elasticsearch"}, nil
	case OpenSearch:
		return Descriptor{Distribution: OpenSearch, Version: versionNumber(info), ProductName: "OpenSearch"}, nil
	case Easysearch:
		return Descriptor{Distribution: Easysearch, Version: versionNumber(info), ProductName: "Easysearch"}, nil
	default:
		return Descriptor{}, fmt.Errorf("unsupported search engine %q", override)
	}
}

func versionNumber(info map[string]any) string {
	version, _ := info["version"].(map[string]any)
	if value := stringValue(version, "number"); value != "" {
		return value
	}
	return "unknown"
}
