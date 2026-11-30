package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPairesDeNomsMarque surveille les PAIRES de constantes : chaque nom d'après
// est écrit à côté de son nom d'avant, dans le même fichier. Si l'un bouge sans
// l'autre, la migration du lancement devient muette — elle chercherait un nom
// que plus personne n'écrit, ou poserait un nom que plus personne ne lit.
//
// Ce filet est là parce qu'un renommage à la main d'une seule des deux
// constantes rougit rarement ailleurs : le code lit le nouveau nom, l'ancien ne
// sert qu'aux postes déjà installés, donc sur CETTE machine (aucun _jean mesuré
// le 26/11) aucun autre test ne s'en apercevrait.
func TestPairesDeNomsMarque(t *testing.T) {
	paires := []struct {
		nouveau, avant, ou string
	}{
		{aidrosDirName, jeanDirNomAvant, "le dossier de mémoire du mode"},
		{aidrosScriptsNom, jeanScriptsNomAvant, "le dossier de scripts du mode"},
		{aidrosUnitName, ajeanUnitNameAvant, "l'unité de l'interface (pid, journal)"},
		{nomBase, nomBaseAvant, "la base"},
		{aidrosWSNom, jeanWSNomAvant, "le dossier de travail du mode"},
		{aidrosWSPrefix, jeanWSPrefixAvant, "le préfixe d'URL des pièces jointes"},
		{aidrosEngineLogNom, ajeanEngineLogAvant, "le journal du moteur (job d'installation)"},
		{aidrosEngineTestLogNom, ajeanEngineTestLogAvant, "le journal du moteur côté portable"},
		// Le slug des tâches EST la valeur du dossier du mode : mesuré avant
		// d'écrire (aidros_memory.go:48), c'est la même chaîne « _jean ». Une seule
		// paire pour les deux usages ; la nommer séparément ici dit à quel point elle
		// sert — il ne faut pas les laisser diverger.
		{aidrosTaskSlug, jeanTaskSlugAvant, "le pseudo-projet des tâches du mode"},
		{aidrosModeVal, jeanModeValAvant, "la valeur du mode, dans les archives et le navigateur"},
		{aidrosConvID, jeanConvIDAvant, "l'identifiant de conversation du mode, LA CLÉ bbolt de son archive"},
	}
	for _, p := range paires {
		if p.nouveau == "" || p.avant == "" {
			t.Fatalf("%s : une des deux constantes est vide", p.ou)
		}
		if p.nouveau == p.avant {
			t.Fatalf("%s : nouveau et ancien nom identiques (%q), la migration ne peut rien faire", p.ou, p.nouveau)
		}
	}
	// Les valeurs sont figées ici exprès : un filet qui ne fait que comparer deux
	// constantes entre elles ne voit pas qu'on les a toutes deux renommées.
	if aidrosDirName != "_aidros" || jeanDirNomAvant != "_jean" {
		t.Fatalf("dossier du mode : %q / %q", aidrosDirName, jeanDirNomAvant)
	}
	if aidrosTaskSlug != "_aidros" || jeanTaskSlugAvant != "_jean" {
		t.Fatalf("slug des tâches du mode : %q / %q", aidrosTaskSlug, jeanTaskSlugAvant)
	}
	// La paire n'est pas décorative : le slug et le dossier du mode sont la MÊME
	// valeur. S'ils divergeaient, les tâches du mode chercheraient une mémoire de
	// projet qui n'existe pas.
	if aidrosTaskSlug != aidrosDirName || jeanTaskSlugAvant != jeanDirNomAvant {
		t.Fatalf("le slug des tâches (%q/%q) a divergé du dossier du mode (%q/%q)",
			aidrosTaskSlug, jeanTaskSlugAvant, aidrosDirName, jeanDirNomAvant)
	}
	if aidrosScriptsNom != "aidros-scripts" || jeanScriptsNomAvant != "jean-scripts" {
		t.Fatalf("scripts du mode : %q / %q", aidrosScriptsNom, jeanScriptsNomAvant)
	}
	if aidrosUnitName != "aidros-ui" || ajeanUnitNameAvant != "ajean-ui" {
		t.Fatalf("unité de l'interface : %q / %q", aidrosUnitName, ajeanUnitNameAvant)
	}
	if aidrosWSNom != "aidros-workspace" || jeanWSNomAvant != "jean-workspace" {
		t.Fatalf("dossier de travail du mode : %q / %q", aidrosWSNom, jeanWSNomAvant)
	}
	// Figé en DUR lui aussi, alors qu'il est DÉRIVÉ (aidrosWSNom + "/") : le
	// JS, lui, écrit « aidros-workspace/ » en dur (ui/src/js/23-aidros-files.js,
	// jfWS). Une dérivation qui perdrait sa barre — ou changerait de nom —
	// ne ferait pas rougit le Go, elle rendrait les pièces jointes muettes.
	if aidrosWSPrefix != "aidros-workspace/" || jeanWSPrefixAvant != "jean-workspace/" {
		t.Fatalf("préfixe d'URL des pièces jointes : %q / %q", aidrosWSPrefix, jeanWSPrefixAvant)
	}
	// Les journaux du moteur, figés eux aussi. Le nom d'hier y est pour une raison
	// précise : ces fichiers existent SUR LE DISQUE des postes, par millions
	// d'octets (18 334 019 o mesurés pour l'un). Changer le nom d'écriture sans
	// la paire, c'est un journal qui repart de zéro en silence chez l'humain.
	if aidrosEngineLogNom != "aidros-engine.log" || ajeanEngineLogAvant != "ajean-engine.log" {
		t.Fatalf("journal du moteur : %q / %q", aidrosEngineLogNom, ajeanEngineLogAvant)
	}
	if aidrosEngineTestLogNom != "aidros-embedding-test.log" || ajeanEngineTestLogAvant != "ajean-embedding-test.log" {
		t.Fatalf("journal du moteur portable : %q / %q", aidrosEngineTestLogNom, ajeanEngineTestLogAvant)
	}

	// Les CLÉS D'ÉTAT du mode, dans le bucket state. Elles ne sont PAS dans la liste
	// de migrate_noms (qui ne nomme que des fichiers et des dossiers) : leur valeur
	// ne vit que sous le nom sous lequel elle a été écrite. Renommer la clé sans la
	// branche de lecture ne rend pas le réglage invalide, il le rend ABSENT — et le
	// défaut de chacune est différent, c'est pour ça qu'elles sont nommées ici :
	// encodeur qui revient au sens large, consolidation à 3 h du matin, consolidation
	// qui consomme le preset que l'humain s'est réservé. Mesuré sur la base EN SERVICE
	// du poste (27/11, ouverture bbolt en lecture seule) : ces trois clés y sont
	// ABSENTES, l'humain ne les a jamais touchées ici. Leur client est un poste où il
	// les a réglées avant de changer de binaire — et le 26/11, la bascule a été JOUÉE
	// sur un poste reconstitué : la migration des fichiers y a mordu, pas celle-ci.
	if aidrosEmbedKey != "aidros_embed" || jeanEmbedKeyAvant != "jean_embed" {
		t.Fatalf("clé de l'encodeur : %q / %q", aidrosEmbedKey, jeanEmbedKeyAvant)
	}
	if aidrosSleepHourKey != "aidros_sleep_hour" || jeanSleepHourKeyAvant != "jean_sleep_hour" {
		t.Fatalf("clé de l'heure de consolidation : %q / %q", aidrosSleepHourKey, jeanSleepHourKeyAvant)
	}
	if aidrosSleepPresetKey != "aidros_sleep_preset" || jeanSleepPresetKeyAvant != "jean_sleep_preset" {
		t.Fatalf("clé du preset de consolidation : %q / %q", aidrosSleepPresetKey, jeanSleepPresetKeyAvant)
	}

	// Les DELTAS du fil du mode, PERSISTÉS dans le journal de chaque conversation
	// archivée. Eux non plus ne sont pas dans la liste de migrate_noms : un delta
	// est une CLÉ DE JSON dans une valeur de bbolt, et bbolt n'est pas migré. Le
	// défaut n'est ni une erreur ni une perte : c'est une DISPARITION À L'ÉCRAN. Lu
	// sous un seul nom, un delta ne fait simplement pas partie du fil rejoué — le
	// fil du mode devient plus court, sans un mot. C'est le même piège que les noms
	// d'outils du 27/11 (les fiches cessent de compter), au même endroit.
	//
	// La clé des scripts n'est PAS persistée : elle est plus fragile d'une autre
	// façon, elle vit des deux côtés d'un seul appel HTTP. Le Go la rend, le JS la
	// lit ; renommer un seul des deux rend la liste des scripts du mode vide, et
	// une interface d'avant encore chargée dans un navigateur non vidé la relit
	// sous le nom d'hier.
	if aidrosTaskDelta != "aidros_task" || jeanTaskDeltaAvant != "jean_task" {
		t.Fatalf("delta de tâche du mode : %q / %q", aidrosTaskDelta, jeanTaskDeltaAvant)
	}
	if aidrosPostDelta != "aidros_post" || jeanPostDeltaAvant != "jean_post" {
		t.Fatalf("delta de message spontané du mode : %q / %q", aidrosPostDelta, jeanPostDeltaAvant)
	}
	if aidrosScriptsCle != "aidros_scripts" || jeanScriptsCleAvant != "jean_scripts" {
		t.Fatalf("clé HTTP des scripts du mode : %q / %q", aidrosScriptsCle, jeanScriptsCleAvant)
	}

	if aidrosModeVal != "aidros" || jeanModeValAvant != "jean" {
		t.Fatalf("valeur du mode : %q / %q", aidrosModeVal, jeanModeValAvant)
	}
	if strings.HasPrefix(aidrosModeVal, jeanModeValAvant) {
		t.Fatalf("la valeur du mode %q commence par l'ancien %q", aidrosModeVal, jeanModeValAvant)
	}
	if aidrosConvID != jeanModeValAvant {
		t.Logf("la clé de conversation %q n'est plus la valeur d'hier %q : les deux surfaces ont divergé — vérifier que l'étape « clé bbolt » est bien jouée", aidrosConvID, jeanModeValAvant)
	}

	// Le FICHIER /etc/default/<nom>, la racine des données pour les invocations root.
	// Ni fichier de migrate_noms (il n'est pas sous le home, il est dans /etc), ni clé
	// de bbolt. Son défaut à lui : l'installeur l'écrit, readEtcDefault le relit, et
	// systemd ne le référence PAS (mesuré 27/11 : aucun template d'unité ne porte de
	// champ EnvironmentFile). Écrire le nom neuf en lisant l'ancien suffit donc — si
	// systemd l'avait nommé lui-même, le renommage aurait rendu le service muet en
	// silence. C'est pour cette raison, pas par goût, que la paire est figée ici : la
	// branche de lecture est ce qui rend le geste sûr, et rien d'autre ne le prouve.
	if aidrosDefautChemin != "/etc/default/aidros" || ajeanDefautAvant != "/etc/default/ajean" {
		t.Fatalf("fichier /etc/default : %q / %q", aidrosDefautChemin, ajeanDefautAvant)
	}

	// Le PRÉFIXE d'une unité systemd pilotable (EXTERNAL_SERVICE). La valeur vient
	// d'un preset, donc de la saisie : le nom d'hier reste admis parce qu'une unité
	// installée d'avant s'appelle encore ainsi sur le disque. Figé ici parce que le
	// regex se construit À PARTIR de ces deux constantes (backend_extservice.go) : une
	// constante vidée ou renommée sans l'autre, et la garde refuse les unités d'un
	// poste installé — le moteur du preset ne démarre plus, avec une erreur qui a l'air
	// d'un problème de nom et non d'une paire rompue.
	if aidrosUnitePrefixe != "aidros-" || ajeanUniteAvant != "ajean-" {
		t.Fatalf("préfixe d'unité pilotable : %q / %q", aidrosUnitePrefixe, ajeanUniteAvant)
	}
	// Un préfixe qui perdrait son tiret avalerait des unités qui ne sont pas nôtres :
	// « aidros » sans tiret ferait passer « sshd » comme… non, mais ferait passer
	// « aidrosX-y ». La garde est un préfixe ANCRÉ, le tiret en fait partie.
	if !strings.HasPrefix(aidrosUnitePrefixe, "aidros-") || !strings.HasPrefix(ajeanUniteAvant, "ajean-") {
		t.Fatalf("un préfixe d'unité a perdu son tiret : %q / %q", aidrosUnitePrefixe, ajeanUniteAvant)
	}

	// Le MOTEUR MoE 1.1 : le NEUF que nous écrivons (les alias posés dans bin/, la
	// config finale et son journal) et l'ANCIEN que nous retrouvons (le dossier des
	// sources, posé par l'archive amont, et la porte de moeMigrate qui le reconnaît).
	// Figée ici parce que les deux nomment le MÊME objet — le dossier du moteur — par
	// deux chemins distincts du code : moeSrcDir() le construit, la porte le
	// reconnaît. L'un au neuf, l'autre à l'ancien, et l'installation d'avant cesse
	// d'être reconnue : moeMigrate retourne nil, moeSrcDir cherche un dossier qui
	// n'existe pas, et la panne s'énonce « le moteur n'est pas installé » au lieu de
	// « la paire est rompue ». Le re-téléchargement qui suit est silencieux.
	if aidrosMoeConfigPref != "aidros-moe-" || moeSrcDirNom != "ajean-moe-" {
		t.Fatalf("préfixe du dossier du moteur MoE : neuf %q / ancien %q", aidrosMoeConfigPref, moeSrcDirNom)
	}
	// Le neuf ne doit PAS commencer par l'ancien : la porte de moeMigrate distingue
	// l'installation d'avant de la courante sur ce seul critère. Un neuf qui débuterait
	// par l'ancien rendrait la courante « migrable » à chaque lancement.
	if strings.HasPrefix(aidrosMoeConfigPref, moeSrcDirNom) {
		t.Fatalf("le préfixe neuf %q commence par l'ancien %q : la porte ne les distingue plus", aidrosMoeConfigPref, moeSrcDirNom)
	}
	// Les deux alias portent des noms DISTINCTS : le moteur et son encodeur d'images
	// sont liés (Linux) ou copiés (Windows) dans le même dossier bin/ sous ces noms.
	// Égaux, l'un écraserait l'autre et le moteur démarrerait sur le mauvais binaire.
	if aidrosAliasMoteur == aidrosAliasVision {
		t.Fatalf("les deux alias du moteur valent %q : ils porteraient le même nom dans bin/", aidrosAliasMoteur)
	}
	// Le NOMBRE d'entrées de la table de tolérance n'est pas vérifié ici : il l'est
	// par TestDeltasModeAvantTable, qui vérifie aussi lesquelles. Deux filets sur la
	// même mesure, c'est deux fois le même rouge quand une constante bouge.
}

// TestMigrateNomsJournauxMoteur joue l'ordre du 26/11 (« même ajean-engine.log
// doit changer de nom à sa génération ») sur les deux journaux, et SURTOUT sur
// leurs lignes : un renommage qui casserait le contenu du journal serait pire
// que pas de renommage du tout.
func TestMigrateNomsJournauxMoteur(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	ancien := filepath.Join(home, ajeanEngineLogAvant)
	contenu := "nouvel essai (3/3) : le moteur ne démarre pas\n"
	if err := os.WriteFile(ancien, []byte(contenu), 0o600); err != nil {
		t.Fatal(err)
	}
	ancienTest := filepath.Join(home, ajeanEngineTestLogAvant)
	if err := os.WriteFile(ancienTest, []byte("[strata] une ligne\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	n, err := migrateNomsMarque()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	if n == 0 {
		t.Fatal("rien n'a été renommé alors que les deux journaux portent le nom d'hier")
	}
	for _, p := range []struct{ nouveau, avant string }{
		{filepath.Join(home, aidrosEngineLogNom), ancien},
		{filepath.Join(home, aidrosEngineTestLogNom), ancienTest},
	} {
		if isFile(p.avant) {
			t.Fatalf("l'ancien nom est resté en place : %s", p.avant)
		}
		if !isFile(p.nouveau) {
			t.Fatalf("le nouveau nom est absent : %s", p.nouveau)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(home, aidrosEngineLogNom)); string(b) != contenu {
		t.Fatalf("les lignes du journal ont bougé : %q", b)
	}

	// Et la GENERATION écrit bien sous le nom d'aujourd'hui, même dans un home
	// qui n'a jamais rien eu : c'est le mot « génération » de l'ordre.
	t.Setenv("AJEAN_HOME", home)
	ecrire, lire := journalMoteurSous(aidrosEngineLogNom, ajeanEngineLogAvant)
	if filepath.Base(ecrire) != aidrosEngineLogNom {
		t.Fatalf("l'écriture ne se fait pas sous le nom d'aujourd'hui : %q", ecrire)
	}
	if filepath.Base(lire) != aidrosEngineLogNom {
		t.Fatalf("le nom d'hier a été renommé, la lecture devrait avoir suivi : %q", lire)
	}
}

// TestJournalMoteurGenerationEcritNeuf joue LE PRODUCTEUR, pas l'aide. L'ordre
// du 26/11 dit « changer de nom À SA GÉNÉRATION » : la génération, c'est
// lcSaveLine. Un filet sur journalMoteurSous seul laisserait rouvrir l'ancien
// chemin dans lcSaveLine que personne ne regarderait — c'est exactement là
// qu'était le nom d'hier.
func TestJournalMoteurGenerationEcritNeuf(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)

	// ⚠ LE POSTE JOUÉ EST CELUI D'AVANT LA BASCULE : le journal d'hier EST DÉJÀ LÀ.
	// Mon premier filet ne le posait pas, et la morsure l'a démasqué : écrire sur
	// le chemin de LECTURE, dans un home vide, rend le nom NEUF quand même (il n'y
	// a rien à retrouver), donc le filet restait VERT sur un défaut réel. Un cas
	// d'école ne prouve pas le cas qui arrive.
	if err := os.WriteFile(filepath.Join(home, ajeanEngineLogAvant), []byte("les lignes d avant\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	lcSaveLine("nouvel essai (3/3) : le moteur ne démarre pas")

	nouveau := filepath.Join(home, aidrosEngineLogNom)
	if !isFile(nouveau) {
		t.Fatalf("le journal généré ne porte pas le nom d'aujourd'hui (%s) : %q", aidrosEngineLogNom, nouveau)
	}
	// Ce n'est PAS la présence de l'ancien nom qui prouve le geste — on vient de le
	// poser, il EST là. Ce qui le prouve, c'est OÙ la ligne neuve est tombée :
	// l'ancien doit garder ses lignes d'avant, sans la mienne.
	ancien := filepath.Join(home, ajeanEngineLogAvant)
	if b, _ := os.ReadFile(ancien); strings.Contains(string(b), "nouvel essai (3/3)") {
		t.Fatalf("la génération a écrit sous le nom d'hier : %s contient %q", ajeanEngineLogAvant, b)
	}
	b, err := os.ReadFile(nouveau)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "nouvel essai (3/3)") {
		t.Fatalf("la ligne n'est pas dans le journal neuf : %q", b)
	}

	// lcResetLog doit racler les DEUX noms : effacer un seul laisse l'autre, et la
	// tolérance de lecture le retrouve — l'erreur rouge ressuscite (issue #37).
	if err := os.WriteFile(ancien, []byte("une erreur d avant\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lcResetLog()
	for _, p := range []string{nouveau, ancien} {
		if isFile(p) {
			t.Fatalf("lcResetLog a laissé un journal derrière lui : %s", p)
		}
	}
}

// TestJournalPortableGenerationEcritNeuf : même geste pour le second nom, le
// plus gros mesuré (18 334 019 o sur la machine du développement).
func TestJournalPortableGenerationEcritNeuf(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)

	ecrire, _ := journalMoteurSous(aidrosEngineTestLogNom, ajeanEngineTestLogAvant)
	if filepath.Base(ecrire) != aidrosEngineTestLogNom {
		t.Fatalf("le portable n'écrit pas sous le nom d'aujourd'hui : %q", ecrire)
	}
	// Le fichier préexiste sous le nom d'hier (un poste qui n'a pas basculé) :
	// parallelEngineLogPath, qui sert à la LECTURE (le tail de /api/service/log),
	// doit le retrouver.
	ancien := filepath.Join(home, ajeanEngineTestLogAvant)
	if err := os.WriteFile(ancien, []byte("[strata] [engine] une ligne\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := parallelEngineLogPath(); got != ancien {
		t.Fatalf("la lecture du portable a abandonné l'ancien nom : obtenu %q, voulu %q", got, ancien)
	}
	if got := parallelEngineLogEcrire(); got != ecrire {
		t.Fatalf("l'écriture du portable ne vise pas le nom neuf : obtenu %q, voulu %q", got, ecrire)
	}
}

// TestJournalMoteurRelitAncienNom : le renommage peut ÉCHOUER (journal tenu
// ouvert par une instance qui tourne encore, droits). La lecture doit alors
// retrouver les lignes sous le nom d'hier — patron de dbPath, store.go:83.
func TestJournalMoteurRelitAncienNom(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	ancien := filepath.Join(home, ajeanEngineTestLogAvant)
	if err := os.WriteFile(ancien, []byte("[strata] les lignes d avant\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ecrire, lire := journalMoteurSous(aidrosEngineTestLogNom, ajeanEngineTestLogAvant)
	if filepath.Base(lire) != ajeanEngineTestLogAvant {
		t.Fatalf("la lecture a abandonné l'ancien nom : obtenu %q, voulu %q", lire, ancien)
	}
	if filepath.Base(ecrire) != aidrosEngineTestLogNom {
		t.Fatalf("l'écriture doit déjà viser le nom d'aujourd'hui : %q", ecrire)
	}
	// CONTRE-ÉPREUVE : posé sous le nom neuf, la lecture bascule sur le neuf.
	if err := os.WriteFile(filepath.Join(home, aidrosEngineTestLogNom), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, lire = journalMoteurSous(aidrosEngineTestLogNom, ajeanEngineTestLogAvant); filepath.Base(lire) != aidrosEngineTestLogNom {
		t.Fatalf("le nom d'aujourd'hui devrait gagner chez lui : %q", lire)
	}
}

// TestMigrateNomsBase joue le geste sur la base, le fichier qui porte tout.
func TestMigrateNomsBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	ancien := filepath.Join(home, nomBaseAvant)
	if err := os.WriteFile(ancien, []byte("la memoire"), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := migrateNomsMarque()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	if n == 0 {
		t.Fatal("rien n'a été renommé alors que la base s'appelle encore « " + nomBaseAvant + " »")
	}
	if isFile(ancien) {
		t.Fatalf("l'ancien nom est resté en place : %s", ancien)
	}
	nouveau := filepath.Join(home, nomBase)
	if !isFile(nouveau) {
		t.Fatalf("le nouveau nom est absent : %s", nouveau)
	}
	if b, _ := os.ReadFile(nouveau); string(b) != "la memoire" {
		t.Fatalf("le contenu a bougé : %q", b)
	}
	// Le marqueur de migration coupée ne doit pas survivre à une migration finie.
	if isFile(filepath.Join(home, marqueurNomsMarque)) {
		t.Fatal("le marqueur est resté : une migration achevée le retire")
	}
	// rejouable : relancer ne doit rien casser de plus.
	if _, err := migrateNomsMarque(); err != nil {
		t.Fatalf("seconde migration : %v", err)
	}
	if !isFile(nouveau) {
		t.Fatal("la seconde passe a abîmé la base")
	}
}

// TestMigrateNomsBaseCollision : les deux noms existent. Le nouveau GAGNE,
// l'ancien est mis de côté, rien n'écrase rien.
func TestMigrateNomsBaseCollision(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	if err := os.WriteFile(filepath.Join(home, nomBaseAvant), []byte("ancien"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, nomBase), []byte("nouveau"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateNomsMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, nomBase)); string(b) != "nouveau" {
		t.Fatal("la cible a été écrasée par l'ancien nom")
	}
	cote := filepath.Join(home, nomBaseAvant+suffixeNomsAvant)
	if !isFile(cote) {
		t.Fatal("la source n'a pas été mise de côté : elle a disparu ou elle gêne encore")
	}
	if b, _ := os.ReadFile(cote); string(b) != "ancien" {
		t.Fatal("la copie de côté a perdu son contenu")
	}
}

// TestMigrateNomsDossierSansCollision : le cas courant chez un poste installé
// d'avant — le dossier du mode n'existe que sous son nom d'hier. L'arbre entier
// traverse, la source disparaît.
func TestMigrateNomsDossierSansCollision(t *testing.T) {
	testHome(t)
	ancien := filepath.Join(projectsRoot(), jeanDirNomAvant)
	nouveau := filepath.Join(projectsRoot(), aidrosDirName)
	if err := os.MkdirAll(ancien, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ancien, "profile.md"), []byte("profil"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateNomsMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	if isDir(ancien) {
		t.Fatal("l'ancien dossier est encore là alors qu'il n'y avait aucun conflit")
	}
	if b, _ := os.ReadFile(filepath.Join(nouveau, "profile.md")); string(b) != "profil" {
		t.Fatal("la page n'a pas traversé le geste")
	}
}

// TestMigrateNomsDossierFusion : memory/_jean et memory/_aidros existent tous
// deux. La cible garde ses pages, la source est déplacée ou mise de côté, et
// AUCUNE page n'est écrasée. C'est le cas qui pouvait faire perdre de la mémoire
// sans le dire.
//
// ATTENTION, ce que le DESSEIN décide ici : une page en conflit est mise de côté
// SOUS SON DOSSIER D'ORIGINE (profile.md → profile.md.avant-marque, resté sous
// l'ancien nom). L'ancien dossier garde donc cette copie et N'EST PAS supprimé :
// c'est voulu, rien ne se détruit et le reste est nommé, l'humain tranche. Un
// filet qui exigerait le dossier vide après fusion accuserait le geste de ne pas
// avoir détruit.
func TestMigrateNomsDossierFusion(t *testing.T) {
	testHome(t)
	ancien := filepath.Join(projectsRoot(), jeanDirNomAvant)
	nouveau := filepath.Join(projectsRoot(), aidrosDirName)
	for _, f := range []struct{ dir, nom, val string }{
		{ancien, "profile.md", "profil d'avant"},
		{ancien, "fiche-outil.md", "fiche qui n'existe qu'en ancien"},
		{nouveau, "profile.md", "profil d'apres"},
	} {
		if err := os.MkdirAll(f.dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dir, f.nom), []byte(f.val), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := migrateNomsMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	// La page en conflit : celle de la cible gagne, celle de la source est de côté,
	// et les DEUX restent lisibles.
	if b, _ := os.ReadFile(filepath.Join(nouveau, "profile.md")); string(b) != "profil d'apres" {
		t.Fatal("la cible a perdu sa page")
	}
	if b, _ := os.ReadFile(filepath.Join(ancien, "profile.md"+suffixeNomsAvant)); string(b) != "profil d'avant" {
		t.Fatal("la page en conflit a été écrasée au lieu d'être mise de côté")
	}
	// La page sans conflit traverse le geste.
	if b, _ := os.ReadFile(filepath.Join(nouveau, "fiche-outil.md")); string(b) != "fiche qui n'existe qu'en ancien" {
		t.Fatal("la page sans conflit n'a pas été déplacée vers le nouveau dossier")
	}
	// L'ancien dossier ne garde QUE la mise de côté : plus aucune page vivante.
	restes, err := os.ReadDir(ancien)
	if err != nil {
		t.Fatalf("lecture de l'ancien dossier après fusion : %v", err)
	}
	for _, e := range restes {
		if !strings.HasSuffix(e.Name(), suffixeNomsAvant) {
			t.Fatalf("une page vivante est restée sous l'ancien nom : %s", e.Name())
		}
	}
	// Et la lecture suit le nouveau nom, fusion ou pas.
	if got := aidrosDir(); got != nouveau {
		t.Fatalf("après fusion, la lecture doit suivre le nouveau nom : obtenu %q", got)
	}
}

// TestAidrosDirAdmetAncienNom : la lecture du dossier du mode accepte les deux
// noms, et l'ancien seulement tant que le nouveau n'existe pas. C'est le filet
// qui empêche un mode Jean de redémarrer la tête vide sur un poste qui n'a pas
// encore basculé — le même piège que dbPath pour la base (store.go:83).
func TestAidrosDirAdmetAncienNom(t *testing.T) {
	testHome(t)
	ancien := filepath.Join(projectsRoot(), jeanDirNomAvant)
	nouveau := filepath.Join(projectsRoot(), aidrosDirName)

	// Rien n'existe : c'est le nouveau qui sera créé.
	if got := aidrosDir(); got != nouveau {
		t.Fatalf("dossier neuf attendu quand rien n'existe, obtenu %q", got)
	}
	// L'ancien existe seul : on LIT chez lui.
	if err := os.MkdirAll(ancien, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := aidrosDir(); got != ancien {
		t.Fatalf("l'ancien nom n'est plus admis à la lecture : obtenu %q", got)
	}
	// Les deux existent : le nouveau gagne.
	if err := os.MkdirAll(nouveau, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := aidrosDir(); got != nouveau {
		t.Fatalf("le nouveau nom ne gagne pas quand les deux existent : obtenu %q", got)
	}
}

// TestAidrosScriptsDirAdmetAncienNom : même contrat pour le dossier de scripts.
func TestAidrosScriptsDirAdmetAncienNom(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	ancien := filepath.Join(home, jeanScriptsNomAvant)
	nouveau := filepath.Join(home, aidrosScriptsNom)
	if got := aidrosScriptsDir(); got != nouveau {
		t.Fatalf("dossier neuf attendu quand rien n'existe, obtenu %q", got)
	}
	if err := os.MkdirAll(ancien, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := aidrosScriptsDir(); got != ancien {
		t.Fatalf("l'ancien nom n'est plus admis : obtenu %q", got)
	}
	if err := os.MkdirAll(nouveau, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := aidrosScriptsDir(); got != nouveau {
		t.Fatalf("le nouveau ne gagne pas : obtenu %q", got)
	}
}

// TestEstDossierModeLesDeuxNoms : le dossier du mode n'est pas un projet, sous
// son nom d'aujourd'hui comme sous celui d'hier. Un poste installé avant la
// campagne a pu l'enregistrer sous « _jean ».
func TestEstDossierModeLesDeuxNoms(t *testing.T) {
	if !estDossierMode(jeanDirNomAvant) {
		t.Fatal("« " + jeanDirNomAvant + " » n'est plus reconnu : un poste installé d'avant verrait la mémoire du mode comme un projet")
	}
	if !estDossierMode(aidrosDirName) {
		t.Fatal("« " + aidrosDirName + " » n'est pas reconnu")
	}
	if estDossierMode("moe-aidros") {
		t.Fatal("un vrai projet est pris pour le dossier du mode")
	}
}

// TestMigrateNomsMarqueNeDetruitRien : contre-épreuve. Sur un home neuf, le
// geste ne invente aucun fichier et ne rend aucune erreur.
func TestMigrateNomsMarqueNeDetruitRien(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	// Un fichier sans rapport, pour vérifier qu'il ressort intact.
	témoin := filepath.Join(home, "devices.json")
	if err := os.WriteFile(témoin, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := migrateNomsMarque()
	if err != nil {
		t.Fatalf("le geste a rendu une erreur sur un home neuf : %v", err)
	}
	if n != 0 {
		t.Fatalf("le geste a déplacé %d chose(s) qu'il ne fallait pas", n)
	}
	if !isFile(témoin) {
		t.Fatal("un fichier sans rapport a disparu")
	}
	if isFile(filepath.Join(home, marqueurNomsMarque)) {
		t.Fatal("le marqueur est resté après un tour propre")
	}
}
