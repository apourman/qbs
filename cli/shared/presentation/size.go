package presentation

import "fmt"

// Size writes bytes the way du -h does, in powers of 1024.
func Size(bytes int64) string {
	units := []string{"KB", "MB", "GB"}
	value := float64(bytes) / 1024
	for len(units) > 1 && value >= 1024 {
		value /= 1024
		units = units[1:]
	}
	return fmt.Sprintf("%.1f %s", value, units[0])
}
