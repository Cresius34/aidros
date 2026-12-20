package aidros

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Preset struct {
	ID     string
	Name   string
	Path   string
	Active bool
}

var nameLineRe = regexp.MustCompile(`(?mi)^[ \t]*#?[ \t]*NAME[ \t]*=.*$`)

func presetDisplayName(content, fallback string) string {
	for _, line := range strings.Split(content, "\n") {
		s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "#"))
		i := strings.IndexByte(s, '=')
		if i >= 0 && strings.EqualFold(strings.TrimSpace(s[:i]), "NAME") {
			if v := unquoteValue(strings.TrimSpace(s[i+1:])); v != "" {
				return v
			}
		}
	}
	return fallback
}

func withDisplayName(content, name string) string {
	line := "# NAME=" + name
	if nameLineRe.MatchString(content) {
		return nameLineRe.ReplaceAllString(content, line)
	}
	return line + "\n" + content
}

func configFingerprint(m map[string]string) string {
	if parallelBuild() {
		if portable, err := normalizeParallelConfig(m); err == nil {
			m = portable
		}
	}
	pairs := make([]string, 0, len(m))
	for k, v := range m {
		if isPreservedKey(k) {
			continue
		}
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	h := sha1.Sum([]byte(strings.Join(pairs, "\n")))
	return hex.EncodeToString(h[:])
}

func presetFingerprint(content []byte) string {
	return configFingerprint(parseEnv(string(content)))
}

func isPreservedKey(key string) bool {
	for _, k := range preservedKeys {
		if key == k {
			return true
		}
	}
	return false
}

func ListPresets() ([]Preset, error) {
	dir := presetsDir()
	_ = os.MkdirAll(dir, 0o755)
	cur := configFingerprint(ReadConfig())
	activeID := getStr(bkState, "active_preset")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if activeID != "" {
		if _, e := os.Stat(filepath.Join(dir, activeID+".env")); e != nil {
			activeID = ""
		}
	}
	out := []Preset{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".env") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".env")
		active := presetFingerprint(b) == cur
		if activeID != "" {
			active = id == activeID
		}
		out = append(out, Preset{
			ID:     id,
			Name:   presetDisplayName(string(b), id),
			Path:   p,
			Active: active,
		})
	}
	if activeID == "" {
		matched := ""
		n := 0
		for _, p := range out {
			if p.Active {
				matched = p.ID
				n++
			}
		}
		if n == 1 {
			_ = putStr(bkState, "active_preset", matched)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return applyPresetOrder(out), nil
}

func loadPresetOrder() []string {
	var ids []string
	getJSON(bkState, "preset_order", &ids)
	return ids
}

func savePresetOrder(ids []string) error { return putJSON(bkState, "preset_order", ids) }

func applyPresetOrder(list []Preset) []Preset {
	order := loadPresetOrder()
	if len(order) == 0 {
		return list
	}
	pos := map[string]int{}
	for i, id := range order {
		pos[id] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		pi, oki := pos[list[i].ID]
		pj, okj := pos[list[j].ID]
		if oki && okj {
			return pi < pj
		}
		if oki != okj {
			return oki
		}
		return false
	})
	return list
}

func uniquePresetID(name string) (string, error) {
	base := strings.TrimSpace(strings.NewReplacer("/", "-", "\\", "-").Replace(name))
	if base == "" {
		base = "preset"
	}
	cand := base
	for n := 2; n < 10000; n++ {
		p, err := safePresetPath(cand)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return cand, nil
		}
		cand = fmt.Sprintf("%s (%d)", base, n)
	}
	return "", fmt.Errorf("impossible de générer un nom de fichier unique")
}

func validPresetName(name string) error {
	if name == "" {
		return fmt.Errorf("nom vide")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("nom réservé")
	}
	if strings.ContainsAny(name, `/\`+"\x00") {
		return fmt.Errorf(`le nom ne peut pas contenir / ni \`)
	}
	for _, r := range name {
		if r < 0x20 {
			return fmt.Errorf("le nom contient un caractère de contrôle invalide")
		}
	}
	return nil
}

func safePresetPath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if err := validPresetName(name); err != nil {
		return "", err
	}
	root, err := filepath.Abs(presetsDir())
	if err != nil {
		return "", err
	}
	p := filepath.Join(root, name+".env")
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		return "", fmt.Errorf("path invalide")
	}
	return abs, nil
}

var preservedKeys = []string{
	"MEM_MODE", "CUDA_VISIBLE_DEVICES", "HOST",
	"MEM_ENCRYPTED", "COMPACT", "COMPACT_MAX", "COMPACT_FRAC", "MACHINES",
}

var softPreservedKeys = map[string]bool{"CUDA_VISIBLE_DEVICES": true, "HOST": true}

func applyPresetFile(target string) error {
	src, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	previousMemory := readEmbeddingConfig()
	next := parseEnv(string(src))
	if parallelBuild() {
		before := formatEnv(next)
		next, err = prepareParallelPreset(next)
		if err != nil {
			return err
		}
		if formatEnv(next) != before {
			if err := parallelWritablePath(target); err != nil {
				return err
			}
			id := strings.TrimSuffix(filepath.Base(target), ".env")
			body := withDisplayName(formatEnv(next), presetDisplayName(string(src), id))
			if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
				return err
			}
		}
	}
	cur := ReadConfig()
	for _, k := range preservedKeys {
		v, ok := cur[k]
		if !ok {
			continue
		}
		if softPreservedKeys[k] {
			if _, claimed := next[k]; claimed {
				continue
			}
		}
		next[k] = v
	}
	if err := WriteConfig(next); err != nil {
		return err
	}
	if currentMemory := readEmbeddingConfig(); currentMemory != previousMemory {
		stopEmbeddingServer()
		if currentMemory.Enabled {
			root, _ := filepath.Abs(memoryDir())
			queueEmbeddingIndex(root, currentMemory)
		}
	}
	_ = putStr(bkState, "active_preset", strings.TrimSuffix(filepath.Base(target), ".env"))
	return nil
}

func SwitchToPreset(target string) error {
	if err := applyPresetFile(target); err != nil {
		return err
	}
	fmt.Printf("%s configuration <- %s\n", green("[ok]"), filepath.Base(target))
	fmt.Println(dim("[info] redémarrage du service..."))
	cfg := ReadConfig()
	if !usesRemoteEndpoint(cfg) {
		if err := syncExternalService(cfg); err != nil {
			return err
		}
		return serviceAction("restart")
	}
	if err := serviceAction("restart"); err != nil {
		return err
	}
	if err := syncExternalService(cfg); err != nil {
		return err
	}
	if s := externalServiceOf(cfg); s != "" {
		fmt.Printf("%s %s démarré (chargement du modèle en cours)\n", green("[ok]"), s)
	}
	return nil
}

func cmdSwitch(args []string) error {
	list, err := ListPresets()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("aucun preset dans %s", presetsDir())
	}
	fmt.Printf("\n  %s  (%s)\n\n", cyan("Presets disponibles"), presetsDir())
	for i, p := range list {
		mark := " "
		if p.Active {
			mark = green("●") + " actif"
		}
		fmt.Printf("  %2d) %-30s %s\n", i+1, p.Name, mark)
	}
	fmt.Println()
	choice := ""
	if len(args) > 0 {
		choice = args[0]
	} else {
		fmt.Print("Numéro à activer (vide = annuler) : ")
		sc := bufio.NewScanner(os.Stdin)
		if sc.Scan() {
			choice = strings.TrimSpace(sc.Text())
		}
	}
	if choice == "" {
		fmt.Println(dim("[info] annulé"))
		return nil
	}
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(list) {
		return fmt.Errorf("choix invalide")
	}
	return SwitchToPreset(list[n-1].Path)
}

var newPresetSeedKeys = []string{"HOST", "PORT"}

func newPresetSeed() map[string]string {
	cur := ReadConfig()
	seed := map[string]string{}
	for _, k := range newPresetSeedKeys {
		if v := cur[k]; v != "" {
			seed[k] = v
		}
	}
	return seed
}

func SavePreset(id, name, content string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("nom requis")
	}
	if id != "" {
		if _, err := safePresetPath(id); err != nil {
			return "", err
		}
	}
	if parallelBuild() {
		cfg, err := prepareParallelPreset(parseEnv(content))
		if err != nil {
			return "", err
		}
		content = formatEnv(cfg)
	}
	content = withDisplayName(content, name)
	if id == "" {
		newID, err := uniquePresetID(name)
		if err != nil {
			return "", err
		}
		p, err := safePresetPath(newID)
		if err != nil {
			return "", err
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		return newID, os.WriteFile(p, []byte(content), 0o644)
	}
	p, err := safePresetPath(id)
	if err != nil {
		return "", err
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	old, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	if id == getStr(bkState, "active_preset") && presetFingerprint(old) != presetFingerprint([]byte(content)) {
		_ = putStr(bkState, "active_preset", "")
	}
	return id, nil
}

var presetStopEngine = func() {
	if serviceIsActive() {
		_ = serviceAction("stop")
	}
}

func DeletePreset(id string) error {
	p, err := safePresetPath(id)
	if err != nil {
		return err
	}
	target, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("introuvable")
	}
	cur := ReadConfig()
	if presetFingerprint(target) == configFingerprint(cur) || getStr(bkState, "active_preset") == id {
		presetStopEngine()
		keep := map[string]string{}
		for _, k := range preservedKeys {
			if v, ok := cur[k]; ok {
				keep[k] = v
			}
		}
		if err := WriteConfig(keep); err != nil {
			return err
		}
		_ = putStr(bkState, "active_preset", "")
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	deletePresetBench(id)
	return nil
}

func ReadPreset(id string) (string, error) {
	p, err := safePresetPath(id)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
