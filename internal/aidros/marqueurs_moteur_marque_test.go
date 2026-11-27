package aidros

// marqueurs_moteur_marque_test.go — les marqueurs d'installation du moteur se lisent sous
// les deux noms.
//
// POURQUOI CE FILET, et pourquoi il est JouÉ et pas lu dans le source. Un marqueur d'état
// renommé sans admettre l'ancien ne provoque AUCUNE panne visible :
//   .aidros-engine absent là où .ajean-engine existe   -> le moteur posé ressort « pas
//                              installé » : re-téléchargement à chaque lancement, silencieux.
//   .aidros-patch-applied absent là où .ajean-patch-applied existe
//                              -> le patch remote-drop est REJOUÉ sur un arbre qui l'a déjà,
//                              et git apply y échoue avec une erreur qui accuse les SOURCES.
// Les deux cas tournent au vert sans un test : rien ne rougit, rien ne ralentit assez pour
// qu'un humain le nomme. C'est le lot où un fichier lu sous un seul nom coûte le plus cher.

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMarqueurDejaLaAdmetLesDeuxNoms : la garde, jouée sur de vrais fichiers. Les quatre
// cas, y compris « aucun des deux » — sans lui, une garde qui renvoie toujours true serait
// verte, et elle ferait CROIRE le patch appliqué sans jamais l'appliquer.
func TestMarqueurDejaLaAdmetLesDeuxNoms(t *testing.T) {
	dir := t.TempDir()
	neuve := filepath.Join(dir, marqueurTestNeuf)
	avant := filepath.Join(dir, marqueurTestAvant)

	// 1. Aucun des deux : pas là.
	if marqueurDejaLa(neuve, avant) {
		t.Error("les deux marqueurs sont absents et la garde dit « déjà là » : le patch ne serait jamais appliqué")
	}

	// 2. SEUL L'ANCIEN, le cas d'un poste d'avant. C'est LUI que le renommage cassait.
	if err := os.WriteFile(avant, []byte("1"), 0o644); err != nil {
		t.Fatalf("écriture de l'ancien marqueur : %v", err)
	}
	if !marqueurDejaLa(neuve, avant) {
		t.Errorf("%s existe et la garde le refuse : le patch serait REJOUÉ sur un arbre qui l'a déjà", avant)
	}

	// 3. SEUL LE NEUF, le cas d'aujourd'hui.
	os.Remove(avant)
	if err := os.WriteFile(neuve, []byte("1"), 0o644); err != nil {
		t.Fatalf("écriture du nouveau marqueur : %v", err)
	}
	if !marqueurDejaLa(neuve, avant) {
		t.Errorf("%s existe et la garde le refuse", neuve)
	}

	// 4. LES DEUX : là aussi la garde dit « déjà là », et c'est tout ce qu'on demande.
	if err := os.WriteFile(avant, []byte("1"), 0o644); err != nil {
		t.Fatalf("écriture de l'ancien marqueur : %v", err)
	}
	if !marqueurDejaLa(neuve, avant) {
		t.Error("les deux existent et la garde dit « pas là »")
	}
}

const (
	marqueurTestNeuf  = ".aidros-témoin-test"
	marqueurTestAvant = ".ajean-témoin-test"
)

// TestMarqueurMoteurInstalleSousLesDeuxNoms : moeEngineMarker, joué. Il est ÉCRIT par
// l'installeur et LU par moeEngineInstalled, qui décide si le moteur posé est « déjà le
// bon ». Le marqueur est lu par trois plateformes (backend_moe_windows.go:111,
// backend_moe_linux.go:22, backend_moe_other.go) et par trois tests existants : un seul
// nom lu ferait ressortir un moteur posé comme absent.
//
// ⚠ Le marqueur est posé sous moeEngineDir(), qui est SPÉCIFIQUE À LA PLATEFORME. Le test
// passe donc par la fonction, jamais par un chemin en dur — un chemin en dur dans un test
// d'un fichier partagé mentirait sur les deux autres plateformes (la leçon des messages de
// test qui citaient memory/_jean en dur).
func TestMarqueurMoteurInstalleSousLesDeuxNoms(t *testing.T) {
	t.Setenv("AJEAN_HOME", t.TempDir())
	if err := os.MkdirAll(moeEngineDir(), 0o755); err != nil {
		t.Fatalf("mkdir %s : %v", moeEngineDir(), err)
	}

	neuve := filepath.Join(moeEngineDir(), moteurInstalleMarqueur)
	avant := filepath.Join(moeEngineDir(), moteurInstalleMarqueurAvant)

	// 1. RIEN sur le disque : la fonction rend le NEUF, pour que l'installeur y écrive.
	if got := moeEngineMarker(); got != neuve {
		t.Errorf("moteur non installé : moeEngineMarker rend %q, veut %q — l'installeur écrirait ailleurs que là qu'on relit", got, neuve)
	}

	// 2. SEUL L'ANCIEN : un poste d'avant. C'est le cas qui coûte un re-téléchargement.
	if err := os.WriteFile(avant, []byte(moeEngineAssetName()+"\n"), 0o644); err != nil {
		t.Fatalf("écriture de l'ancien marqueur : %v", err)
	}
	if got := moeEngineMarker(); got != avant {
		t.Errorf("poste d'avant : moeEngineMarker rend %q, veut %q — le moteur posé ressortirait « pas installé »", got, avant)
	}
	if lu := moeEngineInstalled(); lu != moeEngineAssetName() {
		t.Errorf("poste d'avant : moeEngineInstalled rend %q, veut %q", lu, moeEngineAssetName())
	}

	// 3. LES DEUX : le NEUF GAGNE, la règle du dépôt (dbPath, aidrosDir, dbPath des
	//    presets). L'ancien ne doit jamais passer devant, sinon un poste qui a basculé
	//    relirait un marqueur périmé.
	if err := os.WriteFile(neuve, []byte("le-neuf\n"), 0o644); err != nil {
		t.Fatalf("écriture du nouveau marqueur : %v", err)
	}
	if got := moeEngineMarker(); got != neuve {
		t.Errorf("les deux marqueurs existent : moeEngineMarker rend %q, veut %q — le neuf doit gagner", got, neuve)
	}
	if lu := moeEngineInstalled(); lu != "le-neuf" {
		t.Errorf("le neuf doit gagner à la lecture aussi : rendu %q", lu)
	}

	// 4. Les deux noms sont BIEN distincts. Un renomage qui aurait écrit le même nom des
	//    deux côtés rendrait la garde verte sans admettre quoi que ce soit.
	if moteurInstalleMarqueur == moteurInstalleMarqueurAvant {
		t.Errorf("marqueur neuf == marqueur d'avant (%q) : la paire ne prouve rien", moteurInstalleMarqueur)
	}
	if moteurInstalleMarqueur != ".aidros-engine" || moteurInstalleMarqueurAvant != ".ajean-engine" {
		t.Errorf("paire figée d'hier : %q / %q", moteurInstalleMarqueur, moteurInstalleMarqueurAvant)
	}
	if patchAppliqueMarqueur != ".aidros-patch-applied" || patchAppliqueMarqueurAvant != ".ajean-patch-applied" {
		t.Errorf("paire figée d'hier : %q / %q", patchAppliqueMarqueur, patchAppliqueMarqueurAvant)
	}
}
