package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const Version = "2.4.0"

func Main() {
	if parallelBuild() {
		mustExit(initParallelProfile())
	}
	haveConsole := setupConsole()

	cleanupOldBinary()

	if n, err := migrateNomsMarque(); n > 0 || err != nil {
		if err != nil {
			fmt.Fprintf(os.Stderr, "[marque] renommage au lancement : %v (l'application démarre malgré tout)\n", err)
		}
		if n > 0 {
			fmt.Printf("[marque] %d fichier(s) ou dossier(s) ont quitté le nom d'avant\n", n)
		}
	}

	if n, err := migreCleConversationMarque(); n > 0 || err != nil {
		if err != nil {
			fmt.Fprintf(os.Stderr, "[marque] déplacement de la clé de conversation : %v (l'application démarre malgré tout)\n", err)
		}
		if n > 0 {
			fmt.Printf("[marque] %d clé(s) de la base ont quitté le nom d'avant\n", n)
		}
	}

	if n, err := migreSlugProjetMoe(); n > 0 || err != nil {
		if err != nil {
			fmt.Fprintf(os.Stderr, "[marque] migration du slug de projet : %v (l'application démarre malgré tout)\n", err)
		}
		if n > 0 {
			fmt.Printf("[marque] %d élément(s) du projet ont quitté le slug d'avant\n", n)
		}
	}

	args := os.Args[1:]
	noArgs := len(args) == 0
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	if parallelBuild() {
		if noArgs || cmd == "app" || cmd == "web" {
			mustExit(cmdParallelApp())
			return
		}
		if !parallelCommandAllowed(cmd) {
			mustExit(fmt.Errorf("commande désactivée dans cette version parallèle : %s", cmd))
			return
		}
		if cmd == "import-presets" {
			mustExit(importParallelPresets(args))
			return
		}
	}
	if noArgs && !haveConsole {
		mustExit(cmdApp(args))
		return
	}
	switch cmd {
	case "app":
		mustExit(cmdApp(args))
	case "start", "restart":
		mustExit(preflightEngine())
		mustExit(serviceAction(cmd))
	case "stop", "status", "enable", "disable":
		mustExit(serviceAction(cmd))
	case "logs":
		mustExit(serviceLogs())
	case "edit":
		mustExit(editConfig())
	case "set-api-key":
		mustExit(cmdSetAPIKey(args))
	case "set-web-key":
		mustExit(cmdSetWebKey(args))
	case "vram":
		mustExit(showVram())
	case "gpu":
		mustExit(cmdGPU(args))
	case "network":
		mustExit(cmdNetwork(args))
	case "switch":
		mustExit(cmdSwitch(args))
	case "chat":
		mustExit(cmdChat(args))
	case "export":
		mustExit(cmdExport(args))
	case "dialog-test":
		mustExit(cmdDialogTest(args))
	case "window-icon":
		mustExit(cmdWindowIcon(args))
	case "cu-probe":
		mustExit(cmdCUProbe(args))
	case "jean-sleep-test":
		mustExit(cmdAidrosSleepTest(args))
	case "web":
		mustExit(cmdWeb(args))
	case "ui":
		mustExit(cmdUI(args))
	case "bridge":
		mustExit(cmdParallelBridge(args))
	case "peer":
		mustExit(cmdParallelPeer(args))
	case "agent":
		mustExit(cmdAgent(args))
	case "internet":
		mustExit(cmdInternet(args))
	case "computer":
		mustExit(cmdComputer(args))
	case "memory":
		mustExit(cmdMemory(args))
	case "serve":
		mustExit(cmdServe(args))
	case "test":
		mustExit(cmdTest(args))
	case "bench":
		mustExit(cmdBench(args))
	case "engine":
		mustExit(cmdEngine(args))
	case "llamacpp":
		fmt.Fprintf(os.Stderr, "%s « aidros llamacpp » n'existe plus : le moteur llama.cpp est livré avec Aidros et s'installe seul. Voir %s.\n\n",
			yellow("[info]"), bold("aidros engine"))
		mustExit(cmdEngine(nil))
	case "update":
		mustExit(cmdUpdate(args))
	case "where":
		mustExit(cmdWhere(args))
	case restartArg:
		mustExit(cmdRestartAfterUpdate(args))
	case "install":
		mustExit(cmdInstall(args))
	case "uninstall":
		mustExit(cmdUninstall(args))
	case "version", "-v", "--version":
		fmt.Println("aidros", displayVersion())
	case "help", "-h", "--help", "":
		printHelp()
	default:
		fmt.Fprintf(os.Stderr, "commande inconnue: %s\n\n", cmd)
		printHelp()
		os.Exit(2)
	}
}

func printHelp() {
	fmt.Printf(`aidros %s — manager llama.cpp + UI web (single binary)

Usage: aidros <commande> [args]

Aidros tourne en deux services : ajean-engine (le modèle) et aidros-ui
(l'interface web, le tunnel d'accès distant et l'endpoint OpenAI). Le premier
garde son nom d'hier : c'est le nom sous lequel les postes installés le pilotent.

Moteur (ajean-engine) :
  start | stop | restart        gérer le service
  status | logs                 état / logs en direct
  enable | disable              auto-démarrage au boot
  edit                          éditer la configuration dans $EDITOR
  switch [N]                    activer un preset de presets/ (interactif ou par numéro)
  test | bench [N]              vérifier que l'IA répond / mesurer prefill + decode tok/s
  vram                          utilisation GPU/VRAM (nvidia-smi)
  gpu [index…]                  liste les GPU / choisit le(s)quel(s) utiliser (gpu all = tous)
  set-api-key [clé]             protéger llama-server (clé Bearer); vide = générer, "" = retirer
  network [on|off|status]       rendre l'endpoint OpenAI joignable depuis le réseau local
                                (HOST + règle de pare-feu sous Windows)

Interface (aidros-ui) :
  ui [start|stop|restart|status]  pilote le service d'interface
  web [PORT]                    sert l'interface au premier plan (défaut 8090,
                                18090 sur le portable ; AIDROS_UI_PORT décale) —
                                ouvre aussi le tunnel si un jeton est enregistré
  set-web-key [clé]             protéger l'API de pilotage; vide = générer, "" = retirer

Interaction:
  chat [system-prompt]          chat terminal streamé
  export [options] [fichier]    exporte la conversation de l'interface web
                                (Markdown par défaut, « - » = sortie standard)
                                --json  --last N  --no-reasoning
                                --no-tools  --no-results
  agent [on|off|status]         donne à l'IA ses outils (shell, fichiers, mémoire)
  computer [on|off|status]      contrôle du navigateur (l'IA pilote un Chrome local)
  memory [off|ondemand|always|search|status]  mode mémoire de l'IA
  internet [on|off|status]
                                accès web de l'IA (moteur intégré)

Moteur llama.cpp (livré avec Aidros : une version précise, testée, installée
automatiquement ; elle change avec les mises à jour d'Aidros) :
  engine                        version livrée, variante installée (CUDA/ROCm/Vulkan/Metal/CPU)
  engine install                l'installer tout de suite (sinon : au premier démarrage)
  engine repair                 le retélécharger
    --variant=vulkan|cuda|rocm|cpu|auto  imposer une variante sur cette machine

Installation:
  where                         affiche l'emplacement du binaire, de la base et des dossiers
  install | uninstall           installer / désinstaller
  update [--check]              mettre à jour depuis les releases GitHub
  serve                         entrypoint du service : exec llama-server (usage interne)

Env:
  AIDROS_HOME  racine des données (défaut : /etc/aidros, %%ProgramData%%\Aidros sous Windows).
               AJEAN_HOME, le nom d'avant, reste LU : c'est la variable que les postes
               installés avant le 26/11 posent, et retirer ce nom effacerait leur mémoire.
               ⚠ Les deux noms sont deux variables DISTINCTES qui peuvent coexister ; celle
               qui gagne est AIDROS_HOME. Ne les pose pas à deux valeurs différentes.
  AIDROS_WORKSPACE  dossier où l'agent écrit (défaut : sous le home, puis le home de
                    l'utilisateur, puis un dossier temporaire). AJEAN_WORKSPACE, le nom
                    d'avant, reste LU ; le nom neuf gagne s'ils coexistent.
                    « aidros chat » pose les DEUX noms au dossier courant.
  EDITOR       éditeur pour 'aidros edit' (défaut : nano, notepad sous Windows)
`, Version)
}

func mustExit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "[err]", err)
		os.Exit(1)
	}
}

const (
	aidrosHomeEnv        = "AIDROS_HOME"
	ajeanHomeAvant       = "AJEAN_HOME"
	aidrosServiceEnv     = "AIDROS_SERVICE"
	ajeanServiceAvant    = "AJEAN_SERVICE"
	ajeanServiceNomAvant = "ajean-engine"

	aidrosDefautChemin = "/etc/default/aidros"
	ajeanDefautAvant   = "/etc/default/ajean"

	aidrosUnitePrefixe = "aidros-"
	ajeanUniteAvant    = "ajean-"
)

func AidrosHome() string {
	if h := os.Getenv(aidrosHomeEnv); h != "" {
		return h
	}
	if h := os.Getenv(ajeanHomeAvant); h != "" {
		return h
	}
	if h := readEtcDefault(); h != "" {
		return h
	}
	return defaultAidrosHome()
}

func readEtcDefault() string {
	for _, chemin := range []string{"/etc/default/aidros", "/etc/default/ajean"} {
		if h := lireDefautSous(chemin); h != "" {
			return h
		}
	}
	return ""
}

func lireDefautSous(chemin string) string {
	b, err := os.ReadFile(chemin)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		s = strings.TrimPrefix(s, "export ")
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == aidrosHomeEnv || k == ajeanHomeAvant {
			return strings.Trim(strings.TrimSpace(v), "\"'")
		}
	}
	return ""
}

func backendsDir() string { return filepath.Join(AidrosHome(), "backends") }
func binDir() string      { return filepath.Join(AidrosHome(), "bin") }
func presetsDir() string  { return filepath.Join(AidrosHome(), "presets") }

func memoryDir() string    { return projectMemoryDir(activeProjectSlug()) }
func modelsDir() string    { return filepath.Join(AidrosHome(), "models") }
func workspaceDir() string { return filepath.Join(AidrosHome(), "workspace") }

func scriptsDir() string { return filepath.Join(AidrosHome(), "scripts") }

func serviceName() string {
	if n := os.Getenv(aidrosServiceEnv); n != "" {
		return n
	}
	if n := os.Getenv(ajeanServiceAvant); n != "" {
		return n
	}
	return ajeanServiceNomAvant
}

const (
	aidrosEngineLogNom  = "aidros-engine.log"
	ajeanEngineLogAvant = "ajean-engine.log"
)

const (
	aidrosEngineTestLogNom  = "aidros-embedding-test.log"
	ajeanEngineTestLogAvant = "ajean-embedding-test.log"
)

func journalMoteurSous(nouveau, avant string) (ecrire, lire string) {
	ecrire = filepath.Join(AidrosHome(), nouveau)
	lire = ecrire
	if !isFile(lire) {
		if a := filepath.Join(AidrosHome(), avant); isFile(a) {
			lire = a
		}
	}
	return ecrire, lire
}

func journalMoteurDesDeuxNoms(nouveau, avant string) []string {
	return []string{
		filepath.Join(AidrosHome(), nouveau),
		filepath.Join(AidrosHome(), avant),
	}
}

var colorOn = isTerminal() && os.Getenv("NO_COLOR") == ""

func col(code, s string) string {
	if !colorOn {
		return s
	}
	return "\033[" + code + "m" + s + "\033[0m"
}
func bold(s string) string   { return col("1", s) }
func cyan(s string) string   { return col("1;36", s) }
func green(s string) string  { return col("32", s) }
func red(s string) string    { return col("31", s) }
func dim(s string) string    { return col("2", s) }
func yellow(s string) string { return col("33", s) }
