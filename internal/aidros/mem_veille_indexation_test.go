package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mem_veille_indexation_test.go — le veilleur qui indexe AU CALME (8/12, brique 2).
//
// Ce que le veilleur devait réparer, mesuré : la sémantique ne se relançait que
// sous la contrainte. queueEmbeddingIndex est appelé à huit endroits, dont le
// site qui compte — SearchMemory, quand l'index est jugé inutilisable. Donc le
// job ne partait que SOUS une recherche, donc pendant que l'humain travaillait,
// donc sur un dossier en train de bouger, donc il échouait sur la page bougée et
// re-fileait la marche entière. Le 8/12 : 2620 fragments en 7,6 min, repartis à
// zéro, job.error répétant « relancer ».
//
// ⭐ Ces filets se jouent SANS ENCODEUR : veilleIndexationDoitLancer est une
// fonction pure sur un état. Le juge du 25/11 (« un filet qui se met en congé
// tout seul ne garde rien ») s'applique des deux côtés : le CONGÉ du veilleur
// (testing.Testing) est gardé à part, et le juge, lui, ne doit jamais se congédier.

func etatCalme() etatVeilleIndexation {
	return etatVeilleIndexation{
		encodeurPret: true,
		indexFrais:   false,
		calme:        true,
		plancher:     time.Now().Add(-10 * time.Minute),
		traitePour:   time.Time{},
	}
}

// TestLeVeilleurNeRelancePasCeQuiNenAPasBesoin : les quatre refus, un par garde.
// Le veilleur tourne à la minute ; une garde qui manque se paierait en moteur
// relancé toutes les soixante secondes, sur le poste de l'humain, pendant qu'il
// travaille.
func TestLeVeilleurNeRelancePasCeQuiNenAPasBesoin(t *testing.T) {
	if !veilleIndexationDoitLancer(etatCalme()) {
		t.Error("refusé à un index périmé, encodeur prêt, au calme : c'est le seul cas où le veilleur sert à quelque chose")
	}

	e := etatCalme()
	e.encodeurPret = false
	if veilleIndexationDoitLancer(e) {
		t.Error("lancé sans encodeur : le job mourrait sur « encodeur indisponible », et le veilleur aurait relancé une panne")
	}

	e = etatCalme()
	e.enCours = true
	if veilleIndexationDoitLancer(e) {
		t.Error("lancé pendant un job en cours : queueEmbeddingIndex refuserait, mais le veilleur aurait usé le poste pour rien")
	}

	e = etatCalme()
	e.indexFrais = true
	if veilleIndexationDoitLancer(e) {
		t.Error("lancé sur un index déjà frais : un job de 7,6 min pour rien, mesuré le 8/12")
	}

	e = etatCalme()
	e.calme = false
	if veilleIndexationDoitLancer(e) {
		t.Error("lancé pendant l'écriture : le job échouerait sur la page bougée, le défaut exact que le veilleur devait fermer")
	}
}

// TestLAntiRebondNeRepaitPasLaMemePage : LA garde qui distingue le veilleur d'une
// tempête. Sans elle, un job qui échoue pendant l'écriture repartirait à chaque
// minute — 7,6 min de moteur reprises soixante fois par heure.
func TestLAntiRebondNeRepaitPasLaMemePage(t *testing.T) {
	e := etatCalme()
	// Déjà mis en file POUR CE PLANCHER : le job a fini, le plancher n'a pas bougé.
	e.traitePour = e.plancher
	if veilleIndexationDoitLancer(e) {
		t.Error("relancé pour un plancher déjà servi : l'anti-rebond est mort, le veilleur repaie la marche à chaque tick")
	}
	// Le plancher a bougé : une page a été écrite APRÈS la dernière mise en file.
	e.plancher = e.plancher.Add(time.Minute)
	if !veilleIndexationDoitLancer(e) {
		t.Error("refusé alors qu'une page a bougé depuis : l'anti-rebond est devenu un verrou, l'index ne se rattraperait plus jamais")
	}
	// Un plancher PLUS ANCIEN que la fiche ne relance pas : le temps ne se remonte pas.
	e.plancher = e.traitePour.Add(-time.Second)
	if veilleIndexationDoitLancer(e) {
		t.Error("relancé sur un plancher antérieur à la fiche")
	}

	// ⭐ LA FICHE NE SE POSE QU'APRÈS LE SUCCÈS, relue dans la source : une fiche
	// posée avant un échec de queueEmbeddingIndex (job déjà en cours, mémoire
	// verrouillée) interdirait toute reprise pour un plancher jamais servi.
	sonder := corpsDeFonction(t, "mem_embedding_veille_indexation.go", "sonderPourIndexation")
	i := strings.Index(sonder, "queueEmbeddingIndex(")
	if i < 0 {
		t.Fatal("le veilleur ne met rien en file : il ne sert à rien, ce filet n'a plus de prise")
	}
	j := strings.Index(sonder[i:], "noterVeilleIndexationTraite(")
	if j < 0 {
		t.Fatal("aucune fiche posée après la mise en file : l'anti-rebond n'existe pas")
	}
	if strings.Contains(sonder[:i], "noterVeilleIndexationTraite(") {
		t.Error("la fiche est posée AVANT la mise en file : un refus laisserait le plancher jamais servi et plus jamais relancé")
	}
}

// TestLaFicheSeReleveEtSePose : la fiche vit en RAM, par chemin absolu de projet.
// Elle ne doit pas survivre à un verrouillage de la mémoire, qui efface l'index :
// sinon le veilleur croirait avoir déjà servi un plancher dont l'index n'est plus.
func TestLaFicheSeReleveEtSePose(t *testing.T) {
	oublierVeilleIndexation()
	t.Cleanup(oublierVeilleIndexation)

	root := filepath.Join(t.TempDir(), "bac")
	if !veilleIndexationTraite(root).IsZero() {
		t.Error("une fiche existait pour un projet jamais veillé")
	}
	plancher := time.Now().Add(-5 * time.Minute)
	noterVeilleIndexationTraite(root, plancher)
	if !veilleIndexationTraite(root).Equal(plancher) {
		t.Errorf("fiche relue %v, reposé %v : l'anti-rebond ne retrouve pas ce qu'il a posé", veilleIndexationTraite(root), plancher)
	}
	if !veilleIndexationTraite(root + "-autre").IsZero() {
		t.Error("la fiche d'un projet déborde sur un autre : le veilleur veille plusieurs projets")
	}
	oublierVeilleIndexation()
	if !veilleIndexationTraite(root).IsZero() {
		t.Error("la fiche survit à l'oubli : après un verrouillage, le veilleur refuserait de rattraper l'index effacé")
	}
}

// TestLeVeilleurEstBrancheEtEnCongeAuxTests : la couture, et le congé.
func TestLeVeilleurEstBrancheEtEnCongeAuxTests(t *testing.T) {
	demarre := corpsDeFonction(t, "mem_embedding_veille_indexation.go", "demarrerVeilleIndexation")
	if !strings.Contains(demarre, "testing.Testing()") {
		t.Error("le veilleur démarre pendant les tests : chaque banc paierait un moteur lancé en plus")
	}
	// ⭐ LE CONGÉ NE DOIT PAS GAGNER LE JUGE. veilleIndexationDoitLancer est pur et
	// se joue aux tests : c'est le filet du 25/11, qui a déjà attrapé un garde
	// rendu muet par son propre congé.
	if strings.Contains(demarre, "veilleIndexationDoitLancer") {
		t.Error("le juge est appelé dans le chemin de démarrage : le congé des tests ne le garderait pas, il faut le jouer à part")
	}

	veille := corpsDeFonction(t, "mem_embedding_veille_indexation.go", "veillerIndexation")
	if !strings.Contains(veille, "sonderPourIndexation()") {
		t.Error("le tick ne sonde rien")
	}
	if !strings.Contains(veille, "<-arret") {
		t.Error("aucune porte d'arrêt : la goroutine survivrait à tout le reste du process")
	}

	// ⭐ LE ROUTAGE, et non la seule existence. Un veilleur écrit et fileté dans
	// son propre fichier est du code mort : ses filets restent verts pendant que
	// l'index ne se rattrape toujours pas. La leçon du 22/11 (symbole inutilisé =
	// code mort OU ROUTAGE PERDU) se joue ici, à la commande du juge : l'appel,
	// dans le chemin qui démarre le process.
	mux := corpsDeFonction(t, "web_server.go", "newWebMux")
	if !strings.Contains(mux, "demarrerVeilleIndexation()") {
		t.Error("le veilleur n'est pas démarré par newWebMux : il ne tourne nulle part, et ses filets verts ne disent rien de l'index")
	}

	// Les gardes réutilisées, pas réinventées : le veilleur passe par CEUX que la
	// recherche et le démarrage emploient déjà. Un veilleur avec ses propres juges
	// finirait par décider autrement qu'eux, et les deux se contrediraient.
	sonder := corpsDeFonction(t, "mem_embedding_veille_indexation.go", "sonderPourIndexation")
	for _, garde := range []string{
		"readEmbeddingConfig()",  // la config du projet, la même que partout
		"memLocked()",            // mémoire verrouillée : la DEK est partie
		"embeddingEncoderReady(", // encodeur absent : ne pas relancer une panne
		"embeddingFingerprint(",  // le juge strict d'empreinte, le même
		"indexFresh(",            // déjà frais : ne pas repayer la marche
		"queueEmbeddingIndex(",   // la seule voie de mise en file
	} {
		if !strings.Contains(sonder, garde) {
			t.Errorf("le veilleur ne consulte pas %s : il se donnerait ses propres règles, et contredirait la recherche", garde)
		}
	}
	// Le TRI DES PAGES est la garde du balayage, pas de la sonde : le plancher se
	// lit sur CE QUE LA RECHERCHE INDEXE. Le filet du 25/11 (« le garde avait le
	// même trou ») s'applique : chercher cette chaîne dans la sonde l'aurait
	// laissée sans prise, et un balayage qui voit les archives ne le dirait pas.
	balayage := corpsDeFonction(t, "mem_embedding_veille_indexation.go", "plusRecentModTimeMemoire")
	if !strings.Contains(balayage, "canonicalMemoryName(") {
		t.Error("le balayage ne passe pas par canonicalMemoryName : une archive, une sauvegarde ou un point de retour écrit à côté du ferait courir le moteur pour rien")
	}
	if !strings.Contains(balayage, "e.IsDir()") {
		t.Error("le balayage descend dans les sous-dossiers : le plancher se lirait sur du hors-index")
	}

	// ⭐ LE COÛT DU TICK, gardé par l'ORDRE. indexFresh relit et hache toutes les
	// pages du bac — ce que la page du 24/11 me reprochait déjà pour la recherche
	// (« indexFresh re-scanne et hache LES 1 561 PAGES À CHAQUE RECHERCHE »). Un
	// veilleur qui l'appellerait à chaque minute reproduirait le défaut chez lui :
	// soixante relectures complètes à l'heure, dont cinquante-neuf pour rien,
	// puisque le cas courant est « rien n'a bougé ». Le lourd ne vient qu'après le
	// premier triage, donc au plus une fois par page écrite.
	iTriage := strings.Index(sonder, "veilleIndexationDoitLancer(e)")
	iLourd := strings.Index(sonder, "indexFresh(")
	if iTriage < 0 || iLourd < 0 {
		t.Fatal("le triage ou le juge frais a disparu de la sonde : ce filet ne borde plus le coût du tick")
	}
	if iTriage > iLourd {
		t.Error("indexFresh est appelé AVANT le triage léger : le veilleur relit et hache tout le bac à chaque minute, le défaut du 24/11 déménagé chez lui")
	}
	if !strings.Contains(sonder, "plusRecentModTimeMemoire(") {
		t.Error("aucun plancher lu par ModTime : le triage léger n'existe pas, tout se paie en relecture de texte")
	}

	// Le pas de veille et le calme sont des constantes nommées, pas des nombres
	// répétés : changer l'une se lit, pas se déduit d'une ligne de ticker.
	if veilleIndexationCalme < veilleIndexationPas {
		t.Error("le calme est plus court que le pas de veille : l'anti-rebond ne pourrait jamais se vérifier")
	}
}

// TestLeBalayageNeVoitQueLesPages : le plancher se lit sur CE que la recherche
// indexe. Une sauvegarde, une archive, un point de retour écrits à côté du bac ne
// doivent pas faire courir le moteur — et un .md du bac doit le faire courir.
func TestLeBalayageNeVoitQueLesPages(t *testing.T) {
	bac := t.TempDir()
	ilYaLongtemps := time.Now().Add(-3 * time.Hour)
	ecris := func(nom string, quand time.Time) {
		t.Helper()
		chemin := filepath.Join(bac, nom)
		if err := os.WriteFile(chemin, []byte("# "+nom+"\nDu texte.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(chemin, quand, quand); err != nil {
			t.Fatal(err)
		}
	}

	ecris("une-page.md", ilYaLongtemps)
	for _, parasite := range []string{"archive-2026.md", ".cache.md", "MEMORY.md", "sauvegarde.md.bak", "notes.txt"} {
		ecris(parasite, time.Now())
	}
	if err := os.Mkdir(filepath.Join(bac, "sous-dossier"), 0o700); err != nil {
		t.Fatal(err)
	}
	ecris(filepath.Join("sous-dossier", "autre.md"), time.Now())

	dernier, err := plusRecentModTimeMemoire(bac)
	if err != nil {
		t.Fatal(err)
	}
	if dernier.After(ilYaLongtemps.Add(time.Minute)) {
		t.Errorf("le plancher ressort à %v : le balayage a vu un fichier que la recherche n'indexe pas (archive, cache, MEMORY.md, sauvegarde, ou un sous-dossier)", dernier)
	}

	// Et la page du compte : écrire dans le bac déplace le plancher.
	ecris("page-neuve.md", time.Now())
	dernier, err = plusRecentModTimeMemoire(bac)
	if err != nil {
		t.Fatal(err)
	}
	if dernier.Before(time.Now().Add(-time.Minute)) {
		t.Error("le plancher n'a pas bougé après l'écriture d'une page : le veilleur ne verrait jamais le travail à rattraper")
	}
}
