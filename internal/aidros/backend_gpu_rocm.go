package aidros

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

func rocmVramGPUs() []map[string]any {
	if !amdSmiAllowed() || !hasTool("rocm-smi") {
		return nil
	}
	out, err := hideCmd(exec.Command("rocm-smi",
		"--showproductname", "--showmeminfo", "vram", "--showuse", "--showtemp",
		"--showdriverversion", "--json")).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return rocmParseJSON(out)
}

func rocmParseJSON(out []byte) []map[string]any {
	if i := strings.IndexByte(string(out), '{'); i > 0 {
		out = out[i:]
	}
	var root map[string]map[string]any
	if json.Unmarshal(out, &root) != nil || len(root) == 0 {
		return nil
	}
	cards := make([]string, 0, len(root))
	for k := range root {
		if strings.HasPrefix(strings.ToLower(k), "card") {
			cards = append(cards, k)
		}
	}
	if len(cards) == 0 {
		return nil
	}
	sort.Strings(cards)
	gpus := []map[string]any{}
	for i, key := range cards {
		e := root[key]
		name := rocmStr(e, "card series", "card model", "gpu id")
		if name == "" {
			name = fmt.Sprintf("AMD GPU %d", i)
		}
		carte := map[string]any{
			"name":     name,
			"used":     rocmBytesToMiB(rocmNum(e, "vram total used memory")),
			"total":    rocmBytesToMiB(rocmNum(e, "vram total memory")),
			"util":     rocmPos(rocmNum(e, "gpu use (%)", "gpu use")),
			"temp":     rocmTemp(e),
			"provider": fournisseurCarteRocmSmi,
		}
		if pilote := texteDuReleve(rocmStr(e, "driver version", "driver")); pilote != "" {
			carte["driver"] = pilote
		}
		gpus = append(gpus, carte)
	}
	return gpus
}

func rocmStr(e map[string]any, frags ...string) string {
	for _, frag := range frags {
		for k, v := range e {
			if strings.Contains(strings.ToLower(k), frag) {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	return ""
}

func rocmNum(e map[string]any, frags ...string) int64 {
	for _, frag := range frags {
		for k, v := range e {
			if !strings.Contains(strings.ToLower(k), frag) {
				continue
			}
			switch t := v.(type) {
			case float64:
				return int64(t)
			case json.Number:
				if n, err := t.Int64(); err == nil {
					return n
				}
			case string:
				s := strings.TrimSpace(t)
				if f, err := strconv.ParseFloat(strings.Fields(s + " ")[0], 64); err == nil {
					return int64(f)
				}
			}
		}
	}
	return -1
}

func rocmTemp(e map[string]any) int {
	for _, frag := range []string{"junction", "edge", "memory"} {
		if v := rocmNum(e, "temperature (sensor "+frag+")"); v > 0 {
			return int(v)
		}
	}
	if v := rocmNum(e, "temperature"); v > 0 {
		return int(v)
	}
	return 0
}

func rocmBytesToMiB(b int64) int {
	if b <= 0 {
		return 0
	}
	return int(b / (1024 * 1024))
}

func rocmPos(n int64) int {
	if n < 0 {
		return 0
	}
	return int(n)
}
