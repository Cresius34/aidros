package aidros

import (
	"fmt"
	"strings"
)

const (
	extKeyFlag   = "EXTERNAL"
	extKeyURL    = "EXTERNAL_URL"
	extKeyModel  = "EXTERNAL_MODEL"
	extKeyToken  = "EXTERNAL_KEY"
	extKeyVision = "EXTERNAL_VISION"
)

type chatEndpoint struct {
	URL      string
	Model    string
	Key      string
	External bool
}

func isExternalConfig(cfg map[string]string) bool {
	return strings.TrimSpace(cfg[extKeyFlag]) == "1"
}

func externalActive() bool { return usesRemoteEndpoint(ReadConfig()) }

func externalVisionActive() bool {
	cfg := ReadConfig()
	return isExternalConfig(cfg) && strings.TrimSpace(cfg[extKeyVision]) == "1"
}

func completionsURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return ""
	}
	if strings.HasSuffix(u, "/chat/completions") {
		return u
	}
	if strings.HasSuffix(u, "/v1") {
		return u + "/chat/completions"
	}
	return u + "/v1/chat/completions"
}

func resolveChatEndpoint() chatEndpoint {
	cfg := ReadConfig()
	if isExternalConfig(cfg) {
		model := strings.TrimSpace(cfg[extKeyModel])
		if model == "" && serviceCmdOf(cfg) != "" {
			model = serviceFirstModel(cfg)
		}
		return chatEndpoint{
			URL:      completionsURL(extBaseURL(cfg)),
			Model:    model,
			Key:      extAPIKey(cfg),
			External: true,
		}
	}
	return chatEndpoint{
		URL:      fmt.Sprintf("http://localhost:%d/v1/chat/completions", LLMPort()),
		Model:    "aidros",
		Key:      readAPIKey(),
		External: false,
	}
}

func externalPresetContent(url, model, key, ctx string, vision bool) string {
	m := map[string]string{
		extKeyFlag:  "1",
		extKeyURL:   strings.TrimSpace(url),
		extKeyModel: strings.TrimSpace(model),
	}
	if k := strings.TrimSpace(key); k != "" {
		m[extKeyToken] = k
	}
	if c := strings.TrimSpace(ctx); c != "" {
		m["CTX"] = c
	}
	if vision {
		m[extKeyVision] = "1"
	}
	return formatEnv(m)
}

func externalPresetWithMachine(content string, machine map[string]string) string {
	if len(machine) == 0 {
		return content
	}
	m := parseEnv(content)
	for k, v := range machine {
		if s := strings.TrimSpace(v); s != "" {
			m[k] = s
		}
	}
	return formatEnv(m)
}

func externalMachineKeys(id string) map[string]string {
	m := newPresetSeed()
	if id == "" {
		return m
	}
	old, err := ReadPreset(id)
	if err != nil {
		return m
	}
	have := parseEnv(old)
	for _, k := range newPresetSeedKeys {
		if v := strings.TrimSpace(have[k]); v != "" {
			m[k] = v
		}
	}
	return m
}
