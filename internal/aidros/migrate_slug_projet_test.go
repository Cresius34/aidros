package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// La valeur d'un tracker, dans la forme que Tracker sait décoder (TrackerEvent, pas
// un tableau de nombres : une fixture que trackerLoadIn refuse ferait passer une
// migration fausse pour vraie, ou l'inverse).
const valeurTracker = `{"name":"bench","events":[{"id":"e1","ts":123,"text":"4210"},{"id":"e2","ts":456,"text":"4310"}]}`

// prepareSlugMoe monte un home de test où le projet « MOE Aidros » porte encore le
// slug d'avant, À TOUS LES ENDROITS que la sonde de la base a comptés sur le poste
// réel : le dossier mémoire, le registre des projets, le projet actif, les clés des
// trackers, et le champ « project » des archives, de l'index de sessions et des tâches.
// Renvoie le home. testHome réinitialise le cache du projet actif (store_test.go).
func prepareSlugMoe(t *testing.T) string {
	t.Helper()
	home := testHome(t)
	ensureDefaultProject()

	dir := projectMemoryDir(slugMoeAvant)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("dossier mémoire du projet : %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "une-page.md"), []byte("# une page\n"), 0o600); err != nil {
		t.Fatalf("page mémoire : %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte("# Index mémoire — MOE Aidros\n"), 0o600); err != nil {
		t.Fatalf("index : %v", err)
	}

	list := append(listProjects(), Project{Slug: slugMoeAvant, Name: "MOE Aidros", CreatedAt: 1})
	if err := saveProjects(list); err != nil {
		t.Fatalf("registre : %v", err)
	}
	if err := setActiveProject(slugMoeAvant); err != nil {
		t.Fatalf("projet actif : %v", err)
	}

	if err := putBytes(bkTracker, trackerKey(slugMoeAvant, "bench"), []byte(valeurTracker)); err != nil {
		t.Fatalf("tracker : %v", err)
	}
	if err := putBytes(bkChatHist, "c|1", []byte(`{"id":"c|1","project":"`+slugMoeAvant+`","title":"fil"}`)); err != nil {
		t.Fatalf("archive : %v", err)
	}
	if err := putBytes(bkChatMeta, "c|1", []byte(`{"id":"c|1","project":"`+slugMoeAvant+`","title":"fil"}`)); err != nil {
		t.Fatalf("index de sessions : %v", err)
	}
	if err := putBytes(bkTasks, "t1", []byte(`{"id":"t1","project":"`+slugMoeAvant+`","name":"purge"}`)); err != nil {
		t.Fatalf("tâche : %v", err)
	}
	return home
}

// Le renommage du dossier et des écritures de la base se joue, et le projet reste
// LISIBLE : une page mémoire, un tracker, une archive, une tâche sous le slug neuf.
func TestMigrationSlugProjetMoe(t *testing.T) {
	home := prepareSlugMoe(t)

	n, err := migreSlugProjetMoe()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	// 1 dossier + 1 registre + 1 projet actif + 1 clé de tracker + 3 valeurs
	// (archive, index de sessions, tâche).
	if n != 7 {
		t.Errorf("éléments déplacés = %d, veut 7", n)
	}

	neufDir := projectMemoryDir(slugMoeNeuf)
	if _, err := os.Stat(filepath.Join(neufDir, "une-page.md")); err != nil {
		t.Fatalf("la page mémoire n'a pas suivi le dossier : %v", err)
	}
	if _, err := os.Stat(filepath.Join(neufDir, "MEMORY.md")); err != nil {
		t.Fatalf("l'index mémoire n'a pas suivi le dossier : %v", err)
	}
	if _, err := os.Stat(projectMemoryDir(slugMoeAvant)); !os.IsNotExist(err) {
		t.Errorf("le dossier d'avant est encore en place (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(home, marqueurSlugMoe)); !os.IsNotExist(err) {
		t.Errorf("le marqueur de migration est resté (%v) : une migration coupée ne se distinguisherait plus", err)
	}

	var slugRegistre, nomRegistre string
	for _, p := range listProjects() {
		if p.Name == "MOE Aidros" {
			slugRegistre, nomRegistre = p.Slug, p.Name
		}
	}
	if slugRegistre != slugMoeNeuf {
		t.Errorf("registre : slug = %q, veut %q (le libellé doit rester « MOE Aidros »)", slugRegistre, slugMoeNeuf)
	}
	if nomRegistre != "MOE Aidros" {
		t.Errorf("registre : libellé = %q, le renommage du slug ne doit pas toucher le nom affiché", nomRegistre)
	}
	if got := activeProjectSlug(); got != slugMoeNeuf {
		t.Errorf("projet actif = %q, veut %q : sans ce déplacement, memoryDir() pointe un dossier vide", got, slugMoeNeuf)
	}

	// Les trackers : le slug de la CLÉ change, la valeur reste octet pour octet.
	if brut := getBytes(bkTracker, trackerKey(slugMoeAvant, "bench")); len(brut) > 0 {
		t.Errorf("l'ancienne clé du tracker est encore lisible (%d octets)", len(brut))
	}
	if brut := getBytes(bkTracker, trackerKey(slugMoeNeuf, "bench")); string(brut) != valeurTracker {
		t.Errorf("le tracker déplacé ne porte plus la même valeur : %s", brut)
	}
	// Le tracker doit se CHARGER sous le slug neuf, pas seulement y être posé :
	// c'est ainsi que le tool tracker le retrouve au tour suivant.
	tr, ok := trackerLoadIn(slugMoeNeuf, "bench")
	if !ok {
		t.Fatalf("trackerLoadIn(%s, bench) : introuvable sous le slug neuf", slugMoeNeuf)
	}
	if tr.Name != "bench" || len(tr.Events) != 2 || tr.Events[1].Text != "4310" {
		t.Errorf("le tracker chargé est incomplet : %+v", tr)
	}
	if vus := trackerListIn(slugMoeNeuf); len(vus) != 1 {
		t.Errorf("trackerListIn(%s) = %d entrées, veut 1 : mes trackers disparaîtraient du contexte", slugMoeNeuf, len(vus))
	}

	// Les trois buckets qui portent le slug dans leur VALEUR.
	for _, bucket := range []string{bkChatHist, bkChatMeta, bkTasks} {
		for _, cle := range allKeys(bucket) {
			brut := string(getBytes(bucket, cle))
			if strings.Contains(brut, champProjetAvant) {
				t.Errorf("%s/%s cite encore le slug d'avant : %s", bucket, cle, brut)
			}
		}
	}
	if brut := string(getBytes(bkTasks, "t1")); !strings.Contains(brut, champProjetNeuf) {
		t.Errorf("la tâche ne porte pas le slug neuf : %s", brut)
	}
	if brut := string(getBytes(bkChatHist, "c|1")); !strings.Contains(brut, champProjetNeuf) {
		t.Errorf("l'archive ne porte pas le slug neuf : %s", brut)
	}
	if brut := string(getBytes(bkChatMeta, "c|1")); !strings.Contains(brut, champProjetNeuf) {
		t.Errorf("l'index de sessions ne porte pas le slug neuf : %s", brut)
	}
	// Ce qui n'est PAS à nous ne bouge pas.
	if brut := string(getBytes(bkTasks, "t1")); !strings.Contains(brut, `"name":"purge"`) {
		t.Errorf("le reste de la tâche a été touché : %s", brut)
	}

	// SÛRE À REJOUER : plus rien ne porte le nom d'avant, la migration rend 0.
	n2, err2 := migreSlugProjetMoe()
	if err2 != nil {
		t.Fatalf("second jeu : %v", err2)
	}
	if n2 != 0 {
		t.Errorf("second jeu = %d éléments déplacés, veut 0", n2)
	}
}

// Rien à faire : pas de dossier sous le nom d'avant (le cas de tous les postes qui
// n'ont jamais eu ce projet, et de celui-ci après la migration).
func TestMigrationSlugProjetMoeRienAFaire(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	n, err := migreSlugProjetMoe()
	if err != nil {
		t.Fatalf("migration sur base sans le projet d'avant : %v", err)
	}
	if n != 0 {
		t.Errorf("éléments déplacés = %d, veut 0", n)
	}
	for _, p := range listProjects() {
		if p.Slug == slugMoeNeuf {
			t.Errorf("le projet %q a été inventé par une migration qui n'avait rien à faire", slugMoeNeuf)
		}
	}
}

// LA GARDE DE DONNÉES : les deux dossiers existent (un « moe-aidros » a été créé à la
// main avant le lancement, ou un renommage manuel a laissé l'ancien derrière lui). La
// migration REFUSE de toucher à la base et nomme les deux dossiers : sinon le registre
// pointerait un dossier pendant qu'une page reste de l'autre côté, et la fusion des deux
// arbres risquerait d'écraser une page mémoire sans le dire.
func TestMigrationSlugProjetMoeRefuseLaCollision(t *testing.T) {
	home := prepareSlugMoe(t)

	cote := projectMemoryDir(slugMoeNeuf)
	if err := os.MkdirAll(cote, 0o755); err != nil {
		t.Fatalf("dossier neuf : %v", err)
	}
	if err := os.WriteFile(filepath.Join(cote, "une-page.md"), []byte("# la page d'aujourd'hui\n"), 0o600); err != nil {
		t.Fatalf("page du dossier neuf : %v", err)
	}

	n, err := migreSlugProjetMoe()
	if err == nil {
		t.Fatalf("collision acceptée sans le dire (%d éléments déplacés) : une page mémoire serait perdue sans témoin", n)
	}
	if !strings.Contains(err.Error(), slugMoeAvant) {
		t.Errorf("l'erreur ne nomme pas le dossier en cause : %v", err)
	}
	if n != 0 {
		t.Errorf("éléments déplacés = %d sur une collision, veut 0 : la base ne doit rien bouger tant que les dossiers se disputent", n)
	}

	// La cible a gardé SA page : écraser l'une des deux serait en perdre une.
	garde, err := os.ReadFile(filepath.Join(cote, "une-page.md"))
	if err != nil {
		t.Fatalf("la page du dossier neuf est illisible : %v", err)
	}
	if string(garde) != "# la page d'aujourd'hui\n" {
		t.Errorf("la page du dossier neuf a été écrasée : %s", garde)
	}
	// La page de la source est restée en place, intacte : rien n'a été déplacé, donc
	// rien n'a pu être perdu. C'est ce que vaut un refus — l'état du départ, entier.
	if brut, e := os.ReadFile(filepath.Join(projectMemoryDir(slugMoeAvant), "une-page.md")); e != nil || string(brut) != "# une page\n" {
		t.Errorf("la page du dossier d'avant a bougé : %q (%v)", brut, e)
	}
	// La base n'a pas bougé : le registre dit encore l'ancien slug, donc l'application
	// continue de lire le dossier qui porte ses pages.
	if got := activeProjectSlug(); got != slugMoeAvant {
		t.Errorf("projet actif déplacé malgré le refus (%q) : la mémoire lirait un dossier sans ses pages", got)
	}
	portant := false
	for _, p := range listProjects() {
		if p.Slug == slugMoeAvant {
			portant = true
		}
	}
	if !portant {
		t.Error("le registre a quitté l'ancien slug alors que le dossier n'est pas réglé")
	}
	// Le marqueur de passage a été retiré : la garde de l'état ne se confond pas avec
	// une migration coupée.
	if _, e := os.Stat(filepath.Join(home, marqueurSlugMoe)); !os.IsNotExist(e) {
		t.Errorf("le marqueur est resté après un refus : %v", e)
	}
}

// LA BRANCHE CHIFFRÉE : une valeur d'archive chiffrée, lue mémoire verrouillée,
// doit REFUSER d'écrire et le dire, pas réécrire du clair par-dessus.
func TestMigrationSlugProjetMoeRefuseLeChiffreVerrouille(t *testing.T) {
	prepareSlugMoe(t)
	if err := putBytes(bkChatHist, "c|chiffre", append(memPageMagic[:], []byte("illisible sans la DEK")...)); err != nil {
		t.Fatalf("valeur chiffrée : %v", err)
	}

	n, err := migreSlugProjetMoe()
	if err == nil {
		t.Fatalf("le chiffré verrouillé a été traversé sans erreur (%d éléments) : une valeur chiffrée aurait pu être réécrite en clair", n)
	}
	if !strings.Contains(err.Error(), bkChatHist) {
		t.Errorf("l'erreur ne nomme pas le bucket : %v", err)
	}
	// La valeur est restée telle quelle : le magic d'en-tête est toujours là.
	brut := getBytes(bkChatHist, "c|chiffre")
	if !looksEncrypted(brut) {
		t.Errorf("l'archive chiffrée a été remplacée par %q : le chiffrement est perdu", brut)
	}
}

// LE CAS DU DOSSIER RENOMME A LA MAIN : l'humain (ou un outil) a renommé le dossier
// mémoire, la base est restée à l'ancien slug. Sans cette branche, la migration croit
// n'avoir rien à faire et memoryDir() pointe un dossier SANS PAGES : la mémoire est
// vide et le tableau de bord compte zéro.
func TestMigrationSlugProjetMoeSuitLeDossierRenommeALaMain(t *testing.T) {
	prepareSlugMoe(t)

	// On renomme SEULEMENT le dossier, comme l'aurait fait l'humain.
	src := projectMemoryDir(slugMoeAvant)
	dst := projectMemoryDir(slugMoeNeuf)
	if err := os.Rename(src, dst); err != nil {
		t.Fatalf("renommage manuel du dossier : %v", err)
	}

	n, err := migreSlugProjetMoe()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	if n == 0 {
		t.Fatal("la migration n'a rien trouvé à faire alors que la base porte encore l'ancien slug : la mémoire lirait un dossier vide")
	}
	if got := activeProjectSlug(); got != slugMoeNeuf {
		t.Errorf("projet actif = %q, veut %q", got, slugMoeNeuf)
	}
	// La page est bien lisible depuis le projet actif : c'est l'effet recherche.
	if err := setActiveProject(slugMoeNeuf); err != nil {
		t.Fatalf("retour sur le projet neuf : %v", err)
	}
	tr, ok := trackerLoadIn(slugMoeNeuf, "bench")
	if !ok {
		t.Fatal("les trackers n'ont pas suivi : le projet actif les chercherait sous l'ancien slug")
	}
	if len(tr.Events) != 2 {
		t.Errorf("tracker incomplet : %+v", tr)
	}
}

// Les DEUX dossiers existent et la base n'est pas touchée : la migration le dit au
// lieu de choisir un camp. C'est le cas du renommage manuel fait A LA MAIN a priori,
// déjà couvert par TestMigrationSlugProjetMoeRefuseLaCollision ; ici on vérifie que
// le message nomme les deux dossiers, pour qu'un humain sache lequel vider.
func TestMigrationSlugProjetMoeNommeLesDeuxDossiers(t *testing.T) {
	prepareSlugMoe(t)
	if err := os.MkdirAll(projectMemoryDir(slugMoeNeuf), 0o755); err != nil {
		t.Fatalf("dossier neuf : %v", err)
	}
	_, err := migreSlugProjetMoe()
	if err == nil {
		t.Fatal("les deux dossiers coexistent sans que la migration le dise")
	}
	e := err.Error()
	if !strings.Contains(e, slugMoeAvant) || !strings.Contains(e, slugMoeNeuf) {
		t.Errorf("le message ne nomme pas les deux dossiers : %v", err)
	}
}

// LA MIGRATION JOUEE SUR LES DONNEES REELLES, en copie : AJEAN_COPIE_BASE nomme un
// dossier qui contient une COPIE de la base et le dossier memory/ qui va avec. Le
// compte rendu sort sur les chiffres du poste, pas sur une fixture. Saute ailleurs
// (le CI n'a ni la copie ni le dossier) : rien de cassé sous Linux et macOS.
func TestMigrationSlugProjetMoeSurLaCopieReelle(t *testing.T) {
	dossier := os.Getenv("AJEAN_COPIE_BASE")
	if dossier == "" {
		t.Skip("AJEAN_COPIE_BASE non pose : la donnee reelle n'est pas jouee ici")
	}
	if _, err := os.Stat(filepath.Join(dossier, "bddtchat.db")); err != nil {
		t.Fatalf("copie de la base introuvable sous %s : %v", dossier, err)
	}
	t.Setenv("AJEAN_HOME", dossier)
	activeProjMu.Lock()
	activeProjCache = ""
	activeProjMu.Unlock()
	setProjectOverride("")

	if _, err := os.Stat(projectMemoryDir(slugMoeAvant)); err == nil {
		t.Logf("le dossier %s est sous la copie : il sera deplace", slugMoeAvant)
	} else {
		t.Logf("le dossier %s n'est pas sous la copie : seule la base est jouee", slugMoeAvant)
	}
	n, err := migreSlugProjetMoe()
	t.Logf("DONNEES REELLES : %d elements deplaces, erreur = %v", n, err)
	if err != nil {
		t.Fatalf("migration sur la copie reelle : %v", err)
	}
	if got := activeProjectSlug(); got != slugMoeNeuf {
		t.Errorf("projet actif = %q apres migration", got)
	}
	vus := trackerListIn(slugMoeNeuf)
	t.Logf("trackers sous %s : %d", slugMoeNeuf, len(vus))
	if len(vus) == 0 {
		t.Errorf("aucun tracker sous le slug neuf : mes trackers seraient perdus")
	}
	porteurs := 0
	for _, b := range []string{bkChatHist, bkChatMeta, bkTasks} {
		for _, cle := range allKeys(b) {
			if strings.Contains(string(getBytes(b, cle)), champProjetNeuf) {
				porteurs++
			}
		}
	}
	t.Logf("valeurs des trois buckets passant au slug neuf : %d", porteurs)
}

// La migration est bien BRANCHÉE au lancement, à côté des deux qui existent déjà :
// sans l'appel, le code ne tourne sur aucun poste.
func TestMigrationSlugProjetMoeEstAppeleeAuLancement(t *testing.T) {
	src, err := os.ReadFile("run.go")
	if err != nil {
		src, err = os.ReadFile(filepath.Join(".", "run.go"))
		if err != nil {
			t.Skipf("run.go introuvable depuis le dossier des tests : %v", err)
		}
	}
	if !strings.Contains(string(src), "migreSlugProjetMoe()") {
		t.Error("run.go n'appelle pas migreSlugProjetMoe : la migration ne se jouerait sur aucun poste")
	}
}
