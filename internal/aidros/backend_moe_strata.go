package aidros

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//lint:ignore U1000 mémoire du millésime du paquet, côté Go. Ce que l'installeur lit est le JSON déplié à côté (moe_windows_manifest.json porte "version": "0.2.34" et le commit "eb6613fa…", mesuré) ; cette constante est le jumeau lisible par un humain, plus rien ne la lit.
const strataSourceVersion = "0.2.34"

const strataVersion = "0.1.84"

//lint:ignore U1000 mémoire du millésime du paquet Control : l'installeur lit la sienne dans moe_windows_manifest.json (engine_version), et le préflight compare BUILD.json à strataVersion seule (L178-181). La constante documente, elle n'est plus lue.
const strataControlVersion = "0.1.84"

//lint:ignore U1000 même raison que strataSourceVersion : le commit réellement téléchargé est celui du manifeste JSON (moe_windows_manifest.json:3, :8, :11, mesuré), la constante Go est là pour qu'un humain sache sur quel arbre l'installeur déplie.
const strataSourceCommit = "eb6613fa60b2cf8ce565bd240950988ff67baf22"

const (
	strataEcritJeton = "${AIDROS_HOME}/"
	strataLitJeton   = "${AJEAN_HOME}/"
	strataPathToken  = strataLitJeton
)

//go:embed moe_portable_install.ps1
var strataInstallScript []byte

const nomWrapperSetup = "aidros_setup.py"
const nomWrapperSetupAvant = "ajean_setup.py"

//go:embed moe_portable_setup.py
var strataSetupWrapper []byte

//go:embed moe_windows_manifest.json
var strataWindowsManifest []byte

func isStrataMoe(c map[string]string) bool {
	return isMoeConfig(c) && c["MOE_RUNTIME"] == "strata-windows"
}
func strataDossierDuMoteur(mill, backend, toolkit string) string {
	if backend == "cuda" {
		backend += toolkit
	}
	return filepath.Join(moeHome(), "strata-"+mill+"-"+backend)
}
func strataSourceDir(backend, toolkit string) string {
	return strataDossierDuMoteur(moteurDuPoste(), backend, toolkit)
}

func strataDossierInstalle(manifeste []byte, backend, toolkit string) string {
	mill := strings.TrimSpace(moteurDuManifeste(manifeste))
	if mill == "" {
		mill = moteurRepliMuet()
	}
	return strataDossierDuMoteur(mill, backend, toolkit)
}

const strataReferenceComposant = "component:"

const strataResoutExePython = "import json,sys\n" +
	"from strata_control import engine_component as ec\n" +
	"cfg=json.load(open(sys.argv[1],encoding='utf-8'))\n" +
	"e=cfg.get('exe')\n" +
	"try:\n" +
	"    r=ec.expand(e,cfg,full=False) if ec.is_reference(e) else (e or '')\n" +
	"except Exception as x:\n" +
	"    sys.stderr.write('%s: %s\\n' % (type(x).__name__,x)); raise SystemExit(3)\n" +
	"print(r)\n"

var (
	strataExeMu    sync.Mutex
	strataExeAt    time.Time
	strataExeKey   string
	strataExeValue string
	strataExeErr   error
)

func strataResoutExeDuMoteur(configPath string) (string, error) {
	strataExeMu.Lock()
	defer strataExeMu.Unlock()
	if strataExeKey == configPath && time.Since(strataExeAt) < strataCatalogueTTL {
		return strataExeValue, strataExeErr
	}
	if strataExeKey != configPath {
		strataExeValue, strataExeErr = "", nil
	}
	chemin, err := demanderExeDuComposant(configPath)
	strataExeAt, strataExeKey, strataExeValue, strataExeErr = time.Now(), configPath, chemin, err
	return chemin, err
}

func demanderExeDuComposant(configPath string) (string, error) {
	src := filepath.Dir(configPath)
	py := filepath.Join(src, "python", "python.exe")
	if !strataFileExists(py) {
		return "", fmt.Errorf("le python du moteur est absent (%s)", py)
	}
	ctx, cancel := context.WithTimeout(context.Background(), strataCatalogueTimeout)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, py, "-E", "-c", strataResoutExePython, configPath))
	cmd.Dir = src
	cmd.Env = upsertEnv(os.Environ(), "STRATA_NO_ACQUIRE=1")
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		avis := strings.TrimSpace(errOut.String())
		if avis == "" {
			avis = err.Error()
		}
		return "", fmt.Errorf("le moteur ne sait pas résoudre son composant : %s", avis)
	}
	return strings.TrimSpace(out.String()), nil
}
func strataPath(p string) string {
	if p != "" && !filepath.IsAbs(p) {
		return filepath.Join(AidrosHome(), p)
	}
	return p
}
func versionDuDossierMoteur(src string) string {
	if src == "" {
		return ""
	}
	meta, err := strataReadConfig(filepath.Join(strataPath(src), "engine", "BUILD.json"))
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(fmt.Sprint(meta["version"]))
	if v == "" || v == "<nil>" {
		return ""
	}
	return v
}

func versionMoteurStrata(c map[string]string, secours string) string {
	if v := versionDuDossierMoteur(c["MOE_SOURCE"]); v != "" {
		return v
	}
	return secours
}

func versionMoteurServi(presets map[string]map[string]string, active map[string]bool) string {
	for id, c := range presets {
		if !active[id] {
			continue
		}
		if v := versionDuDossierMoteur(c["MOE_SOURCE"]); v != "" {
			return v
		}
	}
	return ""
}

func versionMoteurChoisi(moteur string, poses []moteurStrataPose, servie, secours string) string {
	for _, m := range poses {
		if m.Mill == moteur {
			return moteur
		}
	}
	if servie != "" {
		return servie
	}
	return secours
}

func moteurRepliMuet() string {
	if v := moteurDuManifesteEmbarque(); v != "" {
		return v
	}
	return strataVersion
}

func moteurServiDesPresets() string {
	list, _ := ListPresets()
	presets := map[string]map[string]string{}
	active := map[string]bool{}
	for _, p := range list {
		raw, err := ReadPreset(p.ID)
		if err != nil {
			continue
		}
		c := parseEnv(raw)
		if !isStrataMoe(c) {
			continue
		}
		presets[p.ID] = c
		active[p.ID] = p.Active
	}
	return versionMoteurServi(presets, active)
}

func moteurPoséLePlusRécentDe(poses []moteurStrataPose) string {
	for _, m := range poses {
		if m.Complet {
			return m.Mill
		}
	}
	return ""
}

func moteurPoséLePlusRécent() string {
	return moteurPoséLePlusRécentDe(moteursStrataPoses())
}

func moteurDuPoste() string {
	if v := moteurServiDesPresets(); v != "" {
		return v
	}
	if v := moteurPoséLePlusRécent(); v != "" {
		return v
	}
	return moteurRepliMuet()
}

func moteurDossierDuComposant(mill, backend, dossier string) string {
	var candidats []string
	if mill != "" {
		candidats = append(candidats, strataDossierDuMoteur(mill, backend, "13"))
	}
	if dossier != "" {
		candidats = append(candidats, filepath.Join(moeHome(), dossier))
	}
	for _, chemin := range candidats {
		if info, err := os.Stat(chemin); err == nil && info.IsDir() {
			return chemin
		}
	}
	return ""
}

func moteurComposantInstallé(dossier string) bool {
	if dossier == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dossier, "strata_control", "engine_component.py"))
	return err == nil && info.Mode().IsRegular()
}

func avisComposantDuMoteur(backend, dossier string) string {
	dossierDuComposant := moteurDossierDuComposant(moteurDuPoste(), backend, dossier)
	if dossierDuComposant == "" || moteurComposantInstallé(dossierDuComposant) {
		return ""
	}
	return fmt.Sprintf("le moteur %s est posé sans son composant strata_control : Strata installe son moteur dans ses propres composants, le contrôle du fabricant ne le reconnaît pas",
		moteurDuPoste())
}

func strataPresetName(family, quant, backend string) string {
	return moePresetName(family, quant) + " · " + strings.ToUpper(backend)
}

func strataPortableJSON(value any, encode bool) (any, error) {
	switch v := value.(type) {
	case map[string]any:
		next := make(map[string]any, len(v))
		for k, x := range v {
			y, err := strataPortableJSON(x, encode)
			if err != nil {
				return nil, err
			}
			next[k] = y
		}
		return next, nil
	case []any:
		next := make([]any, len(v))
		for i, x := range v {
			y, err := strataPortableJSON(x, encode)
			if err != nil {
				return nil, err
			}
			next[i] = y
		}
		return next, nil
	case string:
		if encode && filepath.IsAbs(v) {
			if err := parallelWritablePath(v); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(AidrosHome(), v)
			if err != nil {
				return nil, err
			}
			return strataEcritJeton + filepath.ToSlash(rel), nil
		}
		if !encode && (strings.HasPrefix(v, strataLitJeton) || strings.HasPrefix(v, strataEcritJeton)) {
			jeton := strataLitJeton
			if strings.HasPrefix(v, strataEcritJeton) {
				jeton = strataEcritJeton
			}
			p := filepath.Join(AidrosHome(), filepath.FromSlash(strings.TrimPrefix(v, jeton)))
			if err := parallelWritablePath(p); err != nil {
				return nil, err
			}
			return p, nil
		}
	}
	return value, nil
}

func strataReadConfig(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out map[string]any
	err = json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&out)
	return out, err
}
func strataWriteJSON(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".aidros-new"
	if err = os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func moeStrataPreflight(c map[string]string) (string, map[string]any, error) {
	if c["MOE_BACKEND"] != "hip" && c["MOE_BACKEND"] != "cuda" {
		return "", nil, errors.New("backend MoE invalide")
	}
	path, src, py := strataPath(c["MOE_CONFIG"]), strataPath(c["MOE_SOURCE"]), strataPath(c["MOE_PYTHON"])
	for _, p := range []string{path, src, py} {
		if p == "" {
			return "", nil, errors.New("installation MoE incomplète")
		}
		if err := parallelWritablePath(p); err != nil {
			return "", nil, err
		}
	}
	if !isFile(py) || !isFile(filepath.Join(src, "serve", "server.py")) {
		return "", nil, errors.New("Python ou serveur MoE absent : reprendre l’installation depuis Moteur")
	}
	base, err := strataReadConfig(path)
	if err != nil {
		return "", nil, err
	}
	value, err := strataPortableJSON(base, false)
	if err != nil {
		return "", nil, err
	}
	base = value.(map[string]any)
	exe, _ := base["exe"].(string)
	resolu := false
	if strings.HasPrefix(exe, strataReferenceComposant) {
		chemin, err := strataResoutExeDuMoteur(path)
		if err != nil {
			return "", nil, err
		}
		exe, resolu = chemin, true
	}
	if !isFile(exe) {
		return "", nil, fmt.Errorf("moteur MoE absent : %s", exe)
	}
	if !resolu {
		if err := parallelWritablePath(exe); err != nil {
			return "", nil, err
		}
	}
	meta, err := strataReadConfig(filepath.Join(filepath.Dir(exe), "BUILD.json"))
	if err != nil {
		return "", nil, errors.New("le moteur MoE ne déclare pas sa version dans engine/BUILD.json : reprendre son installation")
	}
	if c["MOE_BACKEND"] == "hip" && meta["backend"] != "hip" {
		return "", nil, errors.New("le preset HIP ne référence pas un moteur HIP")
	}
	toolkit := fmt.Sprint(meta["toolkit"])
	if toolkit == "<nil>" {
		toolkit = strings.Split(fmt.Sprint(meta["cuda"]), ".")[0]
	}
	if c["MOE_BACKEND"] == "cuda" && (meta["backend"] == "hip" || toolkit != c["MOE_TOOLKIT"]) {
		return "", nil, errors.New("le paquet CUDA ne correspond pas au preset")
	}
	if c["MOE_VISION"] == "1" {
		vision, ok := base["vision"].(map[string]any)
		if !ok || !isFile(fmt.Sprint(vision["exe"])) || !isFile(fmt.Sprint(vision["mmproj"])) {
			return "", nil, errors.New("encodeur vision absent ; préparer le modèle avec la vision avant de l’activer")
		}
	}
	return path, base, nil
}

func strataCleDeReglage(k string) bool {
	reste, ok := strings.CutPrefix(k, "STRATA_")
	if !ok || reste == "" {
		return false
	}
	for _, r := range reste {
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func strataAppliquerEnvDuPreset(out map[string]any, c map[string]string) {
	env, _ := out["env"].(map[string]any)
	for k, v := range c {
		if !strataCleDeReglage(k) {
			continue
		}
		if env == nil {
			env = map[string]any{}
			out["env"] = env
		}
		env[k] = v
	}
}

func moeStrataBuildConfig(base map[string]any, c map[string]string, key string) (map[string]any, error) {
	b, err := json.Marshal(base)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err = json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	list, ok := out["args"].([]any)
	if !ok {
		return nil, errors.New("configuration MoE sans arguments")
	}
	args := make([]string, len(list))
	for i, a := range list {
		args[i] = fmt.Sprint(a)
	}
	for flag, k := range map[string]string{"--max-context": "CTX", "--kv": "MOE_KV", "--spec": "MOE_SPEC", "--vram-reserve-mib": "MOE_VRAM_RESERVE"} {
		if s := c[k]; s != "" {
			args = setArg(args, flag, s)
		}
	}
	strataAppliquerEnvDuPreset(out, c)
	applied := map[string]string{}
	if s := c["MOE_VRAM_RESERVE"]; s != "" {
		applied["--vram-reserve-mib"] = s
	}
	if c["MOE_VISION"] != "1" {
		delete(out, "vision")
		args = dropFlag(args, "--vision")
		applied["--vision"] = ""
	}
	list = make([]any, len(args))
	for i, a := range args {
		list[i] = a
	}
	out["args"] = list
	strataSyncUserFlags(out, applied)
	out["host"] = firstNonEmpty(c["HOST"], "127.0.0.1")
	port := firstNonEmpty(c["PORT"], "8080")
	if parallelBuild() {
		port = parallelEnginePort()
	}
	out["port"], _ = strconv.Atoi(port)
	if key != "" {
		out["api_key"] = key
	} else {
		delete(out, "api_key")
	}
	out["log"] = cheminDuJournalDuMoteur(c["MOE_BACKEND"])
	delete(out, "mcp_servers")
	delete(out, "images")
	return out, nil
}

func strataAsStrings(list any) []string {
	switch v := list.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return nil
}

func strataArgGroups(list any) [][]string {
	var out [][]string
	for _, a := range strataAsStrings(list) {
		if strings.HasPrefix(a, "--") || len(out) == 0 {
			out = append(out, []string{a})
		} else {
			out[len(out)-1] = append(out[len(out)-1], a)
		}
	}
	return out
}

func strataSyncUserFlags(out map[string]any, applied map[string]string) {
	if len(applied) == 0 {
		return
	}

	groups := strataArgGroups(out["user_args"])
	if len(groups) > 0 {
		kept := make([][]string, 0, len(groups))
		for _, g := range groups {
			if _, ok := applied[g[0]]; ok {
				continue
			}
			kept = append(kept, g)
		}
		flags := make([]string, 0, len(applied))
		for flag := range applied {
			flags = append(flags, flag)
		}
		sort.Strings(flags)
		for _, flag := range flags {
			if v := applied[flag]; v != "" {
				kept = append(kept, []string{flag, v})
			}
		}
		if len(kept) == 0 {
			delete(out, "user_args")
		} else {
			flat := make([]any, 0, len(kept))
			for _, g := range kept {
				for _, t := range g {
					flat = append(flat, t)
				}
			}
			out["user_args"] = flat
		}
	}

	if args, ok := out["args"].([]any); ok {
		if _, existed := out["args_written"]; existed {
			copie := make([]any, len(args))
			copy(copie, args)
			out["args_written"] = copie
		}
	}
}

func strataMillésimeDuMoteur(c map[string]string) (millésime, avis string) {
	if !isStrataMoe(c) {
		return "", ""
	}
	path := strataPath(c["MOE_CONFIG"])
	if path == "" {
		return "", "MOE_CONFIG non défini"
	}
	base, err := strataReadConfig(path)
	if err != nil {
		return "", "configuration du moteur introuvable"
	}
	decoded, err := strataPortableJSON(base, false)
	if err != nil {
		return "", "configuration du moteur illisible"
	}
	base, _ = decoded.(map[string]any)
	exe, _ := base["exe"].(string)
	if strings.HasPrefix(exe, strataReferenceComposant) {
		chemin, err := strataResoutExeDuMoteur(path)
		if err != nil {
			return "", err.Error()
		}
		exe = chemin
	}
	if exe == "" || !isFile(strataPath(exe)) {
		return "", "moteur MoE absent du disque"
	}
	meta, err := strataReadConfig(filepath.Join(filepath.Dir(strataPath(exe)), "BUILD.json"))
	if err != nil {
		return "", "BUILD.json absent à côté du moteur"
	}
	v := fmt.Sprint(meta["version"])
	if v == "" || v == "<nil>" {
		return "", "BUILD.json sans version"
	}
	return v, ""
}

func strataMillésimePreset(c map[string]string) (millésime string, ok bool, avis string) {
	if !isStrataMoe(c) {
		return "", false, ""
	}
	demande := moeMillésimeDe(c)
	pose, avis := strataMillésimeDuMoteur(c)
	if avis != "" {
		return pose, false, avis
	}
	if demande == "" {
		return pose, false, "le preset ne nomme pas son moteur"
	}
	if demande != pose {
		return pose, false, fmt.Sprintf("le preset demande %s, le moteur posé est %s", demande, pose)
	}
	return pose, true, ""
}

func serveStrataMoe(c map[string]string) error {
	_, base, err := moeStrataPreflight(c)
	if err != nil {
		return err
	}
	final, err := moeStrataBuildConfig(base, c, readAPIKey())
	if err != nil {
		return err
	}
	run := filepath.Join(moeHome(), "run", "strata-"+c["MOE_BACKEND"]+".json")
	if err = strataWriteJSON(run, final); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(moeHome(), "logs"), 0o700); err != nil {
		return err
	}
	if err = os.Chdir(strataPath(c["MOE_SOURCE"])); err != nil {
		return err
	}
	_ = os.Unsetenv("CUDA_VISIBLE_DEVICES")
	_ = os.Unsetenv("HIP_VISIBLE_DEVICES")
	py := strataPath(c["MOE_PYTHON"])
	args := []string{py, "-u", "-m", "serve.server", "--engine", "strata", "--config", run, "--host", fmt.Sprint(final["host"]), "--port", fmt.Sprint(final["port"])}
	_ = putBytes(bkState, engineCmdlineKey, []byte(engineCmdline(args)))
	fmt.Fprintf(os.Stderr, "[aidros serve] Strata %s · %s · port %v\n", versionMoteurStrata(c, moteurRepliMuet()), c["MOE_BACKEND"], final["port"])
	return execServer(py, args)
}

const (
	strataRepliContexte   = 86016
	strataRepliReserveMiB = 4096
)

func reglageDuPreset(preset map[string]string, cle string) int {
	n, err := strconv.Atoi(strings.TrimSpace(preset[cle]))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func presetsDeMoteur(presets map[string]map[string]string, ids []string, dossier string) []map[string]string {
	var out []map[string]string
	dossier = strings.ToLower(strings.TrimSpace(dossier))
	if dossier == "" {
		return out
	}
	for _, id := range ids {
		c := presets[id]
		if c == nil {
			continue
		}
		for _, cle := range []string{"MOE_SOURCE", "MOE_CONFIG", "MOE_PYTHON"} {
			if strings.Contains(strings.ToLower(strataPath(c[cle])), dossier) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func contexteDuMoteurStrata(cat *strataCatalogue, siens []map[string]string) (int, string) {
	if cat != nil && cat.Recommendation != nil && cat.Recommendation.Context > 0 {
		return cat.Recommendation.Context, "catalogue du moteur"
	}
	for _, c := range siens {
		if n := reglageDuPreset(c, "CTX"); n > 0 {
			return n, "preset de ce moteur"
		}
	}
	return 0, ""
}

func reserveDesPresets(presets map[string]map[string]string, ids []string, siens []map[string]string) (int, string) {
	for _, c := range siens {
		if n := reglageDuPreset(c, "MOE_VRAM_RESERVE"); n > 0 {
			return n, "preset de ce moteur"
		}
	}
	for _, id := range ids {
		if c := presets[id]; c != nil {
			if n := reglageDuPreset(c, "MOE_VRAM_RESERVE"); n > 0 {
				return n, "reserve des presets Strata du poste"
			}
		}
	}
	return 0, ""
}

func presetsDuMoteurInstalle(moteur, backend, dossier string) []map[string]string {
	liste, err := ListPresets()
	if err != nil {
		return nil
	}
	par := map[string]map[string]string{}
	var ids []string
	for _, p := range liste {
		brut, err := ReadPreset(p.ID)
		if err != nil {
			continue
		}
		if c := parseEnv(brut); isStrataMoe(c) {
			par[p.ID] = c
			ids = append(ids, p.ID)
		}
	}
	cible := ""
	if pose, ok := moteurStrataTrouve(moteur, backend, dossier); ok {
		cible = pose.Dossier
	}
	return presetsDeMoteur(par, ids, cible)
}

func contexteProposePourInstall(cat *strataCatalogue, siens []map[string]string) (int, string) {
	if n, src := contexteDuMoteurStrata(cat, siens); n > 0 && n >= 32768 && n <= moeMaxCtx && n%4096 == 0 {
		return n, src
	}
	return strataRepliContexte, "valeur de repli de l'application"
}

func reserveProposeePourInstall(siens []map[string]string) (int, string) {
	for _, c := range siens {
		if n := reglageDuPreset(c, "MOE_VRAM_RESERVE"); n > 0 {
			return n, "preset de ce moteur"
		}
	}
	return strataRepliReserveMiB, "valeur de repli de l'application"
}

func normalizeStrataInstall(r moeInstallReq) (moeInstallReq, error) {
	if r.Backend == "" {
		r.Backend = "hip"
	}
	if r.Backend != "hip" && r.Backend != "cuda" {
		return r, errors.New("choisir AMD HIP ou NVIDIA CUDA")
	}
	if r.Toolkit == "" {
		r.Toolkit = "13"
	}
	if r.Toolkit != "12" && r.Toolkit != "13" {
		return r, errors.New("version CUDA inconnue")
	}
	siens := presetsDuMoteurInstalle(r.Moteur, r.Backend, r.Dossier)
	if r.Context == 0 {
		n, _ := contexteProposePourInstall(nil, siens)
		r.Context = n
	}
	if r.Context < 32768 || r.Context > moeMaxCtx || r.Context%4096 != 0 {
		return r, errors.New("contexte entre 32 768 et 262 144, multiple de 4 096")
	}
	if r.VRAMReserve == nil {
		n, _ := reserveProposeePourInstall(siens)
		r.VRAMReserve = &n
	}
	if *r.VRAMReserve < 0 || *r.VRAMReserve > 65536 {
		return r, errors.New("réserve VRAM hors limites")
	}
	if !moeKnowsChoice(r.Family, r.Quant) && !leFeedNommeLeMoteurDemande(r) {
		if cat, err := strataCatalogueDuMoteurDans(r.Moteur, r.Backend, r.Dossier); err == nil {
			if s := strataSize(cat, r.Family, r.Quant); s == nil || s.Experimental {
				return r, fmt.Errorf("famille %s en %s : le moteur %s ne la connait pas, choisir ce moteur dans la liste ou un autre modele", r.Family, r.Quant, moteurConsulte(r.Moteur))
			} else if why := strataFamilyBlocked(r.Family, r.Backend); why != "" {
				return r, errors.New(why)
			}
		} else {
			return r, fmt.Errorf("le catalogue du moteur %s est indisponible (%v) : famille %s en %s non verifiee", moteurConsulte(r.Moteur), err, r.Family, r.Quant)
		}
	}
	if r.GGUFDir != "" {
		d := strataAbsPath(r.GGUFDir)
		if !strataFileExists(d) {
			return r, fmt.Errorf("le dossier de GGUF n'existe pas : %s", d)
		}
		r.GGUFDir = d
	}
	return r, nil
}

func moeKnowsChoice(family, quant string) bool {
	for _, f := range moeFamilies {
		if f.ID == family && moeHas(f.Quants, quant) {
			return true
		}
	}
	return false
}

type manifesteMoteurStrata struct {
	EngineVersion string `json:"engine_version"`
}

func moteurDuManifeste(brut []byte) string {
	var m manifesteMoteurStrata
	if err := json.Unmarshal(brut, &m); err != nil {
		return ""
	}
	return strings.TrimSpace(m.EngineVersion)
}

func moteurDuManifesteEmbarque() string {
	return moteurDuManifeste(strataWindowsManifest)
}

func gardeMoteurDemande(moteur, manifeste string) error {
	if moteur == "" || moteur == manifeste {
		return nil
	}
	if manifeste == "" {
		return fmt.Errorf("manifeste du moteur embarqué sans engine_version : installation impossible, reprendre la publication")
	}
	return fmt.Errorf("le fabricant ne nomme pas le moteur %s pour cette carte : l'installeur embarqué connaît le %s", moteur, manifeste)
}

func moteurConsulte(moteur string) string {
	for _, m := range moteursStrataPoses() {
		if m.Mill == moteur {
			return moteur
		}
	}
	return moteurDuPoste()
}

func strataAbsPath(p string) string {
	p = strings.TrimSpace(strings.Trim(p, "\""))
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(AidrosHome(), p))
}

type queueDeRefus struct {
	mu      sync.Mutex
	lignes  []string
	relique string
}

const queueDeRefusBorn = 80

const marqueurRefusPoseur = "FullyQualifiedErrorId :"

const longueurCauseDuRefus = 400

func (q *queueDeRefus) Write(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	morceaux := strings.Split(strings.ReplaceAll(string(p), "\r", "\n"), "\n")
	morceaux[0] = q.relique + morceaux[0]
	q.relique = morceaux[len(morceaux)-1]
	for _, l := range morceaux[:len(morceaux)-1] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		q.lignes = append(q.lignes, l)
		if len(q.lignes) > queueDeRefusBorn {
			q.lignes = q.lignes[len(q.lignes)-queueDeRefusBorn:]
		}
	}
	return len(p), nil
}

func (q *queueDeRefus) cause() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	lignes := q.lignes
	if strings.TrimSpace(q.relique) != "" {
		lignes = append(append(make([]string, 0, len(lignes)+1), lignes...), q.relique)
	}
	return causeDuRefusDuPoseur(lignes)
}

func causeDuRefusDuPoseur(lignes []string) string {
	for i := len(lignes) - 1; i >= 0; i-- {
		place := strings.Index(lignes[i], marqueurRefusPoseur)
		if place < 0 {
			continue
		}
		var texte strings.Builder
		texte.WriteString(strings.TrimSpace(lignes[i][place+len(marqueurRefusPoseur):]))
		for j := i + 1; j < len(lignes); j++ {
			l := strings.TrimSpace(lignes[j])
			if l == "" || strings.HasPrefix(l, "+") || strings.Contains(l, "~~~") {
				break
			}
			texte.WriteString(l)
		}
		morceaux := strings.Fields(texte.String())
		if len(morceaux) == 0 {
			return ""
		}
		cause := strings.Join(morceaux, " ")
		if r := []rune(cause); len(r) > longueurCauseDuRefus {
			return string(r[:longueurCauseDuRefus]) + "…"
		}
		return cause
	}
	return ""
}

func runStrataInstallStep(dir, script string, args ...string) error {
	if err := os.MkdirAll(filepath.Join(moeHome(), "logs"), 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(moeHome(), "logs", "installation.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := hideCmd(exec.Command("powershell.exe", append([]string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script}, args...)...))
	cmd.Dir = dir
	cmd.Env = upsertEnv(os.Environ(), "PYTHONUNBUFFERED=1")
	queue := &queueDeRefus{}
	cmd.Stdout = io.MultiWriter(log, &sinkWriter{}, queue)
	cmd.Stderr = cmd.Stdout
	prepareBoundChild(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	bindChild(cmd)
	setCurCmd(cmd)
	err = cmd.Wait()
	setCurCmd(nil)
	if buildWasCanceled() {
		return errors.New("installation MoE annulée ; relancer reprend les téléchargements déjà terminés")
	}
	if err != nil {
		if cause := queue.cause(); cause != "" {
			return fmt.Errorf("%w — %s", err, cause)
		}
	}
	return err
}

func moeStrataInstall(req moeInstallReq) {
	if req.Backend == "" {
		req.Backend = moeStrataEnvironment("").Backend
	}
	r, err := normalizeStrataInstall(req)
	if err != nil {
		lcFail(err)
		return
	}
	env := moeStrataEnvironment(r.Backend)
	if !env.Supported {
		lcFail(errors.New(env.Reason))
		return
	}
	qq := moeQuants[r.Quant]
	if cat, err := strataCatalogueDuMoteurDans(r.Moteur, r.Backend, r.Dossier); err == nil {
		if s := strataSize(cat, r.Family, r.Quant); s != nil {
			qq = strataQuant(s)
		}
	}
	if !r.MoteurSeul {
		if f := moeFitFor(qq, env, moeHaveGB(r.Family, r.Quant)); !f.OK {
			lcFail(errors.New(f.Why))
			return
		}
	}
	if why := strataFamilyBlocked(r.Family, r.Backend); why != "" {
		lcFail(errors.New(why))
		return
	}
	if err = os.MkdirAll(moeHome(), 0o700); err != nil {
		lcFail(err)
		return
	}
	if err = parallelWritablePath(moeHome()); err != nil {
		lcFail(err)
		return
	}
	manifeste, installeur, avis := manifesteDuMoteurDemande(r)
	if avis != "" {
		lcAppend(avis)
	}
	if ecart := gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste)); ecart != nil {
		lcAppend("avis : " + ecart.Error())
		if pose, deja := moteurDemandeDejaPose(r.Moteur, r.Dossier); deja {
			lcAppend("le moteur " + pose.Mill + " est deja pose (" + pose.Dossier + ") : l'installeur embarque n'a rien a poser")
			lcDone("moteur Strata " + pose.Mill + " en place ; aucun poids touche, aucun preset ecrit")
			return
		}
		lcAppend("faute de moteur " + r.Moteur + " au catalogue, l'installeur embarque pose le " + moteurDuManifeste(manifeste) + " : le moteur en place sera arrete")
	}
	script := filepath.Join(moeHome(), "installer-r6.ps1")
	wrapper := filepath.Join(moeHome(), nomWrapperSetup)
	if err = os.WriteFile(script, append([]byte{0xef, 0xbb, 0xbf}, strataInstallScript...), 0o600); err != nil {
		lcFail(err)
		return
	}
	if err = os.WriteFile(wrapper, strataSetupWrapper, 0o600); err != nil {
		lcFail(err)
		return
	}
	if err = os.WriteFile(filepath.Join(moeHome(), "windows-manifest.json"), manifeste, 0o600); err != nil {
		lcFail(err)
		return
	}
	args := []string{"-MoeHome", moeHome(), "-Backend", r.Backend, "-Toolkit", r.Toolkit, "-Family", r.Family, "-Quant", r.Quant, "-Context", strconv.Itoa(r.Context), "-ReserveMiB", strconv.Itoa(*r.VRAMReserve)}
	if installeur.Variante != "" {
		args = append(args, "-HipVariant", installeur.Variante)
	}
	if r.MoteurSeul {
		args = append(args, "-EngineOnly")
	}
	if r.Vision {
		args = append(args, "-Vision")
	}
	if r.GGUFDir != "" {
		args = append(args, "-GGUFDir", r.GGUFDir)
	}
	if r.MoteurSeul {
		lcPhase(fmt.Sprintf("Strata %s · %s : moteur seul, aucun poids touche", moteurDuManifeste(manifeste), r.Backend))
	} else {
		lcPhase(fmt.Sprintf("Strata %s · %s %s : préparation portable puis ~%.0f Go de poids", moteurDuManifeste(manifeste), r.Backend, r.Quant, qq.DownloadGB))
	}
	eteint, installe := false, false
	if serviceIsActive() {
		lcPhase("arrêt du moteur en place avant le lancement : sa mémoire doit être libre pour le nouveau")
		if err = serviceAction("stop"); err != nil {
			lcFail(fmt.Errorf("le moteur en place ne s'est pas arrêté : %w", err))
			return
		}
		eteint = true
		defer func() {
			if !eteint || installe {
				return
			}
			if relance := serviceAction("start"); relance != nil {
				lcAppend("le moteur d'avant n'a pas redémarré (" + relance.Error() + ") : le relancer à la main")
			}
		}()
	}
	if err = runStrataInstallStep(moeHome(), script, args...); err != nil {
		lcFail(fmt.Errorf("installation MoE : %w ; voir data/moe/logs/installation.log", err))
		return
	}
	if r.MoteurSeul {
		installe = true
		lcDone("moteur Strata " + moteurDuManifeste(manifeste) + " en place ; aucun poids touche, aucun preset ecrit")
		return
	}
	src := strataDossierInstalle(manifeste, r.Backend, r.Toolkit)
	path := filepath.Join(src, "strata-"+strings.ToLower(moeTag(r.Family, r.Quant))+".json")
	base, err := strataReadConfig(path)
	if err != nil {
		lcFail(err)
		return
	}
	portable, err := strataPortableJSON(base, true)
	if err != nil {
		lcFail(err)
		return
	}
	if err = strataWriteJSON(path, portable); err != nil {
		lcFail(err)
		return
	}
	rel := func(p string) string { v, _ := filepath.Rel(AidrosHome(), p); return v }
	cfg := map[string]string{"ENGINE": "moe", "MOE_RUNTIME": "strata-windows", "MOE_BACKEND": r.Backend, "MOE_TOOLKIT": r.Toolkit,
		"MOE_SOURCE": rel(src), "MOE_PYTHON": rel(filepath.Join(src, "python", "python.exe")), "MOE_CONFIG": rel(path),
		"MOE_KV": "int8", "MOE_SPEC": "3", "MOE_VISION": map[bool]string{true: "1", false: "0"}[r.Vision], "MOE_VRAM_RESERVE": strconv.Itoa(*r.VRAMReserve),
		"CTX": strconv.Itoa(r.Context), "HOST": "127.0.0.1", "PORT": "18080", "REASONING": "on"}
	for k, v := range ReadConfig() {
		if strings.HasPrefix(k, "MEMORY_") || k == "MEM_MODE" {
			cfg[k] = v
		}
	}
	id := strataPresetName(r.Family, r.Quant, r.Backend)
	if _, err = SavePreset(id, moeFamilyLabel(r.Family)+" "+r.Quant+" · "+strings.ToUpper(r.Backend), formatEnv(cfg)); err != nil {
		lcFail(err)
		return
	}
	lcPhase("modèle préparé ; activation dans le processus du TEST…")
	if err = SwitchToPreset(filepath.Join(presetsDir(), id+".env")); err != nil {
		lcFail(fmt.Errorf("installé, démarrage impossible : %w", err))
		return
	}
	installe = true
	lcDone("MoE installé ; chargement en cours, vérifier son état puis lancer le test du moteur")
}

func moeStrataDetails(c map[string]string) *moeDetails {
	n, _ := strconv.Atoi(c["MOE_VRAM_RESERVE"])
	base, _ := strataReadConfig(strataPath(c["MOE_CONFIG"]))
	_, visionAvailable := base["vision"].(map[string]any)
	return &moeDetails{Version: "Strata " + versionMoteurStrata(c, moteurRepliMuet()), Ctx: c["CTX"], KV: c["MOE_KV"], Spec: c["MOE_SPEC"], Backend: c["MOE_BACKEND"], VRAMReserve: n, Modern: true,
		Vision: c["MOE_VISION"] == "1", VisionAvailable: visionAvailable, MainGPU: strings.ToUpper(c["MOE_BACKEND"]), Prefill: "auto", ShortRead: "auto", CacheRoot: "défaut du moteur"}
}
func moeStrataSettings(content string, r moeSettingsReq) (string, error) {
	c := parseEnv(content)
	if r.Ctx < 32768 || r.Ctx > moeMaxCtx || r.Ctx%4096 != 0 {
		return "", errors.New("contexte hors limites")
	}
	if r.KV != "int8" && r.KV != "q4_0" && r.KV != "k8v4" {
		return "", errors.New("cache KV inconnu")
	}
	if r.Spec < 2 || r.Spec > 4 {
		return "", errors.New("MTP hors limites")
	}
	if r.Helper || r.Split == "layers" {
		return "", errors.New("ce prototype utilise une carte par modèle ; pas de mélange AMD/NVIDIA")
	}
	if r.Vision && !moeStrataDetails(c).VisionAvailable {
		return "", errors.New("la vision doit être choisie lors de la préparation initiale de ce modèle")
	}
	c["CTX"], c["MOE_KV"], c["MOE_SPEC"] = strconv.Itoa(r.Ctx), r.KV, strconv.Itoa(r.Spec)
	c["MOE_VISION"] = map[bool]string{true: "1", false: "0"}[r.Vision]
	if r.VRAMReserve != nil {
		if *r.VRAMReserve < 0 || *r.VRAMReserve > 65536 {
			return "", errors.New("réserve VRAM hors limites")
		}
		c["MOE_VRAM_RESERVE"] = strconv.Itoa(*r.VRAMReserve)
	}
	return formatEnv(c), nil
}

var strataGPUCache struct {
	sync.Mutex
	At   time.Time
	GPUs []moeGPU
}

func strataWindowsCards() []moeGPU {
	strataGPUCache.Lock()
	defer strataGPUCache.Unlock()
	if time.Since(strataGPUCache.At) < 30*time.Second {
		return append([]moeGPU(nil), strataGPUCache.GPUs...)
	}
	var cards []moeGPU
	if found, err := detectGPUs(); err == nil {
		for _, g := range found {
			mib, _ := strconv.ParseFloat(g.MemTotal, 64)
			cap, _ := strconv.ParseFloat(g.Cap, 64)
			if cap >= 6 && mib >= 7500 {
				cards = append(cards, moeGPU{Index: g.Index, Name: g.Name, VRAMGB: mib / 1024, Arch: int(cap*10 + .5), Backend: "cuda"})
			}
		}
	}
	if runtime.GOOS == "windows" {
		const ps = `$regs=@(Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}' -ErrorAction SilentlyContinue | Where-Object {$_.PSChildName -match '^\d{4}$'} | ForEach-Object {Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue}); $items=@(Get-CimInstance Win32_VideoController | Where-Object {$_.PNPDeviceID -match 'VEN_1002'} | ForEach-Object {$card=$_; $size=0; foreach($r in $regs){if($r.DriverDesc -eq $card.Name -and $r.'HardwareInformation.qwMemorySize' -gt $size){$size=$r.'HardwareInformation.qwMemorySize'}}; [PSCustomObject]@{name=$card.Name;pnp=$card.PNPDeviceID;bytes=$size}}); [PSCustomObject]@{items=$items} | ConvertTo-Json -Depth 3 -Compress`
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := hideCmd(exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps))
		if b, err := cmd.Output(); err == nil {
			cards = append(cards, strataParseAMDCards(b)...)
		}
	}
	strataGPUCache.At, strataGPUCache.GPUs = time.Now(), cards
	return append([]moeGPU(nil), cards...)
}
func strataParseAMDCards(b []byte) []moeGPU {
	var input struct {
		Items []struct {
			Name  string
			PNP   string
			Bytes float64
		}
	}
	if json.Unmarshal(b, &input) != nil {
		return nil
	}
	var out []moeGPU
	for i, g := range input.Items {
		upper := strings.ToUpper(g.PNP + " " + g.Name)
		arch := ""
		for id, a := range map[string]string{"744C": "gfx1100", "7448": "gfx1100", "745E": "gfx1100", "747E": "gfx1101", "7480": "gfx1102", "7590": "gfx1200", "7550": "gfx1201", "7551": "gfx1201", "73BF": "gfx1030", "73AF": "gfx1030", "73A5": "gfx1030"} {
			if strings.Contains(upper, "DEV_"+id) {
				arch = a
				break
			}
		}
		if arch == "" && strings.Contains(upper, "R9700") {
			arch = "gfx1201"
		}
		if arch != "" {
			out = append(out, moeGPU{Index: i, Name: g.Name, VRAMGB: g.Bytes / (1 << 30), HIPArch: arch, Backend: "hip"})
		}
	}
	return out
}
func strataSelectEnvironment(cards []moeGPU, backend string, ram, disk float64) moeEnv {
	e := moeEnv{Main: -1, Helper: -1, RAMGB: ram, DiskFreeGB: disk, Backend: backend, Portable: true}
	for _, b := range []string{"hip", "cuda"} {
		for _, g := range cards {
			if g.Backend == b {
				e.Backends = append(e.Backends, b)
				break
			}
		}
	}
	if e.Backend == "" && len(e.Backends) > 0 {
		e.Backend = e.Backends[0]
	}
	for _, g := range cards {
		if g.Backend == e.Backend {
			e.GPUs = append(e.GPUs, g)
		}
	}
	if len(e.GPUs) == 0 {
		e.Visible = true
		e.Reason = "aucun GPU compatible détecté pour ce backend ; pilote requis"
		return e
	}
	sort.SliceStable(e.GPUs, func(i, j int) bool { return e.GPUs[i].VRAMGB > e.GPUs[j].VRAMGB })
	e.Main = e.GPUs[0].Index
	e.Visible = true
	if e.GPUs[0].VRAMGB > 0 && e.GPUs[0].VRAMGB < 7.5 {
		e.Reason = "8 Go de VRAM minimum"
		return e
	}
	e.Supported = true
	return e
}
func moeStrataEnvironment(backend string) moeEnv {
	disk := float64(diskFree(AidrosHome())) / 1e9
	return strataSelectEnvironment(strataWindowsCards(), backend, totalRAMGB(), disk)
}

type strataPanelFamily struct {
	moeFamily
	Fits         []moeFit `json:"fits"`
	Recommend    string   `json:"recommend"`
	Blocked      string   `json:"blocked,omitempty"`
	Moteurs      []string `json:"moteurs_compatibles,omitempty"`
	MoteurRecent string   `json:"moteur_recent,omitempty"`
}

func handleStrataMoe(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	e := moeStrataEnvironment(q.Get("backend"))
	moteur := q.Get("moteur")
	dossier := strings.TrimSpace(q.Get("dossier"))
	cat, catErr := strataCatalogueDuMoteurDans(moteur, e.Backend, dossier)
	var installed []string
	list, _ := ListPresets()
	presets := map[string]map[string]string{}
	backends := map[string]string{}
	active := map[string]bool{}
	for _, p := range list {
		raw, err := ReadPreset(p.ID)
		if err != nil {
			continue
		}
		c := parseEnv(raw)
		if isStrataMoe(c) {
			installed = append(installed, p.ID)
			presets[p.ID] = c
			backends[p.ID] = c["MOE_BACKEND"]
			active[p.ID] = p.Active
		}
	}
	src := strataFamilies(cat, e.Backend)
	if len(src) == 0 {
		src = moeFamilies
	}
	arch := ""
	if e.Backend == "hip" {
		arch = archDuMoteurHIP()
	}
	plateforme := plateformeStrata(runtime.GOOS, runtime.GOARCH)
	feed := lireFeedStrataEnCache()
	poses := moteursStrataPoses()
	mill := versionMoteurChoisi(moteur, poses, versionMoteurServi(presets, active), moteurRepliMuet())
	familles := strataPanelFamilies(e, cat, catErr, src, presets, active, func(famille string) []string {
		return millésimesCompatibles(feed, cat, mill, plateforme, e.Backend, arch, famille)
	})
	resp := strataPanelResponse(e, familles, installed, backends, cat, catErr, mill, poses...)
	if pose, ok := moteurStrataTrouve(moteur, e.Backend, dossier); ok && catErr == nil {
		resp["catalogue_dossier"] = pose.Dossier
	}
	ajouteReglagesDuMoteur(resp, cat, presets, installed, poses, moteur, dossier, e.Backend)
	if avis := avisComposantDuMoteur(e.Backend, dossier); avis != "" {
		resp["avis_composant"] = avis
	}
	resp["installations_proposees"] = installationsProposeesDuFeed(feed, plateforme, e.Backend, arch, poses)
	sendJSON(w, 200, resp)
}

func ajouteReglagesDuMoteur(resp map[string]any, cat *strataCatalogue,
	presets map[string]map[string]string, ids []string, poses []moteurStrataPose,
	moteur, dossier, backend string) {
	cible := dossier
	if pose, ok := moteurStrataTrouve(moteur, backend, dossier); ok {
		cible = pose.Dossier
	}
	siens := presetsDeMoteur(presets, ids, cible)
	if n, src := contexteDuMoteurStrata(cat, siens); n > 0 {
		resp["default_context"] = n
		resp["context_source"] = src
	}
	if n, src := reserveDesPresets(presets, ids, siens); n > 0 {
		resp["default_vram_reserve_mib"] = n
		resp["reserve_source"] = src
	}
}

func installationsProposeesDuFeed(feed *feedStrata, plateforme, backend, arch string,
	poses []moteurStrataPose) []map[string]any {
	out := []map[string]any{}
	if feed == nil || plateforme == "" {
		return out
	}
	posees := map[string]bool{}
	for _, m := range poses {
		posees[normaliseForme(m.Forme)] = true
	}
	for _, forme := range []string{"", "nemochonk"} {
		if posees[normaliseForme(forme)] {
			continue
		}
		p := dernierPaquetDuFeed(feed, plateforme, backend, arch, forme)
		if p == nil {
			continue
		}
		out = append(out, map[string]any{
			"forme":         normaliseForme(forme),
			"version":       p.Version,
			"taille_octets": p.Size,
			"sha256":        p.SHA256,
			"url":           resoudreURLStrata(p.URL, ""),
			"nom":           nomPaquetStrata(p.URL),
			"arches":        p.Archs,
		})
	}
	return out
}

func millésimesCompatibles(f *feedStrata, cat *strataCatalogue, choisi, plateforme, backend, arch, famille string) []string {
	var tous []string
	garde := func(version string) {
		version = strings.TrimSpace(version)
		if version == "" {
			return
		}
		for _, v := range tous {
			if v == version {
				return
			}
		}
		tous = append(tous, version)
	}
	for _, v := range millésimesStrataDuFeed(f, plateforme, backend, arch, famille) {
		garde(v)
	}
	if familleDansLeCatalogue(cat, famille) {
		garde(choisi)
	}
	sort.Slice(tous, func(i, j int) bool { return cmpVersion(tous[i], tous[j]) > 0 })
	return tous
}

func familleDansLeCatalogue(cat *strataCatalogue, famille string) bool {
	if cat == nil {
		return false
	}
	for _, fam := range cat.Families {
		if fam.Family == famille {
			return true
		}
	}
	return false
}

func strataPanelFamilies(e moeEnv, cat *strataCatalogue, catErr error, src []moeFamily,
	presets map[string]map[string]string, active map[string]bool,
	resolveurMillésimes func(string) []string) []strataPanelFamily {
	families := make([]strataPanelFamily, 0, len(src))
	for _, f := range src {
		v := strataPanelFamily{moeFamily: f, Fits: []moeFit{}, Recommend: strataRecoDeLaFamille(cat, f.ID, e)}
		if resolveurMillésimes != nil {
			v.Moteurs = resolveurMillésimes(f.ID)
			if len(v.Moteurs) > 0 {
				v.MoteurRecent = v.Moteurs[0]
			}
		}
		if why := strataFamilyBlocked(f.ID, e.Backend); why != "" {
			v.Blocked = why
		}
		for _, q := range f.Quants {
			qq, connu := moeQuants[q]
			if s := strataSize(cat, f.ID, q); s != nil {
				qq = strataQuant(s)
				connu = true
			}
			if !connu {
				continue
			}
			have := moeHaveGB(f.ID, q)
			if catErr == nil {
				have = strataHaveGB(cat, f.ID, q)
			}
			fit := moeFitFor(qq, e, have)
			if s := strataSize(cat, f.ID, q); s != nil {
				fit.EngineVerdict = s.OnThisPC
				fit.EngineMin = strataEngineMin(s.EngineMin)
			}
			if why := strataFamilyBlocked(f.ID, e.Backend); why != "" {
				fit.Blocked = why
			}
			id := strataPresetName(f.ID, q, e.Backend)
			if c, ok := presets[id]; ok {
				fit.Preset = id
				fit.Active = active[id]
				fit.Details = moeStrataDetails(c)
			}
			v.Fits = append(v.Fits, fit)
		}
		families = append(families, v)
	}
	return families
}

func strataPanelResponse(e moeEnv, families any, installed []string, backends map[string]string,
	cat *strataCatalogue, catErr error, mill string, moteurs ...moteurStrataPose) map[string]any {
	if moteurs == nil {
		moteurs = []moteurStrataPose{}
	}
	if mill == "" {
		mill = moteurRepliMuet()
	}
	resp := map[string]any{"version": "Strata " + mill, "env": e, "families": families,
		"installed": installed, "preset_backends": backends, "modern": true,
		"moteurs":   moteurs,
		"catalogue": "local"}
	if catErr == nil && cat != nil {
		resp["catalogue"] = "moteur"
		resp["catalogue_source"] = cat.Source
		resp["contexts"] = cat.Contexts
		resp["context_note"] = cat.ContextNote
		if cat.Recommendation != nil {
			resp["engine_recommend"] = map[string]any{
				"family": cat.Recommendation.Family, "model": cat.Recommendation.Model,
				"context": cat.Recommendation.Context,
				"why":     cat.Recommendation.Why, "notes": cat.Recommendation.Notes,
			}
		}
	} else if catErr != nil {
		resp["catalogue_error"] = catErr.Error()
	}
	return resp
}
