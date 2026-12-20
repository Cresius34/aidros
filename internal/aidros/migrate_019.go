package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const migrated019Key = "migrated_019"

type service019 struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Command    string            `json:"command"`
	Exec       string            `json:"exec"`
	Args       []string          `json:"args"`
	Workdir    string            `json:"workdir"`
	Env        map[string]string `json:"env"`
	URL        string            `json:"url"`
	APIKey     string            `json:"api_key"`
	Model      string            `json:"model"`
	Vision     bool              `json:"vision"`
	Context    int               `json:"context"`
	Preset     string            `json:"preset"`
	ChatParams map[string]string `json:"chat_params"`
}

func (s service019) commandLine() string {
	if c := strings.TrimSpace(s.Command); c != "" {
		return strings.Join(strings.Fields(strings.ReplaceAll(c, "\n", " ")), " ")
	}
	if s.Exec == "" {
		return ""
	}
	parts := []string{quoteArg019(s.Exec)}
	for _, a := range s.Args {
		parts = append(parts, quoteArg019(a))
	}
	return strings.Join(parts, " ")
}

func quoteArg019(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\"'") {
		return a
	}
	return `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
}

var envKey019 = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func presetContent019(s service019) string {
	ctx := ""
	if s.Context > 0 {
		ctx = strconv.Itoa(s.Context)
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(externalPresetContent(strings.TrimSpace(s.URL), strings.TrimSpace(s.Model), strings.TrimSpace(s.APIKey), ctx, s.Vision), "\n"))
	b.WriteString("\n")
	line := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" && !strings.ContainsAny(v, "\r\n") {
			fmt.Fprintf(&b, "%s=%s\n", k, v)
		}
	}
	if cmd := s.commandLine(); cmd != "" {
		line("SERVICE_CMD", cmd)
		line("SERVICE_WORKDIR", s.Workdir)
		keys := make([]string, 0, len(s.Env))
		for k := range s.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var env []string
		for _, k := range keys {
			env = append(env, k+"="+quoteArg019(s.Env[k]))
		}
		line("SERVICE_ENV", strings.Join(env, " "))
	}
	keys := make([]string, 0, len(s.ChatParams))
	for k := range s.ChatParams {
		if envKey019.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		line(k, s.ChatParams[k])
	}
	return b.String()
}

var retire019Unit = func(id string) error {
	name := "ajean-svc-" + id
	run := func(bin string, args ...string) error { return exec.Command(bin, args...).Run() }
	switch runtime.GOOS {
	case "linux":
		if _, err := os.Stat("/etc/systemd/system/" + name + ".service"); err != nil {
			return nil
		}
		ctl := func(op string) error {
			if os.Geteuid() == 0 {
				return run("systemctl", op, name)
			}
			return run("sudo", "-n", "/bin/systemctl", op, name)
		}
		err := ctl("stop")
		if e := ctl("disable"); err == nil {
			err = e
		}
		return err
	case "windows":
		if run("sc.exe", "query", name) != nil {
			return nil
		}
		err := run("sc.exe", "stop", name)
		if e := run("sc.exe", "config", name, "start=", "demand"); e != nil {
			return e
		}
		_ = err
		return nil
	case "darwin":
		label := "com.ajean.svc." + id
		_ = run("launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+label)
		if h, err := os.UserHomeDir(); err == nil {
			_ = os.Remove(filepath.Join(h, "Library", "LaunchAgents", label+".plist"))
		}
	}
	return nil
}

var unitExists019 = func(name string) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	for _, d := range []string{"/etc/systemd/system", "/lib/systemd/system", "/usr/lib/systemd/system"} {
		if _, err := os.Stat(filepath.Join(d, name+".service")); err == nil {
			return true
		}
	}
	return false
}

func revive018Preset(s service019) error {
	cmd := s.commandLine()
	if cmd == "" {
		return nil
	}
	path := filepath.Join(presetsDir(), s.Preset+".env")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	unit := strings.TrimSpace(parseEnv(string(b))[extKeyService])
	if unit == "" || unitExists019(unit) {
		return nil
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		k, _, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch strings.TrimSpace(k) {
		case extKeyService, "SERVICE_CMD", "SERVICE_WORKDIR", "SERVICE_ENV":
			continue
		}
		out = append(out, l)
	}
	svc := presetContent019(service019{Command: cmd, Workdir: s.Workdir, Env: s.Env})
	for _, l := range strings.Split(svc, "\n") {
		if strings.HasPrefix(l, "SERVICE_") {
			out = append(out, l)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	if getStr(bkState, stateExtService) == unit {
		_ = putStr(bkState, stateExtService, "")
	}
	return nil
}

func read019Services() []service019 {
	b, err := os.ReadFile(filepath.Join(AidrosHome(), "services.json"))
	if err != nil {
		return nil
	}
	var list []service019
	if json.Unmarshal(b, &list) != nil {
		var wrap struct {
			Services []service019 `json:"services"`
		}
		if json.Unmarshal(b, &wrap) != nil {
			return nil
		}
		list = wrap.Services
	}
	return list
}

func retire019Units() []string {
	var left []string
	for _, s := range read019Services() {
		if s.ID == "" || s.commandLine() == "" {
			continue
		}
		if err := retire019Unit(s.ID); err != nil {
			left = append(left, "ajean-svc-"+s.ID)
		}
	}
	return left
}

func migrateFrom019() {
	list := read019Services()
	if list == nil || getStr(bkState, migrated019Key) == "1" {
		return
	}
	have := map[string]bool{}
	names := map[string]bool{}
	if ps, err := ListPresets(); err == nil {
		for _, p := range ps {
			have[p.ID] = true
			names[strings.ToLower(p.Name)] = true
		}
	}
	chatID := strings.TrimSpace(ReadConfig()["AJEAN_SERVICE"])
	chatPreset := ""
	created := 0
	for _, s := range list {
		if s.ID == "" {
			continue
		}
		if s.Preset != "" && have[s.Preset] {
			if err := revive018Preset(s); err != nil {
				fmt.Fprintf(os.Stderr, "[aidros] reprise du preset %s : %v\n", s.Preset, err)
			}
			if s.ID == chatID {
				chatPreset = s.Preset
			}
			continue
		}
		if strings.TrimSpace(s.URL) == "" && s.commandLine() == "" {
			continue
		}
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = s.ID
		}
		if names[strings.ToLower(name)] {
			name += " (0.19)"
		}
		id, err := SavePreset("", name, presetContent019(s))
		if err != nil {
			fmt.Fprintf(os.Stderr, "[aidros] reprise du service 0.19 %s : %v\n", s.ID, err)
			continue
		}
		have[id], names[strings.ToLower(name)] = true, true
		created++
		if s.ID == chatID {
			chatPreset = id
		}
	}
	if left := retire019Units(); len(left) > 0 {
		fmt.Fprintf(os.Stderr, "[aidros] unités de la 0.19 encore actives (droits insuffisants) : %s. Lancez « aidros install » en administrateur pour les retirer.\n", strings.Join(left, ", "))
	}
	target := chatPreset
	if target == "" {
		if id := getStr(bkState, "active_preset"); have[id] {
			target = id
		}
	}
	if target != "" {
		if err := applyPresetFile(filepath.Join(presetsDir(), target+".env")); err != nil {
			fmt.Fprintf(os.Stderr, "[aidros] reprise du preset actif %s : %v\n", target, err)
		}
	}
	_ = putStr(bkState, migrated019Key, "1")
	fmt.Fprintf(os.Stderr, "[aidros] installation 0.19 reprise : %d service(s) converti(s) en preset\n", created)
}
