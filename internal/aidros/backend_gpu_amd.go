package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

func amdSmiAllowed() bool {
	return runtime.GOOS != "windows"
}

func gpuTelemetryOff() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AJEAN_GPU_TELEMETRY"))) {
	case "off", "0", "false", "no":
		return true
	}
	return false
}

var (
	amdMu         sync.Mutex
	amdNames      map[int]string
	amdStatique   map[int]amdStatiqueGPU
	amdStatiqueLu time.Time
	amdRetryAt    time.Time
)

type amdStatiqueGPU struct {
	arch   string
	pilote string
}

func amdVramGPUs() []map[string]any {
	if !amdSmiAllowed() || !hasTool("amd-smi") {
		return nil
	}
	amdMu.Lock()
	defer amdMu.Unlock()
	if time.Now().Before(amdRetryAt) {
		return nil
	}
	if len(amdNames) == 0 || time.Since(amdStatiqueLu) >= 10*time.Minute {
		amdLireLeStatique()
	}
	names := amdNames
	static := amdStatique
	metric := amdSmiJSON("metric")
	if len(metric) == 0 {
		amdRetryAt = time.Now().Add(time.Minute)
		return nil
	}
	out := []map[string]any{}
	for i, e := range metric {
		idx := amdNum(e["gpu"])
		if idx < 0 {
			idx = i
		}
		name := names[idx]
		if name == "" {
			name = fmt.Sprintf("AMD GPU %d", idx)
		}
		st := static[idx]
		carte := map[string]any{
			"name":     name,
			"used":     amdPos(amdDig(e, "mem_usage", "used_vram")),
			"total":    amdPos(amdDig(e, "mem_usage", "total_vram")),
			"util":     amdPos(amdDig(e, "usage", "gfx_activity")),
			"temp":     amdPos(amdTemp(e)),
			"provider": fournisseurCarteAmdSmi,
		}
		if arch := texteDuReleve(st.arch); arch != "" {
			carte["arch"] = arch
		}
		if pilote := texteDuReleve(st.pilote); pilote != "" {
			carte["driver"] = pilote
		}
		out = append(out, carte)
	}
	return out
}

func amdPos(n int) int {
	if n < 0 {
		return 0
	}
	return n
}

func amdLireLeStatique() {
	noms, statique := nomsEtStatiqueDeAmd(amdSmiJSON("static"))
	amdNames, amdStatique = noms, statique
	if len(noms) > 0 {
		amdStatiqueLu = time.Now()
	}
}

func nomsEtStatiqueDeAmd(entrees []map[string]any) (map[int]string, map[int]amdStatiqueGPU) {
	names := map[int]string{}
	static := map[int]amdStatiqueGPU{}
	for i, e := range entrees {
		idx := amdNum(e["gpu"])
		if idx < 0 {
			idx = i
		}
		if asic, ok := e["asic"].(map[string]any); ok {
			if s, ok := asic["market_name"].(string); ok && strings.TrimSpace(s) != "" {
				names[idx] = strings.TrimSpace(s)
			}
		}
		arch := texteDuReleve(amdDigTexte(e, "asic", "target_graphics_version"))
		pilote := texteDuReleve(amdDigTexte(e, "driver", "version"))
		if arch != "" || pilote != "" {
			static[idx] = amdStatiqueGPU{arch: arch, pilote: pilote}
		}
	}
	return names, static
}

func amdDigTexte(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = mm[k]
		if !ok {
			return ""
		}
	}
	if s, ok := cur.(string); ok {
		return s
	}
	return ""
}

func amdSmiJSON(sub string) []map[string]any {
	out, err := hideCmd(exec.Command("amd-smi", sub, "--json")).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return amdParseJSON(out)
}

func amdParseJSON(out []byte) []map[string]any {
	var arr []map[string]any
	if json.Unmarshal(out, &arr) == nil && len(arr) > 0 {
		return arr
	}
	var one map[string]any
	if json.Unmarshal(out, &one) == nil && len(one) > 0 {
		if raw, ok := one["gpu_data"].([]any); ok {
			gpus := make([]map[string]any, 0, len(raw))
			for _, g := range raw {
				if gm, ok := g.(map[string]any); ok {
					gpus = append(gpus, gm)
				}
			}
			if len(gpus) > 0 {
				return gpus
			}
		}
		return []map[string]any{one}
	}
	return nil
}

func amdDig(m map[string]any, keys ...string) int {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur, ok = mm[k]
		if !ok {
			return 0
		}
	}
	return amdNum(cur)
}

func amdTemp(e map[string]any) int {
	for _, k := range []string{"hotspot", "junction", "edge", "mem"} {
		if v := amdDig(e, "temperature", k); v > 0 {
			return v
		}
	}
	return 0
}

func amdNum(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return int(n)
		}
	case string:
		s := strings.TrimSpace(t)
		s = strings.TrimRight(s, " %°CcF")
		s = strings.TrimSpace(s)
		if f, err := strconv.ParseFloat(strings.Fields(s + " ")[0], 64); err == nil {
			return int(f)
		}
	case map[string]any:
		if inner, ok := t["value"]; ok {
			return amdNum(inner)
		}
	}
	return -1
}
