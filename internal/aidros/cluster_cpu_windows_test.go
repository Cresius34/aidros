//go:build windows

package aidros

import (
	"runtime"
	"testing"
)

// cluster_cpu_windows_test.go — la voie WINDOWS du relevé du processeur, jugée
// sur CETTE machine. Le test de table (cluster_cpu_test.go) joue cpuFabricue avec
// une valeur d'entrée qu'il a lui-même écrite : il prouve le tri, pas la lecture.
// Le filet vivant de la vue, lui, traite l'absence comme licite — ce qu'elle est
// sur une machine où l'API refuse. Ces deux filets laissaient donc un trou : la
// contre-epreuve qui casse le comptage des coeurs physiques (relation == 1) ne
// faisait rougir personne, et le meme trou laissait passer une GetSystemTimes qui
// ne repondrait plus. Ici la voie doit repondre : GetLogicalProcessorInformationEx
// et GetSystemTimes sont documentees depuis Windows 7, un refus est une
// degradation reelle, pas un etat ordinaire.

func TestLesCoeursPhysiquesDeCetteMachineSontComptes(t *testing.T) {
	lu := lisProcesseurDuSysteme()
	if lu.Nom == "" {
		t.Fatal("le registre hardware ne rend pas de nom sur cette machine")
	}
	if lu.CoeursPhysiquesLus <= 0 {
		t.Fatalf("GetLogicalProcessorInformationEx compte %d coeurs physiques : la voie est atteignable et ne rend rien", lu.CoeursPhysiquesLus)
	}
	if lu.CoeursPhysiquesLus > runtime.NumCPU() {
		t.Errorf("%d coeurs physiques pour %d logiques", lu.CoeursPhysiquesLus, runtime.NumCPU())
	}
	t.Logf("coeurs physiques comptes par la voie Windows sur cette machine : %d (logiques %d)",
		lu.CoeursPhysiquesLus, runtime.NumCPU())
}
