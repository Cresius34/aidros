package aidros

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ioregPerfStat = regexp.MustCompile(`"([^"]+)"=(\d+)`)

type appleGPUStat struct {
	allocBytes int64
	util       int
	cores      int
}

func parseIOAccelerator(out string) (s appleGPUStat, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, `"PerformanceStatistics"`):
			for _, m := range ioregPerfStat.FindAllStringSubmatch(t, -1) {
				n, err := strconv.ParseInt(m[2], 10, 64)
				if err != nil {
					continue
				}
				switch m[1] {
				case "Alloc system memory":
					s.allocBytes, ok = n, true
				case "Device Utilization %":
					s.util, ok = int(n), true
				}
			}
		case strings.HasPrefix(t, `"gpu-core-count"`):
			if _, v, found := strings.Cut(t, "="); found {
				s.cores, _ = strconv.Atoi(strings.TrimSpace(v))
			}
		}
	}
	return s, ok
}

var appleChipName = sync.OnceValue(func() string {
	out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output()
	if name := strings.TrimSpace(string(out)); err == nil && name != "" {
		return name
	}
	return "Apple GPU"
})

func appleGPUs() []map[string]any {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ioreg", "-r", "-c", "IOAccelerator", "-d", "1").Output()
	if err != nil {
		return nil
	}
	s, ok := parseIOAccelerator(string(out))
	if !ok {
		return nil
	}
	total := int(totalRAMGB() * 1024)
	if total <= 0 {
		return nil
	}
	used := int(s.allocBytes / (1024 * 1024))
	if used > total {
		used = total
	}
	if s.util < 0 || s.util > 100 {
		s.util = 0
	}
	return []map[string]any{{
		"name": appleChipName(), "used": used, "total": total, "util": s.util, "temp": 0,
		"unified":  true,
		"provider": fournisseurCarteIoreg,
	}}
}
