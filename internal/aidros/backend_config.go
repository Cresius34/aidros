package aidros

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

func readAPIKey() string { return getStr(bkState, "api_key") }

func authHeader(req *http.Request) {
	if k := readAPIKey(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
}

func genAPIKey() (string, error) {
	buf := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return "sk-ajean-" + hex.EncodeToString(buf), nil
}

func writeAPIKey(key string) error {
	_ = SetConfigKey("API_KEY", "")
	return putStr(bkState, "api_key", key)
}

func maskAPIKey(k string) string {
	if k == "" {
		return ""
	}
	if len(k) <= 2 {
		return "…"
	}
	if len(k) <= 13 {
		return "…" + k[len(k)-2:]
	}
	return k[:9] + "…" + k[len(k)-4:]
}

func cmdSetAPIKey(args []string) error {
	var key string
	switch {
	case len(args) == 0:
		generated, err := genAPIKey()
		if err != nil {
			return err
		}
		key = generated
		fmt.Printf("%s clé générée : %s\n", green("[ok]"), bold(key))
	case args[0] == "" || args[0] == "off" || args[0] == "none":
		key = ""
	default:
		key = strings.TrimSpace(args[0])
	}
	if err := writeAPIKey(key); err != nil {
		return err
	}
	if key == "" {
		fmt.Printf("%s API_KEY supprimée — serveur ouvert (pas d'authentification)\n", yellow("[info]"))
	} else {
		fmt.Printf("%s API_KEY enregistrée\n", green("[ok]"))
		fmt.Printf("       les clients doivent envoyer : %s\n", dim("Authorization: Bearer "+key))
	}
	fmt.Print(dim("[info] redémarrer le service pour appliquer ? [Y/n] "))
	sc := bufio.NewScanner(os.Stdin)
	if sc.Scan() && strings.HasPrefix(strings.ToLower(strings.TrimSpace(sc.Text())), "n") {
		fmt.Println(dim("[info] pense à lancer 'aidros restart'"))
		return nil
	}
	return serviceAction("restart")
}

func ReadConfig() map[string]string {
	cfg := cachedKV(bkConfig)
	if parallelBuild() {
		return resolveParallelConfig(cfg)
	}
	return cfg
}

func SetConfigKey(key, value string) error {
	if parallelBuild() {
		cfg, err := normalizeParallelConfig(map[string]string{key: value})
		if err != nil {
			return err
		}
		value = cfg[key]
	}
	return putStr(bkConfig, key, value)
}

func WriteConfig(m map[string]string) error {
	if parallelBuild() {
		var err error
		m, err = normalizeParallelConfig(m)
		if err != nil {
			return err
		}
	}
	return replaceKV(bkConfig, m)
}

func unquoteValue(v string) string {
	if len(v) >= 2 {
		if q := v[0]; (q == '"' || q == '\'') && v[len(v)-1] == q {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func parseEnv(text string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(s, "export "), "=")
		if !ok {
			continue
		}
		m[strings.TrimSpace(k)] = unquoteValue(strings.TrimSpace(v))
	}
	return m
}

func quoteValue(v string) string {
	if v == "" || strings.ContainsRune(v, '"') {
		return v
	}
	if strings.ContainsAny(v, " \t") || unquoteValue(v) != v {
		return `"` + v + `"`
	}
	return v
}

func formatEnv(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, quoteValue(m[k]))
	}
	return b.String()
}

func splitArgs(s string) []string {
	out := []string{}
	var cur strings.Builder
	var quote rune
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				if cur.Len() == 0 {
					out = append(out, "")
				}
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

var samplingKeys = []struct {
	cfg, field string
	integer    bool
}{
	{"TEMP", "temperature", false},
	{"TOP_P", "top_p", false},
	{"TOP_K", "top_k", true},
	{"MIN_P", "min_p", false},
	{"PRESENCE_PENALTY", "presence_penalty", false},
	{"REPEAT_PENALTY", "repeat_penalty", false},
}

func applySampling(payload map[string]any) { applySamplingFrom(payload, ReadConfig()) }

func applySamplingFrom(payload map[string]any, cfg map[string]string) {
	for _, s := range samplingKeys {
		v := strings.TrimSpace(cfg[s.cfg])
		if v == "" {
			continue
		}
		if s.integer {
			if n, err := strconv.Atoi(v); err == nil {
				payload[s.field] = n
			}
			continue
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			payload[s.field] = f
		}
	}
	if eff := strings.TrimSpace(cfg["REASONING_EFFORT"]); eff != "" {
		if isExternalConfig(cfg) {
			for k, v := range reasoningParams(extBaseURL(cfg), eff) {
				payload[k] = v
			}
		} else {
			payload["chat_template_kwargs"] = map[string]any{"reasoning_effort": eff}
		}
	}
}

func LLMPort() int {
	if p, ok := ReadConfig()["PORT"]; ok {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			return n
		}
	}
	return 8080
}
