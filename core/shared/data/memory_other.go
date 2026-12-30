//go:build !windows

package data

import (
	"fmt"
	"os"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// MemoryHere reads what Linux says about it.
func MemoryHere() (shared.ComputerMemory, error) {
	said, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return shared.ComputerMemory{}, fmt.Errorf("find out how much memory there is: %w", err)
	}
	var memory shared.ComputerMemory
	for line := range strings.Lines(string(said)) {
		var name string
		var kilobytes int
		_, _ = fmt.Sscan(line, &name, &kilobytes)
		switch name {
		case "MemTotal:":
			memory.TotalMB = kilobytes / 1024
		case "MemAvailable:":
			memory.FreeMB = kilobytes / 1024
		}
	}
	return memory, nil
}
