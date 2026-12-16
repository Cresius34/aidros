// aidros — single-binary LLM server manager + web UI for llama.cpp deployments.
// Point d'entrée réel : Main(), appelé par cmd/aidros (les métadonnées Windows
// .syso/go:generate vivent là-bas, dans le dossier du package main).
package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Version est NOTRE millésime, plus celui de l'amont. La scission est actée le
// 21/11 : v1.0.x de nathaninline est un projet SANS ANCRÊTRE COMMUN avec nous
// (racine sans parent, historique réécrit, 689 fichiers qui ne se recouvrent
// pas), et ses étiquettes v1.0.0→v1.0.10 vivent dans notre dépôt local sans
// être nos ancêtres. Reprendre sa base (« 0.20.1 ») n'a plus de sens : la base
// est la nôtre.
//
// La forme est à TROIS chiffres depuis la campagne du 24/11, et le cran
// de correctif vit ICI, plus dans buildFlavorSuffix. La raison est mesurée dans
// le code qui décide : sys_update.go:190 compare l'étiquette publiée à
// semver.Canonical(ensureV(Version)) — JAMAIS à displayVersion(). Une base à
// deux chiffres canonise donc en « v1.1.0 » : publier v1.2.0 laissait
// Compare > 0 pour toujours, la mise à jour s'offrant en boucle à un binaire
// qui reste à « 1.1 ». C'est le défaut de 0.8.0, que version_test.go existe
// pour empêcher, revenu par l'autre bout.
//
// LE CHIFFRE DU MILIEU MONTE, sur arbitrage de l'humain (24/11 pour 1.2.0,
// 30/11 pour 1.3.0). La règle des trois nombres tient — Majeur.fonction.correction —,
// le cran du milieu nomme la fonction touchée en profondeur, pas un correctif de
// plus.
//
// Jamais QUATRE chiffres : "1.3.0" + ".4" rendrait « 1.3.0.4 », que
// semver.IsValid refuse (mesuré avec tools/sonde-semver, la sonde versionnée) ;
// sys_update.go:185 rend alors l'erreur « tag de release inattendu » et il ne
// se propose plus jamais rien, silencieusement. Le nom du patch ne figure
// toujours pas dans le millésime (ordre de l'humain du 21/11) : il vit dans
// l'étiquette git.
const Version = "2.3.5"

// Main est le vrai main() du binaire (cmd/aidros ne fait que l'appeler).
func Main() {
	if parallelBuild() {
		mustExit(initParallelProfile())
	}
	// Rattache la console du terminal parent si on est lancé depuis un shell
	// (Windows : binaire GUI). Retourne false au double-clic (aucune console) →
	// on bascule alors sur l'expérience « application ». Hors Windows : toujours
	// true. À faire AVANT toute écriture.
	haveConsole := setupConsole()

	// Nettoie un éventuel binaire .old laissé par une mise à jour Windows.
	cleanupOldBinary()

	// Renomme les fichiers et dossiers qui portent encore le nom d'avant (ordre de
	// l'humain du 26/11 : « faire un renommage des ancienne version nominative vers
	// la nouvelle au lancement de l'exe »). Placé ICI, après le placement
	// d'AJEAN_HOME par initParallelProfile (parallel_profile.go:202) et avant la
	// première ouverture de la base : le build portable passe par cette même ligne,
	// mustExit n'interrompt que sur erreur. Une erreur de renommage se dit,
	// l'application démarre quand même — les chemins de lecture admettent l'ancien
	// nom (dbPath, aidrosDir).
	if n, err := migrateNomsMarque(); n > 0 || err != nil {
		if err != nil {
			fmt.Fprintf(os.Stderr, "[marque] renommage au lancement : %v (l'application démarre malgré tout)\n", err)
		}
		if n > 0 {
			fmt.Printf("[marque] %d fichier(s) ou dossier(s) ont quitté le nom d'avant\n", n)
		}
	}

	// La CLÉ bbolt de la conversation du mode, que migrate_noms ne sait pas
	// déplacer (il ne connaît que les fichiers). Placée ici, après les renommages
	// et avant LoadConversation (web_server.go:91) : le fil vivant et l'archive sont
	// lus sous le nom neuf dès la première lecture, et persist() réécrit le fil
	// vivant avec son id normalisé.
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
	// Double-clic sur le binaire (aucun argument, aucune console rattachée) → on
	// lance l'expérience « application » (UI web + navigateur + icône tray) plutôt
	// que d'afficher l'aide. Le binaire étant compilé en sous-système GUI, il n'y a
	// AUCUNE console à ce stade (donc plus de fenêtre noire). Lancé depuis un shell,
	// `aidros` sans argument garde son comportement d'aide.
	if noArgs && !haveConsole {
		mustExit(cmdApp(args))
		return
	}
	switch cmd {
	case "app":
		mustExit(cmdApp(args))
	case "start", "restart":
		// Un moteur sans BIN ni MODEL démarre, meurt, et systemd le relance en
		// boucle : l'utilisateur ne voyait qu'un « activating » rassurant et un
		// /health muet. On le dit AVANT de lancer le service.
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
	case "dialog-test": // banc d'essai de la boîte de dialogue de mise à jour (Windows)
		mustExit(cmdDialogTest(args))
	case "window-icon": // banc d'essai de l'icône de fenêtre (Windows)
		mustExit(cmdWindowIcon(args))
	case "cu-probe": // banc d'essai des outils du navigateur, sans modèle
		mustExit(cmdCUProbe(args))
	case "jean-sleep-test": // banc d'essai du sommeil, sur une copie de la mémoire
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
		// Avant la 0.20 : install / update / uninstall d'un llama.cpp au choix.
		// Le moteur est désormais livré avec Aidros ; on renvoie vers « engine ».
		fmt.Fprintf(os.Stderr, "%s « aidros llamacpp » n'existe plus : le moteur llama.cpp est livré avec Aidros et s'installe seul. Voir %s.\n\n",
			yellow("[info]"), bold("aidros engine"))
		mustExit(cmdEngine(nil))
	case "update":
		mustExit(cmdUpdate(args))
	case "where":
		mustExit(cmdWhere(args))
	case restartArg:
		// Sous-commande interne, absente de l'aide : l'accompagnateur détaché qui
		// attend la fermeture de l'app puis la relance.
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

// Les deux noms de la variable qui dit où vivent les données. AIDROS_HOME est celui
// d'aujourd'hui, écrit par NOUS partout où l'on pose ; AJEAN_HOME reste LU, car c'est
// un CONTRAT EXTÉRIEUR : la variable est posée par l'humain lui-même (mesuré chez Bekka :
// variable User ET Machine), et par les postes installés avant la campagne du 26/11. La
// retirer rendrait chaque poste amnésique — sa racine, donc sa mémoire.
//
// ⚠ Le bloc d'environnement du noyau est INSENSIBLE À LA CASSE : « ajean_home » et
// « AJEAN_HOME » sont la même entrée. Les deux ORTHOGRAPHES AIDROS_HOME et AJEAN_HOME
// sont en revanche deux entrées DISTINCTES qui coexistent (mesuré le 26/11 : PowerShell
// rend les deux valeurs l'une et l'autre). L'ordre ci-dessous décide donc CHEZ L'HUMAIN,
// sur chaque plateforme : le neuf gagne, c'est le sens d'une bascule.
const (
	aidrosHomeEnv  = "AIDROS_HOME"
	ajeanHomeAvant = "AJEAN_HOME"
	// Le nom neuf du service moteur. Son nom d'avant se lit dans AJEAN_SERVICE, que les
	// postes installés posent eux-mêmes et que l'installateur écrivait.
	aidrosServiceEnv     = "AIDROS_SERVICE"
	ajeanServiceAvant    = "AJEAN_SERVICE"
	ajeanServiceNomAvant = "ajean-engine"

	// Le FICHIER /etc/default/<nom>, la racine des données pour les invocations root.
	// Ce que NOUS écrivons passe au nom neuf (l'ordre du 26/11, et le commentaire de
	// l'installeur le disait déjà avant que le code ne le fasse) ; ce que NOUS lisons
	// admet les deux — readEtcDefault les parcourt dans cet ordre. Un poste installé
	// d'avant garde son fichier tel quel et retrouve sa racine.
	aidrosDefautChemin = "/etc/default/aidros"
	ajeanDefautAvant   = "/etc/default/ajean"

	// Le nom d'unité qu'un service EXTERNE de preset doit porter pour être pilotable
	// (EXTERNAL_SERVICE, voir backend_extservice.go). Le NEUF d'abord, l'ANCIEN encore
	// admis : la valeur est saisie dans un preset, et un preset écrit d'avant pointe
	// une unité qui s'appelle encore « ajean-… » sur le disque.
	aidrosUnitePrefixe = "aidros-"
	ajeanUniteAvant    = "ajean-"
)

// AjeanHome resolves the data directory.
// Précédence : $AIDROS_HOME → $AJEAN_HOME → /etc/default/aidros → /etc/default/ajean
// (unix) → défaut plateforme. Les deux noms à chaque étage : un poste d'avant ne porte
// que ceux-là, et rien ne le préviendrait qu'il vient de perdre sa racine.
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

// readEtcDefault lit la racine des données dans /etc/default/aidros, puis dans
// /etc/default/ajean — le fichier que l'installeur d'avant écrivait. Quiet on errors.
// Les DEUX fichiers et les DEUX clés : un poste installé d'avant ne porte que le nom
// d'hier, et l'installeur d'aujourd'hui peut n'en toucher aucun des deux.
func readEtcDefault() string {
	for _, chemin := range []string{"/etc/default/aidros", "/etc/default/ajean"} {
		if h := lireDefautSous(chemin); h != "" {
			return h
		}
	}
	return ""
}

// lireDefautSous lit la racine des données dans un fichier, sous le nom neuf d'abord
// puis sous celui d'hier : un fichier écrit par l'installeur d'avant ne porte que ce
// dernier, et il n'a rien qui le lui dise.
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

// Arborescence de $AJEAN_HOME. Elle tient en six dossiers, et rien d'autre :
// tout le reste (config, préférences, conversation, clés, drapeaux) vit dans la
// base bddtchat.db — voir store.go.
func backendsDir() string { return filepath.Join(AidrosHome(), "backends") }
func binDir() string      { return filepath.Join(AidrosHome(), "bin") }
func presetsDir() string  { return filepath.Join(AidrosHome(), "presets") }

// memoryDir est le dossier mémoire du projet ACTIF (memory/<slug>). Tout le code
// mémoire passe par ici : il hérite du cloisonnement par projet sans le savoir.
func memoryDir() string    { return projectMemoryDir(activeProjectSlug()) }
func modelsDir() string    { return filepath.Join(AidrosHome(), "models") }
func workspaceDir() string { return filepath.Join(AidrosHome(), "workspace") }

// scriptsDir est le dossier des scripts de l'agent : à côté de memory/presets,
// HORS du workspace. Le workspace est un bac à sable jetable (clones, tests) qu'un
// nettoyage peut raser ; les scripts qu'on veut CONSERVER vivent ici, protégés par
// guardDestructive (voir chat_scripts.go) contre toute suppression récursive.
func scriptsDir() string { return filepath.Join(AidrosHome(), "scripts") }

// serviceName est le nom de l'unité qui exécute llama-server. Son pendant est
// aidrosUnitName (« aidros-ui », « ajean-ui » avant la campagne du 26/11), qui
// sert l'interface.
//
// Le nom de CE service : « aidros-engine ». La variable qui le porte se lit sous les
// DEUX noms, et le nom d'hier reste le repli — c'est le nom que les postes installés
// avant la campagne posent eux-mêmes, et celui que leurs unités systemd, launchd et
// Windows portent SUR LE DISQUE. Le retirer laisserait un poste installé sans service :
// l'unité existerait, le binaire ne la nommerait plus.
//
// ⚠ Mesuré ce 26/11, la variable ne vit pas qu'en os.Getenv (mon commit du pont disait
// le contraire, je l'avais recopié sans relire) : elle est aussi la CLÉ du fichier
// /etc/default/*, la clé du dictionnaire EnvironmentVariables de la plist launchd, le
// jeton ${AJEAN_HOME}/ gravé dans chaque preset .env portable, et une CLÉ DE CONFIG en
// bbolt lue par migrate_019.go:265. Les surfaces que NOUS écrivons passent au nom neuf ;
// celles que NOUS lisons admettent les deux ; la valeur d'avant en base reste lue.
func serviceName() string {
	if n := os.Getenv(aidrosServiceEnv); n != "" {
		return n
	}
	if n := os.Getenv(ajeanServiceAvant); n != "" {
		return n
	}
	return ajeanServiceNomAvant
}

// Les JOURNAUX du moteur. Ordre de l'humain du 26/11 : « même ajean-engine.log
// doit changer de nom à sa génération ». Ces deux noms sont écrits EN DUR dans
// NOTRE code et écrits par NOUS : ils ne dérivent pas de serviceName(), donc ils
// ne portent AUCUN contrat extérieur — les renommer ne parle pas une langue que
// les postes ne parleraient pas.
//
// Ce qui DERIVE de serviceName() (sys_service_windows.go:44/:53/:60,
// sys_service_darwin.go:49/:161, sys_install_darwin.go:54) reste à son nom :
// ces chemins-là suivent AJEAN_SERVICE, la variable que les postes installés
// posent eux-mêmes. Les renommer, c'est la tranche « home et service », celle où
// l'humain a dit « on reliera les postes à nouveau » — pas celle-ci.
const (
	aidrosEngineLogNom  = "aidros-engine.log"
	ajeanEngineLogAvant = "ajean-engine.log"
)

const (
	aidrosEngineTestLogNom  = "aidros-embedding-test.log"
	ajeanEngineTestLogAvant = "ajean-embedding-test.log"
)

// journalMoteurSous rend DEUX chemins : celui d'ÉCRITURE — toujours le nom
// d'aujourd'hui, c'est ça « changer de nom à sa génération » — et celui de
// LECTURE, le neuf s'il existe, sinon celui d'hier. Patron de dbPath
// (store.go:83) : un poste qui n'a pas encore basculé doit retrouver ses lignes,
// pas repartir d'un journal vide. La migration du lancement renomme le fichier ;
// si elle échoue (journal tenu ouvert par une instance qui tourne, droits), la
// lecture retombe sur l'ancien et l'application démarre.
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

// journalMoteurDesDeuxNoms rend les DEUX chemins, pour les nettoyages :
// lcResetLog, appelée par lcDismiss (le bouton « masquer ») et par le démarrage
// d'un job. Effacer un seul nom laisserait l'autre en vie, et la tolérance de
// lecture le retrouverait : c'est exactement l'issue #37 qui revenait — l'erreur
// rouge d'une tentative ratée ressuscitée à chaque démarrage faute d'avoir
// effacé un fichier de côté.
func journalMoteurDesDeuxNoms(nouveau, avant string) []string {
	return []string{
		filepath.Join(AidrosHome(), nouveau),
		filepath.Join(AidrosHome(), avant),
	}
}

// Color helpers (ANSI). Disabled when stdout is not a TTY.
// NO_COLOR (convention no-color.org) coupe les couleurs même dans un terminal.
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
