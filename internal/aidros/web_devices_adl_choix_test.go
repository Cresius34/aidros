package aidros

import "testing"

func amdPresent(index int32) candidatAdl {
	return candidatAdl{index: index, vendeurAMD: true, present: true, existe: true}
}

// TestLaPuceMorteNeRafflePasLeChoix : ADL énumère une entrée par sortie
// d'affichage, et une entrée peut rester « existante » sans être « présente »
// (mesuré le 16/12 sur le poste de référence : index 0 « AMD
// Radeon(TM) Graphics » avec Exist=1, Present=0 ; index 5 « Radeon AI PRO
// R9700 » avec les deux à 1). La requête de capteurs posée sur l'entrée non
// présente rend une erreur, et le lecteur de température rend alors une absence
// que la vue sert en 0. La carte présente doit être choisie même quand elle
// vient après dans l'énumération.
func TestLaPuceMorteNeRafflePasLeChoix(t *testing.T) {
	morte := candidatAdl{index: 0, vendeurAMD: true, present: false, existe: true}
	vivante := amdPresent(5)

	index, choisi := choixDeLAdaptateurAMD([]candidatAdl{morte, vivante})
	if !choisi {
		t.Fatal("aucun adaptateur choisi : la carte présente a été écartée")
	}
	if index != 5 {
		t.Errorf("adaptateur choisi = %d, attendu 5 : la carte présente mais venue après a perdu la température de la carte de calcul", index)
	}
}

// TestUneEntreeRejeteeNeFaitPasEcarterLaCarte : une entrée qui n'existe pas
// n'est pas une carte, une entrée d'un autre vendeur n'est pas une carte AMD.
// Ni l'une ni l'autre ne doit être retenue, ni faire écarter la carte AMD qui
// vient après elles.
func TestUneEntreeRejeteeNeFaitPasEcarterLaCarte(t *testing.T) {
	absente := candidatAdl{index: 0, vendeurAMD: true, present: true, existe: false}
	autreVendeur := candidatAdl{index: 1, vendeurAMD: false, present: true, existe: true}

	index, choisi := choixDeLAdaptateurAMD([]candidatAdl{absente, autreVendeur, amdPresent(2)})
	if !choisi {
		t.Fatal("aucun adaptateur choisi : une entrée rejetée a écarté la carte AMD")
	}
	if index != 2 {
		t.Errorf("adaptateur choisi = %d, attendu 2", index)
	}

	if _, choisi := choixDeLAdaptateurAMD([]candidatAdl{absente, autreVendeur}); choisi {
		t.Error("une entrée non existante ou d'un autre vendeur a été retenue comme carte AMD")
	}
	if _, choisi := choixDeLAdaptateurAMD(nil); choisi {
		t.Error("une énumération vide rend un adaptateur")
	}
}

// TestLeRepliSurLaSeulePuceExistanteSurvit : avant ce correctif, la première
// entrée existante était choisie sans regarder la présence. Une énumération qui
// ne déclare aucune entrée présente ne doit donc pas rester sans choix : le
// correctif retirerait sa seule chance de lecture à une machine qui n'a que
// cela. Le repli garde l'entrée existante au plus bas index, comme avant.
func TestLeRepliSurLaSeulePuceExistanteSurvit(t *testing.T) {
	seule := candidatAdl{index: 0, vendeurAMD: true, present: false, existe: true}

	index, choisi := choixDeLAdaptateurAMD([]candidatAdl{seule})
	if !choisi || index != 0 {
		t.Errorf("choix = %d, %v ; attendu 0, true : le repli sur la seule entrée existante a disparu", index, choisi)
	}

	deuxSansPresence := []candidatAdl{
		candidatAdl{index: 0, vendeurAMD: true, present: false, existe: true},
		candidatAdl{index: 1, vendeurAMD: true, present: false, existe: true},
	}
	if index, _ := choixDeLAdaptateurAMD(deuxSansPresence); index != 0 {
		t.Errorf("repli = %d, attendu 0 : le repli doit rester l'entrée existante au plus bas index, comme avant", index)
	}
}
