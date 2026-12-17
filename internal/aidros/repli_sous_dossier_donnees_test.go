//go:build windows

package aidros

// repli_sous_dossier_donnees_test.go — le poste dont les données sont sous
// <ProgramData>\Aidros\data est reconnu par le poseur, sans que personne ait
// déplacé un octet.
//
// Ce que ce filet protège est la RECONNAISSANCE PAR LE CONTENU, pas la présence
// d'un dossier. Sur le poste mesuré le 17/12/2026, <Aidros> ET <Aidros>\data
// existent TOUS LES DEUX : admettre le second « en second » n'aurait rien
// réparé, puisque le premier existe et gagnait. C'est donc la base qui parle —
// le même marqueur que dbPath() (store.go:83), sous son nom d'aujourd'hui ou
// sous celui d'hier.
//
// La voie est celle de sa voisine TestRepliNeCreePasUnFauxVide : un dossier
// vide ne gagne pas pendant qu'un autre est plein. Ici le plein est un étage
// plus bas, ce qui est nouveau depuis que le build portable pose la même
// arborescence à côté de son exécutable (parallelHome).
//
// Chaque cas commence par vider les DEUX variables d'environnement du home :
// AidrosHome() les lit avant le défaut (run.go:333-343), donc un résidu du
// shell qui joue ferait passer un test sans regarder le code.

import (
	"os"
	"path/filepath"
	"testing"
)

// homeSansVariable : %ProgramData% feint, et ni $AIDROS_HOME ni $AJEAN_HOME.
// C'est le seul état où defaultAidrosHome() est réellement consulté.
func homeSansVariable(t *testing.T, noms ...string) string {
	t.Helper()
	racine := racineFeinte(t, noms...)
	t.Setenv(aidrosHomeEnv, "")
	t.Setenv(ajeanHomeAvant, "")
	return racine
}

// ecritUnMarqueur pose un fichier dans un dossier. La base seule suffit à dire
// « ici vivent les données » ; un dossier vide ne prouverait rien, c'est
// exactement le faux vide que la série Gyro a laissé passer (17/11).
func ecritUnMarqueur(t *testing.T, dossier, nom string) {
	t.Helper()
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		t.Fatalf("créer %s : %v", dossier, err)
	}
	if err := os.WriteFile(filepath.Join(dossier, nom), []byte("x"), 0o600); err != nil {
		t.Fatalf("poser %s : %v", nom, err)
	}
}

// TestRepliReconnaitLeSousDossierDonnees : LE cas mesuré du poste. <Aidros>
// existe, posé vide par le poseur ; <Aidros>\data porte la base.
func TestRepliReconnaitLeSousDossierDonnees(t *testing.T) {
	racine := homeSansVariable(t, "Aidros")
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros", sousDossierDonnees), nomBase)

	if got, voulu := defaultAidrosHome(), filepath.Join(racine, "Aidros", sousDossierDonnees); got != voulu {
		t.Fatalf("obtenu %q, voulu %q : le poste dont les données sont sous data serait lu sur un Aidros vide", got, voulu)
	}
}

// TestRepliLaRacineQuiPorteLaBaseGagne : un poste réellement installé par le
// poseur a sa base à la racine. Le sous-dossier peut exister (un portable y a
// été lancé une fois) : il ne doit PAS déplacer le home.
func TestRepliLaRacineQuiPorteLaBaseGagne(t *testing.T) {
	racine := homeSansVariable(t, "Aidros")
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros"), nomBase)
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros", sousDossierDonnees), nomBase)

	if got, voulu := defaultAidrosHome(), filepath.Join(racine, "Aidros"); got != voulu {
		t.Fatalf("obtenu %q, voulu %q : la racine qui porte sa propre base est dépassée par son sous-dossier", got, voulu)
	}
}

// TestRepliSousDossierSansBaseNeDeplaceRien : la contre-épreuve du premier cas.
// Les deux dossiers existent, aucun ne porte la base : personne ne saute sur le
// sous-dossier, et le home reste la racine que le poseur va créer.
func TestRepliSousDossierSansBaseNeDeplaceRien(t *testing.T) {
	racine := homeSansVariable(t, filepath.Join("Aidros", sousDossierDonnees))
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros"), "notes-sans-rapport.txt")

	got := defaultAidrosHome()
	if voulu := filepath.Join(racine, "Aidros"); got != voulu {
		t.Fatalf("obtenu %q, voulu %q : un sous-dossier sans base ne désigne pas les données", got, voulu)
	}
}

// TestRepliBaseSousSonNomDAvant : le portable d'avant a pu laisser la base sous
// le nom d'hier. Le marqueur se lit sous les deux noms, comme dbPath().
func TestRepliBaseSousSonNomDAvant(t *testing.T) {
	racine := homeSansVariable(t, "Aidros")
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros", sousDossierDonnees), nomBaseAvant)

	if got, voulu := defaultAidrosHome(), filepath.Join(racine, "Aidros", sousDossierDonnees); got != voulu {
		t.Fatalf("obtenu %q, voulu %q : la base d'hier ne marque pas les données", got, voulu)
	}
}

// TestLeBinSuitLaRacineReconnue : la conséquence visée par la demande. Le
// raccourci du bureau est posé sur binDir(), donc sur AidrosHome() : tant que le
// home s'arrête à un Aidros vide, le raccourci vise un bin inexistant. Mesuré le
// 17/12/2026 sur le poste : « Aidros.lnk » ciblait
// C:\ProgramData\Aidros\bin\aidros.exe, Test-Path = False.
func TestLeBinSuitLaRacineReconnue(t *testing.T) {
	racine := homeSansVariable(t, "Aidros")
	ecritUnMarqueur(t, filepath.Join(racine, "Aidros", sousDossierDonnees), nomBase)

	if got, voulu := binDir(), filepath.Join(racine, "Aidros", sousDossierDonnees, "bin"); got != voulu {
		t.Fatalf("binDir() = %q, voulu %q : le raccourci suivrait une racine sans données", got, voulu)
	}
}

// TestLePortablePoseCeQueLePoseurReconnait : la paire des deux voies, tenue par
// la constante. parallelHome est ce que le portable écrit dans $AJEAN_HOME ; si
// son sous-dossier changeait de nom sans le dire au poseur, la reconnaissance
// manquerait la racine que le portable vient de créer.
func TestLePortablePoseCeQueLePoseurReconnait(t *testing.T) {
	racine := homeSansVariable(t, "Aidros")
	exe := filepath.Join(racine, "Aidros", "aidros.exe")

	if got, voulu := parallelHome(exe), filepath.Join(racine, "Aidros", sousDossierDonnees); got != voulu {
		t.Fatalf("parallelHome = %q, voulu %q : le portable ne pose plus la racine que le poseur sait reconnaître", got, voulu)
	}

	// Le portable garnit cette racine de sa base : le poseur doit la désigner.
	ecritUnMarqueur(t, parallelHome(exe), nomBase)
	if got := defaultAidrosHome(); got != parallelHome(exe) {
		t.Fatalf("le poseur ne retrouve pas la racine du portable : obtenu %q, voulu %q", got, parallelHome(exe))
	}
}
