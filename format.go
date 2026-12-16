package main

import (
	"fmt"
	"strings"
)

// formatBytes renders a size like "812 MB" or "4.6 GB", keeping a decimal
// place only for small numbers.
func formatBytes(v float64) string {
	units := []string{"B", "kB", "MB", "GB", "TB", "PB"}
	i := 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 || v >= 10 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func formatRate(v float64) string {
	return formatBytes(v) + "/s"
}

func formatUsage(used, total uint64) string {
	return formatBytes(float64(used)) + " / " + formatBytes(float64(total))
}

func formatPercent(v float64) string {
	return fmt.Sprintf("%.0f%%", v)
}

// formatUptime renders seconds like "3 h 24 m".
func formatUptime(secs uint64) string {
	days := secs / 86400
	hours := secs % 86400 / 3600
	mins := secs % 3600 / 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d d", days))
	}
	if days > 0 || hours > 0 {
		parts = append(parts, fmt.Sprintf("%d h", hours))
	}
	parts = append(parts, fmt.Sprintf("%d m", mins))
	return strings.Join(parts, " ")
}

func formatCores(n int) string {
	if n == 1 {
		return "1 Core"
	}
	return fmt.Sprintf("%d Cores", n)
}
