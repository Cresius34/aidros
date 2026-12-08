package aidros

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Filets de la vue « Mémoire sémantique » (demande de Julien du 6/12 : ses réglages
// et le fonctionnement de l'encodeur doivent être suivables dans une section dédiée
// du menu latéral, entre « Outils de l'IA » et « Voix d'Aidros »).
//
// Comme pour le cluster, la vue traverse trois langages et rien dans le dépôt ne
// gardait les coutures :
//
//   - la parité des clés sur les SEPT langues du dictionnaire : tools/verify-i18n ne
//     lit que fr et en (mesuré : « Reference (fr) 1594 keys, en 1594/1594 »), une
//     clé oubliée en néerlandais ressort verte et affiche le français à l'écran ;
//   - les clés JSON que /api/embeddings rend sont relues par le JS sous forme de
//     chaînes : renommer une clé de embeddingStatus() côté Go peint une carte vide
//     sans qu'aucune compilation ne bronche ;
//   - LE PIÈGE PAYÉ PENDANT LA SÉANCE : embeddingJob déclare « Done, Total int »
//     SANS étiquette json, là où ses voisines en portent une. encoding/json écrit
//     donc « Total », pas « total ». La page satellite, elle, lit j.Total depuis le
//     départ ; un JS écrit d'instinct en minuscules ne lit jamais la progression,
//     sans que rien ne le dise. Les noms ci-dessous sont DERIVÉS DU STRUCT Go, pas
//     de mon souvenir ni de la page satellite.
//
// Les sept champs du cahier et la route du registre sont gardés par
// cluster_vue_test.go. blocsDeLangue, clesDeFamille, languesDuDictionnaire,
// sourceJs, sourceGabaritDeLInterface, corpsDeFonction et litLaSource viennent
// d'autres fichiers de test du même paquet : réutilisés, pas refaits.

// la place exacte demandée par Julien : entre tools et voice.
var ordreVoisinsDeLaCarte = []string{"tools", "memory", "voice"}

// clesDuPayload relit les clés que embeddingStatus() met dans sa réponse.
//
// ⚠ DEUX pièges payés à la première exécution, tous deux dans la borne :
//   - corpsDeFonction rend un corps qui COMMENCE par son accolade ouvrante : ancrer
//     « ^return » ne mord jamais ;
//   - le return de la route se termine par « }} » sur la MÊME ligne (la dernière
//     sous-map se ferme avec lui) : chercher « \n} » après lui ne mord pas non plus.
//
// On prend donc tout ce qui suit le return, jusqu'à la fin du corps. Les sous-maps
// imbriquées ajoutent leurs propres clés (bin, model, modalities…) : l'ensemble est
// plus large que les 25 clés de premier niveau, et c'est voulu. Le contrat jugé est
// « toute clé que le JS lit est nommée quelque part dans le payload » ; renommer
// memory_pages le fait rougir, lui n'apparaît qu'au premier niveau.
func clesDuPayload(t *testing.T) map[string]bool {
	t.Helper()
	corps := corpsDeFonction(t, "web_embeddings.go", "embeddingStatus")
	i := strings.Index(corps, "return map[string]any{")
	if i < 0 {
		t.Fatal("le payload de embeddingStatus est introuvable : la route a changé de forme")
	}
	cles := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([a-z_]+)"\s*:`).FindAllStringSubmatch(corps[i:], -1) {
		cles[m[1]] = true
	}
	if len(cles) < 20 {
		t.Fatalf("%d clés au payload : la lecture ne suit plus la route", len(cles))
	}
	return cles
}

// champsDuJob rend, pour embeddingJob, le NOM sous lequel encoding/json écrit
// chaque champ : l'étiquette json si elle existe, le nom Go sinon. C'est là que
// tombent Done et Total, sans étiquette.
func champsDuJob(t *testing.T) map[string]bool {
	t.Helper()
	brut, err := os.ReadFile("mem_embeddings.go")
	if err != nil {
		t.Fatalf("relire mem_embeddings.go : %v", err)
	}
	corps := regexp.MustCompile("(?s)type embeddingJob struct \\{(.*?)\n\\}").FindStringSubmatch(string(brut))
	if corps == nil {
		t.Fatal("embeddingJob est introuvable : le job d'indexation a changé de forme")
	}
	champs := map[string]bool{}
	for _, m := range regexp.MustCompile("(?m)^\\s*(\\w+)(?:,\\s*(\\w+))?\\s+\\w+\\s*\u0060json:\"([^\"]+)\"\u0060|^\\s*(\\w+)(?:,\\s*(\\w+))?\\s+\\w+\\s*$").FindAllStringSubmatch(corps[1], -1) {
		for _, nom := range []string{m[1], m[2], m[4], m[5]} {
			if nom == "" {
				continue
			}
			champs[nom] = true
		}
		if m[3] != "" {
			champs[strings.TrimSuffix(m[3], ",omitempty")] = true
		}
	}
	if !champs["Total"] || !champs["Done"] {
		t.Errorf("embeddingJob ne rend plus Total/Done sous ces noms : %v", champs)
	}
	return champs
}

// clesDuReglage : les étiquettes json d'embeddingConfig, la partie « réglages » de
// la carte. Un champ renommé côté Go laisse un champ vide à l'écran.
func clesDuReglage(t *testing.T) map[string]bool {
	t.Helper()
	brut, err := os.ReadFile("mem_embedding_backend.go")
	if err != nil {
		t.Fatalf("relire mem_embedding_backend.go : %v", err)
	}
	corps := regexp.MustCompile("(?s)type embeddingConfig struct \\{(.*?)\n\\}").FindStringSubmatch(string(brut))
	if corps == nil {
		t.Fatal("embeddingConfig est introuvable : les réglages ont changé de forme")
	}
	cles := map[string]bool{}
	for _, m := range regexp.MustCompile(`json:"([^"]+)"`).FindAllStringSubmatch(corps[1], -1) {
		cles[m[1]] = true
	}
	if len(cles) < 8 {
		t.Fatalf("%d champs de réglage : la lecture ne suit plus la configuration", len(cles))
	}
	return cles
}

// TestClesSemantiquesDansLesSeptLangues : la parité que verify-i18n ne rend pas.
func TestClesSemantiquesDansLesSeptLangues(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	attendu := clesDeFamille(t, blocs["fr"], "semantic")
	if len(attendu) < 30 {
		t.Fatalf("seulement %d clés semantic en français : la carte n'a plus de quoi se traduire", len(attendu))
	}
	for _, langue := range languesDuDictionnaire {
		cles := clesDeFamille(t, blocs[langue], "semantic")
		if len(cles) != len(attendu) {
			t.Errorf("%s porte %d clés semantic, le français en porte %d : cette langue afficherait le français sans que personne le voie", langue, len(cles), len(attendu))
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
			t.Errorf("%s : %d clés semantic absentes, que le français a : %v", langue, len(manquantes), manquantes)
		}
	}
	t.Logf("clés semantic : %d dans chacune des %d langues", len(attendu), len(languesDuDictionnaire))
}

// TestClesSemantiquesInvoqueesExistent : toute clé posée au gabarit ou dans le JS
// doit exister dans TOUTES les langues. applyI18n et t() retombent sur le français
// puis sur la clé elle-même : le trou est invisible à l'écran.
//
// ⚠ Le JS appelle ses clés entre APOSTROPHES (t('semantic.et_pret')), le gabarit
// entre guillemets (data-i18n="semantic.title") : une des deux formes seulement
// laisserait la moitié des clés hors du compte.
//
// ⚠ Et le motif capture TOUT ce qui suit « semantic. », majuscules comprises :
// mesuré à la contre-épreuve n° 8, un motif [a-z_.]+ ne capturait pas
// « semantic.saveFantome » — la clé n'était pas comptée comme invoquée, donc son
// absence ne faisait rougir personne. Une clé d'interface mal orthographiée est
// justement ce que ce filet doit attraper : il ne peut pas se permettre de ne
// regarder que les bien formées.
func TestClesSemantiquesInvoqueesExistent(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	vue := sourceJs(t, "11-memory.js")

	invoquées := map[string]bool{}
	for _, source := range []string{sourceGabaritDeLInterface(t), vue} {
		for _, m := range regexp.MustCompile(`['"]semantic\.[A-Za-z0-9_.]+['"]`).FindAllStringSubmatch(source, -1) {
			invoquées[m[0][1:len(m[0])-1]] = true
		}
	}
	if len(invoquées) < 30 {
		t.Fatalf("seulement %d clés semantic invoquées au gabarit et dans le JS", len(invoquées))
	}
	manquantes := 0
	for _, langue := range languesDuDictionnaire {
		cles := clesDeFamille(t, blocs[langue], "semantic")
		var absentes []string
		for cle := range invoquées {
			if !cles[cle] {
				absentes = append(absentes, cle)
			}
		}
		if len(absentes) > 0 {
			manquantes += len(absentes)
			sort.Strings(absentes)
			t.Errorf("%s : %d clés invoquées n'y sont pas : %v", langue, len(absentes), absentes)
		}
	}
	// Le message rend la mesure : un Logf qui dirait « toutes présentes » en bas
	// d'une rafale d'Errorf raconterait un état que le test vient d'infirmer.
	if manquantes == 0 {
		t.Logf("%d clés invoquées, toutes présentes dans les %d langues", len(invoquées), len(languesDuDictionnaire))
	} else {
		t.Logf("%d clés invoquées, %d absences constatées sur %d langues", len(invoquées), manquantes, len(languesDuDictionnaire))
	}
}

// TestLaCarteLitCeQueLaRouteRend : la couture Go ↔ JS, appariée depuis le Go.
func TestLaCarteLitCeQueLaRouteRend(t *testing.T) {
	vue := sourceJs(t, "11-memory.js")
	payload, reglages, job := clesDuPayload(t), clesDuReglage(t), champsDuJob(t)

	lues := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bd\.([a-z_]+)\b`).FindAllStringSubmatch(vue, -1) {
		lues[m[1]] = true
	}
	for cle := range lues {
		if cle == "config" || cle == "error" {
			continue
		}
		if !payload[cle] {
			t.Errorf("le JS lit d.%s : la route ne rend plus cette clé, la carte afficherait un trou", cle)
		}
	}

	lus := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bcfg\.([a-z_]+)\b`).FindAllStringSubmatch(vue, -1) {
		lus[m[1]] = true
	}
	for cle := range lus {
		if cle == "enabled" {
			continue
		}
		if !reglages[cle] {
			t.Errorf("le JS lit cfg.%s : embeddingConfig ne porte plus ce champ", cle)
		}
	}

	lusJob := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bj\.([A-Za-z_]+)\b`).FindAllStringSubmatch(vue, -1) {
		lusJob[m[1]] = true
	}
	if len(lusJob) < 3 {
		t.Fatalf("seulement %d champs du job lus par le JS : la progression n'est plus suivie", len(lusJob))
	}
	for cle := range lusJob {
		if !job[cle] {
			t.Errorf("le JS lit j.%s, que encoding/json n'écrit pas sous ce nom", cle)
		}
	}
	if !lusJob["Total"] || !lusJob["Done"] {
		t.Error("le JS ne lit pas j.Total et j.Done : embeddingJob les écrit SANS étiquette json, la progression resterait figée")
	}
	t.Logf("%d clés de la route, %d réglages, %d champs du job appariés avec le Go", len(lues), len(lus), len(lusJob))
}

// TestLaCarteEstEntreSesDeuxVoisines : la demande de Julien est une PLACE, pas
// seulement une carte. « entre Outils de l'IA et Voix d'Aidros » se relit dans
// l'ordre du gabarit ; un coupé-collé ailleurs ne casse rien et personne ne le voit.
func TestLaCarteEstEntreSesDeuxVoisines(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	var sections []string
	for _, m := range regexp.MustCompile(`data-sec="([a-z-]+)"`).FindAllStringSubmatch(gabarit, -1) {
		sections = append(sections, m[1])
	}
	if len(sections) < len(ordreVoisinsDeLaCarte)+9 {
		t.Fatalf("%d sections au gabarit : la lecture ne suit plus le menu latéral", len(sections))
	}
	positions := map[string]int{}
	for n, section := range sections {
		if _, existe := positions[section]; existe {
			t.Errorf("la section « %s » apparaît deux fois au gabarit", section)
		}
		positions[section] = n
	}
	for _, attendue := range ordreVoisinsDeLaCarte {
		if _, existe := positions[attendue]; !existe {
			t.Fatalf("la section « %s » n'est plus au gabarit", attendue)
		}
	}
	avant, milieu, apres := positions["tools"], positions["memory"], positions["voice"]
	if !(avant < milieu && milieu < apres) {
		t.Errorf("la carte mémoire est section %d, tools %d et voice %d : elle doit tomber ENTRE les deux", milieu, avant, apres)
	}
	t.Logf("sections dans l'ordre : tools %d → memory %d → voice %d", avant, milieu, apres)
}

// TestLesBoutonsSemantiquesSontDefinis : comme pour le cluster, un onclick qui
// appelle une fonction absente ne lève aucune erreur, il ne se passe rien.
//
// ⚠ Ce qui est compté est le nombre de BOUTONS, pas celui des fonctions : mes trois
// gestes (enregistrer, relancer l'indexation, arrêter) n'en appellent que DEUX,
// semanticSave et semanticAction('index'|'stop'). Exiger trois fonctions distinctes
// est une exigence que je m'invente, mesurée fausse à la première exécution.
func TestLesBoutonsSemantiquesSontDefinis(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "11-memory.js")

	entree := regexp.MustCompile(`(?s)<details data-sec="memory"[^>]*>(.*?)\n  </details>`).FindStringSubmatch(gabarit)
	if entree == nil {
		t.Fatal("la carte mémoire est introuvable au gabarit")
	}
	appels := regexp.MustCompile(`<button[^>]*onclick="([A-Za-z_$][A-Za-z0-9_$]*)\(`).FindAllStringSubmatch(entree[1], -1)
	if len(appels) < 3 {
		t.Fatalf("%d boutons à la carte mémoire, attendu 3 au moins (enregistrer, relancer l'indexation, arrêter)", len(appels))
	}
	var invoquées []string
	for _, m := range appels {
		nom := m[1]
		if !strings.HasPrefix(nom, "semantic") && nom != "loadSemantic" {
			t.Errorf("le bouton appelle %s, hors de la vue mémoire", nom)
			continue
		}
		if !strings.Contains(vue, "function "+nom+"(") {
			t.Errorf("onclick appelle %s, que le JS de la vue ne définit pas", nom)
		}
		invoquées = append(invoquées, nom)
	}
	if len(invoquées) < 3 {
		t.Fatalf("%d appels sémantiques sur %d boutons", len(invoquées), len(appels))
	}
	sort.Strings(invoquées)
	t.Logf("%d boutons, appelant %v, tous définis dans le JS", len(invoquées), invoquées)
}

// TestLesChoixDeLaCarteAppellentDesFonctionsDefinies : les trois réglages qui
// s'appellent entre eux (encodeur → modalités, placement → périphérique GPU,
// modalités → encodeur) sont câblés par des onchange. Un onchange qui nomme une
// fonction absente ne lève RIEN : le réglage devient muet, sans message.
//
// ⚠ Il porte sur onchange et pas seulement sur onclick, et c'est une leçon de
// cette séance : mon premier filet ne regardait que les boutons, et j'avais écrit
// semChoixPlacement, semChoixEncodeur, semChoixModalites sans que personne les
// vérifie.
func TestLesChoixDeLaCarteAppellentDesFonctionsDefinies(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "11-memory.js")

	entree := regexp.MustCompile(`(?s)<details data-sec="memory"[^>]*>(.*?)\n  </details>`).FindStringSubmatch(gabarit)
	if entree == nil {
		t.Fatal("la carte mémoire est introuvable au gabarit")
	}
	nommées := map[string]bool{}
	for _, m := range regexp.MustCompile(`on(?:change|input|click)="([A-Za-z_$][A-Za-z0-9_$]*)\(`).FindAllStringSubmatch(entree[1], -1) {
		nommées[m[1]] = true
	}
	if len(nommées) < 5 {
		t.Fatalf("%d fonctions appelées par la carte, attendu 5 au moins (trois boutons, trois choix)", len(nommées))
	}
	for nom := range nommées {
		if !strings.HasPrefix(nom, "semantic") && !strings.HasPrefix(nom, "sem") && nom != "loadSemantic" {
			t.Errorf("un appelant de la carte nomme %s, hors de la vue mémoire", nom)
			continue
		}
		if !strings.Contains(vue, "function "+nom+"(") {
			t.Errorf("un onchange appelle %s, que le JS de la vue ne définit pas : le réglage ne réagirait plus", nom)
		}
	}
	t.Logf("%d fonctions appelées par les boutons et les choix, toutes définies dans le JS", len(nommées))
}

// TestLesOptionsDeLaCarteOntDesValeursUniques : deux <option> à la même valeur
// dans un même select, le navigateur n'en dit rien et le second est injoignable.
//
// ⚠ Payé à cette séance, par moi : j'ai posé « Texte + images + vidéo » avec
// value="text,image", la valeur de l'option du dessus. Relu dans le gabarit, pas
// trouvé à l'œil ; c'est la contre-épreuve qui l'aurait fait rougir.
//
// Les libellés des options sont traduits par data-i18n : le filet les compte parmi
// les clés invoquées, et ils doivent exister dans les sept langues comme les autres.
func TestLesOptionsDeLaCarteOntDesValeursUniques(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)

	entree := regexp.MustCompile(`(?s)<details data-sec="memory"[^>]*>(.*?)\n  </details>`).FindStringSubmatch(gabarit)
	if entree == nil {
		t.Fatal("la carte mémoire est introuvable au gabarit")
	}
	selecteurs := regexp.MustCompile(`(?s)<select id="(semantic-[a-z-]+)"[^>]*>(.*?)</select>`).FindAllStringSubmatch(entree[1], -1)
	if len(selecteurs) < 3 {
		t.Fatalf("%d sélecteurs à la carte mémoire, attendu 3 au moins (encodeur, placement, modalités, dimensions)", len(selecteurs))
	}
	for _, selecteur := range selecteurs {
		vues := map[string]int{}
		for _, m := range regexp.MustCompile(`(?s)<option[^>]*value="([^"]*)"[^>]*>([^<]*)</option>`).FindAllStringSubmatch(selecteur[2], -1) {
			vues[m[1]]++
			if strings.TrimSpace(m[2]) == "" {
				t.Errorf("%s : l'option %s n'a aucun libellé", selecteur[1], m[1])
			}
		}
		for valeur, n := range vues {
			if n > 1 {
				t.Errorf("%s : %d options portent la valeur %q, la seconde est injoignable", selecteur[1], n, valeur)
			}
		}
		if len(vues) < 1 {
			t.Errorf("%s : aucune option lue", selecteur[1])
		}
	}

	// Les libellés des options passent par data-i18n : ils sont comptés comme les
	// autres clés, et un oubli se voit à l'écran sous la langue active.
	var libelles int
	for _, m := range regexp.MustCompile(`(?s)<select id="semantic-[a-z-]+"[^>]*>.*?</select>`).FindAllString(entree[1], -1) {
		libelles += strings.Count(m, `data-i18n="semantic.`)
	}
	// 8 était la mesure d'avant, quand la carte proposait les huit modalités. Elle
	// ne propose plus que la voie GGUF : les modalités ne se règlent plus, le
	// sélecteur est sorti. La borne vaut toujours 8, mais pour une autre
	// composition, mesurée au lieu de la répéter : un libellé d'encodeur, deux de
	// placement, cinq périodes de veille. Les quatre dimensions en rendent
	// zéro — ce sont des nombres, il n'y a rien à traduire.
	if libelles < 8 {
		t.Errorf("%d libellés d'options traduits dans les sélecteurs, attendu 8 au moins (l'encodeur, CPU et GPU, les cinq périodes de veille)", libelles)
	}
	t.Logf("%d sélecteurs, valeurs d'options toutes distinctes, %d libellés traduits", len(selecteurs), libelles)
}

// TestLaCarteSeMontreQuandLaRouteRepond : la carte part cachée et son chargeur la
// lève. Une carte qui reste hidden sous un /api/embeddings vert, ou qui appellerait
// fetch à la main au lieu de jfetch, sont deux trous sans message.
func TestLaCarteSeMontreQuandLaRouteRepond(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "11-memory.js")

	entree := regexp.MustCompile(`<details data-sec="memory"[^>]*>`).FindString(gabarit)
	if entree == "" {
		t.Fatal("la carte mémoire est introuvable au gabarit")
	}
	if !strings.Contains(entree, "hidden") {
		t.Error("la carte mémoire ne part pas cachée : elle afficherait un panneau vide avant la première réponse")
	}
	if !strings.Contains(vue, "card.hidden=false") {
		t.Error("le chargeur ne lève jamais hidden : la carte resterait vide sous une route verte")
	}
	if !strings.Contains(vue, "jfetch('/api/embeddings')") {
		t.Error("le chargeur n'appelle plus /api/embeddings par jfetch : sans jeton, la carte ne se chargerait pas derrière le relais")
	}
	if !strings.Contains(sourceJs(t, "06-settings.js"), ",loadSemantic,") {
		t.Error("loadSemantic n'est pas dans la liste de loadAll : la carte ne se chargerait qu'au rafraîchissement périodique")
	}
}

// TestLeStatutDeLEncodeurEstUnePastilleAuDessusDuChiffre : la demande de Julien du
// 8/12, sur capture — « il manque un espace dans "Encodeurprêt", d'ailleurs ça
// devrait être juste "Encodeur" ; le statut de celui-ci devrait être dans la brique
// au-dessus du nombre de pages ».
//
// Les deux défauts étaient mesurés, et l'un des deux n'était pas le texte : le
// gabarit portait bien une espace entre les deux <span>, mais .subhead est en
// display:flex, et flexbox JETTE les nœuds de texte faits d'espaces entre deux
// éléments. « Encodeur » et « prêt » se touchaient à l'écran sans qu'aucun octet
// du fichier soit collé — un filet sur le texte seul serait resté vert sur le bug.
//
// Le statut se lit donc dans une pastille .sbadge (le même objet que la pastille
// de la section : point + mot, couleur déjà déclarée pour les deux thèmes), posée
// dans sa ligne, AU-DESSUS de la ligne du chiffre. Les deux positions se relisent
// dans l'ordre du gabarit.
func TestLeStatutDeLEncodeurEstUnePastilleAuDessusDuChiffre(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	vue := sourceJs(t, "11-memory.js")

	entree := regexp.MustCompile(`(?s)<details data-sec="memory"[^>]*>(.*?)\n  </details>`).FindStringSubmatch(gabarit)
	if entree == nil {
		t.Fatal("la carte mémoire est introuvable au gabarit")
	}
	corps := entree[1]

	// La ligne qui porte le statut, cherchée ligne par ligne : le gabarit écrit un
	// élément par ligne. Un motif à lookahead aurait été plus court et est
	// IMPOSSIBLE ici — regexp/RE2 ne connaît ni (?=…) ni (?!…). Payé à l'exécution
	// de ce filet : MustCompile a paniqué sur « (?!</div>) », le test est mort en
	// erreur, pas en échec.
	ligneEtat := ""
	for _, ligne := range strings.Split(corps, "\n") {
		if strings.Contains(ligne, `id="semantic-state"`) {
			ligneEtat = strings.TrimSpace(ligne)
			break
		}
	}
	if ligneEtat == "" {
		t.Fatal("la ligne du statut de l'encodeur est introuvable : elle est sortie de la carte")
	}
	if !strings.Contains(ligneEtat, `class="sbadge"`) {
		t.Errorf("le statut de l'encodeur n'est pas une pastille .sbadge : %s", ligneEtat)
	}
	if strings.Contains(corps, `class="pe-sub" id="semantic-state"`) {
		t.Error("le statut de l'encodeur est rendu en .pe-sub : c'est un texte posé dans une étiquette, là où flexbox mange les espaces")
	}

	auDessus := strings.Index(corps, `id="semantic-state"`)
	chiffre := strings.Index(corps, `id="semantic-count"`)
	if auDessus < 0 || chiffre < 0 {
		t.Fatal("le statut ou le nombre de pages a quitté la carte")
	}
	if auDessus > chiffre {
		t.Errorf("le statut vient après le nombre de pages (positions %d et %d) : la demande le veut au-dessus", auDessus, chiffre)
	}

	libelle := regexp.MustCompile(`data-i18n="semantic\.state_label"[^>]*>([^<]*)<`).FindStringSubmatch(corps)
	if libelle == nil {
		t.Fatal("le libellé de l'encodeur est introuvable dans la carte")
	}
	if strings.TrimSpace(libelle[1]) != "Encodeur" {
		t.Errorf("le libellé de l'encodeur au gabarit est %q, attendu « Encodeur » seul : l'état a sa propre ligne", libelle[1])
	}
	if !strings.Contains(vue, "setBadge('semantic-state'") {
		t.Error("le JS ne remplit plus la pastille du statut par setBadge : la couleur de l'état serait perdue")
	}
	if strings.Contains(vue, "semEcrire('semantic-state'") {
		t.Error("le JS écrit le statut en texte brut : c'est le rendu collé que la demande de Julien retirait")
	}
	// La mesure se rend en deux phrases, pas une : un Logf qui affirmerait « la
	// ligne du haut porte l'état » en bas d'une rafale d'Errorf raconterait l'état
	// que le test vient d'infirmer (la leçon est déjà écrite plus haut, à la ligne
	// des clés sémantiques).
	if auDessus < chiffre {
		t.Logf("statut en pastille à la position %d, chiffre à %d : la ligne du haut porte l'état, l'étiquette porte le nom", auDessus, chiffre)
	} else {
		t.Logf("positions %d / %d : le statut n'est pas au-dessus du chiffre", auDessus, chiffre)
	}
}

// TestLaCarteRelitEnSecondesEtSeTaitQuandElleEstFermee : la cadence de la carte
// et ses deux silences. Julien l'a demandée le 8/12 au soir, après avoir vu la
// carte annoncer « 0 pages / 196 (196 hors index) » pendant qu'une indexation
// tournait : la carte était vraie à cet instant (l'index n'est publié en RAM
// qu'à la fin de la passe, mem_embeddings.go:452), mais elle ne se remariait
// qu'au tour de quinze minutes. Sa phrase, qui règle la conception : « l'idée
// c'est de ne pas ajouter des couches par dessus de l'existant ». Le battement
// de veille EXISTAIT, le signal « une passe tourne » aussi (job.running, déjà
// employé pour la progression) : la tranche remplace ces deux gardes, elle
// n'ajoute ni sélecteur, ni clé i18n, ni format de réglage.
//
// Ce que le filet refuse, chacun mesuré par une contre-épreuve :
//   - le battement de vingt secondes, qui rend la demande non tenue ;
//   - la carte fermée qui appellerait quand même : l'économie que Julien
//     suppose, et qu'il veut voir bornée à ces éléments ;
//   - « Jamais » qui battrait quand même : le réglage de l'humain ne doit pas
//     être débranché par une cadence plus rapide ;
//   - le rebond, deux appels qui se chevauchent à 1,5 s ;
//   - l'appel parti qui ne revient pas, qui figerait la carte pour la session ;
//   - un signal de passe puisé ailleurs que dans la réponse : « en cours »
//     sorti de l'air ferait battre la carte en boucle sans rien à montrer.
func TestLaCarteRelitEnSecondesEtSeTaitQuandElleEstFermee(t *testing.T) {
	vue := sourceJs(t, "11-memory.js")
	veille := corpsDeFonctionDansJS(t, vue, "semVeille")
	chargeur := corpsDeFonctionDansJS(t, vue, "loadSemantic")

	// 1. LE BATTEMENT. Un setInterval sans nombre de millisecondes, ou à la
	// valeur d'avant, rend la demande non tenue ; le nombre est relu, pas conté.
	pas := regexp.MustCompile(`(?s)setInterval\(function\(\)\s*\{.*?\},\s*(\d+)\)`).FindStringSubmatch(veille)
	if pas == nil {
		t.Fatal("aucun setInterval à fonction anonyme dans semVeille : la veille de la carte n'est plus cadencée")
	}
	if pas[1] != "1500" {
		t.Errorf("battement de la carte à %s ms, attendu 1500 : la demande du 8/12 (1,5 s) serait non tenue", pas[1])
	}

	// 2. LE SILENCE HORS DE L'ÉCRAN. Les deux conditions, pas une : une carte
	// cachée (panneau jamais ouvert) et une carte repliée sont deux états où
	// personne ne lit. Retirer l'une des deux laisse un appel de trop.
	for _, silence := range []string{"card.hidden", "card.open"} {
		if !strings.Contains(veille, silence) {
			t.Errorf("semVeille ne consulte plus %s : la carte appellerait l'API pour personne", silence)
		}
	}

	// 3. LE RÉGLAGE DE L'HUMAIN SURVIT. Hors indexation, la période choisie
	// commande encore : « Jamais » doit vouloir dire jamais, même à 1,5 s de
	// battement. Les deux lectures sont exigées, la valeur et l'horodatage.
	for _, reglage := range []string{"semLitVeille()", "SEM_DERNIER"} {
		if !strings.Contains(veille, reglage) {
			t.Errorf("semVeille ne consulte plus %s : la période réglable serait court-circuitée par la cadence rapide", reglage)
		}
	}

	// 4. LE SIGNAL VIENT DE LA RÉPONSE. Le mot « running » se lit dans le
	// payload : l'étiquette json du champ est « running » (embeddingJob,
	// mem_embeddings.go:38, relue par TestLesChampsDuJobSontLusDuBonCoté). Un
	// signal inventé ferait battre la carte sans rien à afficher.
	if !strings.Contains(veille, "job.running") {
		t.Error("semVeille ne lit pas job.running : l'état « une passe tourne » sortirait d'ailleurs que de la réponse de l'API")
	}
	if !strings.Contains(veille, "SEM_DONNEES") {
		t.Error("semVeille ne s'appuie pas sur les données déjà reçues : il faudrait un appel pour savoir s'il faut appeler")
	}

	// 5. PAS DE REBOND. À 1,5 s, deux appels peuvent se chevaucher : le
	// minuteur refuse de repartir pendant qu'une réponse court, et le chargeur
	// pose et lève le drapeau. Les DEUX moitiés, sinon l'une des deux parle
	// seule et le garde ne garde rien.
	if !strings.Contains(veille, "SEM_EN_COURS") {
		t.Error("semVeille n'observe aucun drapeau d'appel en cours : à 1,5 s, deux requêtes partiraient en parallèle")
	}
	for _, drapeau := range []string{"SEM_EN_COURS=true", "SEM_EN_COURS=false"} {
		if !strings.Contains(chargeur, drapeau) {
			t.Errorf("loadSemantic ne pose pas %s : le drapeau du minuteur ne serait jamais remis, la carte se figerait", drapeau)
		}
	}
	if !strings.Contains(chargeur, "finally") {
		t.Error("loadSemantic ne lève pas son drapeau dans finally : un rejet laisserait la carte muette pour la session")
	}

	// 6. LE GARDE-FOU D'HORLOGE. Le drapeau seul ne suffit pas : un appel parti
	// qui ne revient jamais (connexion coupée, requête sans réponse) laisserait
	// le drapeau levé. L'horodatage du départ est la seconde garantie — et il
	// doit être ÉCRIT, pas seulement lu : une variable déclarée et jamais datée
	// rend la garde fausse en silence (mesuré en contre-épreuve).
	if !strings.Contains(chargeur, "SEM_DEPART_DEMANDE=Date.now()") {
		t.Error("loadSemantic ne date pas le départ de son appel : un appel sans réponse figerait la carte, vivante en ne bougeant plus")
	}
	if !strings.Contains(chargeur, "Date.now()-SEM_DEPART_DEMANDE") {
		t.Error("loadSemantic date son appel sans le consulter : l'horloge ne garderait rien")
	}

	t.Logf("cadence : battement %s ms, silence hors écran sur %s et %s, période réglable hors passe, drapeau posé et levé, départ daté",
		pas[1], "card.hidden", "card.open")
}

// TestLesDeuxThemesDeLaCarteSontDeclares : la couleur doit porter le NOM de la
// section, sinon la règle --sec ne la trouve pas et la section sort grise. Le filet
// général (cluster_vue_test.go) énumère les sections ; celui-ci nomme la mienne.
func TestLesDeuxThemesDeLaCarteSontDeclares(t *testing.T) {
	css := litLaSource(t, "styles.css")
	for _, declaration := range []string{"--c-memory:#c026d3;", "--c-memory:#e879f9;"} {
		if n := strings.Count(css, declaration); n != 1 {
			t.Errorf("%s déclaré %d fois, attendu 1 (un par thème)", declaration, n)
		}
	}
}
