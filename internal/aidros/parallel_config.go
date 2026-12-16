package aidros

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

// parallelEnginePortDef : le port historique du moteur sur ce build. Il n'est
// plus une constante gravée dans le marbre : deux installations côte à côte sur
// la même machine doivent pouvoir avancer chacune de leur côté (l'étude du pont
// Aidros↔Aidros butait là — tout était en dur, donc une seconde instance était
// impossible). Le réglage se lit dans la base, la clé reste « PORT » comme
// partout ailleurs.
const parallelEnginePortDef = "18080"

// parallelEnginePort : port du moteur MoE de CETTE instance. Relu à chaque appel
// (le cache du store est invalidé par l'écriture d'un autre process), donc
// modifiable sans recompiler.
func parallelEnginePort() string {
	if p := strings.TrimSpace(getStr(bkState, "parallel_engine_port")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	if p := strings.TrimSpace(os.Getenv("AJEAN_ENGINE_PORT")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	return parallelEnginePortDef
}

// portDeLInterface : le port où l'interface doit s'établir. UNE SEULE voie pour
// les deux builds — la portable et la classique lisaient chacune son chiffre
// (18090 réglable pour l'une, 8090 en dur dans le code pour l'autre), et le
// registre annonçait le réglage de l'une au poste branché sur l'autre.
//
// Précédence : $AIDROS_UI_PORT → $AJEAN_UI_PORT → la clé parallel_ui_port →
// le défaut du build. Les deux orthographes sont DEUX entrées distinctes et
// coexistent (mesuré le 26/11) ; le neuf gagne, c'est le sens d'une bascule.
// AJEAN_UI_PORT reste LU car c'est un contrat extérieur : nos lanceurs et les
// postes posés avant la campagne du 26/11 la connaissent.
//
// Le RÉGLAGE s'applique désormais aux deux builds : avant le 16/12, la voie
// classique écrivait 8090 dans son code et ne consultait ni l'environnement ni
// la base, donc un poste classique ne pouvait pas se décaler.
//
// Les DEUX défauts restent, et ce n'est pas un reste : 8090 est l'empreinte
// d'une installation de production (validateurEncodeurConfig la réserve pour
// cette raison), 18090 celle du portable. C'est ce qui laisse une copie de
// réparation démarrer À CÔTÉ de l'instance vivante sans lui voler son
// interface — le 15/11, aucune des deux ne s'arrête et le portable refuse de
// tuer. Réduire les deux à un chiffre unique supprimerait cette capacité.
func portDeLInterface() string {
	for _, cle := range []string{"AIDROS_UI_PORT", "AJEAN_UI_PORT"} {
		if p := strings.TrimSpace(os.Getenv(cle)); p != "" {
			if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
				return strconv.Itoa(n)
			}
		}
	}
	if p := strings.TrimSpace(getStr(bkState, "parallel_ui_port")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	return portDefautDeLInterface()
}

const (
	portDefautDuPortable  = "18090"
	portDefautDuClassique = "8090"
)

// portDefautDeLInterface : le chiffre du build qui tourne. Le portable connaît
// 18090 (nos lanceurs, le registre, le poste de Bekka, mes scripts de
// diagnostic), l'entrée officielle 8090 (l'aide « aidros web », l'install
// Unix, les postes de nos collègues).
func portDefautDeLInterface() string {
	if parallelBuild() {
		return portDefautDuPortable
	}
	return portDefautDuClassique
}

// portDeLInterfaceEnEntier : le même réglage, en entier, pour les trois voies
// qui posent une écoute (l'application du double-clic, « aidros web », le
// profil portable). Un repli sur le défaut, jamais un zéro : un port zéro
// rendrait une adresse d'écoute qui n'existe pas.
func portDeLInterfaceEnEntier() int {
	n, err := strconv.Atoi(portDeLInterface())
	if err != nil || n <= 0 {
		n, _ = strconv.Atoi(portDefautDeLInterface())
	}
	return n
}

// portEcoule est le port où l'interface de CE processus s'est réellement posée.
// Il se note à la seconde où net.Listen répond, jamais à l'avance.
var portEcoule atomic.Int64

// noteLePortEcoule enregistre l'adresse que net.Listen vient d'accepter. Le
// port d'un serveur qui a dû se décaler, ou qu'un hôte d'écoute a déplacé,
// n'est plus le port qu'on lui avait demandé : c'est l'écouteur qui fait foi.
func noteLePortEcoule(adresse net.Addr) {
	if tcp, ok := adresse.(*net.TCPAddr); ok && tcp.Port > 0 {
		portEcoule.Store(int64(tcp.Port))
	}
}

// portAfficheDeLInterface : le port qu'un tiers doit frapper pour rejoindre
// CETTE instance. L'écouteur d'abord ; le réglage seulement tant qu'aucune
// écoute n'a été prise (un test, ou une route qui répond avant le serveur).
//
// Ni le registre ni le titre de la page ne doivent nommer le réglage : mesuré
// le 16/12, un poste écoutait 8090 — le défaut gravé dans son code — pendant
// que son registre annonçait 18090, le défaut de l'AUTRE build. Deux défauts,
// deux voies, et le Hub plaçait des jobs sur une adresse que personne n'écoutait.
func portAfficheDeLInterface() int {
	if n := portEcoule.Load(); n > 0 {
		return int(n)
	}
	return portDeLInterfaceEnEntier()
}

// parallelLocalEnginePort : le port où le moteur de CETTE instance sert
// réellement. La config porte un PORT (écrit à l'import d'un preset, ou par
// ensureParallelEnginePort) ; c'est lui que lit LLMPort(), donc le proxy du pont
// et le --port du lancement. parallelEnginePort() seul serait un réglage
// d'instance qui peut ne pas coller à la config : le pont annoncerait alors un
// port et en frapperait un autre.
func parallelLocalEnginePort() string {
	if p := strings.TrimSpace(ReadConfig()["PORT"]); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			return strconv.Itoa(n)
		}
	}
	return parallelEnginePort()
}

// ensureParallelEnginePort aligne la config sur le réglage d'instance. Sans ça,
// un dossier sans preset importé a PORT vide → LLMPort() retombe sur 8080, un
// port que nos garde-fous interdisent et que personne n'écoute. Un seul écrit,
// idempotent.
func ensureParallelEnginePort() error {
	want := parallelEnginePort()
	if strings.TrimSpace(ReadConfig()["PORT"]) == want {
		return nil
	}
	return SetConfigKey("PORT", want)
}

// parallelEnginePortFor n'existe pas : un preset n'a PAS son mot à dire sur le
// port du moteur. normalizeParallelConfig l'écrase par celui de l'instance, ce
// qui maintient la garantie d'origine (un preset importé de la production ne
// renvoie jamais le moteur d'essai vers 8080, ni vers un port voisin).

// Presets imported from production must never redirect the test engine to
// port 8080, including a late override hidden in EXTRA_ARGS.
func parallelNetworkArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--host" || a == "--port" || a == "-host" || a == "-port" {
			if i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--host=") || strings.HasPrefix(a, "--port=") || strings.HasPrefix(a, "-host=") || strings.HasPrefix(a, "-port=") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func normalizeParallelConfig(cfg map[string]string) (map[string]string, error) {
	if isMoeConfig(cfg) && !isStrataMoe(cfg) {
		return nil, fmt.Errorf("Cloud et les anciens moteurs MoE système restent désactivés ; utiliser le moteur MoE Windows portable")
	}
	next := make(map[string]string, len(cfg)+2)
	for k, v := range cfg {
		next[k] = v
	}
	if h := next["HOST"]; h != hostLocalOnly && h != hostAllInterfaces {
		next["HOST"] = hostLocalOnly
	}
	next["PORT"] = parallelEnginePort()
	if isStrataMoe(next) {
		for _, key := range []string{"MOE_CONFIG", "MOE_SOURCE", "MOE_PYTHON"} {
			p := next[key]
			if p == "" {
				return nil, fmt.Errorf("%s absent du preset MoE portable", key)
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(AidrosHome(), p)
			}
			if err := parallelWritablePath(p); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(AidrosHome(), p)
			if err != nil {
				return nil, err
			}
			next[key] = rel
		}
		if next["MOE_BACKEND"] != "hip" && next["MOE_BACKEND"] != "cuda" {
			return nil, fmt.Errorf("backend MoE Windows invalide")
		}
	}
	if err := validateEmbeddingPreset(next); err != nil {
		return nil, err
	}
	for _, key := range []string{"MEMORY_EMBED_BIN", "MEMORY_EMBED_MODEL"} {
		if p := next[key]; p != "" {
			if !filepath.IsAbs(p) {
				p = filepath.Join(AidrosHome(), p)
			}
			if err := parallelPackagePath(p); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(AidrosHome(), p)
			if err != nil {
				return nil, err
			}
			next[key] = rel
		}
	}
	delete(next, extKeyService)
	{
		for _, key := range []string{"BIN", "MODEL", "MMPROJ", "MODEL_DRAFT"} {
			if p := next[key]; filepath.IsAbs(p) {
				if err := parallelWritablePath(p); err != nil {
					if isExternalConfig(next) {
						delete(next, key)
						continue
					}
					return nil, fmt.Errorf("%s : utiliser Copier-Presets pour créer une copie portable (%w)", key, err)
				}
				rel, err := filepath.Rel(AidrosHome(), p)
				if err != nil {
					return nil, err
				}
				next[key] = rel
			}
		}
	}
	if extra := next["EXTRA_ARGS"]; extra != "" {
		args := parallelNetworkArgs(splitArgs(extra))
		for i := range args {
			prefix, value := "", args[i]
			if strings.HasPrefix(value, "-") {
				if p, v, ok := strings.Cut(value, "="); ok {
					prefix, value = p+"=", v
				}
			}
			if filepath.IsAbs(value) {
				if err := parallelWritablePath(value); err != nil {
					return nil, fmt.Errorf("EXTRA_ARGS : copier le fichier dans le dossier portable : %w", err)
				}
				rel, err := filepath.Rel(AidrosHome(), value)
				if err != nil {
					return nil, err
				}
				args[i] = prefix + rel
			}
			args[i] = quoteValue(args[i])
		}
		next["EXTRA_ARGS"] = strings.Join(args, " ")
	}
	return next, nil
}

// Disk records use relative paths; runtime/UI callers get paths rebased on the
// current data root. No dependency on the directory from which Windows starts.
func resolveParallelConfig(cfg map[string]string) map[string]string {
	next := make(map[string]string, len(cfg))
	for k, v := range cfg {
		next[k] = v
	}
	for _, key := range []string{"BIN", "MODEL", "MMPROJ", "MODEL_DRAFT", "MOE_CONFIG", "MOE_SOURCE", "MOE_PYTHON"} {
		p := next[key]
		if p != "" && !filepath.IsAbs(p) && (key == "BIN" || strings.ContainsAny(p, `/\`)) {
			next[key] = filepath.Join(AidrosHome(), p)
		}
	}
	return next
}

// Existing shared binaries and weights may be read/executed, but management
// operations can only change files physically inside this copy's data folder.
func parallelWritablePath(path string) error {
	return parallelPathUnder(AidrosHome(), path)
}

func parallelPackagePath(path string) error {
	return parallelPathUnder(filepath.Dir(AidrosHome()), path)
}

func parallelPathUnder(base, path string) error {
	root, err := filepath.Abs(base)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if !pathWithin(root, abs) {
		return fmt.Errorf("chemin partagé en lecture seule dans le TEST : %s", path)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	probe := abs
	var missing []string
	for {
		real, e := filepath.EvalSymlinks(probe)
		if e == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				real = filepath.Join(real, missing[i])
			}
			if !pathWithin(realRoot, real) {
				return fmt.Errorf("lien vers un dossier partagé en lecture seule : %s", path)
			}
			return nil
		}
		if !os.IsNotExist(e) {
			return e
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return e
		}
		missing = append(missing, filepath.Base(probe))
		probe = parent
	}
}

// Give the already working API connection a real, editable preset. Do not
// overwrite a user's local preset when the quick-connect form is used later.
func saveParallelSharedPreset(cfg map[string]string) error {
	id := getStr(bkState, "parallel_shared_preset")
	if id != "" {
		body, err := ReadPreset(id)
		if err != nil || !isExternalConfig(parseEnv(body)) {
			id = ""
		}
	}
	id, err := SavePreset(id, "Swift · API existante", formatEnv(cfg))
	if err != nil {
		return err
	}
	if err = putStr(bkState, "parallel_shared_preset", id); err != nil {
		return err
	}
	return putStr(bkState, "active_preset", id)
}
