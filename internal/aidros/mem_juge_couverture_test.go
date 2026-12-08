package aidros

import (
	"path/filepath"
	"strings"
	"testing"
)

// mem_juge_couverture_test.go — le juge qui classe ce qu'il a, et le dit (8/12).
//
// La mesure qui a décidé, sur le poste de Julien : 194 pages d'empreintes contre
// 195 au bac. indexFresh, qui compare des NOMBRES, refusait SANS APPEL un index
// tenant 2607 vecteurs justes. La recherche retombait au lexical et re-fileait la
// marche entière — 2620 fragments en 7,6 min mesurées — à chaque requête, sur un
// poste où toute séance de travail écrit une page. job.error répétait « relancer »
// sans fin. La sémantique ne tombait pas en panne : elle tombait en silence.
//
// ⚠ Ces filets se jouent SANS ENCODEUR : couvertureIndex, fragmentsClassables et
// indexUtilisable sont des fonctions pures sur des fragments. Le filet du 25/11
// (« un filet qui se met en congé tout seul ne garde rien ») s'applique ici : un
// test qui sauterait faute de GGUF posé ne garderais rien dans la suite.

// lesQuatreCas pose les quatre situations qu'un index peut avoir avec une page,
// à l'exclusion l'une de l'autre. Les textes sont distincts, donc leurs fragments
// ne se confondent pas.
func lesQuatreCas(t *testing.T) (*embeddingIndex, []memoryDocument, []memoryChunk) {
	t.Helper()
	docs := []memoryDocument{
		{File: "a.md", Title: "A", Text: "# A\nLe premier texte, frais et encodé.", Hash: "ha", MediaHash: ""},
		{File: "b.md", Title: "B", Text: "# B\nLe deuxième, encodé à moitié seulement.", Hash: "hb", MediaHash: ""},
		{File: "c.md", Title: "C", Text: "# C\nLe troisième, né après l'indexation.", Hash: "hc", MediaHash: ""},
		{File: "d.md", Title: "D", Text: "# D\nLe quatrième, réécrit hors de nous.", Hash: "hd", MediaHash: ""},
	}
	chunks := chunkMemory(docs)
	if len(chunks) != 4 {
		t.Fatalf("%d fragments pour 4 pages : chunkMemory a changé de découpage, le filet n'a plus de prise", len(chunks))
	}
	idx := &embeddingIndex{
		Fingerprint: "moteur-en-place",
		// c.md ABSENT : la page est née après l'indexation.
		// d.md sous une empreinte qui ne correspond plus : la page a été réécrite.
		Hashes:  map[string]string{"a.md": "ha", "b.md": "hb", "d.md": "hd-avant-l-edition"},
		Vectors: map[string][]float32{},
	}
	for _, c := range chunks {
		if c.File == "b.md" {
			continue // b.md n'a aucun vecteur : sa page est encodée à moitié
		}
		idx.Vectors[c.Key] = []float32{0.5, 0.25}
	}
	return idx, docs, chunks
}

// TestLaCouvertureNommeLesPagesEligibles : la question n'est plus « l'index est-il
// parfait ? » mais « sur combien de pages a-t-il de quoi classer ? ».
func TestLaCouvertureNommeLesPagesEligibles(t *testing.T) {
	idx, docs, chunks := lesQuatreCas(t)

	couvertes, totales := couvertureIndex(idx, docs, chunks)
	if totales != 4 {
		t.Errorf("%d pages totales, attendu 4 : la couverture se lit sur les pages du projet, pas sur celles de l'index", totales)
	}
	if couvertes != 1 {
		t.Errorf("%d pages couvertes, attendu 1 : seul a.md est à jour ET encodé", couvertes)
	}

	classes := fragmentsClassables(idx, docs, chunks)
	if len(classes) != 1 || classes[0].File != "a.md" {
		t.Fatalf("fragments classables = %+v : la voie sémantique parlerait d'une page qu'elle ne doit pas", classes)
	}

	// ⭐ LE GARDE DU VECTEUR PÉRIMÉ, le plus important des quatre. d.md a bien des
	// vecteurs sous ses clés — mais l'empreinte de sa PAGE a bougé. Sans la
	// comparaison d'empreintes, son vieux vecteur ressurgirait et rankHybrid
	// construirait son extrait avec c.Text, lu aujourd'hui : le « vecteur périmé
	// devenu courant » que mem_embeddings.go refuse depuis le 24/11.
	if len(idx.Vectors[chunks[3].Key]) == 0 {
		t.Fatal("d.md n'a plus de vecteur : le cas du vecteur périmé n'est plus joué, ce filet ne garde plus rien")
	}
	for _, c := range classes {
		if c.File == "d.md" {
			t.Error("un fragment d'une page réécrite hors de nous est classé par le sens : son vecteur date d'avant l'édition")
		}
	}

	// Une page née après l'indexation n'est pas couverte, et ne chasse pas les
	// autres : c'est exactement l'état mesuré du poste (194 sur 195).
	if n := len(idx.Hashes); n != 3 {
		t.Errorf("%d empreintes, attendu 3 : c.md doit rester absent pour que le cas soit joué", n)
	}
}

// TestLeJugeDeLaRechercheRefuseCeQuiNeSeRattrapePas : la couverture négocie le
// nombre de pages, jamais la comparaison entre deux moteurs.
func TestLeJugeDeLaRechercheRefuseCeQuiNeSeRattrapePas(t *testing.T) {
	idx, docs, chunks := lesQuatreCas(t)

	if !indexUtilisable(idx, docs, chunks, "moteur-en-place") {
		t.Error("refusé alors qu'une page est classable : la sémantique retomberait en silence, le défaut du 8/12")
	}
	// Un autre moteur ne rend pas des vecteurs comparables : aucune couverture ne
	// rattrape ça, c'est un classement faux, pas un classement court.
	if indexUtilisable(idx, docs, chunks, "un-autre-moteur") {
		t.Error("accepté sous une empreinte de moteur qui ne correspond pas")
	}
	// Zéro page classable = rien à classer : le lexical honnête reprend la main.
	toutesAmputees := &embeddingIndex{
		Fingerprint: "moteur-en-place",
		Hashes:      map[string]string{"a.md": "ha"},
		Vectors:     map[string][]float32{"une-cle-d-ailleurs": {1}},
	}
	if indexUtilisable(toutesAmputees, docs, chunks, "moteur-en-place") {
		t.Error("accepté sans un seul fragment classable : la recherche annoncerait un classement par le sens vide")
	}
	if indexUtilisable(nil, docs, chunks, "moteur-en-place") {
		t.Error("accepté sans index")
	}

	// ⭐ LE JUGEMENT STRICT RESTE STRICT. indexFresh n'a pas été desserré : un
	// deuxième juge a été posé à côté, pour la recherche. Sans ce garde, on
	// confondrait « le juge est devenu permissif » et « il y a deux juges », et
	// les filets du 24/11 perdraient leur raison d'être sans que personne le voie.
	if !indexFresh(complet(docs, chunks), docs, "moteur-en-place") {
		t.Fatal("indexFresh refuse son propre index complet : le juge strict a changé, ce filet ne décrit plus la règle")
	}
	if indexFresh(idx, docs, "moteur-en-place") {
		t.Error("indexFresh déclare frais un index qui ignore une page : le juge strict s'est desserré")
	}
}

// complet construit l'index que publie une indexation sans page bougée.
func complet(docs []memoryDocument, chunks []memoryChunk) *embeddingIndex {
	idx := &embeddingIndex{
		Fingerprint: "moteur-en-place",
		Hashes:      snapshotHashes(docs),
		Vectors:     map[string][]float32{},
	}
	for _, c := range chunks {
		idx.Vectors[c.Key] = []float32{0.5, 0.25}
	}
	idx.Complet = true
	return idx
}

// TestLAnneauPartielTraverseLeDisqueSansMentir : le motif écrit est ce qui
// reconstitue le drapeau à la relecture. Un anneau partiel qui ressortirait
// « complet » ferait mentir la recherche après un redémarrage, et rien d'autre ne
// le verrait.
func TestLAnneauPartielTraverseLeDisqueSansMentir(t *testing.T) {
	testHome(t)
	root, err := filepath.Abs(memoryDir())
	if err != nil {
		t.Fatal(err)
	}
	idx, docs, chunks := lesQuatreCas(t)
	couvertes, totales := couvertureIndex(idx, docs, chunks)
	note := "index complet"
	if !indexFresh(idx, docs, idx.Fingerprint) {
		note = "194 pages sur 195 classées par le sens" // la forme de avisCouverture, chiffres d'ici
	}

	if err := ecrireCacheMemoire(root, idx, note); err != nil {
		t.Fatal(err)
	}
	lu := lireCacheMemoire(root, idx.Fingerprint)
	if lu == nil {
		t.Fatal("l'anneau partiel n'est pas relisible : il serait jeté à chaque lancement")
	}
	if lu.Complet {
		t.Errorf("l'anneau partiel ressort COMPLET sous le motif %q : la recherche le croirait frais après un redémarrage", note)
	}
	if len(lu.Vectors) != len(idx.Vectors) {
		t.Errorf("%d vecteurs relus contre %d posés : le partiel perd du travail sur le disque", len(lu.Vectors), len(idx.Vectors))
	}
	// L'anneau complet, lui, traverse en gardant son drapeau.
	if err := ecrireCacheMemoire(root, complet(docs, chunks), anneauComplet); err != nil {
		t.Fatal(err)
	}
	if lu := lireCacheMemoire(root, idx.Fingerprint); lu == nil || !lu.Complet {
		t.Error("l'anneau complet ne ressort plus complet : la voie rapide est cassée par le changement")
	}
	if couvertes == 0 || totales == 0 {
		t.Fatalf("couverture %d/%d : le cas partiel n'était pas joué", couvertes, totales)
	}
}

// TestLeJugeDeLaRechercheEstBranche : la couture, relue dans la source. Sans ces
// branchements, les fonctions ci-dessus ne servent à rien — et le défaut du 8/12
// resterait entier avec tout le reste en place.
func TestLeJugeDeLaRechercheEstBranche(t *testing.T) {
	recherche := corpsDeFonction(t, "mem_embeddings.go", "SearchMemory")

	if !strings.Contains(recherche, "indexUtilisable(") {
		t.Error("SearchMemory ne consulte pas indexUtilisable : l'index partiel reste jeté, le défaut du 8/12 survit")
	}
	// Le juge strict n'a plus rien à faire là : il refuse ce que la couverture
	// accepte, donc il déciderait encore de tout.
	if strings.Contains(recherche, "!indexFresh(idx,") {
		t.Error("SearchMemory repose encore sur le juge strict : un index partiel ressortirait en lexical, note comprise")
	}
	// La voie sémantique ne doit jamais voir un fragment qu'elle ne peut pas classer.
	if !strings.Contains(recherche, "fragmentsClassables(") {
		t.Error("rankHybrid reçoit tous les fragments : un fragment sans vecteur à jour serait classé")
	}
	// La note se lit sur la couverture, sinon la carte afficherait « index complet »
	// sur un index qui ignore une page — ce que la capture de Julien montrait.
	if !strings.Contains(recherche, "avisCouverture") {
		t.Error("la recherche ne nomme pas sa couverture : la carte ne pourrait pas dire 194 sur 195")
	}
	if !strings.Contains(recherche, "Mode: \"hybrid\"") {
		t.Error("la recherche ne rend plus le mode hybrid")
	}

	// La publication, elle : l'anneau se PUBLIE, et le drapeau dit la vérité.
	pub := corpsDeFonction(t, "mem_embeddings.go", "rebuildEmbeddingIndex")
	if strings.Contains(pub, `errors.New("fichiers modifiés`) {
		t.Error("l'index est encore jeté sur une page bougée : le tout-ou-rien n'est pas levé")
	}
	if !strings.Contains(pub, "idx.Complet = frais") {
		t.Error("le drapeau Complet n'est plus fixé par le juge strict : un index partiel pourrait se dire complet")
	}
	if !strings.Contains(pub, "couvertureIndex(") {
		t.Error("la publication ne nomme pas sa couverture : le motif posé sur le disque ne dirait rien de ce qui manque")
	}
}
