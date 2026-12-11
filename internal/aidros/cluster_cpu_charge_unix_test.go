//go:build unix

package aidros

import (
	"os"
	"strings"
	"testing"
)

// cluster_cpu_charge_unix_test.go — le parseur de /proc/stat, juge sur ses seuls
// chiffres. La CONVENTION est le lieu du risque : le noyau Linux rend « idle »
// SEPARÉMENT, GetSystemTimes rend l'inactivité DÉJÀ COMPRIS dans le noyau. Les
// deux voies doivent arriver au même calcul, donc le parseur ajoute lui-même
// idle+iowait au champ Noyau. Oublier cet ajout gonflerait l'occupation de tout
// ce que la voie Linux rend.

func TestLesCompteursDeLigneStatSuiventLaConventionCommune(t *testing.T) {
	ligne := "cpu  1000 200 500 4000 300 20 30 40 0 0"
	pas, ok := compteursDeLigneStat(ligne)
	if !ok {
		t.Fatal("une ligne complete de /proc/stat n'est pas comprise")
	}
	if pas.Inactif != 4300 {
		t.Errorf("inactif = %d, attendu 4300 (idle 4000 + iowait 300)", pas.Inactif)
	}
	// Le noyau COMPREND l'inactivite : 500+20+30+40+4000+300.
	if pas.Noyau != 4890 {
		t.Errorf("noyau = %d, attendu 4890 : l'inactivite doit entrer ici, comme sous Windows", pas.Noyau)
	}
	if pas.Utilis != 1200 {
		t.Errorf("utilis = %d, attendu 1200 (user 1000 + nice 200)", pas.Utilis)
	}

	// Le calcul commun rendu sur CET intervalle : occupe = (4890-4300)+1200 = 1790,
	// total = 4890+1200 = 6090, soit 29 %.
	pct := pourcentageDOccupation(&pas)
	if pct == nil {
		t.Fatal("un intervalle complet rend l'absence")
	}
	if *pct != 29 {
		t.Errorf("charge = %d, attendu 29", *pct)
	}
}

func TestLesCompteursDeLigneStatRejettentCeIlsNeComprennentPas(t *testing.T) {
	for _, ligne := range []string{
		"",
		"cpu",
		"cpu  1 2 3",
		"cpu  1 2 3 4 5 6 7",
		"cpu  un deux trois quatre cinq six sept huit neuf",
	} {
		if _, ok := compteursDeLigneStat(ligne); ok {
			t.Errorf("une ligne incomplete ou non numerotee est acceptee : %q", ligne)
		}
	}

	// Le seuil, nomme : les HUIT premiers compteurs. Une ligne qui en porte
	// davantage (guest, guest_nice) reste comprise, une ligne qui en porte sept
	// ne l'est pas — elle rendrait un total faux, donc une charge fausse.
	if _, ok := compteursDeLigneStat("cpu  1 2 3 4 5 6 7 8 9 0"); !ok {
		t.Errorf("une ligne a huit compteurs plus guest est rejetee")
	}
	if _, ok := compteursDeLigneStat("cpu  1 2 3 4 5 6 7 8"); !ok {
		t.Errorf("une ligne a exactement huit compteurs est rejetee")
	}
}

func TestLaPremiereLigneStatNePrendPasUnCoeurPourLaMachine(t *testing.T) {
	fausse := t.TempDir() + "/stat"
	if e := os.WriteFile(fausse, []byte("cpu0 10 0 10 100\ncpu1 20 0 20 100\ncpu 30 0 30 300\n"), 0o600); e != nil {
		t.Fatal(e)
	}

	ligne, ok := premiereLigneDe(fausse, "cpu ")
	if !ok {
		t.Fatal("la ligne « cpu » n'est pas trouvee")
	}
	if !strings.HasPrefix(ligne, "cpu 30") {
		t.Errorf("la ligne rendue est %q : le prefixe avec l'espace doit ecarter cpu0, cpu1", ligne)
	}
	if _, ok := premiereLigneDe(fausse, "cpu9 "); ok {
		t.Errorf("une cle absente rend une ligne")
	}
	if _, ok := premiereLigneDe(fausse+"-absent", "cpu "); ok {
		t.Errorf("un fichier absent rend une ligne")
	}
}
