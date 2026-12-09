package aidros

import (
	"strings"
	"testing"
)

func noeuudAvecVRAM(id string, vramLibres []*int, latence *int) NodeHeartbeat {
	return NodeHeartbeat{
		SchemaVersion: schemaVersion,
		NodeID:        id,
		Sante:         santeAgentVivant,
		Gpu:           gpuDeTest(vramLibres),
		LatenceMs:     latence,
	}
}

func gpuDeTest(vramLibres []*int) []GPUResource {
	g := make([]GPUResource, 0, len(vramLibres))
	for i, v := range vramLibres {
		g = append(g, GPUResource{
			SchemaVersion: schemaVersion,
			GpuID:         "carte-" + string(rune('a'+i)),
			Nom:           "R9700",
			VramTotaleMiB: 32768,
			VramLibreMiB:  v,
		})
	}
	return g
}

func jobDemandeVRAM(mib int) ClusterJob {
	return ClusterJob{JobID: "job-1", Etat: jobEnFile, Requirements: map[string]int{cleExigenceVramMib: mib}}
}

// TestLePlusRicheGagne : deux nœuds mesurés, le scheduler place sur celui qui
// laisse le plus après réservation + marge. C'est le geste du cahier (682-693).
func TestLePlusRicheGagne(t *testing.T) {
	pauvre := noeuudAvecVRAM("pauvre", []*int{intPtr(2048)}, intPtr(5))
	riche := noeuudAvecVRAM("riche", []*int{intPtr(12000)}, intPtr(5))

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{pauvre, riche})
	if !allocationAcceptee(d) {
		t.Fatalf("refus alors qu'un nœud est riche : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Noeud != "riche" {
		t.Errorf("placé sur %q, attendu « riche » (le plus libre après réservation + marge)", d.Noeud)
	}
	if d.VramReservee != 4096 {
		t.Errorf("réservation = %d, attendu 4096", d.VramReservee)
	}
	if d.Carte == "" {
		t.Error("la carte retenue n'est pas nommée : la réservation ne saurait quoi lier")
	}
	if !strings.Contains(d.Motif, "marge") || !strings.Contains(d.Motif, "réservation") {
		t.Errorf("le motif ne dit pas pourquoi il gagne : %s", d.Motif)
	}
}

// TestLeNudSansMesureJamaisChoisi : un nœud qui ne rend pas de VRAM mesurée ne
// compte pas. L'absence n'est pas un zéro : on ne place pas à l'aveugle.
func TestLeNudSansMesureJamaisChoisi(t *testing.T) {
	aveugle := noeuudAvecVRAM("aveugle", []*int{nil}, intPtr(1))
	riche := noeuudAvecVRAM("riche", []*int{intPtr(8000)}, intPtr(900))

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{aveugle, riche})
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s", d.Refus)
	}
	if d.Noeud != "riche" {
		t.Errorf("placé sur %q : un nœud sans VRAM mesurée a été choisi, l'absence valait un zéro", d.Noeud)
	}
}

// TestLaMargeInterditLePlacementJuste : 5 000 libres, 4 096 demandés → il reste
// 904, sous la marge (1 024 plancher). Placé, le job étranglerait la carte.
func TestLaMargeInterditLePlacementJuste(t *testing.T) {
	tropJuste := noeuudAvecVRAM("juste", []*int{intPtr(5000)}, nil)

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{tropJuste})
	if allocationAcceptee(d) {
		t.Fatal("placé malgré une marge insuffisante (904 libres < 1 024 de marge)")
	}
	if d.Refus != "vram_insuffisante" {
		t.Errorf("refus = %q, attendu vram_insuffisante", d.Refus)
	}
	if d.AvisRefus == "" {
		t.Error("le refus ne dit rien : le piloteur ne saurait pas que c'est la marge")
	}
}

// TestLaMargeEstUneFractionAvecPlancher : la marge est 5 % du besoin, jamais
// sous 1 024 (le patron du dépôt, compactSafetyMargin).
func TestLaMargeEstUneFractionAvecPlancher(t *testing.T) {
	if got := margeVRAMDeSecurite(4096); got != 1024 {
		t.Errorf("marge pour 4096 = %d, attendu 1024 (le plancher gagne, 5%% = 204)", got)
	}
	if got := margeVRAMDeSecurite(32768); got != 1638 {
		t.Errorf("marge pour 32768 = %d, attendu 1638 (5%% du besoin)", got)
	}
	if got := margeVRAMDeSecurite(0); got != 1024 {
		t.Errorf("marge pour 0 = %d, attendu le plancher 1024", got)
	}
}

// TestReservationAuDessusDuPlafondRefuseeAVantLesCandidats : un job qui demande
// plus que le plafond du moteur ne se place nulle part, sans même regarder les nœuds.
func TestReservationAuDessusDuPlafondRefuseeAVantLesCandidats(t *testing.T) {
	riche := noeuudAvecVRAM("riche", []*int{intPtr(30000)}, nil)

	d := decideAllocation(jobDemandeVRAM(moeMaxReserveMiB+1), []NodeHeartbeat{riche})
	if allocationAcceptee(d) {
		t.Fatal("placé alors que la réservation dépasse le plafond du moteur")
	}
	if d.Refus != "reserve_au_dessus_du_plafond" {
		t.Errorf("refus = %q, attendu reserve_au_dessus_du_plafond", d.Refus)
	}
}

// TestAucunCandidatSeDit : pas de nœud, pas de placement, et le motif est nommé.
func TestAucunCandidatSeDit(t *testing.T) {
	d := decideAllocation(jobDemandeVRAM(1024), nil)
	if allocationAcceptee(d) {
		t.Fatal("placé sans aucun candidat")
	}
	if d.Refus != "aucun_candidat" || d.AvisRefus == "" {
		t.Errorf("refus mal nommé : %q / %q", d.Refus, d.AvisRefus)
	}
}

// TestJobSansExigenceSePlacePartout : un job qui n'exige rien se place, sur le
// plus libre ; il ne doit pas être bloqué par une ressource qu'il ne demande pas.
func TestJobSansExigenceSePlacePartout(t *testing.T) {
	a := noeuudAvecVRAM("a", []*int{intPtr(3000)}, nil)
	b := noeuudAvecVRAM("b", []*int{intPtr(9000)}, nil)

	d := decideAllocation(ClusterJob{JobID: "job-libre", Etat: jobEnFile}, []NodeHeartbeat{a, b})
	if !allocationAcceptee(d) {
		t.Fatalf("un job sans exigence est refusé : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Noeud != "b" {
		t.Errorf("placé sur %q, attendu « b » (le plus libre même sans exigence)", d.Noeud)
	}
}

// TestALegaliteLePlusProcheGagne : deux nœuds laissent la même place ; la latence
// réseau départage (le cahier, ligne 691). Un nœud sans latence ne gagne pas.
func TestALegaliteLePlusProcheGagne(t *testing.T) {
	loin := noeuudAvecVRAM("loin", []*int{intPtr(8000)}, intPtr(120))
	pres := noeuudAvecVRAM("pres", []*int{intPtr(8000)}, intPtr(3))

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{loin, pres})
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s", d.Refus)
	}
	if d.Noeud != "pres" {
		t.Errorf("placé sur %q, attendu « pres » (égale place, latence plus basse)", d.Noeud)
	}

	// Sans latence rendue, il ne gagne pas contre un nœud qui en rend une basse.
	muet := noeuudAvecVRAM("muet", []*int{intPtr(8000)}, nil)
	d2 := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{muet, pres})
	if allocationAcceptee(d2) && d2.Noeud == "muet" {
		t.Error("un nœud sans latence mesurée a été préféré à un nœud à 3 ms : l'absence ne vaut pas zéro")
	}
}

// TestExigenceRAMSeplaceEtLabsenceRefuse : un job qui demande de la RAM se place
// où la RAM libre le permet, et l'absence de RAM mesurée refuse nommément.
func TestExigenceRAMSeplaceEtLabsenceRefuse(t *testing.T) {
	avecRAM := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "avec", Sante: santeAgentVivant, RamLibreMiB: intPtr(16384)}
	sansRAM := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "sans", Sante: santeAgentVivant}
	job := ClusterJob{JobID: "job-ram", Etat: jobEnFile, Requirements: map[string]int{cleExigenceRamMib: 4096}}

	d := decideAllocation(job, []NodeHeartbeat{sansRAM, avecRAM})
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Noeud != "avec" {
		t.Errorf("placé sur %q, attendu « avec »", d.Noeud)
	}
	if d.RamReservee != 4096 {
		t.Errorf("RAM réservée = %d, attendu 4096", d.RamReservee)
	}

	d2 := decideAllocation(job, []NodeHeartbeat{sansRAM})
	if allocationAcceptee(d2) {
		t.Fatal("placé sur un nœud qui ne rend pas sa RAM libre")
	}
	if d2.Refus != "lecture_ram_absente" {
		t.Errorf("refus = %q, attendu lecture_ram_absente", d2.Refus)
	}
}

// TestLeNudAveugleSeDitAveuglePasInsuffisant : un nœud qui ne rend AUCUNE valeur
// libre se refuse par lecture_vram_absente, PAS par vram_insuffisante. C'est la
// distinction « l'absence n'est pas un zéro » : insuffisant dit « j'ai mesuré et
// ça ne suffit pas », aveugle dit « je n'ai rien mesuré ». Les deux ne sont pas le
// même aveu, et un piloteur ne répare pas de la même façon.
func TestLeNudAveugleSeDitAveuglePasInsuffisant(t *testing.T) {
	aveugle := noeuudAvecVRAM("aveugle", []*int{nil, nil}, nil)

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{aveugle})
	if allocationAcceptee(d) {
		t.Fatal("placé sur un nœud sans aucune VRAM mesurée")
	}
	if d.Refus != "lecture_vram_absente" {
		t.Errorf("refus = %q, attendu lecture_vram_absente (et non vram_insuffisante : l'absence n'est pas un zéro mesuré)", d.Refus)
	}
}

// TestLaCarteLaPlusLibreEstCelleQuiEstLiee : multi-cartes, la réservation doit
// lier la carte qui rend le plus, pas la première éligible venue. La carte peu
// libre est placée AVANT la plus libre, pour qu'un tri « premier venu » rougisse.
func TestLaCarteLaPlusLibreEstCelleQuiEstLiee(t *testing.T) {
	multi := noeuudAvecVRAM("multi", []*int{intPtr(9000), intPtr(20000), intPtr(2000)}, nil)

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{multi})
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s", d.Refus)
	}
	if d.Carte != "carte-b" {
		t.Errorf("carte liée = %q, attendu « carte-b » (celle avec 20 000 libres, et non la première éligible carte-a)", d.Carte)
	}
}
