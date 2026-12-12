package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// cluster_supervision_vue_test.go — MISSION 06, la page de supervision. Le cahier,
// l.631-637 : « Créer une page de supervision des Jobs : en cours ; en attente ;
// terminés ; échoués ; historique ; détails d'exécution ». Mesuré le 12/12 avant
// cette tranche : la carte du réseau ne rendait qu'UNE ligne de compte
// (« cluster.jobs_summary »), et rien au dépôt ne nommait les six rubriques.
//
// Les paniers ne sont pas réécrits ici : la table qui les décide est celle du dépôt
// (cluster_bail.go:39 et :47), jugée par cluster_job_paniers_test.go. Cette page les
// APPELLE, et c'est ce lien que ces filets gardent.

// Les six rubriques du cahier et l'endroit où chacune se lit. Les quatre paniers
// sont des éléments du gabarit ; l'historique et les détails d'exécution se peignent
// dans le bloc de détail, donc leur marque est une clé d'en-tête invoquée par le JS.
var rubriquesDuCahier = map[string]string{
	"en attente":     "cluster-filtre-en_attente",
	"en cours":       "cluster-filtre-en_cours",
	"terminés":       "cluster-filtre-termines",
	"échoués":        "cluster-filtre-echoues",
	"toutes":         "cluster-filtre-tous",
	"historique":     "cluster.jobs_history_head",
	"détails":        "cluster.jobs_executions_head",
	"ligne-de-comte": "cluster-jobs-summary",
}

// Les éléments que la page remplit, et ceux qui ne sont que de la mise en page :
// un id de groupe n'a aucune raison d'être nommé par le JS, l'exiger serait un
// rouge sans rapport avec le défaut cherché.
var elementsRemplisParLeJs = []string{
	"cluster-jobs-summary", "cluster-jobs-list", "cluster-job-detail",
}

var elementsDeMiseEnPage = []string{"cluster-jobs-filtres"}

// Les champs que le JS lit, par objet rendu.
var champsDeLaCarteDuJob = []string{
	"job_id", "etat", "priorite", "timeout_s", "mis_a_jour_le", "erreur",
	"requirements", "input", "artifact_ids", "resultat", "panier",
}
var champsDuDetail = []string{"jobs", "job", "evenements", "executions"}
var champsDeLExecution = []string{"execution_id", "tentative", "node_id", "debut", "fin", "progression_pct"}
var champsDeLEvenement = []string{"date", "type", "emetteur", "message"}

// constantePorteLaCle : « le Go écrit-il ce nom ? » se juge sous DEUX formes. La
// chaîne littérale ("etat": ...) et la constante qui la porte (cleRenduEtat =
// "etat", puis carte[cleRenduEtat] = ...). Mesuré à la relecture de ce filet : la
// carte du job écrit etat, priorite, timeout_s, erreur, requirements, input,
// artifact_ids, resultat par leurs CONSTANTES, jamais en littéraux. Un filet qui
// ne regarde que les littéraux rougit sur un code juste.
func constantePorteLaCle(source, cle string) bool {
	if strings.Contains(source, `"`+cle+`"`) {
		return true
	}
	porte := regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"` + regexp.QuoteMeta(cle) + `"`)
	declarees := porte.FindAllStringSubmatch(source, -1)
	if len(declarees) == 0 {
		return false
	}
	for _, m := range declarees {
		if strings.Contains(source, m[1]+":") || strings.Contains(source, "["+m[1]+"]") {
			return true
		}
	}
	return false
}

func lisLaListeDesJobs(t *testing.T) map[string]any {
	t.Helper()
	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster, nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET %s : %d, attendu 200 — %s", cheminDesJobsDuCluster, rendu.Code, rendu.Body.String())
	}
	var carte map[string]any
	if e := json.Unmarshal(rendu.Body.Bytes(), &carte); e != nil {
		t.Fatalf("la liste des jobs ne se relit pas : %v", e)
	}
	return carte
}

func jobDeLaListe(t *testing.T, carte map[string]any, jobID string) map[string]any {
	t.Helper()
	lues, estListe := carte[cleRenduJobs].([]any)
	if !estListe {
		t.Fatalf("la liste ne rend pas %q en tableau : %v", cleRenduJobs, carte[cleRenduJobs])
	}
	var vus []string
	for _, brute := range lues {
		carteJob, estCarte := brute.(map[string]any)
		if !estCarte {
			continue
		}
		if vu, _ := carteJob["job_id"].(string); vu == jobID {
			return carteJob
		}
	}
	for _, brute := range lues {
		if carteJob, estCarte := brute.(map[string]any); estCarte {
			vus = append(vus, carteJob["job_id"].(string))
		}
	}
	t.Fatalf("le job %q n'est pas dans la liste rendue (%v)", jobID, vus)
	return nil
}

// TestLaCarteDuJobRendSonPanier : la vue range les jobs sans réécrire la table des
// neuf états — elle lit le panier que le Go pose. Sans cette clé, un job reçu ne
// se range dans AUCUN filtre : la page affiche sa ligne de compte et se tait.
func TestLaCarteDuJobRendSonPanier(t *testing.T) {
	testHome(t)

	parEtat := map[string]string{
		jobAccepte:  panierEnAttente,
		jobEnFile:   panierEnAttente,
		jobReserve:  panierEnAttente,
		jobEnCours:  panierEnCours,
		jobFinalise: panierEnCours,
		jobReussi:   panierTermines,
		jobEchoue:   panierEchoues,
		jobAnnule:   panierTermines,
		jobPerdu:    panierTermines,
	}
	if len(parEtat) != 9 {
		t.Fatalf("ma table d'attentes porte %d lignes, attendu 9", len(parEtat))
	}

	// Écrits d'ABORD, lus ensuite : la liste rend le magasin tel qu'il est au
	// moment du GET. Lu avant l'écriture, le job n'y est pas et le filet meurt
	// sur sa propre fixture.
	attentes := map[string]string{}
	for etat, panier := range parEtat {
		attentes[jobAvecEtat(t, etat)] = panier
	}
	if len(attentes) != 9 {
		t.Fatalf("%d jobs écrits, attendu 9 : deux états ont rendu le même identifiant", len(attentes))
	}

	cartes := lisLaListeDesJobs(t)
	for id, panier := range attentes {
		carte := jobDeLaListe(t, cartes, id)
		vu, presente := carte[cleRenduPanier]
		if !presente {
			t.Errorf("la carte du job %q ne rend aucune clé %q : la page ne saurait le ranger dans un panier",
				id, cleRenduPanier)
			continue
		}
		if chaine, estChaine := vu.(string); !estChaine || chaine != panier {
			t.Errorf("job %q rendu %v, attendu %q : la page le rangerait dans le mauvais panier", id, vu, panier)
		}
	}
}

// TestLaCarteDuJobNeJetteAucunEtat : un état que la table ne connaît pas doit
// quand même rendre un panier, sinon le job compte à la ligne de compte et ne
// apparaît dans aucun filtre.
func TestLaCarteDuJobNeJetteAucunEtat(t *testing.T) {
	testHome(t)
	id := jobAvecEtat(t, "un-etat-demain")
	carte := jobDeLaListe(t, lisLaListeDesJobs(t), id)
	if vu, _ := carte[cleRenduPanier].(string); vu != panierAutres {
		t.Errorf("un état inconnu rend le panier %q, attendu %q", vu, panierAutres)
	}
}

// TestLaPageDeSupervisionAFaitLesSixRubriquesDuCahier : les paniers au gabarit,
// l'historique et les détails d'exécution au JS. Un nom renommé d'un seul côté
// laisse la rubrique vide sans une ligne nulle part.
func TestLaPageDeSupervisionAFaitLesSixRubriquesDuCahier(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "13c-cluster.js")

	var manquent []string
	for rubrique, marque := range rubriquesDuCahier {
		dansGabarit := strings.Contains(gabarit, `id="`+marque+`"`)
		dansLeJs := strings.Contains(vue, `'`+marque+`'`) || strings.Contains(vue, `"`+marque+`"`)
		if !dansGabarit && !dansLeJs {
			manquent = append(manquent, rubrique+" → "+marque)
		}
	}
	if len(manquent) > 0 {
		sort.Strings(manquent)
		t.Errorf("%d rubrique(s) du cahier (l.631-637) ne se lisent nulle part : %v", len(manquent), manquent)
	}
	if len(rubriquesDuCahier) < 7 {
		t.Fatalf("%d marques pour les six rubriques du cahier, attendu au moins 7", len(rubriquesDuCahier))
	}
	t.Logf("%d marques des rubriques du cahier relues", len(rubriquesDuCahier))
}

// TestLaPageSeChargeAvecLaCarte : la page vit dans la carte du réseau. Casser
// l'appel laisse la fonction définie et le reste du filet muet. Les DEUX voies de
// rendu doivent la demander : registre allumé comme registre éteint, sinon un
// poste sans cluster garde une section vide.
func TestLaPageSeChargeAvecLaCarte(t *testing.T) {
	vue := sourceJs(t, "13c-cluster.js")
	corps := regexp.MustCompile(`(?s)async function loadCluster\(\)\s*\{[\s\S]*?\n\}`).FindString(vue)
	if corps == "" {
		t.Fatal("loadCluster introuvable dans 13c-cluster.js : le filet ne lit plus rien")
	}
	if n := strings.Count(corps, "chargeLesJobsDuMagasin();"); n != 2 {
		t.Errorf("chargeLesJobsDuMagasin() appelée %d fois dans loadCluster, attendu 2 : une voie de rendu laisserait la page de supervision vide", n)
	}
	if !strings.Contains(vue, "async function chargeLesJobsDuMagasin(") {
		t.Error("chargeLesJobsDuMagasin est appelée sans être définie en asynchrone : le magasin ne serait jamais lu")
	}
	for _, garde := range []string{cheminDesJobsDuCluster, "encodeURIComponent", "data-detail"} {
		if !strings.Contains(vue, garde) {
			t.Errorf("le JS de la supervision ne nomme pas %s : il demanderait le magasin hors de la route, ou collerait un identifiant dans une URL sans le garder", garde)
		}
	}
}

// TestLesFiltresNommentLesPaniersDuGo : les paniers sont écrits en toutes lettres
// dans le JS pour que le gabarit les nomme par id. Recollés d'un seul côté, ils
// font un filtre qui n'affiche JAMAIS rien — vert au compilateur, vide à l'écran.
func TestLesFiltresNommentLesPaniersDuGo(t *testing.T) {
	vue := sourceJs(t, "13c-cluster.js")
	gabarit := sourceGabaritDeLInterface(t)

	paniersDuGo := []string{panierEnAttente, panierEnCours, panierTermines, panierEchoues, panierAutres}
	if len(paniersDuGo) != 5 {
		t.Fatalf("la table des paniers du dépôt rend %d noms, attendu 5", len(paniersDuGo))
	}

	corps := regexp.MustCompile(`(?s)function compteDesPaniers\(jobs\)\s*\{[\s\S]*?\n\}`).FindString(vue)
	if corps == "" {
		t.Fatal("compteDesPaniers introuvable dans 13c-cluster.js : le filet ne lit plus rien")
	}
	ecrits := regexp.MustCompile(`([a-z_]+):\s*0`).FindAllStringSubmatch(corps, -1)
	if len(ecrits) != 5 {
		t.Errorf("%d paniers écrits dans compteDesPaniers, attendu 5 : un panier renommé côté JS compte à part", len(ecrits))
	}
	lus := map[string]bool{}
	for _, m := range ecrits {
		lus[m[1]] = true
	}
	for _, nom := range paniersDuGo {
		if !lus[nom] {
			t.Errorf("le JS ne compte pas le panier %q que le Go écrit : les jobs de cet état ne rentreraient dans aucune ligne", nom)
		}
		if nom == panierAutres {
			continue
		}
		if !strings.Contains(gabarit, `id="cluster-filtre-`+nom+`"`) {
			t.Errorf("le gabarit n'a pas de pastille pour le panier %q : le compte s'affiche, le filtre n'existe pas", nom)
		}
		if !strings.Contains(vue, `'`+nom+`'`) {
			t.Errorf("le JS ne nomme nulle part la chaîne %q : le filtre du gabarit ne retrouverait aucun job", nom)
		}
	}
}

// champsHorsDuJob : ce que le JS de la CARTE lit et qui n'appartient pas à la
// payload des jobs — la carte du registre (d.registre, d.materiel, ses compteurs,
// sa fenêtre d'appairage). Mesuré à l'extraction le 12/12 : 34 noms lus par le JS,
// 25 de la payload des jobs, ces 9-là hors d'elle. Un nom qui ne rentre ni ici ni
// dans mes tables est un champ que la page lirait sans que la route l'écrive : le
// garde de couverture le dit. (r.json et r.status ne sortent pas de l'extracteur,
// qui ne suit que les récepteurs de la réponse, pas l'objet HTTP.)
var champsHorsDuJob = map[string]bool{
	"registre": true, "materiel": true, "vivants": true, "sans_vie": true,
	"seuil_sans_vie_lu": true, "jeton": true, "fenetre_appairage": true,
	"duree_minutes": true, "total": true,
}

// TestLeJSNeLitAucunChampInvente : la page lit la carte du job, son détail, ses
// exécutions et ses événements. Un nom lu par le JS que la route n'écrit pas ne
// fait aucune erreur, il rend la ligne muette. Chaque nom est donc confronté au
// Go qui l'écrit, sous la forme littérale OU par sa constante.
//
// Le filet part du JS, pas de mes tables : extraire mes propres noms et les
// contrôler les uns par les autres ne garde rien. Un champ ajouté à la page sans
// mise à jour du filet ressort ici.
func TestLeJSNeLitAucunChampInvente(t *testing.T) {
	vue := sourceJs(t, "13c-cluster.js")
	source := sourceFichierGo(t, "cluster_job_route.go")

	lus := map[string]bool{}
	for _, m := range regexp.MustCompile(`\b(?:d|j|job|e)\.([a-z_][a-z0-9_]*)`).FindAllStringSubmatch(vue, -1) {
		lus[m[1]] = true
	}
	if len(lus) < 34 {
		t.Fatalf("%d nom(s) lu(s) par le JS de la carte, attendu au moins 34 : l'extracteur ne suit plus le fichier", len(lus))
	}

	declares := map[string]bool{}
	for _, champ := range append(append(append(append([]string{}, champsDeLaCarteDuJob...),
		champsDuDetail...), champsDeLExecution...), champsDeLEvenement...) {
		declares[champ] = true
	}
	if len(declares) != 25 {
		t.Fatalf("%d champs dans mes tables, attendu 25", len(declares))
	}
	if len(champsHorsDuJob) != 9 {
		t.Fatalf("%d noms hors payload, attendu 9", len(champsHorsDuJob))
	}

	var inventes, horsTables []string
	for champ := range lus {
		if champsHorsDuJob[champ] {
			continue
		}
		if !declares[champ] {
			horsTables = append(horsTables, champ)
			continue
		}
		if !constantePorteLaCle(source, champ) {
			inventes = append(inventes, champ)
		}
	}
	if len(horsTables) > 0 {
		sort.Strings(horsTables)
		t.Errorf("%d nom(s) lu(s) par le JS que mes tables ne nomment pas : %v — le filet ne garderait plus ce champ, ajoute-le à la table de son objet",
			len(horsTables), horsTables)
	}
	if len(inventes) > 0 {
		sort.Strings(inventes)
		t.Errorf("%d nom(s) lu(s) par la page que la route des jobs n'écrit pas : %v — la ligne resterait muette sans une plainte",
			len(inventes), inventes)
	}

	// L'envers : un champ de mes tables que le JS ne lit plus. Sans ce garde, la
	// table grossit de champs que plus personne n'affiche et le filet reste vert.
	var nonLus []string
	for champ := range declares {
		if !strings.Contains(vue, champ) {
			nonLus = append(nonLus, champ)
		}
	}
	if len(nonLus) > 0 {
		sort.Strings(nonLus)
		t.Errorf("%d nom(s) de mes tables que le JS ne lit pas : %v", len(nonLus), nonLus)
	}
	if !constantePorteLaCle(source, cleRenduPanier) {
		t.Errorf("la route ne déclare aucune clé %q : le panier du job ne sort pas du Go", cleRenduPanier)
	}
	t.Logf("%d noms lus par le JS : %d confrontés à la route, %d nommés hors payload du job",
		len(lus), len(declares), len(champsHorsDuJob))
}

// TestLesElementsDeLaPageSontLusParLeJS : le gabarit pose les éléments de la page.
// Un id renommé d'un seul côté peint dans le vide et le JS ne dit rien — il teste
// l'élément avant d'écrire, comme le reste de la carte.
func TestLesElementsDeLaPageSontLusParLeJS(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "13c-cluster.js")

	for _, id := range elementsRemplisParLeJs {
		if !strings.Contains(gabarit, `id="`+id+`"`) {
			t.Errorf("le gabarit ne pose aucun élément %q : la page de supervision a perdu une rubrique", id)
			continue
		}
		if !strings.Contains(vue, `'`+id+`'`) {
			t.Errorf("le JS ne nomme pas %q : le gabarit l'affiche, personne ne le remplit", id)
		}
	}
	for _, id := range elementsDeMiseEnPage {
		if !strings.Contains(gabarit, `id="`+id+`"`) {
			t.Errorf("le gabarit ne pose plus le groupe %q : les pastilles de filtre n'ont plus de conteneur", id)
		}
	}
	for _, nom := range []string{panierEnAttente, panierEnCours, panierTermines, panierEchoues, "tous"} {
		if !strings.Contains(gabarit, `id="cluster-filtre-`+nom+`"`) {
			t.Errorf("le gabarit n'a aucune pastille %q", nom)
		}
	}
	if !strings.Contains(vue, "'cluster-filtre-'") {
		t.Error("le JS ne construit plus les ids des pastilles par leur préfixe : un id renommé au gabarit ne ferait plus rougir le filet")
	}
}

// TestLaBulleDeLaSupervisionANomSaCle : la bulle d'aide de la rubrique neuve doit
// exister dans les sept langues, sinon l'écran affiche la clé en toutes lettres.
// Le filet des bulles du gabarit la compte ; celui-ci nomme CELLE-LÀ.
func TestLaBulleDeLaSupervisionANomSaCle(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))

	if n := strings.Count(gabarit, `data-i18n="cluster.jobs_help"`); n != 1 {
		t.Errorf("cluster.jobs_help marque %d élément(s) au gabarit, attendu 1", n)
	}
	for _, langue := range languesDuDictionnaire {
		if !clesDeFamille(t, blocs[langue], "cluster")["cluster.jobs_help"] {
			t.Errorf("%s : cluster.jobs_help absente, la bulle afficherait la clé en toutes lettres", langue)
		}
	}
}
