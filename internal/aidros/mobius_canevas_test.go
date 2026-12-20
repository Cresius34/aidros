package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cresius34/aidros/internal/trame"
)

// Filet de l'Orchestrateur Mobius (ordre de Julien du 17/12 : l'orchestrateur
// prend LA PLACE de « Mémoire sémantique » dans la barre d'onglets).
//
// Deux choses sont jugées ici, et les deux étaient ouvertes :
//
//  1. La page. Elle est écrite à la main sous ui/ et non assemblée, donc aucun
//     maillon de la chaîne générée ne la regarde. Sans ce filet, un //go:embed
//     oublié la servirait en 404 dans le calque, et l'humain verrait un rectangle
//     vide que le JS tient pour prêt (le 404 lu dans 26-onglets.js est exactement
//     ce piège, mesuré chez le fabricant des onglets).
//
//  2. Le GET du canevas. Sans lui, une trame rangée ne se relit pas : le GET de
//     la liste ne rend que des longueurs (« noeuds: 4 »), donc enregistrer marchait
//     et rouvrir perdait tout. Un aller-retour complet est le seul contrôle qui
//     distingue « la route répond » de « la page peut montrer la procédure ».
//
// Les filets d'avant qui nommaient l'état d'avant (`id="tab-memory"`,
// `id="mem-frame"`) ont été retournés dans parallel_delivery_test.go : l'ordre du
// 17/12 lève l'interdiction, la garder aurait fait rougir le code JUSTE.

const cheminDesTrames = "/api/trames"

// lireLaPageDeLOrchestrateur relit la page satellite sur le disque. Ce fichier n'est PAS généré
// (tools/assemble-ui ne le connait pas, mesuré : « semantic-memory » ×0 dans son
// main.go), donc le disque EST le servi, contrairement à ui/index.html.
func lireLaPageDeLOrchestrateur(t *testing.T) string {
	t.Helper()
	brut, err := os.ReadFile("ui/orchestrateur.html")
	if err != nil {
		t.Fatalf("relire ui/orchestrateur.html : %v", err)
	}
	return string(brut)
}

func TestLaPageDeLOrchestrateurEstEmbarqueeEtServie(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	table, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("relire web_server.go : %v", err)
	}
	source := string(table)

	// Embarquée : une page sous ui/ que //go:embed ne nomme pas n'est pas dans le
	// binaire, et uiFS.ReadFile la cherche quand même → 500 muet.
	ligneEmbed := ""
	for _, l := range strings.Split(source, "\n") {
		if strings.Contains(l, "//go:embed ui/index.html") {
			ligneEmbed = strings.TrimSpace(l)
			break
		}
	}
	if ligneEmbed == "" {
		t.Fatal("la directive //go:embed de ui/ est introuvable : le filet ne peut plus juger l'embarquement")
	}
	if !strings.Contains(ligneEmbed, "ui/orchestrateur.html") {
		t.Errorf("ui/orchestrateur.html n'est pas embarqué : la page serait absente du binaire (%s)", ligneEmbed)
	}

	// Routée : un handler sans appelant est du code mort que le linker emporte.
	// Non commentée, exigée telle quelle : un commentaire qui nomme la route la
	// nomme aussi, et un filet qui lit le source par son nom est satisfait par un
	// commentaire (leçon du dépôt, rejouée ici par la contre-épreuve C2).
	ligneRoute := ""
	for _, l := range strings.Split(source, "\n") {
		if strings.Contains(l, `"/orchestrateur"`) && !strings.HasPrefix(strings.TrimSpace(l), "//") {
			ligneRoute = strings.TrimSpace(l)
		}
	}
	if ligneRoute == "" {
		t.Fatal(`la route "/orchestrateur" n'est pas déclarée par une ligne jouée : le calque de la barre d'onglets afficherait un 404`)
	}
	if !strings.Contains(ligneRoute, "handleOrchestrateurPage") {
		t.Errorf("%s ne pointe pas sur handleOrchestrateurPage", ligneRoute)
	}

	// Servie : la route seule ne prouve pas la réponse.
	rendu := httptest.NewRecorder()
	handleOrchestrateurPage(rendu, httptest.NewRequest(http.MethodGet, "/orchestrateur", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET /orchestrateur : %d, attendu 200", rendu.Code)
	}
	if ct := rendu.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, attendu du HTML", ct)
	}
	if !strings.Contains(rendu.Body.String(), page[:200]) {
		t.Error("la réponse n'est pas la page relue sur le disque")
	}

	// La méthode : HEAD sert au test d'encadrement de l'iframe (tabEnCadrePermis).
	// Le refuser condamnerait l'onglet sur un serveur qui sert très bien la page.
	rendu = httptest.NewRecorder()
	handleOrchestrateurPage(rendu, httptest.NewRequest(http.MethodHead, "/orchestrateur", nil))
	if rendu.Code != http.StatusOK {
		t.Errorf("HEAD /orchestrateur : %d, attendu 200 — le test d'encadrement de l'iframe lirait un refus", rendu.Code)
	}
}

// TestLesOngletsPortentLOrchestrateur juge le GÉNÉRÉ : c'est ui/index.html qui
// part au navigateur, et la leçon du 12/12 est qu'une clé ou un JS non régénéré
// reste hors du binaire tout en étant juste dans ui/src.
func TestLesOngletsPortentLOrchestrateur(t *testing.T) {
	servi, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatalf("relire le servi ui/index.html : %v", err)
	}
	texte := string(servi)

	for _, voulu := range []string{`id="tab-mobius"`, `id="satellite-frame"`, `id="satellite-tab"`, "Orchestrateur Mobius", "/orchestrateur"} {
		if n := strings.Count(texte, voulu); n == 0 {
			t.Errorf("%q absent du servi : la barre d'onglets ne montrerait pas l'orchestrateur", voulu)
		}
	}

	// L'état d'avant ne survit pas : « Mémoire sémantique » a quitté la BARRE (le
	// lien du menu latéral et la carte, eux, sont gardés — ordre du 17/12).
	for _, interdit := range []string{`id="tab-memory"`, `id="mem-frame"`, "tabs.memory", "tabMemoirePret", "tabRelireLaMemoire", "TAB_MEMORY_URL"} {
		if n := strings.Count(texte, interdit); n > 0 {
			t.Errorf("%q survit %d fois dans le servi : l'onglet a changé de place, le code d'avant aussi — régénérer (go run ../../tools/assemble-ui ui)", interdit, n)
		}
	}

	// Le lien de la mémoire reste le chemin d'entrée de la mémoire : le retirer
	// aurait volé la page à l'humain en même temps que l'onglet. La DÉCLARATION
	// complète avec sa valeur, et non le nom seul : renommer l'aide des deux côtés
	// laisse le JS marcher et la sous-chaîne survivre (contre-épreuve C9), alors
	// que ce qui doit tenir est l'URL que l'onglet ouvre.
	for _, garde := range []string{`href="/semantic-memory"`, "goTab('memoire')", "var TAB_MEMOIRE_URL = '/semantic-memory'", "var TAB_MOBIUS_URL = '/orchestrateur'"} {
		if n := strings.Count(texte, garde); n == 0 {
			t.Errorf("%q absent du servi : la mémoire n'aurait plus de porte depuis l'app", garde)
		}
	}
}

// TestLaCleDeLOrchestrateurDansLesSeptLangues : la clé de l'onglet est traduite ou
// absente, jamais laissée en toutes lettres à l'écran. Le dictionnaire est relu par
// ses blocs, et non par des bornes au doigt : la leçon du 21/11 est qu'arrêter la
// lecture à la fin du fichier fait courir le bloc « fr » jusqu'au bout, donc une clé
// absente du français passait en croyant l'anglais.
func TestLaCleDeLOrchestrateurDansLesSeptLangues(t *testing.T) {
	i18n := sourceJs(t, "00a-i18n-data.js")
	blocs := blocsDeLangue(t, i18n)

	var absentes, vides []string
	for _, langue := range languesDuDictionnaire {
		bloc, ok := blocs[langue]
		if !ok {
			absentes = append(absentes, langue+" (bloc introuvable)")
			continue
		}
		valeur, trouvee := valeurDeCle(bloc, "tabs.mobius")
		if !trouvee {
			absentes = append(absentes, langue)
			continue
		}
		if strings.TrimSpace(valeur) == "" {
			vides = append(vides, langue)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("tabs.mobius absente de %d langue(s) sur %d : %v — l'onglet afficherait la clé", len(absentes), len(languesDuDictionnaire), absentes)
	}
	if len(vides) > 0 {
		t.Errorf("tabs.mobius vide dans %v : l'onglet n'aurait plus de titre", vides)
	}

	// La clé d'avant ne traîne pas : une clé que plus personne n'invoque reste
	// comptée dans les totaux que d'autres filets vérifient.
	for _, langue := range languesDuDictionnaire {
		if valeur, trouvee := valeurDeCle(blocs[langue], "tabs.memory"); trouvee {
			t.Errorf("tabs.memory survit en %s (%q) : l'onglet a changé de nom, la clé aussi", langue, valeur)
		}
	}

	t.Logf("tabs.mobius traduite dans les %d langues", len(languesDuDictionnaire))
}

// listeSousCle rend la liste d'une clé, et rend t.Error au lieu de paniquer si la
// clé n'est pas une liste : un filet qui panique ne nomme pas ce qui cloche.
func listeSousCle(t *testing.T, lu map[string]any, cle string) []any {
	t.Helper()
	v, ok := lu[cle].([]any)
	if !ok {
		t.Errorf("%v sous %q, attendu une liste", lu[cle], cle)
		return nil
	}
	return v
}

// trameDuCanevasDeTest : l'aller-retour a besoin d'une trame QUE ValiderTrame
// accepte. Deux nœuds du registre et un lien de leurs extrémités nommées : le
// registre refuse une extrémité qu'il ne connaît pas (codeSortieInconnue), donc le
// corps se construit avec les noms du dépôt (« sortie », « entree »), pas les miens.
func trameDuCanevasDeTest(id string) *trame.Trame {
	return &trame.Trame{
		SchemaVersion: trame.SchemaVersion,
		ID:            id,
		Nom:           "canevas " + id,
		Declencheur:   trame.Declencheur{Type: "manuel"},
		Noeuds: []trame.Noeud{
			{ID: "e", Type: "entree", Intitule: "Départ", Position: trame.Position{X: 120, Y: 80}},
			{ID: "s", Type: "sortie", Intitule: "Fin", Position: trame.Position{X: 460, Y: 240}},
		},
		Liens: []trame.Lien{{De: "e", Sortie: "sortie", Vers: "s", Entree: "entree"}},
	}
}

func deposerLaTrame(t *testing.T, id string) {
	t.Helper()
	assemblerLesTrames()
	if e := ecrireLaTrame(trameDuCanevasDeTest(id)); e != nil {
		t.Fatalf("ranger la trame de test : %+v", e)
	}
}

// TestLeCanevasRelitLesNoeudsEtLesLiens est le filet du GET : la séance du 17/12
// mesurait qu'aucune route ne rend les nœuds ni les liens, donc la page pouvait
// enregistrer une procédure sans jamais la revoir.
func TestLeCanevasRelitLesNoeudsEtLesLiens(t *testing.T) {
	testHome(t)
	deposerLaTrame(t, "canevas-aller-retour")

	rendu := httptest.NewRecorder()
	handleTrames(rendu, httptest.NewRequest(http.MethodGet, cheminDesTrames+"?trame_id=canevas-aller-retour", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET du canevas : %d — %s", rendu.Code, rendu.Body.String())
	}

	var lu map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &lu); err != nil {
		t.Fatalf("relire le rendu : %v", err)
	}

	noeuds, ok := lu["noeuds"].([]any)
	if !ok || len(noeuds) != 2 {
		t.Fatalf("noeuds = %v, attendu 2 nœuds rendus en liste", lu["noeuds"])
	}
	if n := len(listeSousCle(t, lu, "liens")); n != 1 {
		t.Errorf("liens = %d, attendu 1", n)
	}

	premier, ok := noeuds[0].(map[string]any)
	if !ok {
		t.Fatalf("le nœud rendu n'est pas un objet : %T", noeuds[0])
	}
	position, ok := premier["position"].(map[string]any)
	if !ok {
		t.Fatalf("position absente du nœud : le canevas perdrait la place des nœuds (%v)", premier)
	}
	if position["x"] != float64(120) || position["y"] != float64(80) {
		t.Errorf("position relue = %v, attendu x=120 y=80", position)
	}
	if premier["intitule"] != "Départ" {
		t.Errorf("intitule relu = %v, attendu « Départ »", premier["intitule"])
	}

	if valide, ok := lu["passe_valider"].(bool); !ok || !valide {
		t.Errorf("passe_valider = %v, attendu true sur une trame du registre", lu["passe_valider"])
	}
	if refus, ok := lu["refus_de_valider"].(string); !ok || refus != "" {
		t.Errorf("refus_de_valider = %v, attendu vide", lu["refus_de_valider"])
	}
}

// TestLeCanevasNommeLeRefusDeValider tient deux choses que le premier jet ignorait.
//
// D'abord le CODE : un refus renvoyé en 422 aurait empêché d'OUVRIR la procédure,
// alors que le canevas doit la montrer et dire ce qui cloche — une trame rangée avant
// un changement de registre serait devenue illisible.
//
// Ensuite la FORME : un error marshalle en {}, donc « refus_de_valider": {} » aurait
// été lu comme un motif par la page et comme rien par l'humain. Le motif se nomme en
// toutes lettres, comme le POST du même fichier le fait déjà (sendJSON(..., *e)).
func TestLeCanevasNommeLeRefusDeValider(t *testing.T) {
	testHome(t)
	assemblerLesTrames()

	// Écrite par putJSON et non par ecrireLaTrame : le magasin refuse lui-même une
	// trame invalide, il faudrait donc la tricher deux fois. Là, elle est rangée
	// telle qu'elle se relira sur un poste dont le registre a bougé.
	abimee := trameDuCanevasDeTest("canevas-abime")
	abimee.Noeuds = []trame.Noeud{{ID: "f", Type: "type-qui-nexiste-plus", Position: trame.Position{X: 10, Y: 10}}}
	if err := putJSON(bkTrames, cleDeLaTrame(abimee.ID), abimee); err != nil {
		t.Fatalf("ranger la trame abîmée : %v", err)
	}

	rendu := httptest.NewRecorder()
	handleTrames(rendu, httptest.NewRequest(http.MethodGet, cheminDesTrames+"?trame_id=canevas-abime", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET d'une trame invalide : %d, attendu 200 — le canevas doit pouvoir l'ouvrir (%s)", rendu.Code, rendu.Body.String())
	}

	var lu map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &lu); err != nil {
		t.Fatalf("relire le rendu : %v", err)
	}
	if valide, ok := lu["passe_valider"].(bool); !ok || valide {
		t.Errorf("passe_valider = %v, attendu false sur un type absent du registre", lu["passe_valider"])
	}
	refus, ok := lu["refus_de_valider"].(string)
	if !ok {
		t.Fatalf("refus_de_valider = %#v, attendu une phrase lisible : un error marshalle en {} et la page n'a rien à afficher", lu["refus_de_valider"])
	}
	if strings.TrimSpace(refus) == "" {
		t.Error("refus_de_valider vide alors que passe_valider est false : le défaut serait muet")
	}
	if n := len(listeSousCle(t, lu, "noeuds")); n != 1 {
		t.Errorf("noeuds = %d sur une trame invalide, attendu 1 : le refus ne doit pas effacer la procédure", n)
	}
}

// TestLeCanevasRefuseUneTrameInconnue : un identifiant qui n'est pas dans la liste
// se nomme, il ne rend pas une procédure vide que la page peindrait en canevas neuf.
func TestLeCanevasRefuseUneTrameInconnue(t *testing.T) {
	testHome(t)
	assemblerLesTrames()

	rendu := httptest.NewRecorder()
	handleTrames(rendu, httptest.NewRequest(http.MethodGet, cheminDesTrames+"?trame_id=introuvable", nil))
	if rendu.Code != http.StatusNotFound {
		t.Fatalf("GET d'une trame absente : %d, attendu 404", rendu.Code)
	}
	var refus ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
		t.Fatalf("relire le refus : %v — %s", err, rendu.Body.String())
	}
	if refus.Code != "trame_inconnue" {
		t.Errorf("code = %q, attendu trame_inconnue", refus.Code)
	}
}

// TestLaPageNeNommeAucuneFonctionMorte : la page satellite est écrite à la main
// et non assemblée, donc aucun maillon de la chaîne générée ne la regarde, et
// `node --check` ne voit pas un `onclick` qui appelle une fonction absente : la
// syntaxe est bonne, l'appel échoue à l'exécution, sans message. Leçon du 23/11
// jouée sur la page du tchat (loadRemote survit à la suppression de son fichier,
// le tableau mourait sur ReferenceError) : ici c'est le bouton « Ranger la
// trame » qui appelait ranger() alors que la fonction s'appelle rangerTrame().
//
// Le jugement porte sur TOUS les segments d'un attribut d'événement, pas sur son
// premier : le menu contextuel écrit « rangerTrame();dessinerScene();fermerMenu()
// », et ne lire que le premier segment laisserait passer un défaut au troisième.
// La clé du filet est le NOM de la fonction absente, jamais un mot du message.
func TestLaPageNeNommeAucuneFonctionMorte(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	definies := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*(?:async\s+)?function\s+([A-Za-z_$][\w$]*)`).FindAllStringSubmatch(page, -1) {
		definies[m[1]] = true
	}
	if len(definies) < 60 {
		t.Fatalf("seulement %d fonctions trouvées dans la page : le filet ne peut plus juger les appels", len(definies))
	}

	// Un gestionnaire d'événement, sous ses deux formes : l'attribut du balisage
	// et la chaîne construite par le JS du menu contextuel.
	gestionnaires := regexp.MustCompile(`on(?:click|input|change|submit|keydown|keyup|wheel|mousedown|mousemove|mouseup|contextmenu)\s*=\s*"([^"]*)"`)
	appel := regexp.MustCompile(`^return\s+`)
	nommer := regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*\(`)

	vus := 0
	for _, g := range gestionnaires.FindAllStringSubmatch(page, -1) {
		for _, segment := range strings.Split(g[1], ";") {
			segment = strings.TrimSpace(segment)
			segment = appel.ReplaceAllString(segment, "")
			m := nommer.FindStringSubmatch(segment)
			if m == nil {
				continue
			}
			vus++
			if !definies[m[1]] {
				t.Errorf("bouton mort : %q est appelé par %q, aucune fonction de ce nom dans la page", m[1], segment)
			}
		}
	}
	if vus < 30 {
		t.Errorf("seulement %d appels jugés sur %d fonctions définies : le filet ne regarde plus la page", vus, len(definies))
	}
}

// TestLaPageDemarreSansCle : le serveur ouvre l'API quand aucune clé n'est
// posée (requireWebAuth, web_auth.go : « if hash == "" { next(w, r) } »). Exiger
// la clé AVANT le premier appel fermait la page d'un poste sans clé : le registre
// des types n'arrivait pas, la palette restait vide, et l'humain lisait une
// invite à ranger une clé que le serveur ne demande pas. La clé se tolère à
// l'ouverture et se nomme à l'échec 401, là où le serveur l'a vraiment exigée.
func TestLaPageDemarreSansCle(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	demarrer := regexp.MustCompile(`(?s)function\s+demarrer\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if demarrer == nil {
		t.Fatal("la fonction demarrer est introuvable : le filet ne peut plus juger l'ouverture de la page")
	}
	if strings.Contains(demarrer[1], "return") {
		t.Errorf("demarrer retourne avant d'appeler le serveur : %s", strings.TrimSpace(demarrer[1]))
	}
	if !strings.Contains(demarrer[1], "chargerRegistre()") || !strings.Contains(demarrer[1], "chargerListes()") {
		t.Error("demarrer ne charge plus le registre et les listes : la page s'ouvrirait sans types ni procédures")
	}

	// La clé garde sa place : c'est le 401 qui la nomme, pas l'absence locale.
	if !strings.Contains(page, "e.statut===401?tr('msg_cle')") {
		t.Error("le 401 ne nomme plus la clé : l'humain lirait un message technique là où le serveur demande une clé")
	}
}

// TestLeBoutonAjouterNeDependPasDuneTrameOuverte : le « + » créait un nœud dans
// etatPage.trame, qui vaut null tant qu'aucune procédure n'est rangée ni ouverte.
// Sur un poste neuf — le premier que voit l'humain — le premier clic sur « + »
// levait donc une exception, sans rien afficher : la palette se fermait, aucun
// nœud n'apparaissait. Leçon du 22/11 rejouée (un symbole présent n'est pas une
// voie ouverte) : ici la voie existait, elle menait à une valeur absente.
//
// Le garde-fou est jugé sur la DÉCLARATION avec sa valeur, et la trame vide
// appelée par son nom : une garde qui invente un littéral ne peuplerait pas les
// champs que sauverTrame exige (schema_version, declencheur).
func TestLeBoutonAjouterNeDependPasDuneTrameOuverte(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	corps := regexp.MustCompile(`(?s)function\s+ajouterNoeud\([^)]*\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if corps == nil {
		t.Fatal("ajouterNoeud est introuvable : le filet ne peut plus juger le bouton « + »")
	}
	if !strings.Contains(corps[1], "if(!etatPage.trame)etatPage.trame=trameVide();") {
		t.Errorf("ajouterNoeud ne se garde pas d'une trame absente : un poste neuf lève à son premier clic — %s", strings.TrimSpace(corps[1]))
	}
	if !strings.Contains(page, "function trameVide()") {
		t.Error("trameVide n'est plus définie : la garde du « + » n'aurait rien à poser")
	}

	// Le garde-fou des gestes, lui, ne se juge pas sur un mot : il doit précéder
	// la capture du pointeur, sinon il ne sert à rien (voir le filet d'après).
	if n := strings.Count(page, "geste=null"); n < 4 {
		t.Errorf("« geste=null » apparaît %d fois : les controles de la scene ne sont plus gardes du panoramique", n)
	}
}

// TestLesControlesDeLaSceneGardentLeurClic : brancherLesGestes appelle
// scene.setPointerCapture sur tout appui qui n'est pas un nœud. La capture
// redirige le « click » vers la scène : le onclick d'AUCUN contrôle posé dans la
// scène ne se joue — ni le « + », ni zoom, ni recadrer, ni ranger, ni mini-carte.
// Le symptôme vu par l'humain : « le bouton + ne permet pas de créer de nœud ».
//
// Le filet exige donc que le garde-fou vienne AVANT le premier
// setPointerCapture : un garde-fou écrit après la capture ne garde rien. Il nomme
// la classe du bouton, pas un mot du message.
func TestLesControlesDeLaSceneGardentLeurClic(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	geste := regexp.MustCompile(`(?s)function\s+brancherLesGestes\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if geste == nil {
		t.Fatal("brancherLesGestes est introuvable : le filet ne peut plus juger les gestes de la scène")
	}
	corps := geste[1]

	// Les garde-fous se cherchent par leur FORME, pas par le contenu de leur liste :
	// un préfixe qui nomme « .ajout » ferait sonner « garde-fou disparu » dès que
	// .ajout quitte la liste, et le contrôle au nom du bouton ne serait atteignable
	// depuis aucune casse (mesuré 18/12 : C4 rougissait sur l'autre message).
	// .boutons-scene est l'ancre : c'est la barre des boutons de la scène, celle que
	// la capture du pointeur tue. Les autres garde-fous (la note, le menu) n'ont pas
	// à précéder la capture, ils ne sont pas sous elle.
	gardes := regexp.MustCompile(`if\(cible\.closest&&cible\.closest\('([^']*)'\)\)\{geste=null;`).FindAllStringSubmatch(corps, -1)
	capture := strings.Index(corps, "scene.setPointerCapture")
	if capture < 0 {
		t.Fatal("scene.setPointerCapture est introuvable : le filet ne sait plus où se joue la capture")
	}
	ouGarde, liste := -1, ""
	for _, g := range gardes {
		if strings.Contains(g[1], ".boutons-scene") {
			ouGarde = strings.Index(corps, g[0])
			liste = g[1]
			break
		}
	}
	if ouGarde < 0 {
		t.Fatal("le garde-fou des contrôles de la scène a disparu : la capture du pointeur mangerait leur clic")
	}
	if ouGarde > capture {
		t.Errorf("le garde-fou vient après la capture du pointeur (%d > %d) : les boutons de la scène ne répondraient plus", ouGarde, capture)
	}
	for _, nom := range []string{".boutons-scene", ".ajout", "#palette", "#mini-carte"} {
		if !strings.Contains(liste, nom) {
			t.Errorf("%s n'est plus gardé : son clic partirait dans le panoramique de la scène", nom)
		}
	}

	// La place du bouton se juge ici : il était à droite, dans l'emprise de la
	// mini-carte (right:14, bottom:14, 196×126). Les sept langues du message
	// disaient « en bas à gauche » ; c'est le CSS qui mentait, pas le texte.
	regle := regexp.MustCompile(`(?m)^\.ajout\{([^}]*)\}`).FindStringSubmatch(page)
	if regle == nil {
		t.Fatal("la règle CSS de .ajout est introuvable : le filet ne peut plus juger sa place")
	}
	if strings.Contains(regle[1], "right:") {
		t.Errorf(".ajout est ancré à droite : il retomberait sur la mini-carte — %s", regle[1])
	}
	if !strings.Contains(regle[1], "left:") {
		t.Errorf(".ajout n'est plus ancré à gauche, là où les sept langues du message le placent — %s", regle[1])
	}
}

// TestLesBoutonsDuNoemNeSontPasTronques : la carte d'un nœud ne doit pas rogner
// ce qui se dessine hors de sa boîte. Les boutons se posent à top:-13px, les
// broches d'entrée à left:-6px et celles de sortie à left:(largeur-5)px : les
// trois débordent la carte, et une règle overflow:hidden sur .noem les coupe
// chacun à moitié (mesuré 18/12, capture de l'humain : « une partie du visuel
// est tronquée, les boutons qui apparaissent quand on survole »).
//
// Le clipsage ne disparaît pas pour autant : la pastille d'assurance porte
// white-space:nowrap et déborderait la carte. Il descend sur .noem .barre, la
// rangée qui la porte. Le filet juge donc les DEUX règles, une qui interdit et
// une qui exige : retirer l'une ou l'autre rougit.
//
// La barre se montre aussi quand le nœud EST choisi, pas seulement au survol :
// sans le sélecteur .noem.choisi, le survol est le seul accès, et un nœud choisi
// puis survolé par hasard perd ses boutons dès que le pointeur le quitte.
func TestLesBoutonsDuNoemNeSontPasTronques(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	regleDe := func(declaree string) string {
		m := regexp.MustCompile(`(?m)^\Q` + declaree + `\E\{([^}]*)\}`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("la règle CSS de %s est introuvable : le filet ne peut plus juger la carte", declaree)
		}
		return m[1]
	}

	if carte := regleDe(".noem"); strings.Contains(carte, "overflow:hidden") {
		t.Errorf(".noem clipse sa propre boîte : les boutons (top:-13px) et les broches (left:-6px) seraient tronqués — %s", carte)
	}
	if barre := regleDe(".noem .barre"); !strings.Contains(barre, "overflow:hidden") {
		t.Errorf(".noem .barre ne clippe plus : la pastille nowrap déborderait la carte — %s", barre)
	}

	boutons := regleDe(".boutons-noem")
	if !regexp.MustCompile(`z-index:\s*\d+`).MatchString(boutons) {
		t.Errorf(".boutons-noem n'a plus de z-index : la première broche du nœud, posée en haut, passerait sur ses boutons — %s", boutons)
	}

	affichage := regexp.MustCompile(`(?m)^(\.noem[^{]*)\{display:flex\}`).FindStringSubmatch(page)
	if affichage == nil {
		t.Fatal("la règle qui rend les boutons visibles est introuvable : le filet ne peut plus juger leur accès")
	}
	if !strings.Contains(affichage[1], ".noem.choisi") {
		t.Errorf("les boutons ne se montrent qu'au survol (%s) : un nœud choisi n'y aurait plus accès", affichage[1])
	}
	if !strings.Contains(affichage[1], ":hover") {
		t.Errorf("le survol ne montre plus les boutons (%s) : rien ne les fait apparaître", affichage[1])
	}

	// Les boutons se montrent AU-DESSUS du nœud, avec un écart visible : posés trop
	// bas, ils chevauchent le haut de la carte et l'humain les juge « trop bas ».
	// La hauteur de la boîte se relit TOUTE dans les règles — bouton, rembourrage,
	// bordure : additionner un habillage codé en dur rendrait la mesure fausse le
	// jour où le rembourrage changerait, et un écart faux accuse un code juste.
	bouton := regexp.MustCompile(`(?m)^\.boutons-noem button\{[^}]*?height:\s*(\d+)px`).FindStringSubmatch(page)
	if bouton == nil {
		t.Fatal("la hauteur des boutons du nœud est introuvable : le filet ne peut plus juger leur hauteur")
	}
	hauteur := nombreDe(bouton[1])
	if m := regexp.MustCompile(`(?m)^\.boutons-noem\{[^}]*?padding:\s*(\d+)px`).FindStringSubmatch(page); m != nil {
		hauteur += 2 * nombreDe(m[1]) // les deux bords du rembourrage
	}
	if m := regexp.MustCompile(`(?m)^\.boutons-noem\{[^}]*?border:\s*(\d+)px`).FindStringSubmatch(page); m != nil {
		hauteur += 2 * nombreDe(m[1]) // les deux bordures
	}
	haut := regexp.MustCompile(`(?m)^\.boutons-noem\{[^}]*?top:\s*-(\d+)px`).FindStringSubmatch(page)
	if haut == nil {
		t.Fatal("le haut des boutons du nœud est introuvable (top négatif) : ils ne se poseraient plus au-dessus de la carte")
	}
	if ecart := nombreDe(haut[1]) - hauteur; ecart < 3 {
		t.Errorf("les boutons du nœud ne dégagent le haut de la carte que de %d px (top:-%d, boîte de %d) : ils collent au nœud, l'humain les juge trop bas", ecart, nombreDe(haut[1]), hauteur)
	}

	// Un appui sur un bouton ne doit pas devenir un geste de la scène : sinon la
	// capture du pointeur sur #scene détourne le clic et le bouton ne part jamais.
	// La voie lue est la liste des clics qui ne sont pas des gestes. La liste se
	// juge par ce qu'ELLE contient, pas par l'ordre de ses termes : les ranger
	// autrement garde le code juste, et un filet qui exigerait mon ordre rougirait
	// sur un tri. Deux termes nommés, pour que la garde ne se satisfasse pas d'un seul.
	gardeDesGestes := ""
	for _, liste := range regexp.MustCompile(`closest\('([^']+)'\)`).FindAllStringSubmatch(page, -1) {
		if strings.Contains(liste[1], ".boutons-scene") {
			gardeDesGestes = liste[1]
		}
	}
	if gardeDesGestes == "" {
		t.Fatal("la liste des clics qui ne sont pas des gestes est introuvable : le filet ne peut plus juger les boutons")
	}
	if !strings.Contains(gardeDesGestes, ".boutons-noem") {
		t.Errorf("un appui sur un bouton du nœud n'est pas écarté du geste de la scène (%s) : setPointerCapture sur #scene avalerait son clic, le bouton serait affiché et mort", gardeDesGestes)
	}

	// Le bouton « désactiver » passe l'absence comme second argument, et RIEN après :
	// une chaîne en troisième position rend `bose` vrai, le code touche .className sur
	// cette chaîne sans effet, et le nœud ne se redessine pas. Le clic ne partait déjà
	// pas ; le geste réparé, ce troisième argument eût été le second bouton mort.
	corps := regexp.MustCompile(`(?s)function\s+basculeDesactive\([^)]*\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if corps == nil {
		t.Fatal("basculeDesactive est introuvable : le filet ne peut plus juger le bouton")
	}
	if !strings.Contains(corps[1], "basculeDesactive2(id,null)") || strings.Contains(corps[1], "basculeDesactive2(id,null,") {
		t.Errorf("basculeDesactive ne passe plus (id,null) seul : un argument de plus est pris pour le commutateur du panneau, et le nœud ne se redessine pas — %s", strings.TrimSpace(corps[1]))
	}
}

// TestLaTrameNonRangeeSurviveAuChangementOnglet : l'ordre des onglets décharge la
// page. 26-onglets.js pose « cadre.src='about:blank' » — un vrai changement de
// page, pas une mise à hidden (le filet du 18/12 qui nomme about:blank l'écrit).
// Tout l'état du canevas meurt donc avec elle : l'humain ajoutait des nœuds,
// changeait d'onglet, revenait, et la scène était vide. Rien ne se rangeait tant
// que la procédure n'était pas enregistrée.
//
// Les gardes se jugent chacune dans la FONCTION qui les porte, jamais sur la page
// entière (leçon du 9/12 : une chaîne qui vit à deux endroits satisfait un test
// qui n'en vise qu'un).
func TestLaTrameNonRangeeSurviveAuChangementOnglet(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	// Le geste qui décharge la page doit être écouté : sans l'écoute, rien ne range.
	if n := strings.Count(page, "addEventListener('pagehide',rangerBrouillon)"); n != 1 {
		t.Errorf("pagehide écouté %d fois : la trame en cours ne serait pas rangée quand l'onglet décharge la page", n)
	}

	corps := regexp.MustCompile(`(?s)function\s+rangerBrouillon\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if corps == nil {
		t.Fatal("rangerBrouillon est introuvable : le filet ne peut plus juger le rangement")
	}
	if !strings.Contains(corps[1], "setItem(CLE_BROUILLON") {
		t.Errorf("rangerBrouillon n'écrit pas sous sa propre clé : %s", strings.TrimSpace(corps[1]))
	}
	// Une trame vide ne doit rien laisser : sinon la page se rouvrirait sur une
	// procédure vide et l'humain croirait à une reprise là où il n'y a rien.
	if !strings.Contains(corps[1], "removeItem(CLE_BROUILLON)") {
		t.Error("rangerBrouillon ne retire rien pour une trame vide : la page se rouvrirait sur une procédure vide")
	}

	// La reprise se joue à l'ouverture, et une seule fois : « Recharger » doit
	// rester le geste qui relit le magasin, pas celui qui ressaisit un brouillon.
	// Le drapeau se juge LU et POSÉ : chercher seulement son nom laissait vert un
	// corps qui le lit sans jamais le poser, donc qui se rejoue à chaque ouverture.
	demarrer := regexp.MustCompile(`(?s)function\s+demarrer\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if demarrer == nil {
		t.Fatal("demarrer est introuvable : le filet ne peut plus juger l'ouverture de la page")
	}
	if !strings.Contains(demarrer[1], "reprendre()") {
		t.Error("demarrer ne reprend plus le brouillon : la trame non rangée serait perdue au retour sur l'onglet")
	}
	reprendre := regexp.MustCompile(`(?s)function\s+reprendre\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if reprendre == nil {
		t.Fatal("reprendre est introuvable : le filet ne peut plus juger la reprise")
	}
	if !regexp.MustCompile(`repriseFaite\s*=\s*true`).MatchString(reprendre[1]) {
		t.Errorf("reprendre ne pose jamais son drapeau : la reprise se rejouerait à chaque ouverture, « Recharger » n'irait plus relire le magasin — %s", strings.TrimSpace(reprendre[1]))
	}
	// Une reprise sans nœud n'est pas une reprise : la garde vide doit refuser.
	if !strings.Contains(reprendre[1], "noeuds") {
		t.Error("reprendre ne vérifie pas la liste des nœuds : une reprise vide masquerait la scène")
	}

	// Ouvrir une procédure rangée, ou en commencer une neuve, écarte le brouillon :
	// sinon la page rouvrirait la dernière saisie au-dessus de ce que l'humain a choisi.
	for _, nom := range []string{"ouvrirTrame", "nouvelleTrame"} {
		corps := regexp.MustCompile(`(?s)(?:async\s+)?function\s+` + nom + `\([^)]*\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
		if corps == nil {
			t.Fatalf("%s est introuvable : le filet ne peut plus juger ce qui écarte le brouillon", nom)
		}
		if !strings.Contains(corps[1], "oublierBrouillon()") {
			t.Errorf("%s n'écarte pas le brouillon : la reprise passerait au-dessus de la procédure que l'humain vient d'ouvrir", nom)
		}
	}

	// La clé de la reprise ne doit pas être une clé qui vit déjà : le brouillon
	// écraserait la langue ou la clé de l'API rangées à côté. La page déclare les
	// quatre clés sur UNE ligne (« var CLE_LANGUE = …, CLE_BROUILLON = … ») : un
	// ancrage sur « ^var » ne mordrait que la première, et le filet se croirait
	// aveugle là où il juge (mesuré à la relecture, avant de jouer).
	cle := regexp.MustCompile(`\bCLE_BROUILLON\s*=\s*'([^']+)'`).FindStringSubmatch(page)
	if cle == nil {
		t.Fatal("CLE_BROUILLON est introuvable : le filet ne peut plus juger la clé du brouillon")
	}
	for _, voisine := range []string{"aidros-lang", "aidros-theme", "aidros-api-key"} {
		if cle[1] == voisine {
			t.Errorf("CLE_BROUILLON = %q, la clé de %s : le brouillon écraserait un réglage de la page", cle[1], voisine)
		}
	}

	// L'annonce de la reprise est TEMPORAIRE, pas la barre d'état du haut. Écrite
	// dans `etat`, elle y restait : l'humain relisait « la procédure non rangée a été
	// reprise » à CHAQUE ouverture tant que sa saisie n'était pas enregistrée, et le
	// prenait pour un texte étrange. La page a une aide pour ce qui passe : `toast`,
	// qui s'efface. La forme d'APPEL est exigée — un commentaire qui nomme `toast` ne
	// la satisfait pas (la leçon des filets qui acceptent un commentaire).
	if !regexp.MustCompile(`toast\(tr\('brouillon_repris'\)\)`).MatchString(page) {
		t.Error("la reprise ne s'annonce plus par le message qui s'efface : l'annonce resterait collée à la barre du haut et se relirait à chaque ouverture")
	}

	// Enregistrer la procédure écarte le brouillon. Le juge, lu avant d'écrire :
	// `rangerTrame` est purement géométrique (il replace les nœuds, n'écrit nulle
	// part), et `sauverTrame` n'effaçait rien — donc une saisie enregistrée gardait
	// son brouillon vivant, et l'annonce revenait à l'ouverture suivante.
	sauver := regexp.MustCompile(`(?s)function\s+sauverTrame\(\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if sauver == nil {
		t.Fatal("sauverTrame est introuvable : le filet ne peut plus juger la fin du brouillon")
	}
	if !strings.Contains(sauver[1], "oublierBrouillon()") {
		t.Errorf("sauverTrame n'écarte pas le brouillon : une procédure enregistrée garderait sa saisie en réserve, et son annonce reviendrait à chaque ouverture — %s", strings.TrimSpace(sauver[1]))
	}

	// Le mot de la reprise se lit dans les sept langues de la page, sinon l'humain
	// lit la clé là où on lui annonce que son travail est revenu.
	if n := strings.Count(page, "tr('brouillon_repris')"); n != 1 {
		t.Errorf("brouillon_repris appelée %d fois : la reprise se jouerait sans le dire, ou la clé serait morte", n)
	}
	blocs := blocsDeTRDeLaPage(t, page)
	var absentes, vides []string
	for _, langue := range languesDuDictionnaire {
		bloc, ok := blocs[langue]
		if !ok {
			absentes = append(absentes, langue+" (bloc introuvable)")
			continue
		}
		valeur, trouvee := valeurDeClePlate(bloc, "brouillon_repris")
		if !trouvee {
			absentes = append(absentes, langue)
			continue
		}
		if strings.TrimSpace(valeur) == "" {
			vides = append(vides, langue)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("brouillon_repris absente de %d langue(s) sur %d : %v — l'humain lirait la clé", len(absentes), len(languesDuDictionnaire), absentes)
	}
	if len(vides) > 0 {
		t.Errorf("brouillon_repris vide dans %v : rien n'annoncerait la reprise", vides)
	}

	t.Logf("brouillon rangé à pagehide, repris une fois à l'ouverture, écarté à l'ouverture d'une procédure ; mot dans les %d langues", len(languesDuDictionnaire))
}

// TestLaListeResteUneListeSansIdentifiant : le GET sans trame_id doit rester la
// liste. Le branchement du détail se décide sur un paramètre, et s'il mangeait le
// chemin sans paramètre, la colonne de gauche de la page serait vide.
func TestLaListeResteUneListeSansIdentifiant(t *testing.T) {
	testHome(t)
	deposerLaTrame(t, "canevas-liste")

	rendu := httptest.NewRecorder()
	handleTrames(rendu, httptest.NewRequest(http.MethodGet, cheminDesTrames, nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET de la liste : %d — %s", rendu.Code, rendu.Body.String())
	}
	var lu map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &lu); err != nil {
		t.Fatalf("relire la liste : %v", err)
	}
	if n, ok := lu["trames_total"].(float64); !ok || n < 1 {
		t.Errorf("trames_total = %v, attendu au moins 1", lu["trames_total"])
	}
	if _, ok := lu["noeuds"]; ok {
		t.Error("la liste rend « noeuds » en détail : la liste doit rester une liste")
	}
}

// TestLesPassesDeLOrchestrateurSeLisentParSaRoute : la page affichait l'onglet
// « Passes » avec la seule passe qu'elle venait de jouer. Les passes RANGÉES au
// magasin ne se relisaient donc jamais : après un rechargement, l'onglet
// s'annonçait « aucune passe jouée » alors que la procédure en comptait. La route
// existait depuis le branchement du 17/12 ; rien ne la branchait sur l'onglet.
//
// Deux choses sont jugées : la route rend bien les passes d'une trame (et pas
// celles d'une autre), et la page l'appelle quand l'onglet s'ouvre.
func TestLesPassesDeLOrchestrateurSeLisentParSaRoute(t *testing.T) {
	testHome(t)
	deposerLaTrame(t, "canevas-passes")
	deposerLaTrame(t, "canevas-passes-voisine")

	lu := func(id string) *trame.Trame {
		tr, ok := trameDuMagasin(id)
		if !ok {
			t.Fatalf("la trame de test %q n'est pas au magasin", id)
		}
		return tr
	}
	// La voisine est tissée AUSSI : sans elle, sauter le filtre du magasin ne
	// changerait aucun compte et la contre-épreuve P3 resterait verte sur une
	// fixture trop pauvre (leçon du 11/12, une contre-épreuve verte dénonce ma
	// fixture).
	for _, id := range []string{"canevas-passes", "canevas-passes-voisine"} {
		if e := ecrireLaPasse(tisserLaTrameDuMagasin(lu(id), nil)); e != nil {
			t.Fatalf("ranger la passe de %q : %+v", id, e)
		}
	}

	rendu := httptest.NewRecorder()
	handleTramePasses(rendu, httptest.NewRequest(http.MethodGet, "/api/trame/passes?trame_id=canevas-passes", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET des passes : %d — %s", rendu.Code, rendu.Body.String())
	}
	var vues map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &vues); err != nil {
		t.Fatalf("relire les passes : %v", err)
	}
	passes := listeSousCle(t, vues, "passes")
	if len(passes) != 1 {
		t.Fatalf("passes = %v, attendu la seule passe de « canevas-passes »", vues["passes"])
	}
	for _, p := range passes {
		obj, ok := p.(map[string]any)
		if !ok {
			t.Fatalf("une passe rendue n'est pas un objet : %T", p)
		}
		if obj["trame_id"] != "canevas-passes" {
			t.Errorf("une passe rendue vient de %v : le filtre par trame_id ne tient pas", obj["trame_id"])
		}
	}
	if n, ok := vues["passes_total"].(float64); !ok || int(n) != len(passes) {
		t.Errorf("passes_total = %v, attendu %d", vues["passes_total"], len(passes))
	}

	// Une autre procédure n'a pas à voir les passes de celle-ci : la page filtre
	// par trame_id, et le magasin doit honorer ce filtre.
	rendu = httptest.NewRecorder()
	handleTramePasses(rendu, httptest.NewRequest(http.MethodGet, "/api/trame/passes?trame_id=canevas-passes-absente", nil))
	if rendu.Code != http.StatusNotFound {
		t.Errorf("GET des passes d'une trame absente : %d, attendu 404 — %s", rendu.Code, rendu.Body.String())
	}

	page := lireLaPageDeLOrchestrateur(t)
	if !strings.Contains(page, "cheminDesPasses") && !strings.Contains(page, "'/api/trame/passes'") {
		t.Error("la page n'appelle plus /api/trame/passes : l'onglet « Passes » ne relirait rien du magasin")
	}
	corps := regexp.MustCompile(`(?s)function\s+choisirOnglet\(([^)]*)\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if corps == nil {
		t.Fatal("choisirOnglet est introuvable : le filet ne peut plus juger l'ouverture de l'onglet")
	}
	if !strings.Contains(corps[2], "chargerPasses") {
		t.Errorf("choisirOnglet ne charge pas les passes en ouvrant l'onglet : %s", strings.TrimSpace(corps[2]))
	}
}

// TestLaCleDesPassesDeLaPageDansLesSeptLangues : la table TR de cette page est
// PLATE (une clé sans point, « lbl_etapes »), contrairement à 00a-i18n-data.js
// (« tabs.mobius »). Elle est lue par blocs de langue bornés par le nom du bloc,
// jamais par des bornes au doigt : la leçon du 21/11 est qu'une borne de fin
// absente fait courir le bloc « fr » jusqu'au bout du fichier, donc une clé
// absente du français se croyait traduite en lisant l'anglais.
func TestLaCleDesPassesDeLaPageDansLesSeptLangues(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	blocs := blocsDeTRDeLaPage(t, page)
	if len(blocs) != len(languesDuDictionnaire) {
		t.Fatalf("%d blocs de langues trouvés dans la page, attendu %d : le filet ne peut plus juger TR", len(blocs), len(languesDuDictionnaire))
	}

	var absentes, vides []string
	for _, langue := range languesDuDictionnaire {
		bloc, ok := blocs[langue]
		if !ok {
			absentes = append(absentes, langue+" (bloc introuvable)")
			continue
		}
		valeur, trouvee := valeurDeClePlate(bloc, "lbl_etapes")
		if !trouvee {
			absentes = append(absentes, langue)
			continue
		}
		if strings.TrimSpace(valeur) == "" {
			vides = append(vides, langue)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("lbl_etapes absente de %d langue(s) sur %d : %v — l'onglet afficherait la clé", len(absentes), len(languesDuDictionnaire), absentes)
	}
	if len(vides) > 0 {
		t.Errorf("lbl_etapes vide dans %v : la ligne d'une passe n'aurait plus d'intitulé", vides)
	}

	t.Logf("lbl_etapes traduite dans les %d langues de la page", len(languesDuDictionnaire))
}

// nombreDe lit un entier CSS relevé par une expression régulière. Le motif a déjà
// filtré les chiffres ; si le texte n'en est pas, le filet le dit au lieu de
// poursuivre avec un zéro : une hauteur lue 0 rendrait un écart énorme, et le
// jugement passerait à côté (leçon du 11/12, un t.Logf sur un *int rendu « mesuré »).
func nombreDe(texte string) int {
	n, erreur := strconv.Atoi(texte)
	if erreur != nil {
		panic("le texte relevé n'est pas un entier : " + texte)
	}
	return n
}

// TestLaListeDesTachesResteDansLeMenuClassique fixe la frontière posée par l'humain
// le 18/12 : « garde le "Tâches" de la colonne de gauche, supprime la colonne dans
// Mobius ». Les DEUX moitiés se jugent : l'une sans l'autre, le filet ne dirait rien
// (tout partir, ou rien partir, passerait).
func TestLaListeDesTachesResteDansLeMenuClassique(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	// La moitié « supprime » : la page satellite ne demande plus la liste, ne la
	// range plus, n'en garde plus le conteneur. La voie d'APPEL est exigée AVEC SES
	// GUILLEMETS, pas le mot nu : la page satellite garde ses commentaires (strip.go
	// ne la dépouille pas), un commentaire écrivant /api/tasks ne doit pas la faire
	// revenir, et le mot nu se lirait aussi dans une phrase d'explication.
	for _, voie := range []string{
		"api('/api/tasks')",
		"listeTaches",
		"etatPage.taches",
	} {
		if n := strings.Count(page, voie); n != 0 {
			t.Errorf("Mobius contient encore %q %d fois : la colonne des tâches ferait de nouveau doublon avec le menu du bord — %s", voie, n, tourDeLaVoie(page, voie))
		}
	}

	// Les quatre clés ne nomment plus rien : l'intitulé de la colonne, son vide, sa
	// ligne, son bouton. Une clé qui survit sans usage enfle sept dictionnaires et
	// s'affiche à l'écran si quelqu'un la réinvoque un jour par erreur.
	for _, cle := range []string{"col_taches", "vide_taches", "lbl_dernier", "taches_lancer"} {
		if n := strings.Count(page, `"`+cle+`":`); n != 0 {
			t.Errorf("la clé %q survit %d fois dans la page satellite : plus personne ne l'invoque — %s", cle, n, tourDeLaVoie(page, `"`+cle+`":`))
		}
	}

	// La règle CSS de la puce d'état ne dessinait que cette liste.
	if regles := regexp.MustCompile(`(?m)^\.puce`).FindAllString(page, -1); len(regles) != 0 {
		t.Errorf("la règle CSS .puce survit %d fois : elle ne dessinait que les puces de la liste des tâches", len(regles))
	}

	// La moitié « garde » : le menu du bord reste le seul endroit qui règle une
	// tâche. Jugé dans le GABARIT (la source), pas dans le généré : `ui/index.html`
	// s'assemble, le contrat vit dans `ui/src/index.tmpl.html`.
	gabarit := sourceGabaritDeLInterface(t)
	for _, voie := range []string{`data-sec="tasks"`, `id="tasks-list"`, `id="tasks-pause-toggle"`} {
		if n := strings.Count(gabarit, voie); n == 0 {
			t.Errorf("le menu du bord ne porte plus %q : sa section TÂCHES aurait disparu, et Mobius ne l'a pas gardée — une tâche n'aurait plus où se régler", voie)
		}
	}
	if n := strings.Count(gabarit, "openTask("); n == 0 {
		t.Error("le menu du bord n'ouvre plus la fenêtre d'ajout d'une tâche : la section gardée serait une liste muette, sans réglage")
	}

	// Et sa voie VIVANTE : la section se remplit par le JS du menu, pas par la page
	// satellite. Couper la colonne n'a pas dû couper ce remplissage.
	tachesDuMenu := sourceJs(t, "16-tasks.js")
	for _, voie := range []string{"tasks-list", "tasks-pause-toggle", "/api/tasks"} {
		if n := strings.Count(tachesDuMenu, voie); n == 0 {
			t.Errorf("16-tasks.js ne nomme plus %q : la section gardée du menu n'aurait plus de voie pour se remplir", voie)
		}
	}

	t.Log("liste des tâches : gardée au menu du bord (gabarit + 16-tasks.js), retirée de Mobius")
}

// tourDeLaVoie rend la ligne où vit une chaîne. Un « trouvé 1 fois » sans l'endroit
// oblige à rouvrir le fichier à la main pour comprendre ce que le filet a vu.
func tourDeLaVoie(page, voie string) string {
	for i, ligne := range strings.Split(page, "\n") {
		if strings.Contains(ligne, voie) {
			ligne = strings.TrimSpace(ligne)
			if runes := []rune(ligne); len(runes) > 120 {
				ligne = string(runes[:120]) // par RUNES : la page est en UTF-8, couper
			} // en octets fend un accent en deux
			return "ligne " + strconv.Itoa(i+1) + " : " + ligne
		}
	}
	return "ligne introuvable"
}

// blocsDeTRDeLaPage découpe la table TR de la page satellite en ses blocs de
// langue. La page écrit un objet littéral par langue, ouvert par son code à deux
// lettres suivi de « : { ». La borne de fin est le début du bloc SUIVANT : sans
// elle, le dernier bloc déborde et une clé absente se croyait présente (leçon du
// 21/11, déjà jouée sur 00a-i18n-data.js).
func blocsDeTRDeLaPage(t *testing.T, page string) map[string]string {
	t.Helper()
	ouverture := regexp.MustCompile(`(?m)^\s*([a-z]{2}):\s*\{`)
	trouvailles := ouverture.FindAllStringSubmatchIndex(page, -1)
	if len(trouvailles) == 0 {
		t.Fatal("aucun bloc de langue trouvé dans TR : le filet ne peut plus juger les traductions")
	}
	blocs := map[string]string{}
	for i, m := range trouvailles {
		fin := len(page)
		if i+1 < len(trouvailles) {
			fin = trouvailles[i+1][0]
		}
		blocs[page[m[2]:m[3]]] = page[m[1]:fin]
	}
	return blocs
}

// valeurDeClePlate relit une clé d'un objet littéral de la page. La table de la
// page est plate : « "cle": "valeur" », sans point. valeurDeCle, elle, est écrite
// pour les clés à point de 00a-i18n-data.js et ne mordrait pas ici.
func valeurDeClePlate(bloc, cle string) (string, bool) {
	m := regexp.MustCompile(`(?m)^\s*"` + regexp.QuoteMeta(cle) + `"\s*:\s*"((?:[^"\\]|\\.)*)"`).FindStringSubmatch(bloc)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// TestLaBoucleQuiChercheUnIdentifiantLeFaitAvancer : unIdLibre faisait son « rang++
// » HORS de sa boucle, puis « for(;;) » sur le meme identifiant. Le compteur ne
// bougeant pas dans la boucle, le test se repetait a l'identique : des qu'un noeud
// portait deja le prochain identifiant, la page tournait sans fin dans le clic. Vu
// par l'humain le 19/12 : « ca fige quand tu cliques dans un noeud ». Le chemin
// d'entree est le brouillon local — 969d37d l'a pose, il rend des noeuds nommes n1,
// n2... sur une page ou var rang repart a 0 a chaque ouverture.
//
// Quatre choses ne se jugent pas ici, et les juger aurait interdit une reparation
// juste : le NOM du compteur (un renommage n'a rien casse), la FORME du mot-cle
// (for ou while), la TAILLE de la ligne, et le PLAFOND (une boucle bornee rend le
// meme service qu'une boucle qui avance). La propriete jugee est celle que l'humain
// ressent : la boucle doit finir. Donc une boucle sans plafond doit avancer son
// compteur, DANS la boucle — un « rang++ » ecrit apres elle ne la fait pas avancer,
// c'est meme la casse d'origine ; les accolades sont appariees pour le savoir.
func TestLaBoucleQuiChercheUnIdentifiantLeFaitAvancer(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	corps := regexp.MustCompile(`(?s)function\s+unIdLibre\s*\(\s*\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if corps == nil {
		t.Fatal("unIdLibre est introuvable : le filet ne peut plus juger l'identifiant pose sur un noeud")
	}

	boucle, trouvee := corpsDeLaBoucle(corps[1])
	if !trouvee {
		t.Fatal("aucune boucle dans unIdLibre : le filet ne sait plus juger sa sortie")
	}
	tete := teteDeLaBoucle(boucle)

	if !strings.Contains(boucle, "noeudParId") {
		t.Error("la boucle ne consulte plus les noeuds poses : elle rendrait un identifiant deja pris")
	}
	if borne(tete) {
		return
	}

	compteur := regexp.MustCompile(`["']n["']\s*\+\s*([A-Za-z_$][\w$]*)`).FindStringSubmatch(boucle)
	if compteur == nil {
		t.Fatal("l'identifiant ne s'appuie plus sur un compteur dans une boucle sans plafond : rien ne prouve qu'elle avance")
	}
	nom := compteur[1]
	if regexp.MustCompile(`(?:\+\+|--)\s*`+nom+`\b|\b`+nom+`\s*(?:\+\+|--|\+=)`).FindString(boucle) == "" {
		t.Errorf("la boucle teste 'n'+%s et le rend sans jamais avancer %s : elle tourne sans fin des que l'identifiant est pris", nom, nom)
	}
}

// borne dit si la tete d'une boucle porte une condition de sortie : un « for(;;) »
// n'en porte aucune, un « for(var i=0;i<400;i++) » en porte une. Un plafond rend la
// terminaison evidente, personne n'a alors a exiger l'avancement du compteur.
func borne(tete string) bool {
	return strings.Contains(tete, "<") || strings.Contains(tete, ">") || strings.Contains(tete, "!=")
}

// teteDeLaBoucle rend ce qui se lit entre les parentheses de la boucle, en
// appariant les parentheses : un « for(;;) » rend « ;; », un
// « for(var i=0;i<400;i++) » rend la ligne entiere, y compris un appel de fonction
// dans la condition. La tete ne sert qu'a savoir si la boucle est bornee ;
// l'avancement se cherche dans la boucle entiere, car « for(;;rang++) » avance
// depuis sa tete sans etre bornee pour autant.
func teteDeLaBoucle(boucle string) string {
	p := strings.IndexByte(boucle, '(')
	if p < 0 {
		return boucle
	}

	i := p + 1
	profondeur := 1
	for i < len(boucle) && profondeur > 0 {
		if boucle[i] == '(' {
			profondeur++
		}
		if boucle[i] == ')' {
			profondeur--
			if profondeur == 0 {
				break
			}
		}
		i++
	}
	return boucle[p+1 : min(i, len(boucle))]
}

// corpsDeLaBoucle rend la premiere boucle for ou while du texte, de son mot-cle a
// son accolade fermee. Les accolades sont appariees, car une expression reguliere
// non gloutonne s'arreterait a la premiere accolade fermee : une boucle qui en
// contient une (un bloc if, un litteral) perdrait sa ligne d'avancement et
// rougirait sans faute. Le second retour dit si une boucle a ete trouvee — « pas de
// boucle » se lit comme un filet ampute, jamais comme un verdict.
func corpsDeLaBoucle(texte string) (string, bool) {
	ou := regexp.MustCompile(`(?:for|while)\s*\(`).FindStringIndex(texte)
	if ou == nil {
		return "", false
	}

	i := ou[1]
	profondeur := 1
	for i < len(texte) && profondeur > 0 {
		if texte[i] == '(' {
			profondeur++
		}
		if texte[i] == ')' {
			profondeur--
		}
		i++
	}
	for i < len(texte) && (texte[i] == ' ' || texte[i] == '\t') {
		i++
	}
	if i >= len(texte) || texte[i] != '{' {
		return "", false
	}

	i++
	profondeur = 1
	for i < len(texte) && profondeur > 0 {
		if texte[i] == '{' {
			profondeur++
		}
		if texte[i] == '}' {
			profondeur--
			if profondeur == 0 {
				break
			}
		}
		i++
	}
	if profondeur != 0 {
		return "", false
	}
	return texte[ou[0] : i+1], true
}
