package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Filets de la vue « Nœuds du cluster » (mission 05 du cahier, INTERFACE l.546-555).
//
// Le cahier exige une vue de supervision portant sept champs : nom, adresse,
// système, version, état, rôles, dernière activité. Cette vue traverse trois
// langages — la route Go qui rend le JSON, le dictionnaire de sept langues, le JS
// qui le peint — et rien dans le dépôt ne gardait les coutures :
//
//   - la parité des clés sur les SEPT langues n'est gardée que pour la page
//     mémoire (i18n_marque_test.go), jamais pour le dictionnaire de l'interface ;
//     tools/verify-i18n ne lit que fr et en (mesuré : « Reference (fr) 1594 keys,
//     en 1594/1594 »). Une clé oubliée en néerlandais ressort verte et affiche le
//     français à l'écran sans que personne le voie ;
//   - les clés JSON que la route rend sont relues par le JS sous forme de chaînes :
//     renommer un champ côté Go peint des nœuds sans le dire ;
//   - la valeur de vie est une CHAÎNE comparée dans le JS à une constante Go. Go ne
//     compile pas cette couture : la changer d'un seul côté marque tous les nœuds
//     « sans vie » de l'autre.
//
// La carte est jugée EN EXÉCUTION (carteDuRegistre, cluster_assemblage_test.go :
// un vrai httptest sur la route), pas en cherchant des chaînes dans un source Go :
// une constante omissible peut disparaître du binaire sans que l'appel disparaisse,
// et un grep sur le source ne voit ni le omitempty ni le clusterSansSecrets.
//
// blocsDeLangue, sourceJs et noeudDeTest viennent d'autres fichiers de test du
// même paquet : réutilisés, pas refaits.

var languesDuDictionnaire = []string{"fr", "en", "es", "de", "it", "nl", "pt"}

// les sept champs que le cahier nomme, sous le nom que la route rend.
var champsDuCahier = []string{
	"nom_affiche", "hote", "systeme", "version", "etat", "roles", "derniere_vue",
}

// clesDeFamille rend les clés d'une famille dans un bloc de langue, et rougit si
// la même y est écrite deux fois : la seconde écrase la première à l'écran.
func clesDeFamille(t *testing.T, bloc, famille string) map[string]bool {
	t.Helper()
	retrouvées := regexp.MustCompile(`(?m)^\s*"`+regexp.QuoteMeta(famille)+`(\.[A-Za-z0-9_.]+)":\s*"`).FindAllStringSubmatch(bloc, -1)
	cles := map[string]bool{}
	for _, m := range retrouvées {
		cle := famille + m[1]
		if cles[cle] {
			t.Errorf("la clé %q est écrite deux fois dans la même langue : la seconde écrase la première", cle)
		}
		cles[cle] = true
	}
	return cles
}

// TestClesClusterDansLesSeptLangues : la parité que personne ne gardait.
func TestClesClusterDansLesSeptLangues(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	attendu := clesDeFamille(t, blocs["fr"], "cluster")
	if len(attendu) < len(champsDuCahier) {
		t.Fatalf("seulement %d clés cluster en français : la vue n'a plus de quoi rendre les %d champs du cahier", len(attendu), len(champsDuCahier))
	}
	for _, langue := range languesDuDictionnaire {
		cles := clesDeFamille(t, blocs[langue], "cluster")
		if len(cles) != len(attendu) {
			t.Errorf("%s porte %d clés cluster, le français en porte %d : cette langue afficherait le français sans que personne le voie", langue, len(cles), len(attendu))
			continue
		}
		var manquantes []string
		for cle := range attendu {
			if !cles[cle] {
				manquantes = append(manquantes, cle)
			}
		}
		if len(manquantes) > 0 {
			sort.Strings(manquantes)
			t.Errorf("%s : %d clés cluster absentes, que le français a : %v", langue, len(manquantes), manquantes)
		}
	}
	t.Logf("clés cluster : %d dans chacune des %d langues", len(attendu), len(languesDuDictionnaire))
}

// TestClesClusterInvoqueesExistent : une clé posée dans le gabarit ou le JS doit
// exister dans TOUTES les langues. applyI18n et t() retombent sur la clé elle-même
// ou sur le français : le trou est invisible à l'écran.
func TestClesClusterInvoqueesExistent(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "13c-cluster.js")

	invoquees := map[string]bool{}
	for _, m := range regexp.MustCompile(`data-i18n(?:-[a-z-]+)?="(cluster\.[a-z0-9_.]+)"`).FindAllStringSubmatch(gabarit, -1) {
		invoquees[m[1]] = true
	}
	// Dans le JS, la clé est toujours une chaîne entre apostrophes. La lire par la
	// chaîne et non par l'appel laisse la place aux ternaires
	// (`t(vivant ? 'cluster.alive' : 'cluster.dead')`) comme aux appels à plusieurs
	// arguments (`tp('cluster.summary', a, b, c)`), qu'un regex collé à la
	// parenthèse fermante ne voit pas.
	for _, m := range regexp.MustCompile(`'(cluster\.[a-z0-9_.]+)'`).FindAllStringSubmatch(vue, -1) {
		invoquees[m[1]] = true
	}
	if len(invoquees) < len(champsDuCahier) {
		t.Fatalf("seulement %d clés cluster invoquées par la vue : elle ne rend plus les %d champs du cahier", len(invoquees), len(champsDuCahier))
	}

	var absentes []string
	for cle := range invoquees {
		for _, langue := range languesDuDictionnaire {
			if !strings.Contains(blocs[langue], `"`+cle+`":`) {
				absentes = append(absentes, langue+" / "+cle)
			}
		}
	}
	if len(absentes) > 0 {
		sort.Strings(absentes)
		t.Errorf("%d appels sans clé dans le dictionnaire : %v", len(absentes), absentes)
	}
	t.Logf("%d clés cluster invoquées, toutes définies dans les %d langues", len(invoquees), len(languesDuDictionnaire))
}

// TestAucuneCleClusterMorte : l'autre côté de la couture. Une clé que plus rien
// n'appelle reste dans sept blocs et n'affiche jamais rien.
func TestAucuneCleClusterMorte(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	appels := sourceGabaritDeLInterface(t) + sourceJs(t, "13c-cluster.js")

	var mortes []string
	for cle := range clesDeFamille(t, blocs["fr"], "cluster") {
		if !strings.Contains(appels, cle) {
			mortes = append(mortes, cle)
		}
	}
	if len(mortes) > 0 {
		sort.Strings(mortes)
		t.Errorf("%d clés cluster que plus rien n'appelle, en %d langues chacune : %v", len(mortes), len(languesDuDictionnaire), mortes)
	}
}

// TestLaRouteRendLesSeptChampsDuCahier : le cahier ne veut pas une vue décorative.
// La carte est jouée pour de vrai avec un nœud inscrit, et LUE COMME LE JS LA LIT :
// une chaîne dans un coin du fichier ne prouverait rien, `omitempty` peut la rendre
// absente de la réponse.
func TestLaRouteRendLesSeptChampsDuCahier(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeud := noeudDeTest("vue-des-sept-champs", roleHub)
	noeud.PortInterface = 18090
	if _, e := sInscritChezLeHub(noeud, "", true); e != nil {
		t.Fatalf("inscrire un nœud pour la vue : %s — %s", e.Code, e.Message)
	}

	lignes := lignesDeLaCarte(t)
	if len(lignes) != 1 {
		t.Fatalf("%d nœuds sur la carte, attendu 1", len(lignes))
	}
	ligne := lignes[0]

	var absents []string
	for _, champ := range champsDuCahier {
		valeur, presente := ligne[champ]
		if !presente {
			absents = append(absents, champ)
			continue
		}
		if valeur == nil || valeur == "" {
			absents = append(absents, champ+" (vide)")
		}
	}
	if len(absents) > 0 {
		sort.Strings(absents)
		t.Errorf("%d champs du cahier ne sortent pas de la carte : %v — la vue afficherait « ? » ou rien", len(absents), absents)
	}

	var lus []string
	for _, m := range regexp.MustCompile(`\bn\.([a-z_]+)`).FindAllStringSubmatch(sourceJs(t, "13c-cluster.js"), -1) {
		if m[1] == "length" {
			continue
		}
		if _, presente := ligne[m[1]]; !presente {
			lus = append(lus, m[1])
		}
	}
	if len(lus) > 0 {
		uniq := map[string]bool{}
		for _, c := range lus {
			uniq[c] = true
		}
		var triees []string
		for c := range uniq {
			triees = append(triees, c)
		}
		sort.Strings(triees)
		t.Errorf("le JS lit %d clés que la carte ne rend pas pour un nœud inscrit : %v", len(triees), triees)
	}
	t.Logf("%d champs du cahier rendus par la route en execution, tous relus dans le JS", len(champsDuCahier))
}

// TestLaVieDuNoeudSeComprendDesDeuxCotes : la valeur de vie est une chaîne comparée
// dans le JS à une constante Go. Go ne compile pas cette couture.
func TestLaVieDuNoeudSeComprendDesDeuxCotes(t *testing.T) {
	vivant := regexp.MustCompile(`vieRegistreVivant\s*=\s*"([^"]+)"`).FindStringSubmatch(sourceFichierGo(t, "cluster_registre.go"))
	if vivant == nil {
		t.Fatal("la valeur de vie du registre est introuvable : le filet ne voit plus le contrat")
	}

	vue := sourceJs(t, "13c-cluster.js")
	if !strings.Contains(vue, `'`+vivant[1]+`'`) {
		t.Errorf("le JS ne compare plus la vie du nœud à %q : le registre la rend, l'écran marquerait tous les nœuds « sans vie »", vivant[1])
	}
	if !strings.Contains(vue, "n.vie ===") {
		t.Error("le JS ne compare plus n.vie : la chaîne de vie n'est lue d'aucune clé de la carte")
	}

	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	if _, e := sInscritChezLeHub(noeudDeTest("vue-de-la-vie", roleAgent), "", true); e != nil {
		t.Fatalf("inscrire un nœud : %s — %s", e.Code, e.Message)
	}
	lignes := lignesDeLaCarte(t)
	if len(lignes) != 1 {
		t.Fatalf("%d nœuds sur la carte, attendu 1", len(lignes))
	}
	if rendu, ok := lignes[0]["vie"].(string); !ok || rendu != vivant[1] {
		t.Errorf("la carte rend %v pour la vie d'un nœud qui vient de s'inscrire, attendu %q : le JS le peindrait « sans vie »", lignes[0]["vie"], vivant[1])
	}
	t.Logf("contrat de vie joué des deux côtés : %q (route) = %q (JS)", vivant[1], vivant[1])
}

// TestLaCarteSeMontreSeuleEtResteCacheeSansCluster : le cahier interdit de casser
// le mode autonome. La carte ne doit pas s'afficher sur une installation sans Hub.
func TestLaCarteSeMontreSeuleEtResteCacheeSansCluster(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	entree := regexp.MustCompile(`(?s)<div class="gated-group" id="cluster-block"[^>]*>`).FindString(gabarit)
	if entree == "" {
		t.Fatal("la carte du cluster est absente du gabarit : l'INTERFACE du cahier (l.546) n'est plus jouée")
	}
	if !strings.Contains(entree, "hidden") {
		t.Error("la carte du cluster n'est pas cachée par défaut : une installation sans Hub afficherait un tableau vide")
	}

	vue := sourceJs(t, "13c-cluster.js")
	// La présence des deux identifiants dans le fichier ne prouve rien : casser
	// l'appel laisse intacte la fonction qui les lit (mesuré le 7/12, contre-épreuve
	// n° 2 rendue verte par ma propre aide carteReseau/montreNoeuds). On joue donc
	// le CORPS de loadCluster, forme figée par site comme le 28/11.
	corps := regexp.MustCompile(`(?s)async function loadCluster\(\)\s*\{[\s\S]*?\n\}`).FindString(vue)
	if corps == "" {
		t.Fatal("loadCluster introuvable dans 13c-cluster.js : le filet ne lit plus rien")
	}
	if !strings.Contains(corps, "carteReseau()") {
		t.Error("loadCluster ne demande plus la carte du réseau : la carte resterait cachée, le registre invisible dessous")
	}
	if n := strings.Count(corps, "montreNoeuds();"); n != 2 {
		t.Errorf("montreNoeuds() appelée %d fois dans loadCluster, attendu 2 : un registre allumé laisserait le groupe des nœuds caché", n)
	}
	for _, garde := range []string{"403", "404", "503"} {
		if !strings.Contains(vue, garde) {
			t.Errorf("le JS ne distingue pas le statut %s : une version sans cluster lèverait une erreur rouge pour une simple lecture, et un registre éteint resterait vide sans qu'on dise qu'il faut l'allumer", garde)
		}
	}
}

// TestLesBoutonsDuGabaritSontDefinis : le gabarit appelle par onclick. Un nom
// renommé d'un seul côté ne fait rien à l'écran, sans une ligne nulle part.
func TestLesBoutonsDuGabaritSontDefinis(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "13c-cluster.js")

	var cluster []string
	for _, m := range regexp.MustCompile(`on(?:click|change)="([A-Za-z_$][A-Za-z0-9_$]*)\(`).FindAllStringSubmatch(gabarit, -1) {
		if strings.HasPrefix(m[1], "cluster") {
			cluster = append(cluster, m[1])
		}
	}
	if len(cluster) < 2 {
		t.Fatalf("%d bouton cluster au gabarit, attendu 2 au moins (activer le registre, ouvrir la fenêtre d'appairage)", len(cluster))
	}
	for _, nom := range cluster {
		if !strings.Contains(vue, "function "+nom+"(") {
			t.Errorf("onclick appelle %s, que le JS de la vue ne définit pas", nom)
		}
	}
	sort.Strings(cluster)
	t.Logf("%d boutons du gabarit définis dans le JS : %v", len(cluster), cluster)
}

// TestChaqueSectionASaCouleurDansLesDeuxThemes : une section du menu latéral
// teinté porte sa couleur à TROIS endroits du CSS (thème clair, thème sombre, la
// règle qui la rattache à --sec). Oublier un endroit ne casse rien : l'icône
// retombe sur var(--dim), la section sort grise dans un menu coloré.
//
// Le filet est posé ici parce que la section du cluster l'a démontré : elle
// s'affichait grise, et le dépôt ne gardait cette table nulle part (mesuré :
// git grep --sec hors ui/ ne rendait que ce fichier).
func TestChaqueSectionASaCouleurDansLesDeuxThemes(t *testing.T) {
	css, _ := lireInterface(t)
	gabarit := sourceGabaritDeLInterface(t)

	sections := map[string]bool{}
	for _, m := range regexp.MustCompile(`data-sec="([a-z-]+)"`).FindAllStringSubmatch(gabarit, -1) {
		sections[m[1]] = true
	}
	if len(sections) < 12 {
		t.Fatalf("%d sections au gabarit : la lecture ne suit plus le menu latéral", len(sections))
	}

	var sans []string
	for section := range sections {
		if n := strings.Count(css, "--c-"+section+":#"); n != 2 {
			sans = append(sans, fmt.Sprintf("%s (couleur déclarée %d fois, attendu 2 : thème clair et thème sombre)", section, n))
			continue
		}
		if !strings.Contains(css, `[data-sec="`+section+`"]{--sec:var(--c-`+section+`)}`) {
			sans = append(sans, section+" (aucune règle ne rattache sa couleur à --sec : l'icône sort grise)")
		}
	}
	if len(sans) > 0 {
		sort.Strings(sans)
		t.Errorf("%d sections du menu sans couleur complète : %v", len(sans), sans)
	}
	t.Logf("%d sections du menu, chacune teinté dans les deux thèmes", len(sections))
}

// --- trois lectures nommées, pour que chaque filet dise ce qu'il a vraiment lu ---

func sourceGabaritDeLInterface(t *testing.T) string {
	t.Helper()
	brut, err := os.ReadFile(filepath.Join("ui", "src", "index.tmpl.html"))
	if err != nil {
		t.Fatalf("ui/src/index.tmpl.html : %v", err)
	}
	return string(brut)
}

func sourceFichierGo(t *testing.T, nom string) string {
	t.Helper()
	brut, err := os.ReadFile(nom)
	if err != nil {
		t.Fatalf("%s : %v", nom, err)
	}
	return string(brut)
}

// lignesDeLaCarte relit la route GET comme le fait la vue et rend ses nœuds. La
// route répond un tableau sous « registre » ; le lire au travers de JSON, et non
// en supposant la forme, laisse le filet rouge si la route change d'avis.
func lignesDeLaCarte(t *testing.T) []map[string]any {
	t.Helper()
	carte := carteDuRegistre(t)
	brut, e := json.Marshal(carte["registre"])
	if e != nil {
		t.Fatalf("le registre de la carte n'est pas un JSON de liste : %v", e)
	}
	var lignes []map[string]any
	if e := json.Unmarshal(brut, &lignes); e != nil {
		t.Fatalf("le registre de la carte ne se lit pas comme une liste d'objets : %v", e)
	}
	return lignes
}
