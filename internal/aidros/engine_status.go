package aidros

import "strings"

var engineErrPrefixes = []string{
	"[err] ",
	"error:",
	"CUDA error",
	"ROCm error",
	"cudaMalloc failed",
	"cuda driver library failed",
	"GGML_ASSERT",
	"error loading model",
	"llama_init_from_model:",
	"llama_model_load:",
	"Deepseek2 does not support K-shift",
	"panic:",
	"terminate called",
}

var engineErrContains = []string{
	"out of memory",
	"failed to allocate",
	"unable to allocate",
	"insufficient memory",
	"ErrorOutOfDeviceMemory",
	"failed to load model",
	"failed to load mmproj",
	"unknown argument",
	"invalid argument",
	"error while loading shared libraries",
	"Library not loaded",
	"couldn't bind",
	"address already in use",
}

func engineErrorFromLog(log string) string {
	var hits []string
	for _, raw := range strings.Split(strings.ReplaceAll(log, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		msg := line
		if i := strings.Index(msg, "]: "); i >= 0 && i < 80 {
			msg = strings.TrimSpace(msg[i+3:])
		}
		if moteurRelanceLigne(msg) {
			hits = hits[:0]
			continue
		}
		if isEngineErrLine(msg) {
			msg = strings.TrimSpace(strings.TrimPrefix(msg, "[err]"))
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			if n := len(hits); n == 0 || hits[n-1] != msg {
				hits = append(hits, msg)
			}
		}
	}
	if len(hits) > 3 {
		hits = hits[len(hits)-3:]
	}
	return strings.Join(hits, "\n")
}

func moteurRelanceLigne(msg string) bool {
	if !strings.Contains(msg, "model=") {
		return false
	}
	return strings.HasPrefix(msg, "[aidros serve] ") || strings.HasPrefix(msg, "[ajean serve] ")
}

func isEngineErrLine(msg string) bool {
	low := strings.ToLower(msg)
	for _, p := range engineErrPrefixes {
		lp := strings.ToLower(p)
		if strings.HasPrefix(low, lp) {
			return true
		}
		if i := strings.Index(low, lp); i > 0 && i < 60 && (low[i-1] == ' ' || low[i-1] == ':') {
			return true
		}
	}
	for _, c := range engineErrContains {
		if strings.Contains(low, strings.ToLower(c)) {
			return true
		}
	}
	return false
}
