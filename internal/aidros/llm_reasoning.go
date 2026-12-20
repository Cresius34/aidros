package aidros

import (
	"net/url"
	"strings"
	"sync"
)

var reasoningLevels = map[string]bool{"off": true, "low": true, "medium": true, "high": true, "xhigh": true}

func reasoningProvider(base string) string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	has := func(suffixes ...string) bool {
		for _, s := range suffixes {
			if h == s || strings.HasSuffix(h, "."+s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("aliyuncs.com", "aliyun.com", "alibabacloud.com"):
		return "alibaba"
	case has("openrouter.ai"):
		return "openrouter"
	case has("z.ai", "bigmodel.cn", "deepseek.com"):
		return "thinking"
	case !remoteEndpoint(base):
		return "local"
	}
	return ""
}

func reasoningParams(base, level string) map[string]any {
	level = strings.ToLower(strings.TrimSpace(level))
	if !reasoningLevels[level] {
		return nil
	}
	off := level == "off"
	switch reasoningProvider(base) {
	case "alibaba":
		if off {
			return map[string]any{"enable_thinking": false}
		}
		p := map[string]any{"enable_thinking": true}
		switch level {
		case "low":
			p["thinking_budget"] = 1024
		case "medium":
			p["thinking_budget"] = 8192
		}
		return p
	case "openrouter":
		if off {
			return map[string]any{"reasoning": map[string]any{"effort": "none"}}
		}
		return map[string]any{"reasoning": map[string]any{"effort": level}}
	case "thinking":
		if off {
			return map[string]any{"thinking": map[string]any{"type": "disabled"}}
		}
		return map[string]any{"thinking": map[string]any{"type": "enabled"}}
	case "local":
		if off {
			return map[string]any{"chat_template_kwargs": map[string]any{"enable_thinking": false}}
		}
		return map[string]any{"chat_template_kwargs": map[string]any{"enable_thinking": true, "reasoning_effort": level}}
	}
	if off {
		return map[string]any{"reasoning_effort": "none"}
	}
	return map[string]any{"reasoning_effort": level}
}

var reasoningKeys = []string{"reasoning_effort", "reasoning", "thinking", "enable_thinking", "thinking_budget", "chat_template_kwargs"}

func stripReasoning(payload map[string]any) bool {
	found := false
	for _, k := range reasoningKeys {
		if _, ok := payload[k]; ok {
			delete(payload, k)
			found = true
		}
	}
	return found
}

var (
	reasoningRejMu sync.Mutex
	reasoningRej   = map[string]string{}
)

func reasoningRejKey(ep chatEndpoint) string { return ep.URL + "\n" + ep.Model }

func reasoningRejected(ep chatEndpoint, level string) bool {
	reasoningRejMu.Lock()
	defer reasoningRejMu.Unlock()
	return level != "" && reasoningRej[reasoningRejKey(ep)] == level
}

func markReasoningRejected(ep chatEndpoint, level string) {
	reasoningRejMu.Lock()
	reasoningRej[reasoningRejKey(ep)] = level
	reasoningRejMu.Unlock()
}

func reasoningRefusal(code int) bool { return code == 400 || code == 422 }
