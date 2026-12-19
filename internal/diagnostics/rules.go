package diagnostics

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/aisearchkit/inspector/internal/domain"
)

// ThresholdDefinition describes a user-configurable numeric threshold. The
// catalog is the single source of truth for API validation and UI metadata.
type ThresholdDefinition struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Default float64 `json:"default"`
	Minimum float64 `json:"minimum"`
	Maximum float64 `json:"maximum"`
	Step    float64 `json:"step"`
	Unit    string  `json:"unit,omitempty"`
}

type MessageParamDefinition struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type RuleDefinition struct {
	Code          string                   `json:"code"`
	SchemaVersion int                      `json:"schema_version"`
	Category      string                   `json:"category"`
	Title         string                   `json:"title"`
	Description   string                   `json:"description"`
	Params        []MessageParamDefinition `json:"params"`
	Thresholds    []ThresholdDefinition    `json:"thresholds"`
}

type ruleManifest struct {
	SchemaVersion int              `json:"schema_version"`
	Rules         []RuleDefinition `json:"rules"`
}

//go:embed rules.json
var ruleManifestJSON []byte

func loadRuleManifest() ruleManifest {
	var manifest ruleManifest
	if err := json.Unmarshal(ruleManifestJSON, &manifest); err != nil {
		panic("invalid embedded diagnostic rule manifest: " + err.Error())
	}
	if manifest.SchemaVersion != 1 {
		panic(fmt.Sprintf("unsupported diagnostic rule manifest schema version %d", manifest.SchemaVersion))
	}
	seenRules := make(map[string]bool, len(manifest.Rules))
	for _, rule := range manifest.Rules {
		if rule.Code == "" || rule.SchemaVersion != manifest.SchemaVersion || seenRules[rule.Code] {
			panic(fmt.Sprintf("invalid or duplicate diagnostic rule %q", rule.Code))
		}
		seenRules[rule.Code] = true
		seenParams := make(map[string]bool, len(rule.Params))
		for _, param := range rule.Params {
			if param.Name == "" || seenParams[param.Name] || (param.Type != "string" && param.Type != "integer" && param.Type != "number" && param.Type != "boolean") {
				panic(fmt.Sprintf("invalid parameter schema for diagnostic rule %s", rule.Code))
			}
			seenParams[param.Name] = true
		}
	}
	return manifest
}

var ruleDefinitions = loadRuleManifest().Rules

// RuleCatalog returns stable, UI-ready metadata without exposing mutable
// package state. Definitions are sorted by category and code for consistency.
func RuleCatalog() []RuleDefinition {
	out := make([]RuleDefinition, len(ruleDefinitions))
	for i, definition := range ruleDefinitions {
		out[i] = definition
		out[i].Thresholds = append([]ThresholdDefinition(nil), definition.Thresholds...)
		out[i].Params = append([]MessageParamDefinition(nil), definition.Params...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// ValidateRuleConfig rejects unknown rules, unknown thresholds and unsafe
// values before configuration reaches persistent storage or evaluation.
func ValidateRuleConfig(config domain.DiagnosticRuleConfig) error {
	definitions := make(map[string]RuleDefinition, len(ruleDefinitions))
	for _, definition := range ruleDefinitions {
		definitions[definition.Code] = definition
	}
	for code, setting := range config.Rules {
		definition, ok := definitions[code]
		if !ok {
			return fmt.Errorf("unknown diagnostic rule %q", code)
		}
		allowed := make(map[string]ThresholdDefinition, len(definition.Thresholds))
		for _, threshold := range definition.Thresholds {
			allowed[threshold.Key] = threshold
		}
		for key, value := range setting.Thresholds {
			threshold, ok := allowed[key]
			if !ok {
				return fmt.Errorf("unknown threshold %s for rule %s", key, code)
			}
			if math.IsNaN(value) || math.IsInf(value, 0) || value < threshold.Minimum || value > threshold.Maximum {
				return fmt.Errorf("threshold %s for rule %s must be between %g and %g", key, code, threshold.Minimum, threshold.Maximum)
			}
		}
	}
	if setting, ok := config.Rules["JVM_HEAP_PRESSURE"]; ok {
		warning, critical := setting.Thresholds["warning_percent"], setting.Thresholds["critical_percent"]
		if warning == 0 {
			warning = 80
		}
		if critical == 0 {
			critical = 90
		}
		if critical <= warning {
			return fmt.Errorf("JVM critical_percent must exceed warning_percent")
		}
	}
	return nil
}

// ValidateMessageParams enforces the parameter contract shared with the UI catalogs.
func ValidateMessageParams(code string, values map[string]any) error {
	for _, rule := range ruleDefinitions {
		if rule.Code != code {
			continue
		}
		allowed := make(map[string]MessageParamDefinition, len(rule.Params))
		for _, param := range rule.Params {
			allowed[param.Name] = param
		}
		for name := range values {
			if _, ok := allowed[name]; !ok {
				return fmt.Errorf("unknown parameter %s for diagnostic rule %s", name, code)
			}
		}
		for _, param := range rule.Params {
			value, ok := values[param.Name]
			if !ok {
				if param.Required {
					return fmt.Errorf("missing required parameter %s for diagnostic rule %s", param.Name, code)
				}
				continue
			}
			switch param.Type {
			case "string":
				if _, ok := value.(string); !ok {
					return fmt.Errorf("parameter %s for %s must be a string", param.Name, code)
				}
			case "integer":
				switch n := value.(type) {
				case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
					_ = n
				case float64:
					if math.Trunc(n) != n {
						return fmt.Errorf("parameter %s for %s must be an integer", param.Name, code)
					}
				default:
					return fmt.Errorf("parameter %s for %s must be an integer", param.Name, code)
				}
			case "number":
				switch value.(type) {
				case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
				default:
					return fmt.Errorf("parameter %s for %s must be numeric", param.Name, code)
				}
			case "boolean":
				if _, ok := value.(bool); !ok {
					return fmt.Errorf("parameter %s for %s must be boolean", param.Name, code)
				}
			default:
				return fmt.Errorf("unsupported parameter type %q in rule %s", param.Type, code)
			}
		}
		return nil
	}
	return fmt.Errorf("unknown diagnostic rule %q", code)
}

func declaredMessageParams(code string, values map[string]any) map[string]any {
	for _, rule := range ruleDefinitions {
		if rule.Code != code {
			continue
		}
		out := make(map[string]any, len(rule.Params))
		for _, param := range rule.Params {
			if value, ok := values[param.Name]; ok {
				out[param.Name] = value
			}
		}
		return out
	}
	return map[string]any{}
}
