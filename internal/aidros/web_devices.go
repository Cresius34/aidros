package aidros

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func strataDeviceTool(bin string) string {
	base := strings.ToLower(filepath.Base(bin))
	if base != "strata" && base != "strata.exe" {
		return ""
	}
	for _, name := range []string{"strata-device.exe", "strata-device"} {
		p := filepath.Join(filepath.Dir(bin), name)
		if isFile(p) {
			return p
		}
	}
	return ""
}

var strataArchNames = map[string]string{
	"gfx900": "Radeon Instinct MI25", "gfx906": "Radeon Instinct MI50", "gfx908": "Radeon Instinct MI60",
	"gfx90a": "Radeon Instinct MI100", "gfx940": "Instinct MI300", "gfx941": "Instinct MI300",
	"gfx942": "Instinct MI300", "gfx1030": "Radeon RX 6800 / 6900", "gfx1031": "Radeon RX 6700 XT",
	"gfx1032": "Radeon RX 6000", "gfx1033": "Radeon Graphics (RDNA2)", "gfx1034": "Radeon RX 6000",
	"gfx1035": "Radeon Graphics (RDNA2)", "gfx1036": "Radeon Graphics (RDNA2)",
	"gfx1100": "Radeon RX 7900", "gfx1101": "Radeon RX 7800", "gfx1102": "Radeon RX 7600",
	"gfx1103": "Radeon Graphics (RDNA3)", "gfx1150": "Radeon 890M", "gfx1151": "Radeon 8060S",
	"gfx1152": "Radeon 860M", "gfx1200": "Radeon RX 9060", "gfx1201": "Radeon RX 9000",
}

var (
	strataDeviceLine = regexp.MustCompile(`^\s*device\s+(\d+):\s*(.+?)\s*$`)
	strataDeviceMeta = regexp.MustCompile(`(?i)arch\s+([a-z0-9_]+),\s*([0-9.]+)\s*GiB`)
	strataArchOnly   = regexp.MustCompile(`(?i)^gfx[0-9]+$`)
)

func parseStrataDevices(out string) []map[string]any {
	devs := []map[string]any{}
	fallback := []bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := strataDeviceLine.FindStringSubmatch(line); m != nil {
			id := "GPU" + m[1]
			name := strings.TrimSpace(m[2])
			if name == "" {
				name = id
			}
			fallback = fallback[:len(devs)]
			fallback = append(fallback, strataArchOnly.MatchString(name))
			devs = append(devs, map[string]any{
				"id": id, "name": name, "total_mib": 0, "free_mib": 0,
			})
			continue
		}
		if len(devs) == 0 {
			continue
		}
		m := strataDeviceMeta.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		last := &devs[len(devs)-1]
		gib, err := strconv.ParseFloat(m[2], 64)
		if err == nil && gib > 0 {
			total := int(gib * 1024)
			(*last)["total_mib"] = total
			(*last)["free_mib"] = total
		}
		if arch := texteDuReleve(m[1]); arch != "" {
			(*last)["arch"] = arch
		}
		if fallback[len(devs)-1] {
			if label, ok := strataArchNames[strings.ToLower(m[1])]; ok {
				(*last)["name"] = label
			}
		}
	}
	return devs
}

func strataDevices(tool string) []map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, tool, "--list-devices"))
	cmd.Env = append(os.Environ(), libraryPathEnv(filepath.Dir(tool))...)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil
	}
	return parseStrataDevices(string(out))
}

var deviceLine = regexp.MustCompile(`^\s*([A-Za-z]+\d+):\s*(.+?)\s*\((\d+)\s*MiB,\s*(\d+)\s*MiB free\)\s*$`)

func parseListDevices(out string) []map[string]any {
	devs := []map[string]any{}
	for _, line := range strings.Split(out, "\n") {
		m := deviceLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		total, _ := strconv.Atoi(m[3])
		free, _ := strconv.Atoi(m[4])
		devs = append(devs, map[string]any{
			"id": m[1], "name": m[2], "total_mib": total, "free_mib": free,
		})
	}
	return devs
}

type devCacheEntry struct {
	devices []map[string]any
	at      time.Time
}

var (
	devCacheMu sync.Mutex
	devCache   = map[string]devCacheEntry{}
)

const devCacheTTL = 10 * time.Minute

func devCacheGet(bin string) ([]map[string]any, bool) {
	devCacheMu.Lock()
	defer devCacheMu.Unlock()
	e, ok := devCache[bin]
	if !ok || time.Since(e.at) > devCacheTTL {
		return nil, false
	}
	return e.devices, true
}

func devCacheReset() {
	devCacheMu.Lock()
	devCache = map[string]devCacheEntry{}
	devCacheMu.Unlock()
	listDevMu.Lock()
	listDevBin, listDevOut = "", nil
	listDevMu.Unlock()
}

func devCachePut(bin string, devs []map[string]any) {
	devCacheMu.Lock()
	devCache[bin] = devCacheEntry{devices: devs, at: time.Now()}
	devCacheMu.Unlock()
}

var devPersistMu sync.Mutex

func devPersistPath() string { return filepath.Join(AidrosHome(), "devices.json") }

func devPersistLoad() map[string][]map[string]any {
	m := map[string][]map[string]any{}
	if b, err := os.ReadFile(devPersistPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func devPersistGet(key string) ([]map[string]any, bool) {
	devPersistMu.Lock()
	defer devPersistMu.Unlock()
	d, ok := devPersistLoad()[key]
	return d, ok && len(d) > 0
}

func devPersistPut(key string, devs []map[string]any) {
	devPersistMu.Lock()
	defer devPersistMu.Unlock()
	m := devPersistLoad()
	m[key] = devs
	if b, err := json.MarshalIndent(m, "", "  "); err == nil {
		_ = os.WriteFile(devPersistPath(), b, 0o644)
	}
}

func fillMissingMemory(devs []map[string]any) {
	missing := false
	for _, d := range devs {
		if n, _ := d["total_mib"].(int); n <= 0 {
			missing = true
		}
	}
	if !missing {
		return
	}
	gpus, err := detectGPUs()
	if err != nil {
		return
	}
	totals := map[string]int{}
	dup := map[string]bool{}
	for _, g := range gpus {
		name := strings.TrimSpace(g.Name)
		if _, seen := totals[name]; seen {
			dup[name] = true
			continue
		}
		if mb, err := strconv.Atoi(strings.TrimSpace(g.MemTotal)); err == nil {
			totals[name] = mb
		}
	}
	for _, d := range devs {
		if n, _ := d["total_mib"].(int); n > 0 {
			continue
		}
		name, _ := d["name"].(string)
		if mb, ok := totals[strings.TrimSpace(name)]; ok && !dup[strings.TrimSpace(name)] {
			d["total_mib"] = mb
		}
	}
}

func hasZeroMemory(devs []map[string]any) bool {
	for _, d := range devs {
		if n, _ := d["total_mib"].(int); n <= 0 {
			return true
		}
	}
	return false
}

func handleBackendDevices(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bin string `json:"bin"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	bin := strings.TrimSpace(req.Bin)
	if bin == "" {
		bin = engineBin()
	}
	if bin == "" {
		bin = ReadConfig()["BIN"]
	}
	if bin == "" || !isFile(bin) {
		sendJSON(w, 200, map[string]any{"ok": false, "error": "moteur en cours d'installation — reéessaie dans un instant"})
		return
	}
	if tool := strataDeviceTool(bin); tool != "" {
		cacheKey := tool
		if devs, ok := devCacheGet(cacheKey); ok {
			sendJSON(w, 200, map[string]any{"ok": true, "devices": devs})
			return
		}
		devs := strataDevices(tool)
		if len(devs) == 0 {
			sendJSON(w, 200, map[string]any{"ok": false, "error": "strata-device n'a rien renvoyé"})
			return
		}
		fillMissingMemory(devs)
		if !hasZeroMemory(devs) {
			devCachePut(cacheKey, devs)
			devPersistPut(cacheKey, devs)
		}
		sendJSON(w, 200, map[string]any{"ok": true, "devices": devs})
		return
	}
	if base := strings.ToLower(filepath.Base(bin)); base != "llama-server" && base != "llama-server.exe" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "ce chemin n'est pas un llama-server"})
		return
	}
	cfg := ReadConfig()
	cvd := cfg["CUDA_VISIBLE_DEVICES"]
	cacheKey := bin + "\x00" + cvd
	if devs, ok := devCacheGet(cacheKey); ok {
		sendJSON(w, 200, map[string]any{"ok": true, "devices": devs})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, bin, "--list-devices"))
	env := libraryPathEnv(filepath.Dir(bin))
	if cvd != "" {
		env = append(env, "CUDA_VISIBLE_DEVICES="+cvd, "CUDA_DEVICE_ORDER=PCI_BUS_ID")
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	devs := parseListDevices(string(out))
	if err != nil {
		if good, ok := devPersistGet(cacheKey); ok {
			sendJSON(w, 200, map[string]any{"ok": true, "devices": good, "stale": true})
			return
		}
		if len(devs) == 0 {
			sendJSON(w, 200, map[string]any{"ok": false, "error": "le moteur n'a pas répondu : " + err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "devices": devs, "stale": true})
		return
	}
	fillMissingMemory(devs)
	if !hasZeroMemory(devs) {
		devCachePut(cacheKey, devs)
	}
	if len(devs) > 0 {
		devPersistPut(cacheKey, devs)
	}
	sendJSON(w, 200, map[string]any{"ok": true, "devices": devs})
}

var (
	listDevMu  sync.Mutex
	listDevBin string
	listDevAt  time.Time
	listDevOut []map[string]any
)

func listDevicesCached(bin string) []map[string]any {
	if tool := strataDeviceTool(bin); tool != "" {
		return strataDevices(tool)
	}
	win := runtime.GOOS == "windows"
	if win {
		listDevMu.Lock()
		defer listDevMu.Unlock()
		if listDevBin == bin && len(listDevOut) > 0 && time.Since(listDevAt) < time.Minute {
			return listDevOut
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, bin, "--list-devices"))
	cmd.Env = libraryPathEnv(filepath.Dir(bin))
	out, _ := cmd.CombinedOutput()
	devs := parseListDevices(string(out))
	if win {
		listDevBin, listDevAt, listDevOut = bin, time.Now(), devs
	}
	return devs
}

func vulkanVramGPUs() []map[string]any {
	bin := engineBin()
	if bin == "" {
		return nil
	}
	devs := listDevicesCached(bin)
	if len(devs) == 0 {
		return nil
	}
	gpus := make([]map[string]any, 0, len(devs))
	for _, d := range devs {
		total, _ := d["total_mib"].(int)
		free, _ := d["free_mib"].(int)
		used := total - free
		if used < 0 {
			used = 0
		}
		gpus = append(gpus, map[string]any{
			"name": d["name"], "used": used, "total": total, "util": 0, "temp": 0,
			"provider": sourceDEnumerationDuMoteur(bin),
		})
	}
	applyWindowsDedicatedUsage(gpus)
	for _, g := range gpus {
		donneSonPilote(g)
		donneSonArchitecture(g)
	}
	return gpus
}

func cheminDuMoteurMoEAvecOutil() string {
	for _, dir := range dataDirs() {
		racine := filepath.Join(dir, "moe")
		entrees, err := os.ReadDir(racine)
		if err != nil {
			continue
		}
		for _, e := range entrees {
			if !e.IsDir() {
				continue
			}
			atelier := filepath.Join(racine, e.Name())
			for _, moteur := range []string{
				filepath.Join(atelier, "engine", "strata.exe"),
				filepath.Join(atelier, "strata.exe"),
			} {
				if isFile(moteur) && sourceDEnumerationDuMoteur(moteur) == fournisseurCarteStrata {
					return moteur
				}
			}
		}
	}
	return ""
}

var (
	archesMu       sync.Mutex
	archesParNom   map[string]string
	archesAt       time.Time
	archesTrouvees bool
)

const dureeCacheDesArches = 10 * time.Minute

func architecturesWindowsParNom() map[string]string {
	archesMu.Lock()
	defer archesMu.Unlock()
	if archesTrouvees && time.Since(archesAt) < dureeCacheDesArches {
		return archesParNom
	}
	vus := map[string]string{}
	if moteur := cheminDuMoteurMoEAvecOutil(); moteur != "" {
		for _, d := range listDevicesCached(moteur) {
			nom := strings.TrimSpace(uneChaineDeLaCarte(d, "name"))
			arch := texteDuReleve(uneChaineDeLaCarte(d, "arch"))
			if nom != "" && arch != "" {
				vus[nom] = arch
			}
		}
	}
	archesParNom, archesAt, archesTrouvees = vus, time.Now(), true
	return archesParNom
}

func donneSonArchitecture(g map[string]any) {
	if runtime.GOOS != "windows" {
		return
	}
	if deja, _ := g["arch"].(string); strings.TrimSpace(deja) != "" {
		return
	}
	nom, _ := g["name"].(string)
	arch, ok := architecturesWindowsParNom()[strings.TrimSpace(nom)]
	if !ok || arch == "" {
		return
	}
	g["arch"] = arch
	fournisseurAjoute(g, fournisseurCarteStrata)
}

var (
	pilotesMu     sync.Mutex
	pilotesParNom map[string]string
	pilotesAt     time.Time
)

func pilotesWindowsParNom() map[string]string {
	pilotesMu.Lock()
	defer pilotesMu.Unlock()
	if pilotesParNom != nil && time.Since(pilotesAt) < 10*time.Minute {
		return pilotesParNom
	}
	const script = `@(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | ` +
		`Where-Object { $_.Name } | ForEach-Object { [PSCustomObject]@{name=$_.Name;pilote=$_.DriverVersion} }) ` +
		`| ConvertTo-Json -Compress -Depth 3`
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := hideCmd(exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	if err != nil || len(out) == 0 {
		return pilotesParNom
	}
	var parsed []struct {
		Nom    string `json:"name"`
		Pilote string `json:"pilote"`
	}
	if json.Unmarshal(out, &parsed) != nil {
		return pilotesParNom
	}
	vus := map[string]string{}
	for _, it := range parsed {
		nom := strings.TrimSpace(it.Nom)
		pilote := texteDuReleve(it.Pilote)
		if nom != "" && pilote != "" {
			vus[nom] = pilote
		}
	}
	if len(vus) == 0 {
		return pilotesParNom
	}
	pilotesParNom, pilotesAt = vus, time.Now()
	return pilotesParNom
}

func donneSonPilote(g map[string]any) {
	if runtime.GOOS != "windows" {
		return
	}
	nom, _ := g["name"].(string)
	pilote, ok := pilotesWindowsParNom()[strings.TrimSpace(nom)]
	if !ok || pilote == "" {
		return
	}
	g["driver"] = pilote
	fournisseurAjoute(g, fournisseurPiloteWmi)
}

func sourceDEnumerationDuMoteur(bin string) string {
	if tool := strataDeviceTool(bin); tool != "" {
		return fournisseurCarteStrata
	}
	return fournisseurCarteLlama
}

func fournisseurAjoute(g map[string]any, source string) {
	if source == "" {
		return
	}
	if deja, ok := g["provider"].(string); ok && deja != "" {
		if strings.Contains(deja, source) {
			return
		}
		g["provider"] = deja + "+" + source
		return
	}
	g["provider"] = source
}

func applyWindowsDedicatedUsage(gpus []map[string]any) {
	if runtime.GOOS != "windows" || len(gpus) == 0 {
		return
	}
	adapters := windowsAdapterStats()
	if len(adapters) == 0 {
		return
	}
	sort.Slice(adapters, func(i, j int) bool { return adapters[i].DedicatedMiB > adapters[j].DedicatedMiB })
	amdTemp, amdTempOK := adlAMDHotspotTempC()
	amdTempUsed := false
	ai := 0
	for _, g := range gpus {
		name, _ := g["name"].(string)
		if integratedGPUName(name) {
			continue
		}
		if amdTempOK && !amdTempUsed {
			g["temp"] = amdTemp
			amdTempUsed = true
			fournisseurAjoute(g, fournisseurAdlTemperature)
		}
		if ai >= len(adapters) {
			continue
		}
		g["used"] = adapters[ai].DedicatedMiB
		g["util"] = adapters[ai].UtilPct
		fournisseurAjoute(g, fournisseurCompteursWindows)
		ai++
	}
	assignIntegratedUsage(gpus, adapters[min(ai, len(adapters)):])
}

func assignIntegratedUsage(gpus []map[string]any, rest []windowsAdapterStat) {
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].SharedMiB > rest[j].SharedMiB })
	ri := 0
	for _, g := range gpus {
		name, _ := g["name"].(string)
		if !integratedGPUName(name) || ri >= len(rest) {
			continue
		}
		used := rest[ri].SharedMiB + rest[ri].DedicatedMiB
		if total, _ := g["total"].(int); total > 0 && used > total {
			used = total
		}
		g["used"] = used
		g["util"] = rest[ri].UtilPct
		fournisseurAjoute(g, fournisseurCompteursWindows)
		ri++
	}
}

func integratedGPUName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if strings.Contains(n, "intel") {
		return true
	}
	if !strings.Contains(n, "radeon") || !strings.HasSuffix(n, "graphics") {
		return false
	}
	for _, discrete := range []string{" rx ", " pro ", "radeon pro", "radeon vii", "instinct", "firepro"} {
		if strings.Contains(" "+n+" ", discrete) {
			return false
		}
	}
	return true
}

type windowsAdapterStat struct {
	DedicatedMiB int
	SharedMiB    int
	UtilPct      int
}

func windowsAdapterStats() []windowsAdapterStat {
	const script = `$mem = Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUAdapterMemory -ErrorAction Stop | ` +
		`Where-Object { $_.TotalCommitted -gt 5MB } | Select-Object Name, DedicatedUsage, SharedUsage; ` +
		`$eng = Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine -ErrorAction SilentlyContinue; ` +
		`$r = @(foreach ($m in $mem) { ` +
		`  $u = 0; ` +
		`  if ($eng) { $hit = $eng | Where-Object { $_.Name -like "*$($m.Name)*" }; if ($hit) { $mx = ($hit | Measure-Object -Property UtilizationPercentage -Maximum).Maximum; if ($mx -gt $u) { $u = $mx } } }; ` +
		`  if ($u -gt 100) { $u = 100 }; ` +
		`  [PSCustomObject]@{dedicated=$m.DedicatedUsage; shared=$m.SharedUsage; util=[int]$u} ` +
		`}); ` +
		`[PSCustomObject]@{items=$r} | ConvertTo-Json -Compress -Depth 3`
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := hideCmd(exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	var parsed struct {
		Items []struct {
			Dedicated int64 `json:"dedicated"`
			Shared    int64 `json:"shared"`
			Util      int   `json:"util"`
		} `json:"items"`
	}
	if json.Unmarshal(out, &parsed) != nil {
		return nil
	}
	stats := make([]windowsAdapterStat, 0, len(parsed.Items))
	for _, it := range parsed.Items {
		stats = append(stats, windowsAdapterStat{DedicatedMiB: int(it.Dedicated / (1024 * 1024)), SharedMiB: int(it.Shared / (1024 * 1024)), UtilPct: it.Util})
	}
	return stats
}
