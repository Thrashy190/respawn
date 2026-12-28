package docker

import (
	"errors"
	"testing"

	"github.com/moby/moby/api/types/container"
)

func TestUsage(t *testing.T) {
	var s container.StatsResponse
	if _, err := usage(s); !errors.Is(err, ErrNoContainer) {
		t.Errorf("a container that is off gave %v", err)
	}
	s.MemoryStats.Usage, s.MemoryStats.Stats = 1000, map[string]uint64{"inactive_file": 400}
	s.PreCPUStats.SystemUsage, s.CPUStats.SystemUsage = 1000, 3000
	s.PreCPUStats.CPUUsage.TotalUsage, s.CPUStats.CPUUsage.TotalUsage = 100, 600
	if u, err := usage(s); err != nil || u.Memory != 600 || u.CPU != 25 {
		t.Errorf("usage = %+v, %v; want 600 bytes and 25%%", u, err)
	}
}
