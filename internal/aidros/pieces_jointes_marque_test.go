package aidros

// Filets de la tranche « pieces jointes » de la campagne de renommage (26/11).
//
// NOMS EN ASCII PUR, sans accent : un -run joue dans un .bat, et cmd.exe lit ce
// fichier dans la page de codes de la console — « tlocal n'est pas reconnu »,
// mesuré le 21/11. Un filet qu'on ne peut pas selectionner tout seul n'est pas
// un filet, c'est une ligne de la suite.
//
// CE QUE CES FILETS NE POUVAIENT PAS ETRE : un test direct d'aidrosWorkspace().
// Il depend de agentWorkspace(), qui est sous sync.Once (chat_workspace.go:25) :
// resolu par un test lance avant lui, il NE BOUGE PLUS, meme si t.Setenv pose
// AJEAN_HOME ou AJEAN_WORKSPACE ensuite. Un filet « il retrouve l'ancien nom »
// aurait donc dependu de l'ORDRE des tests — vert seul, rouge en suite, ou
// l'inverse. Il est remplace par deux choses testables dans n'importe quel
// ordre : le prefixe (fonction pure) et la liste de migration (parent resolu a
// l'appel). L'isolement du mode, lui, est deja joue par TestAidrosSpaceIsolation.

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fixtureWorkspace : le workspace des PROJETS posé là où le test le veut, et
// surtout RESOLU DE NOUVEAU. agentWorkspace() est sous sync.Once
// (chat_workspace.go:25) : posé par un test lancé avant celui-ci, il ne bouge
// plus, et t.Setenv arrive trop tard. Sans ce reset, les deux filets du dossier
// de travail dépendraient de l'ORDRE des tests — vert lancé seul, rouge en
// suite (ou l'inverse) : la leçon du 21/11 sur le garde-fou du préambule, et
// celle du 26/11 sur la fixture appelée deux fois.
//
// workspacePath est rendu à sa valeur d'avant au nettoyage : un filet qui fige
// le workspace pour toute la suite après lui est un filet qui casse ses
// voisins par un effet qu'il ne nomme pas.
func fixtureWorkspace(t *testing.T, chemin string) {
	t.Helper()
	avant := workspacePath
	workspaceOnce = sync.Once{}
	workspacePath = ""
	t.Setenv(workspaceEnv, chemin)
	t.Cleanup(func() {
		workspaceOnce = sync.Once{}
		workspacePath = avant
	})
}

// TestSousPrefixeDossierMode : la lecture du prefixe admet les deux noms, et
// n'invente pas le reste. Sans le nom d'hier, une piece jointe ecrite avant la
// bascule n'est plus reconnue comme appartenant au mode : elle part dans les
// depots d'uploads, la ou le mode ne la regarde pas.
func TestSousPrefixeDossierMode(t *testing.T) {
	t.Helper()
	cas := []struct {
		entre   string
		attendu string
		estMode bool
	}{
		{"aidros-workspace/docs/note.md", "docs/note.md", true},
		{"jean-workspace/docs/note.md", "docs/note.md", true}, // le nom d'hier
		{"uploads/photo.jpg", "uploads/photo.jpg", false},
		{"docs/note.md", "docs/note.md", false},
		{"aidros-workspace/", "", true},
		{"jean-workspace", "jean-workspace", false}, // pas de barre : pas le prefixe
	}
	for _, c := range cas {
		got, ok := sousPrefixeDossierMode(c.entre)
		if ok != c.estMode {
			t.Errorf("%q : estMode = %v, attendu %v", c.entre, ok, c.estMode)
		}
		if got != c.attendu {
			t.Errorf("%q : rendu %q, attendu %q", c.entre, got, c.attendu)
		}
	}
	// Le nom d'aujourd'hui est celui que le code ECIT ; verifie ici pour que la
	// paire reste lisible a cote de la liste des cas.
	if aidrosWSPrefix != "aidros-workspace/" || jeanWSPrefixAvant != "jean-workspace/" {
		t.Fatalf("paire du prefixe : %q / %q", aidrosWSPrefix, jeanWSPrefixAvant)
	}
}

// TestPieceJointeRelitAncienPrefixe : un attachInfo relu de la base (json:"path",
// evenement user du journal) porte le nom d'hier. Il doit etre reconnu comme une
// piece jointe DU MODE, et annonce au modele sans le prefixe : sinon le modele
// irait lire « jean-workspace/docs/x.md » dans un dossier qui s'appelle
// aidros-workspace, et repondrait « fichier introuvable » a une piece jointe
// bien presente.
func TestPieceJointeRelitAncienPrefixe(t *testing.T) {
	avant := attachInfo{Name: "note.md", Path: "jean-workspace/docs/note.md", Size: 3}
	if !avant.duDossierMode() {
		t.Fatal("une piece jointe d'avant la bascule n'est pas reconnue comme etant du mode")
	}
	if got := avant.modelPath(); got != "docs/note.md" {
		t.Fatalf("annonce au modele : %q, attendu %q", got, "docs/note.md")
	}
	neuf := attachInfo{Name: "note.md", Path: "aidros-workspace/docs/note.md", Size: 3}
	if !neuf.duDossierMode() {
		t.Fatal("la piece jointe d'aujourd'hui n'est pas reconnue")
	}
	if got := neuf.modelPath(); got != avant.modelPath() {
		t.Fatalf("les deux noms ne rendent pas le meme chemin au modele : %q / %q", neuf.modelPath(), avant.modelPath())
	}
	// Une piece jointe des uploads n'est pas du mode, et lui reste annoncee
	// telle quelle : « uploads/x.jpg » est le chemin que le modele recoit.
	depot := attachInfo{Name: "x.jpg", Path: "uploads/x.jpg", Size: 3}
	if depot.duDossierMode() {
		t.Fatal("un depot d'uploads est pris pour une piece jointe du mode")
	}
	if got := depot.modelPath(); got != "uploads/x.jpg" {
		t.Fatalf("depot modifie : %q", got)
	}
}

// TestMigrateNomsDossierTravailMode : le dossier de travail du mode se renomme
// au lancement, avec ses pieces jointes a l'interieur.
func TestMigrateNomsDossierTravailMode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	fixtureWorkspace(t, filepath.Join(home, "workspace"))

	ancien := filepath.Join(home, jeanWSNomAvant)
	if err := os.MkdirAll(filepath.Join(ancien, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	jointe := filepath.Join(ancien, "docs", "note.md")
	if err := os.WriteFile(jointe, []byte("la piece jointe"), 0o600); err != nil {
		t.Fatal(err)
	}

	n, err := migrateNomsMarque()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	if n == 0 {
		t.Fatal("rien n'a ete renomme alors que « " + jeanWSNomAvant + " » est en place")
	}
	neuf := filepath.Join(home, aidrosWSNom, "docs", "note.md")
	if !isFile(neuf) {
		t.Fatalf("la piece jointe n'a pas suivi le dossier : %s absent", neuf)
	}
	if isDir(ancien) {
		t.Fatalf("l'ancien nom du dossier est reste en place : %s", ancien)
	}
	// L'ECRITURE rend le nom d'aujourd'hui : le prefixe que le serveur renvoie a
	// l'interface est celui que le JS fabrique.
	if aidrosWSPrefix == jeanWSPrefixAvant {
		t.Fatal("les deux prefixes sont identiques, la migration ne peut rien faire")
	}
}

// TestPieceJointePariteAvecLeJS : le Go et le JS nomment le MEME dossier.
//
// Pourquoi lire les fichiers et ne pas se contenter des filets Go : le préfixe
// vit dans les DEUX langues, et rien ne les relie à la compilation. Le JS écrit
// « aidros-workspace/ » en DUR (jfWS, fileLinkPath) ; le Go le dérive
// (aidrosWSNom + "/"). Un seul des deux qui bouge ne fait rougit aucun
// compilateur, aucun test Go : les pièces jointes deviennent muettes sur le
// poste, sans une ligne d'erreur. C'est le patron des filets qui lisent le
// source par son nom (i18n_pont_test.go, logo_marque_test.go, url_ouverture_test.go).
func TestPieceJointePariteAvecLeJS(t *testing.T) {
	fichiers := []string{"ui/src/js/23-aidros-files.js", "ui/src/js/14-attach.js"}
	for _, nom := range fichiers {
		b, err := os.ReadFile(nom)
		if err != nil {
			t.Fatalf("%s : %v", nom, err)
		}
		brut := string(b)
		// Le nom d'aujourd'hui est présent, sous la forme que le Go écrit.
		if !strings.Contains(brut, aidrosWSPrefix) {
			t.Errorf("%s ne fabrique plus le préfixe %q : le serveur ne reconnaîtra plus la pièce jointe", nom, aidrosWSPrefix)
		}
		// Le nom d'hier n'y sert QU'À LIRE (le motif du JS), jamais à écrire.
		for _, ligne := range strings.Split(brut, "\n") {
			ligne = strings.TrimSpace(ligne)
			if ligne == "" || strings.HasPrefix(ligne, "//") {
				continue
			}
			if !strings.Contains(ligne, jeanWSPrefixAvant) {
				continue
			}
			// Autorisé : le motif qui RECONNAÎT l'ancien (jean- dans une regex).
			// Interdit : une chaîne envoyée au serveur sous l'ancien nom.
			if strings.Contains(ligne, "'"+jeanWSPrefixAvant) || strings.Contains(ligne, "\""+jeanWSPrefixAvant) {
				t.Errorf("%s ENVOIE encore l'ancien préfixe au serveur : %s", nom, ligne)
			}
		}
	}
}

// TestMigrateNomsHorsHomeNeToucheRien : le dossier du mode est voisin du
// workspace des projets, qui peut tomber hors du home (repli %TEMP%, repli
// dossier courant). Alors la migration ne le pose PAS : c'est le garde qui
// empeche « go test » d'aller renommer le dossier de travail REEL de la machine,
// sync.Once ayant pu le resoudre avant qu'AJEAN_HOME soit isole.
func TestMigrateNomsHorsHomeNeToucheRien(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)
	// Le workspace des projets tombe dans un AUTRE bac a sable, hors du home.
	ailleurs := t.TempDir()
	fixtureWorkspace(t, filepath.Join(ailleurs, "ws"))

	// Un « jean-workspace » sous le home : hors du parent reel, donc laisse en
	// place. Le renommer la serait le chercher ou il n'est pas.
	faux := filepath.Join(home, jeanWSNomAvant)
	if err := os.MkdirAll(filepath.Join(faux, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateNomsMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	if !isDir(faux) {
		t.Fatalf("le dossier a ete deplace hors de son vrai parent : %s", faux)
	}
}
