package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

// cluster_cpu_charge_test.go — la charge du processeur, du compteur brut jusqu'à
// l'ecran. Les filets jugent la CHAINE COMPLETE : un releve qui traverse, une vue
// qui le rend, une vue qui se tait quand il n'est pas la.
//
// Le calcul est une fonction pure, jouee ici sur les six cibles. La voie Windows
// (GetSystemTimes) et la voie Linux (/proc/stat) ont la MEME convention — le temps
// noyau comprend l'inactivite — donc un seul calcul les juge, et les deux parseurs
// se jouent separement.

func TestLeCalculDeChargeSuitLaConventionDuNoyau(t *testing.T) {
	cas := []struct {
		titre   string
		pas     *releveTempsSysteme
		attendu *int
	}{
		{"intervalle absent", nil, nil},
		{"aucun temps ecoule", &releveTempsSysteme{Noyau: 0, Utilis: 0}, nil},
		{"compteur remis a zero", &releveTempsSysteme{Inactif: 50, Noyau: 10}, nil},
		{
			// noyau 100 dont 50 d'inactivite, plus 50 d'utilisateur : total 150,
			// occupe 50+50 = 100, soit 67 %.
			"travail et inactivite confondus",
			&releveTempsSysteme{Inactif: 50, Noyau: 100, Utilis: 50},
			intPtr(67),
		},
		{
			"occupe en entier",
			&releveTempsSysteme{Inactif: 0, Noyau: 50, Utilis: 50},
			intPtr(100),
		},
		{
			"inactif en entier",
			&releveTempsSysteme{Inactif: 100, Noyau: 100, Utilis: 0},
			intPtr(0),
		},
		{
			"arondi au point percentile",
			&releveTempsSysteme{Inactif: 995, Noyau: 1000, Utilis: 0},
			intPtr(1),
		},
	}
	for _, c := range cas {
		t.Run(c.titre, func(t *testing.T) {
			got := pourcentageDOccupation(c.pas)
			if c.attendu == nil {
				if got != nil {
					t.Errorf("attendu l'absence, rendu %d", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("attendu %d, rendu l'absence", *c.attendu)
			}
			if *got != *c.attendu {
				t.Errorf("charge = %d, attendu %d", *got, *c.attendu)
			}
			if *got < 0 || *got > 100 {
				t.Errorf("charge = %d, hors de 0..100", *got)
			}
		})
	}
}

// TestLeNomDeLaVoieDeChargeNeSePretePas : le premier battement d'un process n'a
// pas de passe, donc la charge est absente — et le fournisseur NE DOIT PAS citer
// la voie qui mesure. Un nom prete a une mesure absente ferait croire a une
// mesure (la regle des cartes, mesuree le 10/12).
func TestLeNomDeLaVoieDeChargeNeSePretePas(t *testing.T) {
	base := CPUResource{Fournisseur: fournisseurProcesseurRegistre + "+" + fournisseurProcesseurRuntime}

	absente := avecSaCharge(base, nil, voieDuReleveDeCharge())
	if absente.ChargePct != nil {
		t.Errorf("la charge absente ressort %d : une absence ne se decore pas en valeur", *absente.ChargePct)
	}
	if strings.Contains(absente.Fournisseur, voieDuReleveDeCharge()) {
		t.Errorf("la voie de charge est citee sans mesure : %q", absente.Fournisseur)
	}
	if absente.Fournisseur != base.Fournisseur {
		t.Errorf("le fournisseur a change sans mesure : %q, attendu %q", absente.Fournisseur, base.Fournisseur)
	}

	rendue := avecSaCharge(base, intPtr(37), voieDuReleveDeCharge())
	if rendue.ChargePct == nil || *rendue.ChargePct != 37 {
		t.Errorf("la charge lue ne ressort pas : %v", rendue.ChargePct)
	}
	if !strings.Contains(rendue.Fournisseur, voieDuReleveDeCharge()) {
		t.Errorf("la mesure rendue ne nomme pas sa voie : %q", rendue.Fournisseur)
	}
	if rendue.Fournisseur != base.Fournisseur+"+"+voieDuReleveDeCharge() {
		t.Errorf("le fournisseur ne soude pas les voies dans l'ordre : %q", rendue.Fournisseur)
	}

	sansNom := avecSaCharge(base, intPtr(37), "")
	if sansNom.ChargePct != nil {
		t.Errorf("une voie sans nom rend une charge %d : rien ne peut la nommer", *sansNom.ChargePct)
	}
	if sansNom.Fournisseur != base.Fournisseur {
		t.Errorf("une voie sans nom a soude : %q", sansNom.Fournisseur)
	}
	if base.ChargePct != nil {
		t.Errorf("la source a ete modifiee par la copie : charge %d", *base.ChargePct)
	}
}

// TestLaVueRendLaChargeEtSeTaitSansElle : la lecon du 10/12 jouee a l'endroit —
// une valeur lue doit sortir, et un champ absent ne doit PAS sortir a zero. La
// route se juge sur ses octets, pas sur la table Go (la regle du 1/11).
func TestLaVueRendLaChargeEtSeTaitSansElle(t *testing.T) {
	avec := carteDuCPU(&CPUResource{
		SchemaVersion: 1, NodeID: "poste", Fournisseur: fournisseurProcesseurProcStat,
		Nom: "EPYC", JeuInstructions: "x86-64", CoeursLogiques: 8, ChargePct: intPtr(41),
	})
	if n, ok := entierDeLaCle(avec, "charge_pct"); !ok || n != 41 {
		t.Errorf("charge_pct = %v, attendu 41 : la valeur lue ne sort pas a la vue", avec["charge_pct"])
	}

	sans := carteDuCPU(&CPUResource{
		SchemaVersion: 1, NodeID: "poste", Fournisseur: fournisseurProcesseurRegistre,
		Nom: "Ryzen", JeuInstructions: "AMD64", CoeursLogiques: 16,
	})
	if n, presente := sans["charge_pct"]; presente {
		t.Errorf("charge_pct rendu %v pour un processeur non mesure : l'absence doit rester absence", n)
	}

	brut, e := json.Marshal(sans)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(brut), "charge_pct") {
		t.Errorf("la route rend la cle malgre l'absence : %s", string(brut))
	}
	if !strings.Contains(string(mustMarshal(t, avec)), "charge_pct") {
		t.Errorf("la route ne rend pas la cle d'une charge mesuree")
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
