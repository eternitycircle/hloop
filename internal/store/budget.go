package store

import (
	"encoding/json"
	"strings"
)

// ParseStructuredCostUSD extracts a non-negative numeric cost from a harness's
// structured JSON output using the adapter's declared jsonKey (for example
// "total_cost_usd"). It never scrapes free-text prose: either the whole
// trimmed output must be one JSON object, or its last non-empty line must be
// one JSON object. If jsonKey is empty, it always returns (0, false).
func ParseStructuredCostUSD(output, jsonKey string) (float64, bool) {
	key := strings.TrimSpace(jsonKey)
	if key == "" {
		return 0, false
	}
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return 0, false
	}
	if v, ok := extractJSONFloat(trimmed, key); ok {
		return v, true
	}
	lines := strings.Split(trimmed, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		return extractJSONFloat(line, key)
	}
	return 0, false
}

func extractJSONFloat(raw, key string) (float64, bool) {
	if !strings.HasPrefix(raw, "{") || !strings.HasSuffix(raw, "}") {
		return 0, false
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return 0, false
	}
	val, ok := obj[key]
	if !ok {
		return 0, false
	}
	f, ok := val.(float64)
	if !ok || f < 0 {
		return 0, false
	}
	return f, true
}

// BudgetExceeded reports whether spentUSD has reached or exceeded maxBudgetUSD
// when a positive budget cap is configured.
func BudgetExceeded(spentUSD, maxBudgetUSD float64) bool {
	return maxBudgetUSD > 0 && spentUSD >= maxBudgetUSD
}
