package store

import (
	"regexp"
	"strconv"
)

var costPattern = regexp.MustCompile(`(?i)(?:total_cost_usd|cost)\s*[:=]\s*\$?([0-9]+(?:\.[0-9]+)?)`)

// ParseCostUSD extracts a reported USD cost from harness output if present.
func ParseCostUSD(output string) (float64, bool) {
	m := costPattern.FindStringSubmatch(output)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

// BudgetExceeded reports whether spentUSD has reached or exceeded maxBudgetUSD
// when a positive budget cap is configured.
func BudgetExceeded(spentUSD, maxBudgetUSD float64) bool {
	return maxBudgetUSD > 0 && spentUSD >= maxBudgetUSD
}
