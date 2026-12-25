package aidros

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	moeVersion     = "1.1"
	moeReleaseBase = "https://github.com/nathaninline/ajean/releases/download/moe-v" + moeVersion + "/"
	moeSrcAsset    = "ajean-moe-src-" + moeVersion + ".tar.gz"
	moeEngineAsset = "ajean-moe-engine-" + moeVersion + "-linux-x64-cuda12.zip"

	moeEngineAssetWindows = "ajean-moe-engine-" + moeVersion + "-windows-x64-cuda12.zip"
)

const moeSrcDirNom = "ajean-moe-"

const (
	aidrosAliasMoteur = "aidros-moe-engine"
	aidrosAliasVision = "aidros-moe-vision"

	aidrosMoeConfigPref = "aidros-moe-"
)

func moeEngineAssetName() string {
	if runtime.GOOS == "windows" {
		return moeEngineAssetWindows
	}
	return moeEngineAsset
}

func moeSourceHash(srcDir string) (map[string]string, error) {
	const llamaCommit = "3cf03257f219afbe7334045ff7c6a06ac68c627d"
	hashParts := func(parts []string) (string, error) {
		h := sha256.New()
		_, _ = io.WriteString(h, llamaCommit)
		root := filepath.Clean(srcDir)
		for _, part := range parts {
			base := filepath.Join(root, filepath.FromSlash(part))
			fi, err := os.Stat(base)
			if err != nil {
				continue
			}
			var files []string
			if !fi.IsDir() {
				files = append(files, base)
			} else {
				_ = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
					if err == nil && d.Type().IsRegular() {
						files = append(files, p)
					}
					return nil
				})
			}
			rels := make([]string, 0, len(files))
			for _, f := range files {
				if rel, err := filepath.Rel(root, f); err == nil {
					rels = append(rels, filepath.ToSlash(rel))
				}
			}
			sort.Strings(rels)
			for _, rel := range rels {
				f := filepath.Join(root, filepath.FromSlash(rel))
				data, err := os.ReadFile(f)
				if err != nil {
					return "", err
				}
				norm := strings.ReplaceAll(string(data), "\r\n", "\n")
				_, _ = io.WriteString(h, rel)
				_, _ = io.WriteString(h, "\x00")
				_, _ = io.WriteString(h, norm)
			}
		}
		return hex.EncodeToString(h.Sum(nil))[:16], nil
	}
	engine, err := hashParts([]string{"CMakeLists.txt", "src", "include", "third_party/ggml"})
	if err != nil {
		return nil, err
	}
	vision, err := hashParts([]string{"tools/vision"})
	if err != nil {
		return nil, err
	}
	return map[string]string{"engine": engine, "vision": vision}, nil
}

var moeAssetSHA = map[string]string{
	moeSrcAsset:    "5a72a90f2182ff0ccab2bdbd7cff15598a21ad94501aa19de2b1b18e2dbc8115",
	moeEngineAsset: "8c717206ee90120f967445169dc39bb11beffdad3d592c75ae08f75bec72f0d3",
}

type moeFamily struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	About  string   `json:"about"`
	Quants []string `json:"quants"`
}

type moeQuant struct {
	ID         string  `json:"id"`
	About      string  `json:"about"`
	DownloadGB float64 `json:"download_gb"`
	ArenaGB    float64 `json:"arena_gb"`
}

var moeFamilies = []moeFamily{
	{ID: "swift", Label: "Swift 1.5", About: "réfléchit moins, répond plus vite", Quants: []string{"IQ2_XS", "IQ3_XXS"}},
	{ID: "qwen", Label: "Classique", About: "le Qwen3.8-Flash-Next original", Quants: []string{"Q2_0", "IQ2_XS", "IQ3_XXS", "IQ3_S"}},
}

var moeQuants = map[string]moeQuant{
	"Q2_0":    {ID: "Q2_0", About: "le plus rapide", DownloadGB: 66.4, ArenaGB: 34.0},
	"IQ2_XS":  {ID: "IQ2_XS", About: "un peu plus fidèle, presque aussi rapide", DownloadGB: 68.0, ArenaGB: 35.5},
	"IQ3_XXS": {ID: "IQ3_XXS", About: "99 % de la qualité du modèle complet", DownloadGB: 75.8, ArenaGB: 42.9},
	"IQ3_S":   {ID: "IQ3_S", About: "la meilleure qualité, le plus lent", DownloadGB: 83.6, ArenaGB: 50.3},
}

const moeLowRAMHeadroomGB = 10

const moeDropHeadroomGB = 8

const moeDropMaxCtx = 131072

func moeHelperExpertsGB(vramGB float64) float64 { return max(vramGB-2.5, 0) }

const moeMmapExtraGB = 45

func moeHome() string   { return filepath.Join(AidrosHome(), "moe") }
func moeSrcDir() string { return filepath.Join(moeHome(), moeSrcDirNom+moeVersion) }

const (
	moteurInstalleMarqueur      = ".aidros-engine"
	moteurInstalleMarqueurAvant = ".ajean-engine"
	patchAppliqueMarqueur       = ".aidros-patch-applied"
	patchAppliqueMarqueurAvant  = ".ajean-patch-applied"
)

func moeDataDir() string { return filepath.Join(moeHome(), "data") }
func moeDLDir() string   { return filepath.Join(moeHome(), "dl") }

func isMoeConfig(cfg map[string]string) bool { return cfg["ENGINE"] == "moe" }

type moeGPU struct {
	Index   int     `json:"index"`
	Name    string  `json:"name"`
	VRAMGB  float64 `json:"vram_gb"`
	Arch    int     `json:"arch"`
	Backend string  `json:"backend,omitempty"`
	HIPArch string  `json:"hip_arch,omitempty"`
}

type moeEnv struct {
	Supported  bool     `json:"supported"`
	Visible    bool     `json:"visible"`
	Reason     string   `json:"reason,omitempty"`
	GPUs       []moeGPU `json:"gpus"`
	Main       int      `json:"main"`
	Helper     int      `json:"helper"`
	RAMGB      float64  `json:"ram_gb"`
	DiskFreeGB float64  `json:"disk_free_gb"`
	Python     string   `json:"python,omitempty"`
	Backend    string   `json:"backend,omitempty"`
	Backends   []string `json:"backends,omitempty"`
	Portable   bool     `json:"portable,omitempty"`
}

const moeMinArch = 75

func moeDetect() moeEnv {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return moeStrataEnvironment("")
	}
	env := moeEnv{Main: -1, Helper: -1, RAMGB: totalRAMGB()}
	if f := diskFree(AidrosHome()); f > 0 {
		env.DiskFreeGB = float64(f) / 1e9
	}
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || runtime.GOARCH != "amd64" {
		env.Reason = "ce moteur n'est proposé pour l'instant que sous Linux ou Windows (x86_64)"
		return env
	}
	gpus, err := detectGPUs()
	if err != nil {
		env.Reason = "ce moteur demande une carte NVIDIA (" + err.Error() + ")"
		return env
	}
	for _, g := range gpus {
		mib, _ := strconv.ParseFloat(g.MemTotal, 64)
		cap, _ := strconv.ParseFloat(g.Cap, 64)
		env.GPUs = append(env.GPUs, moeGPU{Index: g.Index, Name: g.Name, VRAMGB: mib / 1024, Arch: int(cap*10 + 0.5)})
	}
	cards := append([]moeGPU(nil), env.GPUs...)
	sort.SliceStable(cards, func(i, j int) bool {
		if cards[i].VRAMGB != cards[j].VRAMGB {
			return cards[i].VRAMGB > cards[j].VRAMGB
		}
		return cards[i].Arch > cards[j].Arch
	})
	if cards[0].Arch < moeMinArch {
		env.Reason = fmt.Sprintf("la carte %s est trop ancienne pour ce moteur (RTX 20 ou plus récente)", cards[0].Name)
		return env
	}
	if cards[0].VRAMGB < 7.5 {
		env.Reason = fmt.Sprintf("la carte %s n'a que %.0f Go de VRAM (8 Go minimum)", cards[0].Name, cards[0].VRAMGB)
		return env
	}
	env.Main = cards[0].Index
	if len(cards) > 1 && cards[1].Arch >= moeMinArch && cards[1].VRAMGB >= 5.5 {
		env.Helper = cards[1].Index
	}
	env.Visible = true
	py, perr := moeCheckPython()
	env.Python = py
	if perr != nil {
		env.Reason = perr.Error()
		return env
	}
	env.Supported = true
	return env
}

var rePyVersion = regexp.MustCompile(`Python (\d+)\.(\d+)`)

func moeCheckPython() (string, error) {
	candidates := []string{"python3"}
	if runtime.GOOS == "windows" {
		candidates = []string{"python"}
	}
	var ver string
	for _, c := range candidates {
		out, err := hideCmd(exec.Command(c, "--version")).CombinedOutput()
		if err != nil {
			continue
		}
		m := rePyVersion.FindStringSubmatch(string(out))
		if m == nil {
			continue
		}
		maj, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		ver = m[1] + "." + m[2]
		if maj < 3 || (maj == 3 && min < 10) {
			return ver, fmt.Errorf("Python %s est trop ancien : il faut Python 3.10 ou plus récent", ver)
		}
		if e := hideCmd(exec.Command(c, "-c", "import venv, ensurepip")).Run(); e != nil {
			what := "sudo apt install python" + ver + "-venv"
			if runtime.GOOS == "windows" {
				what = "réinstaller Python (python.org, option « Add to PATH »)"
			}
			return ver, errors.New("le module venv de Python manque : " + what)
		}
		return ver, nil
	}
	what := "installe-le (sudo apt install python3 python3-venv)"
	if runtime.GOOS == "windows" {
		what = "installe-le (python.org, option « Add to PATH »)"
	}
	return "", errors.New("Python 3 est introuvable : " + what)
}

func moeTag(family, quant string) string {
	if family == "swift" {
		return "swift-" + quant
	}
	if family == "qwen" || family == "" {
		return quant
	}
	return family + "-" + quant
}

func moeDirGB(dir string) float64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, e := d.Info(); e == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	return float64(total) / 1e9
}

func moeHaveGB(family, quant string) float64 {
	tag := moeTag(family, quant)
	return moeDirGB(filepath.Join(moeDataDir(), "models", tag)) +
		moeDirGB(filepath.Join(moeDataDir(), "packs", strings.ToLower(tag))) +
		moeDirGB(filepath.Join(moeDataDir(), "mtp"))
}

func moeNeedsMmap(q moeQuant, ramGB float64) bool {
	return ramGB < q.ArenaGB+moeLowRAMHeadroomGB
}

func moeDropFits(q moeQuant, env moeEnv) bool {
	if env.Helper < 0 {
		return false
	}
	for _, g := range env.GPUs {
		if g.Index == env.Helper {
			return env.RAMGB >= q.ArenaGB-moeHelperExpertsGB(g.VRAMGB)+moeDropHeadroomGB
		}
	}
	return false
}

type moeFit struct {
	Quant         moeQuant    `json:"quant"`
	DiskGB        float64     `json:"disk_gb"`
	Mmap          bool        `json:"mmap"`
	Drop          bool        `json:"drop"`
	OK            bool        `json:"ok"`
	Why           string      `json:"why,omitempty"`
	Preset        string      `json:"preset,omitempty"`
	Active        bool        `json:"active,omitempty"`
	EngineVerdict string      `json:"engine_verdict,omitempty"`
	EngineMin     string      `json:"engine_min,omitempty"`
	Blocked       string      `json:"blocked,omitempty"`
	Details       *moeDetails `json:"details,omitempty"`
}

type moeDetails struct {
	Version         string `json:"version"`
	Ctx             string `json:"ctx"`
	KV              string `json:"kv"`
	KVResident      string `json:"kv_resident,omitempty"`
	Spec            string `json:"spec"`
	Prefill         string `json:"prefill"`
	ShortRead       string `json:"short_read"`
	CacheRoot       string `json:"cache_root"`
	Mmap            bool   `json:"mmap"`
	Drop            bool   `json:"drop"`
	MainGPU         string `json:"main_gpu"`
	HelperGPU       string `json:"helper_gpu,omitempty"`
	VisionGPU       string `json:"vision_gpu,omitempty"`
	HasHelper       bool   `json:"has_helper"`
	HelperOn        bool   `json:"helper_on"`
	Split           bool   `json:"split_layers"`
	Vision          bool   `json:"vision"`
	Backend         string `json:"backend,omitempty"`
	VRAMReserve     int    `json:"vram_reserve_mib"`
	Modern          bool   `json:"modern,omitempty"`
	VisionAvailable bool   `json:"vision_available,omitempty"`
	Reserve         int    `json:"reserve_mib"`
	CtxMax          int    `json:"ctx_max"`
	DropCap         int    `json:"drop_cap,omitempty"`
}

func moeDetailsFor(presetID string, env moeEnv) *moeDetails {
	b, err := os.ReadFile(filepath.Join(presetsDir(), presetID+".env"))
	if err != nil {
		return nil
	}
	pc := parseEnv(string(b))
	if isStrataMoe(pc) {
		return moeStrataDetails(pc)
	}
	raw, err := os.ReadFile(pc["MOE_CONFIG"])
	if err != nil {
		return nil
	}
	var base map[string]any
	if json.Unmarshal(raw, &base) != nil {
		return nil
	}
	out, err := moeBuildConfig(base, pc, "")
	if err != nil {
		return nil
	}
	var args []string
	for _, a := range out["args"].([]any) {
		args = append(args, fmt.Sprint(a))
	}
	val := func(flag string) string {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == flag {
				return args[i+1]
			}
		}
		return ""
	}
	gpuName := func(idx string) string {
		for _, g := range env.GPUs {
			if strconv.Itoa(g.Index) == strings.TrimSpace(idx) {
				return fmt.Sprintf("%s (%.0f Go)", strings.TrimPrefix(g.Name, "NVIDIA GeForce "), g.VRAMGB)
			}
		}
		return ""
	}
	d := &moeDetails{
		Version: moeVersion, Ctx: val("--max-context"), KV: val("--kv"), KVResident: val("--kv-resident"),
		Spec: val("--spec"), Prefill: val("--prefill"), ShortRead: val("--short-read"),
		CacheRoot: val("--prompt-cache-root"), MainGPU: gpuName(pc["MOE_MAIN_GPU"]),
	}
	if e, ok := out["env"].(map[string]any); ok {
		d.Mmap = fmt.Sprint(e["STRATA_ARENA_MMAP"]) == "1"
		d.Drop = fmt.Sprint(e["STRATA_REMOTE_DROP"]) == "1"
	}
	if h := strings.TrimSpace(pc["MOE_HELPER_GPU"]); h != "" && h != "-1" {
		d.HasHelper = true
		if moeHelperOn(pc) {
			d.HelperOn = true
			d.HelperGPU = gpuName(h)
			d.Split = moeLayerSplit(pc)
		}
	}
	d.Vision = pc["MOE_VISION"] != "0"
	d.Reserve = moeDisplayReserve(pc)
	d.CtxMax = moeMaxCtx
	if pc["MOE_DROP"] == "1" {
		d.DropCap = moeDropMaxCtx
	}
	if v, ok := out["vision"].(map[string]any); ok && d.Vision {
		if dev, has := v["cuda_device"]; has {
			d.VisionGPU = gpuName(fmt.Sprint(dev))
		} else {
			d.VisionGPU = d.MainGPU
		}
	}
	return d
}

func moeFitFor(q moeQuant, env moeEnv, haveGB float64) moeFit {
	f := moeFit{Quant: q, Mmap: moeNeedsMmap(q, env.RAMGB)}
	if f.Mmap && moeDropFits(q, env) {
		f.Mmap, f.Drop = false, true
	}
	f.DiskGB = q.DownloadGB
	if f.Mmap || f.Drop {
		f.DiskGB += moeMmapExtraGB
	}
	f.DiskGB = max(f.DiskGB-haveGB, 10)
	vram := 0.0
	for _, g := range env.GPUs {
		if g.Index == env.Main || g.Index == env.Helper {
			vram += g.VRAMGB
		}
	}
	switch {
	case env.RAMGB+vram-12 < q.ArenaGB:
		f.Why = fmt.Sprintf("demande plus de mémoire : %.0f Go de RAM + VRAM, il en faut ~%.0f", env.RAMGB+vram, q.ArenaGB+12)
	case env.DiskFreeGB > 0 && env.DiskFreeGB < f.DiskGB+5:
		f.Why = fmt.Sprintf("pas assez d'espace disque : %.0f Go libres, il en faut ~%.0f", env.DiskFreeGB, f.DiskGB+5)
	default:
		f.OK = true
	}
	return f
}

func moeRecommend(family string, env moeEnv) string {
	var fam *moeFamily
	for i := range moeFamilies {
		if moeFamilies[i].ID == family {
			fam = &moeFamilies[i]
		}
	}
	if fam == nil {
		return ""
	}
	best := ""
	for _, id := range []string{"IQ3_XXS", "IQ2_XS", "Q2_0"} {
		if !moeHas(fam.Quants, id) {
			continue
		}
		if moeFitFor(moeQuants[id], env, moeHaveGB(family, id)).OK {
			best = id
			break
		}
	}
	if moeHas(fam.Quants, "IQ3_S") {
		q := moeQuants["IQ3_S"]
		if f := moeFitFor(q, env, moeHaveGB(family, "IQ3_S")); f.OK && !f.Mmap {
			best = "IQ3_S"
		}
	}
	return best
}

func moeHas(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

type moeInstallReq struct {
	Family      string `json:"family"`
	Quant       string `json:"quant"`
	Moteur      string `json:"moteur,omitempty"`
	Dossier     string `json:"dossier,omitempty"`
	Backend     string `json:"backend,omitempty"`
	Toolkit     string `json:"toolkit,omitempty"`
	Context     int    `json:"context,omitempty"`
	VRAMReserve *int   `json:"vram_reserve_mib,omitempty"`
	Vision      bool   `json:"vision,omitempty"`
	GGUFDir     string `json:"gguf_dir,omitempty"`
	MoteurSeul  bool   `json:"moteur_seul,omitempty"`
}

func moePresetName(family, quant string) string {
	label := "Classique"
	if family == "swift" {
		label = "Swift 1.5"
	}
	if family != "qwen" && family != "swift" && family != "" {
		label += " " + family
	}
	return "FLASH NEXT " + strings.ToUpper(label) + " " + quant
}

func moeFetch(asset string) (string, error) {
	want := moeAssetSHA[asset]
	dst := filepath.Join(moeDLDir(), asset)
	if got, err := sha256File(dst); err == nil && got == want {
		lcAppend(asset + " déjà téléchargé")
		return dst, nil
	}
	if err := os.MkdirAll(moeDLDir(), 0o755); err != nil {
		return "", err
	}
	lcPhase("téléchargement de " + asset + "…")
	tmp := dst + ".part"
	if err := downloadWithProgress(moeReleaseBase+asset, tmp, 0, lcAppend); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("téléchargement de %s : %w", asset, err)
	}
	got, err := sha256File(tmp)
	if err != nil {
		return "", err
	}
	if got != want {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%s : empreinte SHA-256 inattendue (fichier altéré ou incomplet)", asset)
	}
	return dst, os.Rename(tmp, dst)
}

func sha256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func moeRunInstall(req moeInstallReq) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		moeStrataInstall(req)
		return
	}
	env := moeDetect()
	if !env.Supported {
		lcFail(fmt.Errorf("%s", env.Reason))
		return
	}
	q, ok := moeQuants[req.Quant]
	if !ok {
		lcFail(fmt.Errorf("quant inconnu : %s", req.Quant))
		return
	}
	fit := moeFitFor(q, env, moeHaveGB(req.Family, q.ID))
	if !fit.OK {
		lcFail(fmt.Errorf("%s ne tient pas sur cette machine : %s", q.ID, fit.Why))
		return
	}

	src, err := moeFetch(moeSrcAsset)
	if err != nil {
		lcFail(err)
		return
	}
	if _, err := os.Stat(filepath.Join(moeSrcDir(), "setup.py")); err != nil {
		lcPhase("décompression du moteur…")
		if err := extractArchive(src, moeHome()); err != nil {
			lcFail(fmt.Errorf("décompression : %w", err))
			return
		}
	}
	if err := moePrepareEngine(); err != nil {
		lcFail(err)
		return
	}
	pre := filepath.Join(moeHome(), "prebuilt")

	lcPhase(fmt.Sprintf("installation de %s %s (téléchargement de ~%.0f Go)…", req.Family, q.ID, q.DownloadGB))
	setBuildSink(func(l string) { lcAppend(moeNeutral(l)) })
	defer setBuildSink(lcAppend)
	if err := moeRunInstaller(req.Family, q.ID, env, pre); err != nil {
		if buildWasCanceled() {
			lcFail(fmt.Errorf("installation annulée"))
		} else {
			lcFail(fmt.Errorf("l'installation a échoué : %w (voir le journal)", err))
		}
		return
	}
	cfgPath, err := moeFindConfig(q.ID)
	if err != nil {
		lcFail(err)
		return
	}

	name := moePresetName(req.Family, q.ID)
	preset := filepath.Join(presetsDir(), name+".env")
	body := strings.Join([]string{
		"# NAME=" + moeFamilyLabel(req.Family) + " " + q.ID,
		"ENGINE=moe",
		"MOE_CONFIG=" + cfgPath,
		"MOE_MAIN_GPU=" + strconv.Itoa(env.Main),
		"MOE_HELPER_GPU=" + strconv.Itoa(env.Helper),
		"MOE_VISION=1",
		"MOE_MMAP=" + map[bool]string{true: "1", false: "0"}[fit.Mmap],
		"MOE_DROP=" + map[bool]string{true: "1", false: "0"}[fit.Drop],
		"MOE_KV=fp16",
		"MOE_KV_RESIDENT=32768",
		"MOE_SPEC=3",
		"CTX=131072",
		"REASONING=off",
		"",
	}, "\n")
	if err := os.MkdirAll(presetsDir(), 0o755); err != nil {
		lcFail(err)
		return
	}
	if err := os.WriteFile(preset, []byte(body), 0o644); err != nil {
		lcFail(err)
		return
	}
	lcPhase("activation du modèle (premier chargement : quelques minutes)…")
	if err := SwitchToPreset(preset); err != nil {
		lcFail(fmt.Errorf("modèle installé mais bascule impossible : %w", err))
		return
	}
	lcDone(moeFamilyLabel(req.Family) + " " + q.ID + " installé")
}

var (
	reUpstreamName    = regexp.MustCompile(`(?i)strata`)
	reUpstreamVersion = regexp.MustCompile(`engine 0\.1\.[0-9.]*[0-9]`)
)

func moeNeutral(line string) string {
	line = reUpstreamVersion.ReplaceAllString(line, "Aidros MoE "+moeVersion)
	return reUpstreamName.ReplaceAllString(line, "moteur")
}

func moeFamilyLabel(id string) string {
	for _, f := range moeFamilies {
		if f.ID == id {
			if id == "qwen" {
				return "Qwen3.8 Flash Next"
			}
			return "Qwen3.8 Flash Next " + f.Label
		}
	}
	return id
}

func moeFindConfig(quant string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(moeSrcDir(), "strata-*.json"))
	q := strings.ToLower(quant)
	for _, m := range matches {
		if strings.Contains(strings.ToLower(filepath.Base(m)), q) && !strings.HasSuffix(m, "-ajean.json") {
			return m, nil
		}
	}
	return "", fmt.Errorf("l'installeur n'a pas laissé de configuration pour %s dans %s", quant, moeSrcDir())
}

var moeTuning = map[string]string{
	"--prefill":           "16384",
	"--short-read":        "150",
	"--prompt-cache-root": "256",
}

var moeEnvTuning = []string{"STRATA_PLE_BATCH=0", "STRATA_NO_LARGEPAGES=1"}

func setArg(args []string, flag, value string) []string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			args[i+1] = value
			return args
		}
	}
	return append(args, flag, value)
}

func dropFlag(args []string, flag string) []string {
	out := args[:0:0]
	for _, a := range args {
		if a != flag {
			out = append(out, a)
		}
	}
	return out
}

func dropFlagValue(args []string, flag string) []string {
	out := args[:0:0]
	for i := 0; i < len(args); i++ {
		if args[i] == flag {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func moeBuildConfig(base map[string]any, cfg map[string]string, apiKey string) (map[string]any, error) {
	raw, _ := json.Marshal(base)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	var args []string
	if list, ok := out["args"].([]any); ok {
		for _, a := range list {
			args = append(args, fmt.Sprint(a))
		}
	} else {
		return nil, fmt.Errorf("configuration du moteur sans « args »")
	}
	layers := moeLayerSplit(cfg)
	for flag, v := range moeTuning {
		if layers && flag == "--prefill" {
			continue
		}
		args = setArg(args, flag, v)
	}
	helper := strings.TrimSpace(cfg["MOE_HELPER_GPU"])
	hasHelper := moeHelperOn(cfg)
	if layers {
		main, _ := strconv.Atoi(strings.TrimSpace(cfg["MOE_MAIN_GPU"]))
		second, _ := strconv.Atoi(strings.TrimSpace(cfg["MOE_HELPER_GPU"]))
		out["gpu"] = []any{main, second}
		hasHelper = false
	}
	if hasHelper {
		args = setArg(args, "--expert-cache-device1", "auto")
		if !hasArg(args, "--remote-expert-opt") {
			args = append(args, "--remote-expert-opt")
		}
		delete(out, "gpu")
		args = dropFlagValue(args, "--vram-reserve-mib")
		if v, ok := out["vision"].(map[string]any); ok {
			if n, err := strconv.Atoi(helper); err == nil {
				v["cuda_device"] = n
			}
		}
	}
	if mib := moeDisplayReserve(cfg); mib > 0 {
		args = setArg(args, "--vram-reserve-mib", strconv.Itoa(mib))
	}
	env := map[string]any{}
	if e, ok := out["env"].(map[string]any); ok {
		env = e
	}
	if hasHelper && cfg["MOE_DROP"] == "1" && moeDropReady(args) {
		args = dropFlag(dropFlag(args, "--mmap-experts"), "--resident-experts")
		args = dropFlagValue(args, "--pcie-frac")
		delete(env, "STRATA_ARENA_MMAP")
		env["STRATA_REMOTE_DROP"] = "1"
		env["STRATA_STAGER_THREADS"] = "8"
		env["STRATA_STAGER_RING"] = "32"
		env["STRATA_REMOTE_DROP_RESERVE_MIB"] = "640"
	} else if cfg["MOE_MMAP"] == "1" || cfg["MOE_DROP"] == "1" || hasArg(args, "--mmap-experts") || hasArg(args, "--resident-experts") {
		args = dropFlag(dropFlag(args, "--mmap-experts"), "--resident-experts")
		args = setArg(args, "--pcie-frac", "0")
		env["STRATA_ARENA_MMAP"] = "1"
	}
	for _, kv := range moeEnvTuning {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	if hasHelper {
		env["STRATA_PREFILL_HELPER_SOURCE"] = "1"
		args = setArg(args, "--short-read", "48")
	}
	out["env"] = env
	if ctx := strings.TrimSpace(cfg["CTX"]); ctx != "" {
		if n, err := strconv.Atoi(ctx); err == nil && n > moeDropMaxCtx && env["STRATA_REMOTE_DROP"] == "1" {
			ctx = strconv.Itoa(moeDropMaxCtx)
		}
		args = setArg(args, "--max-context", ctx)
	}
	if kv := strings.TrimSpace(cfg["MOE_KV"]); kv != "" {
		args = setArg(args, "--kv", kv)
	}
	if sp := strings.TrimSpace(cfg["MOE_SPEC"]); sp != "" {
		args = setArg(args, "--spec", sp)
	}
	if kr := strings.TrimSpace(cfg["MOE_KV_RESIDENT"]); kr != "" {
		args = setArg(args, "--kv-resident", kr)
	}
	if cfg["MOE_VISION"] == "0" {
		args = dropFlag(args, "--vision")
		delete(out, "vision")
	}
	list := make([]any, len(args))
	for i, a := range args {
		list[i] = a
	}
	out["args"] = list
	out["port"], _ = strconv.Atoi(firstNonEmpty(cfg["PORT"], "8080"))
	out["host"] = firstNonEmpty(cfg["HOST"], "0.0.0.0")
	if apiKey != "" {
		out["api_key"] = apiKey
	}
	return out, nil
}

func moeDropReady(args []string) bool {
	pack := ""
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--pack" {
			pack = args[i+1]
		}
	}
	if pack == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(pack, "experts.bin")); err != nil {
		return false
	}
	return moeEngineInstalled() == moeEngineAssetName()
}

func moeEngineMarker() string {
	neuve := filepath.Join(moeEngineDir(), moteurInstalleMarqueur)
	if !isFile(neuve) {
		if avant := filepath.Join(moeEngineDir(), moteurInstalleMarqueurAvant); isFile(avant) {
			return avant
		}
	}
	return neuve
}

func moeEngineInstalled() string {
	b, _ := os.ReadFile(moeEngineMarker())
	return strings.TrimSpace(string(b))
}

func marqueurDejaLa(neuve, avant string) bool {
	if isFile(neuve) || isFile(avant) {
		return true
	}
	return false
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func moeHelperOn(cfg map[string]string) bool {
	h := strings.TrimSpace(cfg["MOE_HELPER_GPU"])
	return h != "" && h != "-1" && cfg["MOE_HELPER"] != "0"
}

func moeLayerSplit(cfg map[string]string) bool {
	return moeHelperOn(cfg) && cfg["MOE_SPLIT"] == "layers"
}

func moeCudaDevices(cfg map[string]string) string {
	main := strings.TrimSpace(cfg["MOE_MAIN_GPU"])
	if main == "" || main == "-1" {
		return ""
	}
	if moeHelperOn(cfg) {
		return main + "," + strings.TrimSpace(cfg["MOE_HELPER_GPU"])
	}
	return main
}

func moePreflight(cfg map[string]string) (string, map[string]any, error) {
	if isStrataMoe(cfg) {
		return moeStrataPreflight(cfg)
	}
	path := strings.TrimSpace(cfg["MOE_CONFIG"])
	if path == "" {
		return "", nil, fmt.Errorf("MOE_CONFIG non défini : réinstaller le modèle depuis la section Moteur")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("configuration du moteur introuvable : %s (réinstaller le modèle depuis la section Moteur)", path)
	}
	var base map[string]any
	if err := json.Unmarshal(raw, &base); err != nil {
		return "", nil, fmt.Errorf("configuration du moteur illisible (%s) : %w", path, err)
	}
	if py := moeVenvPython(filepath.Dir(path)); !isFile(py) {
		return "", nil, fmt.Errorf("environnement Python du moteur absent (%s) : réinstaller le modèle depuis la section Moteur", py)
	}
	return path, base, nil
}

func serveMoe(cfg map[string]string) error {
	if isStrataMoe(cfg) {
		return serveStrataMoe(cfg)
	}
	if err := moeMigrate(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[aidros serve] passage à Aidros MoE %s impossible (%v) : la version installée reste utilisée\n", moeVersion, err)
	}
	path, base, err := moePreflight(cfg)
	if err != nil {
		return err
	}
	if err := moeEnsureEngine(); err != nil {
		fmt.Fprintf(os.Stderr, "[aidros serve] moteur %s non installé (%v) : l'ancien reste en place\n", moeEngineAsset, err)
	}
	final, err := moeBuildConfig(base, cfg, readAPIKey())
	if err != nil {
		return err
	}
	srcDir := filepath.Dir(path)
	py := moeVenvPython(srcDir)
	tag := moeConfigTag(path)
	final["log"] = filepath.Join(moeHome(), aidrosMoeConfigPref+tag+".log")
	if exe, ok := final["exe"].(string); ok {
		final["exe"] = moeAlias(exe, aidrosAliasMoteur)
		moeAlias(filepath.Join(filepath.Dir(exe), "BUILD.json"), "BUILD.json")
	}
	_ = os.Remove(strings.TrimSuffix(path, ".json") + "-ajean.json")
	if v, ok := final["vision"].(map[string]any); ok {
		if exe, ok := v["exe"].(string); ok {
			v["exe"] = moeAlias(exe, aidrosAliasVision)
		}
	}
	out := filepath.Join(moeHome(), aidrosMoeConfigPref+tag+".json")
	data, _ := json.MarshalIndent(final, "", " ")
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	prog, largs, err := moeWriteLauncher(srcDir, py)
	if err != nil {
		return err
	}
	_ = os.Setenv("CUDA_DEVICE_ORDER", "PCI_BUS_ID")
	if dev := moeCudaDevices(cfg); dev != "" {
		_ = os.Setenv("CUDA_VISIBLE_DEVICES", dev)
	}
	port := fmt.Sprint(final["port"])
	if err := waitPortFree(fmt.Sprint(final["host"]), port, 5e9); err != nil {
		return err
	}
	largs = append(largs, "--config", out, "--port", port)
	full := append([]string{prog}, largs...)
	_ = os.Chdir(srcDir)
	fmt.Fprintf(os.Stderr, "[aidros serve] Aidros MoE %s  config=%s  port=%s  gpu=%s\n", moeVersion, filepath.Base(out), port, os.Getenv("CUDA_VISIBLE_DEVICES"))
	_ = putBytes(bkState, engineCmdlineKey, []byte(engineCmdline(full)))
	return execServer(prog, full)
}

func moeMigrate(cfg map[string]string) error {
	old := strings.TrimSpace(cfg["MOE_CONFIG"])
	oldDir := filepath.Dir(old)
	newDir := moeSrcDir()
	if old == "" || oldDir == newDir || filepath.Dir(oldDir) != moeHome() || !strings.HasPrefix(filepath.Base(oldDir), moeSrcDirNom) {
		return nil
	}
	newPath := filepath.Join(newDir, filepath.Base(old))
	if !isFile(newPath) {
		raw, err := os.ReadFile(old)
		if err != nil {
			return err
		}
		if !isFile(filepath.Join(newDir, "setup.py")) {
			src, err := moeFetch(moeSrcAsset)
			if err != nil {
				return err
			}
			if err := extractArchive(src, moeHome()); err != nil {
				return fmt.Errorf("décompression : %w", err)
			}
		}
		venv := filepath.Join(newDir, ".venv")
		if _, err := os.Lstat(venv); err != nil {
			a, _ := os.ReadFile(filepath.Join(oldDir, "requirements.txt"))
			b, _ := os.ReadFile(filepath.Join(newDir, "requirements.txt"))
			if len(a) == 0 || string(a) != string(b) || !isFile(moeVenvPython(oldDir)) {
				return fmt.Errorf("dépendances Python changées : réinstaller le modèle depuis la section Moteur")
			}
			if err := os.Symlink(filepath.Join(oldDir, ".venv"), venv); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Join(newDir, "engine-cuda12"), 0o755); err != nil {
			return err
		}
		if err := moeEnsureEngine(); err != nil {
			return err
		}
		body := strings.ReplaceAll(string(raw), oldDir+string(os.PathSeparator), newDir+string(os.PathSeparator))
		if err := os.WriteFile(newPath+".new", []byte(body), 0o644); err != nil {
			return err
		}
		if err := os.Rename(newPath+".new", newPath); err != nil {
			return err
		}
	}
	if list, _ := filepath.Glob(filepath.Join(presetsDir(), "*.env")); len(list) > 0 {
		for _, p := range list {
			b, err := os.ReadFile(p)
			if err != nil || !strings.Contains(string(b), "MOE_CONFIG="+old+"\n") {
				continue
			}
			_ = os.WriteFile(p, []byte(strings.ReplaceAll(string(b), "MOE_CONFIG="+old+"\n", "MOE_CONFIG="+newPath+"\n")), 0o644)
		}
	}
	if err := SetConfigKey("MOE_CONFIG", newPath); err != nil {
		return err
	}
	cfg["MOE_CONFIG"] = newPath
	fmt.Fprintf(os.Stderr, "[aidros serve] Aidros MoE %s : installation reprise depuis %s\n", moeVersion, filepath.Base(oldDir))
	return nil
}

func moeConfigTag(path string) string {
	b := strings.TrimSuffix(filepath.Base(path), ".json")
	if i := strings.Index(b, "-"); i >= 0 {
		b = b[i+1:]
	}
	return b
}

//lint:ignore U1000 sa logique est vivante, son appel ne l'est plus : backend_moe.go:509 (d.Vision = pc["MOE_VISION"] != "0") et backend_moe.go:1019 lisent la même clé avec la même condition. La fonction lit sa PROPRE config via ReadConfig() : elle ne peut pas servir un preset autre que celui du processus, ce que le panneau Appareil fait depuis.
func moeVisionActive() bool {
	cfg := ReadConfig()
	return isMoeConfig(cfg) && cfg["MOE_VISION"] != "0"
}

func handleMoe(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		handleStrataMoe(w, r)
		return
	}
	env := moeDetect()
	type famView struct {
		moeFamily
		Fits      []moeFit `json:"fits"`
		Recommend string   `json:"recommend"`
	}
	fams := []famView{}
	for _, f := range moeFamilies {
		v := famView{moeFamily: f, Recommend: moeRecommend(f.ID, env)}
		for _, id := range f.Quants {
			v.Fits = append(v.Fits, moeFitFor(moeQuants[id], env, moeHaveGB(f.ID, id)))
		}
		fams = append(fams, v)
	}
	installed := []string{}
	active := map[string]bool{}
	if list, err := ListPresets(); err == nil {
		for _, p := range list {
			if b, err := os.ReadFile(filepath.Join(presetsDir(), p.ID+".env")); err == nil && isMoeConfig(parseEnv(string(b))) {
				installed = append(installed, p.ID)
				active[p.ID] = p.Active
			}
		}
	}
	for i := range fams {
		for j := range fams[i].Fits {
			id := moePresetName(fams[i].ID, fams[i].Fits[j].Quant.ID)
			if a, ok := active[id]; ok {
				fams[i].Fits[j].Preset, fams[i].Fits[j].Active = id, a
				fams[i].Fits[j].Details = moeDetailsFor(id, env)
			}
		}
	}
	sendJSON(w, 200, map[string]any{
		"version": moeVersion, "env": env, "families": fams, "installed": installed,
	})
}

type moeSettingsReq struct {
	Preset      string `json:"preset"`
	Ctx         int    `json:"ctx"`
	KV          string `json:"kv"`
	Spec        int    `json:"spec"`
	Vision      bool   `json:"vision"`
	Helper      bool   `json:"helper"`
	Split       string `json:"split"`
	VRAMReserve *int   `json:"vram_reserve_mib,omitempty"`
	Reserve     *int   `json:"reserve_mib"`
}

const moeMaxReserveMiB = 8192

//lint:ignore U1000 le garde est appliqué AILLEURS, plus en amont : backend_moe.go:1003-1004 ramène déjà ctx à moeDropMaxCtx quand STRATA_REMOTE_DROP=1, avant que la jauge ne voie la valeur. La jauge et le compactage (le but du correctif dc351f3 du 17/10) lisent donc la limite appliquée : la fonction reste exacte, mais personne ne l'appelle plus.
func moeEffectiveCtx(cfg map[string]string, ctx int) int {
	if isMoeConfig(cfg) && cfg["MOE_DROP"] == "1" && moeHelperOn(cfg) && !moeLayerSplit(cfg) && ctx > moeDropMaxCtx {
		return moeDropMaxCtx
	}
	return ctx
}

func moeDisplayReserve(cfg map[string]string) int {
	n, err := strconv.Atoi(strings.TrimSpace(cfg["MOE_VRAM_RESERVE"]))
	if err != nil || n <= 0 {
		return 0
	}
	return min(n, moeMaxReserveMiB)
}

const moeMaxCtx = 262144

func moeApplySettings(content string, r moeSettingsReq) (string, error) {
	if isStrataMoe(parseEnv(content)) {
		return moeStrataSettings(content, r)
	}
	switch {
	case r.Ctx < 32768 || r.Ctx > moeMaxCtx || r.Ctx%4096 != 0:
		return "", fmt.Errorf("contexte hors limites : %d", r.Ctx)
	case r.KV != "fp16" && r.KV != "int8":
		return "", fmt.Errorf("cache KV inconnu : %s", r.KV)
	case r.Spec < 2 || r.Spec > 4:
		return "", fmt.Errorf("MTP hors limites : %d", r.Spec)
	case r.Split != "" && r.Split != "helper" && r.Split != "layers":
		return "", fmt.Errorf("répartition inconnue : %s", r.Split)
	case r.Reserve != nil && (*r.Reserve < 0 || *r.Reserve > moeMaxReserveMiB):
		return "", fmt.Errorf("réserve de VRAM hors limites : %d Mio", *r.Reserve)
	}
	if parseEnv(content)["MOE_DROP"] == "1" && r.Helper && r.Split != "layers" && r.Ctx > moeDropMaxCtx {
		r.Ctx = moeDropMaxCtx
	}
	set := map[string]string{
		"CTX": strconv.Itoa(r.Ctx), "MOE_KV": r.KV, "MOE_SPEC": strconv.Itoa(r.Spec),
		"MOE_VISION": map[bool]string{true: "1", false: "0"}[r.Vision],
		"MOE_HELPER": map[bool]string{true: "1", false: "0"}[r.Helper],
	}
	if r.Split != "" {
		set["MOE_SPLIT"] = map[bool]string{true: "layers", false: ""}[r.Split == "layers"]
	}
	if r.Reserve != nil {
		set["MOE_VRAM_RESERVE"] = ""
		if *r.Reserve > 0 {
			set["MOE_VRAM_RESERVE"] = strconv.Itoa(*r.Reserve)
		}
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		k, _, _ := strings.Cut(strings.TrimSpace(l), "=")
		if _, ok := set[k]; ok {
			continue
		}
		lines = append(lines, l)
	}
	for _, k := range []string{"CTX", "MOE_KV", "MOE_SPEC", "MOE_VISION", "MOE_HELPER", "MOE_SPLIT", "MOE_VRAM_RESERVE"} {
		if v, ok := set[k]; ok && v != "" {
			lines = append(lines, k+"="+v)
		}
	}
	return strings.Join(lines, "\n") + "\n", nil
}

func moeSetEffort(content, eff string) string {
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		if k, _, _ := strings.Cut(strings.TrimSpace(l), "="); k == "REASONING_EFFORT" {
			continue
		}
		lines = append(lines, l)
	}
	if eff != "" {
		lines = append(lines, "REASONING_EFFORT="+eff)
	}
	return strings.Join(lines, "\n") + "\n"
}

func moePersistEffort(eff string) {
	if !isMoeConfig(ReadConfig()) {
		return
	}
	id := getStr(bkState, "active_preset")
	if id == "" || strings.ContainsAny(id, "/\\") {
		return
	}
	path := filepath.Join(presetsDir(), id+".env")
	b, err := os.ReadFile(path)
	if err != nil || !isMoeConfig(parseEnv(string(b))) {
		return
	}
	_ = os.WriteFile(path, []byte(moeSetEffort(string(b), eff)), 0o644)
}

func handleMoeSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendJSON(w, 405, map[string]any{"ok": false, "error": "POST attendu"})
		return
	}
	var req moeSettingsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if strings.ContainsAny(req.Preset, "/\\") || req.Preset == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "preset invalide"})
		return
	}
	path := filepath.Join(presetsDir(), req.Preset+".env")
	b, err := os.ReadFile(path)
	if err != nil || !isMoeConfig(parseEnv(string(b))) {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "modèle introuvable"})
		return
	}
	next, err := moeApplySettings(string(b), req)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	restarted := false
	if list, err := ListPresets(); err == nil {
		for _, p := range list {
			if p.ID == req.Preset && p.Active {
				if err := SwitchToPreset(path); err != nil {
					sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
					return
				}
				restarted = true
			}
		}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "restarted": restarted})
}

func moeInstalleCeChoix(req moeInstallReq) bool {
	if moeKnowsChoice(req.Family, req.Quant) {
		return true
	}
	if leFeedNommeLeMoteurDemande(req) {
		return true
	}
	backend := req.Backend
	if backend == "" {
		backend = "hip"
	}
	cat, err := strataCatalogueDuMoteurDans(req.Moteur, backend, req.Dossier)
	if err != nil {
		return false
	}
	s := strataSize(cat, req.Family, req.Quant)
	return s != nil && !s.Experimental
}

func handleMoeInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendJSON(w, 405, map[string]any{"ok": false, "error": "POST attendu"})
		return
	}
	var req moeInstallReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if !moeInstalleCeChoix(req) {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "version ou quant inconnu"})
		return
	}
	if err := startLcJob("moe", func() { moeRunInstall(req) }); err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}
