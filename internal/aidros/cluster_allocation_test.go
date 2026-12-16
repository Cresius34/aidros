package aidros

import (
	"sort"
	"strings"
	"testing"
	"time"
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

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{pauvre, riche}, aucuneMemoireRetenue())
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

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{aveugle, riche}, aucuneMemoireRetenue())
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

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{tropJuste}, aucuneMemoireRetenue())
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

// TestLaMargeEstPlateALaValeurDemandee : la marge qui doit rester libre vaut
// 1024 Mio, à plat, quelle que soit la taille de la réservation. Elle ne croît
// plus avec le besoin : un ordre du 10/12 (Julien) — « 1024 Mio en tout, pas
// besoin d'autant, sinon ça bride trop les performances ». La fraction de 5 %
// ne pouvait que dépasser ce chiffre sur la RAM, et y refusait des machines qui
// avaient de la place.
func TestLaMargeEstPlateALaValeurDemandee(t *testing.T) {
	if got := margeVRAMDeSecurite(); got != allocationMargeSecuriteMiB {
		t.Errorf("marge = %d, attendu %d", got, allocationMargeSecuriteMiB)
	}
	if allocationMargeSecuriteMiB != 1024 {
		t.Errorf("la marge réglée vaut %d Mio, attendu 1024", allocationMargeSecuriteMiB)
	}
	// Borné au plafond du moteur : au-delà, decideAllocation refuse la réservation
	// AVANT de regarder la marge, et ce refus-là n'est pas une marge qui bride.
	// Le plafond est aussi ce qui rend la fraction inoffensive en VRAM : 5 % de
	// 8192 valent 410 Mio, toujours sous 1024.
	for _, besoin := range []int{0, 1, 512, 2048, 4096, moeMaxReserveMiB} {
		d := decideAllocation(jobDemandeVRAM(besoin), []NodeHeartbeat{noeuudAvecVRAM("n", []*int{intPtr(besoin + 1024)}, nil)}, aucuneMemoireRetenue())
		if !allocationAcceptee(d) {
			t.Errorf("refus pour un besoin de %d avec %d libres : la marge ne doit pas exiger plus de 1024 au-delà du besoin — %s", besoin, besoin+1024, d.AvisRefus)
		}
	}
}

// TestLaMargeNeBridePlusUnGrosBesoinEnRAM : le chemin où la fraction mordait. Un
// job qui demande 64 GiB de RAM sur une machine qui en a 65 GiB de libres : sous
// la fraction de 5 %, la marge valait 3 277 Mio et le placement était refusé ;
// à marge plate de 1024, il passe. C'est le « ça bride trop » de l'ordre, rendu.
func TestLaMargeNeBridePlusUnGrosBesoinEnRAM(t *testing.T) {
	ram := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "serveur", Sante: santeAgentVivant, RamLibreMiB: intPtr(66560)}
	job := ClusterJob{JobID: "job-ram-grosse", Etat: jobEnFile, Requirements: map[string]int{cleExigenceRamMib: 65536}}

	d := decideAllocation(job, []NodeHeartbeat{ram}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refusé alors qu'il reste 1024 Mio après réservation : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.RamReservee != 65536 {
		t.Errorf("RAM réservée = %d, attendu 65536", d.RamReservee)
	}

	// Et la garde tient : 512 Mio seulement au-delà du besoin, sous la marge.
	juste := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "juste", Sante: santeAgentVivant, RamLibreMiB: intPtr(66048)}
	d2 := decideAllocation(job, []NodeHeartbeat{juste}, aucuneMemoireRetenue())
	if allocationAcceptee(d2) {
		t.Error("placé avec 512 Mio de reste, sous la marge de 1024 : la garde est partie avec la fraction")
	}
	if d2.Refus != "ram_insuffisante" {
		t.Errorf("refus = %q, attendu ram_insuffisante", d2.Refus)
	}
}

// TestReservationAuDessusDuPlafondRefuseeAVantLesCandidats : un job qui demande
// plus que le plafond du moteur ne se place nulle part, sans même regarder les nœuds.
func TestReservationAuDessusDuPlafondRefuseeAVantLesCandidats(t *testing.T) {
	riche := noeuudAvecVRAM("riche", []*int{intPtr(30000)}, nil)

	d := decideAllocation(jobDemandeVRAM(moeMaxReserveMiB+1), []NodeHeartbeat{riche}, aucuneMemoireRetenue())
	if allocationAcceptee(d) {
		t.Fatal("placé alors que la réservation dépasse le plafond du moteur")
	}
	if d.Refus != "reserve_au_dessus_du_plafond" {
		t.Errorf("refus = %q, attendu reserve_au_dessus_du_plafond", d.Refus)
	}
}

// TestAucunCandidatSeDit : pas de nœud, pas de placement, et le motif est nommé.
func TestAucunCandidatSeDit(t *testing.T) {
	d := decideAllocation(jobDemandeVRAM(1024), nil, aucuneMemoireRetenue())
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

	d := decideAllocation(ClusterJob{JobID: "job-libre", Etat: jobEnFile}, []NodeHeartbeat{a, b}, aucuneMemoireRetenue())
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

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{loin, pres}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s", d.Refus)
	}
	if d.Noeud != "pres" {
		t.Errorf("placé sur %q, attendu « pres » (égale place, latence plus basse)", d.Noeud)
	}

	// Sans latence rendue, il ne gagne pas contre un nœud qui en rend une basse.
	muet := noeuudAvecVRAM("muet", []*int{intPtr(8000)}, nil)
	d2 := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{muet, pres}, aucuneMemoireRetenue())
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

	d := decideAllocation(job, []NodeHeartbeat{sansRAM, avecRAM}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Noeud != "avec" {
		t.Errorf("placé sur %q, attendu « avec »", d.Noeud)
	}
	if d.RamReservee != 4096 {
		t.Errorf("RAM réservée = %d, attendu 4096", d.RamReservee)
	}

	d2 := decideAllocation(job, []NodeHeartbeat{sansRAM}, aucuneMemoireRetenue())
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

	d := decideAllocation(jobDemandeVRAM(2048), []NodeHeartbeat{aveugle}, aucuneMemoireRetenue())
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

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{multi}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s", d.Refus)
	}
	if d.Carte != "carte-b" {
		t.Errorf("carte liée = %q, attendu « carte-b » (celle avec 20 000 libres, et non la première éligible carte-a)", d.Carte)
	}
}

// bailDeTest : une réservation en cours, posée à la main. L'échéance se relève
// dans le futur, sinon le placeur ne la compterait pas — et un filet vert sur un
// bail que la déduction ignore ne prouverait rien.
func bailDeTest(id, noeud, carte, jobID string, vram, ram int, expireDans time.Duration) ResourceReservation {
	maintenant := time.Now().UTC()
	return ResourceReservation{
		SchemaVersion:   schemaVersion,
		ReservationID:   id,
		NodeID:          noeud,
		GpuID:           carte,
		JobID:           jobID,
		Politique:       "reserver_avant_execution",
		VramReserveeMiB: vram,
		RamReserveeMiB:  ram,
		AccordeeLe:      maintenant.Format(time.RFC3339),
		ExpireLe:        maintenant.Add(expireDans).Format(time.RFC3339),
	}
}

// TestLaMemoireRetenueNeRetientPasLesBauxMorts : le pli des baux. Un bail expiré
// ne compte plus (sa mémoire est rendue), un bail vivant compte, et le job qu'on
// place ne se compte pas lui-même. Sans l'exclusion, replacer un job déjà réservé
// le pénaliserait de sa propre réservation.
func TestLaMemoireRetenueNeRetientPasLesBauxMorts(t *testing.T) {
	// Le bail « sans-échéance-lisible » porte une échéance qu'on ne peut pas
	// relire : elle n'est pas une expiration, elle RETIENT. Le placeur ne libère
	// rien d'autorité — c'est le réconciliateur qui instruit une échéance folle.
	sansEcheance := bailDeTest("sans-echeance-lisible", "n1", "n1-carte", "job-c", 1000, 0, time.Hour)
	sansEcheance.ExpireLe = "pas-une-date"
	baux := []ResourceReservation{
		bailDeTest("vivant", "n1", "n1-carte", "job-a", 4096, 1024, time.Hour),
		bailDeTest("mort", "n1", "n1-carte", "job-b", 2048, 512, -time.Hour),
		sansEcheance,
		bailDeTest("autre-noeud", "n2", "n2-carte", "job-d", 800, 0, time.Hour),
	}

	tous := memoireRetenueParmiLesBaux(baux, "")
	if got := tous.vramRetenueSurLaCarte("n1", "n1-carte"); got != 5096 {
		t.Errorf("VRAM retenue sur n1/n1-carte = %d, attendu 5096 (vivant 4096 + sans-échéance 1000 ; le bail expiré de 2048 est rendu)", got)
	}
	if got := tous.ramRetenueSurLeNoeud("n1"); got != 1024 {
		t.Errorf("RAM retenue sur n1 = %d, attendu 1024 (les 512 du bail expiré sont rendus)", got)
	}
	if got := tous.vramRetenueSurLeNoeud("n2"); got != 800 {
		t.Errorf("VRAM retenue sur n2 = %d, attendu 800", got)
	}
	if tous.nombre != 3 {
		t.Errorf("baux comptés = %d, attendu 3 : le bail expiré ne retient rien", tous.nombre)
	}

	// La même matière, en excluant le job qu'on place : sa propre réservation
	// (4096) ne doit pas se retourner contre lui.
	hors := memoireRetenueParmiLesBaux(baux, "job-a")
	if got := hors.vramRetenueSurLaCarte("n1", "n1-carte"); got != 1000 {
		t.Errorf("VRAM retenue hors job-a = %d, attendu 1000 (5096 moins les 4096 du job qu'on place)", got)
	}
	if hors.nombre != 2 {
		t.Errorf("baux comptés hors job-a = %d, attendu 2", hors.nombre)
	}
}

// TestLaVRAMDejaRetenueFermeLaCarte : LE geste de la mission 07 (l.685-686,
// « VRAM disponible » ET « VRAM réservée »). La carte annonce 12 000 libres ; le
// job demande 4 096 et la marge 1 024, donc elle gagne sans déduction. Avec 8 000
// déjà retenus sur CETTE carte, il ne reste que 3 904 : sous la marge, la carte
// est fermée. Sans soustraction, ce filet reste vert et le Hub réserve deux fois
// la même mémoire.
func TestLaVRAMDejaRetenueFermeLaCarte(t *testing.T) {
	hb := noeuudAvecVRAM("n1", []*int{intPtr(12000)}, nil)
	baux := []ResourceReservation{bailDeTest("vivant", "n1", "carte-a", "job-dautre", 8000, 0, time.Hour)}

	sans := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if !allocationAcceptee(sans) {
		t.Fatalf("refus sans bail : %s — %s", sans.Refus, sans.AvisRefus)
	}

	avec := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{hb}, memoireRetenueParmiLesBaux(baux, ""))
	if allocationAcceptee(avec) {
		t.Errorf("placé alors que 8 000 Mio sont déjà retenus sur la seule carte : motif %s", avec.Motif)
	}
	if avec.Refus != "vram_insuffisante" {
		t.Errorf("refus = %q, attendu vram_insuffisante (la carte est mesurée, c'est la place qui manque)", avec.Refus)
	}
}

// TestLaReservationSeLitSurLaCarteEtPasSurLaVoisine : la déduction se compte
// PAR CARTE, dans les deux sens. Un bail pris sur carte-a ne doit pas affamer
// carte-b ; un bail pris sur carte-b ne doit pas affamer carte-a. Sans le second
// sens, une déduction comptée sur tout le nœud passerait : elle ferme la carte
// pauvre pour la même raison et le premier sens reste vert.
func TestLaReservationSeLitSurLaCarteEtPasSurLaVoisine(t *testing.T) {
	multi := noeuudAvecVRAM("multi", []*int{intPtr(9000), intPtr(20000)}, nil)

	surLaPauvre := []ResourceReservation{bailDeTest("sur-a", "multi", "carte-a", "job-dautre", 8000, 0, time.Hour)}
	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{multi}, memoireRetenueParmiLesBaux(surLaPauvre, ""))
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Carte != "carte-b" {
		t.Errorf("carte liée = %q, attendu « carte-b » : carte-a n'a plus que 1 000 libres après déduction, sous la marge de 1 024", d.Carte)
	}

	surLaRiche := []ResourceReservation{bailDeTest("sur-b", "multi", "carte-b", "job-dautre", 15000, 0, time.Hour)}
	renverse := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{multi}, memoireRetenueParmiLesBaux(surLaRiche, ""))
	if !allocationAcceptee(renverse) {
		t.Errorf("refus alors que carte-a est libre de bail : %s — %s", renverse.Refus, renverse.AvisRefus)
	} else if renverse.Carte != "carte-a" {
		t.Errorf("carte liée = %q, attendu « carte-a » : la déduction a été comptée sur tout le nœud, pas sur carte-b, et la carte pauvre est morte pour rien", renverse.Carte)
	}
}

// TestLaCarteSansMesureNeFermePasLaCarteMesuree : un poste à deux cartes n'en
// mesure pas toujours les deux — la puce graphique du processeur peut rester
// sans mesure à côté du GPU de calcul. La carte sans mesure doit être écartée du
// choix sans fermer le nœud : « lecture_vram_absente » est le refus d'un nœud
// qui n'en mesure AUCUNE, pas de celui qui en a une sous la main. Les deux sens
// de l'énumération sont joués, sinon un « première venue » lie la carte muette
// quand elle est annoncée en premier et passe quand elle est annoncée après.
func TestLaCarteSansMesureNeFermePasLaCarteMesuree(t *testing.T) {
	muetteAvant := noeuudAvecVRAM("mixte", []*int{nil, intPtr(12000)}, nil)

	d := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{muetteAvant}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus %s — %s : une carte sans mesure à côté d'une carte mesurée ne doit pas fermer le nœud", d.Refus, d.AvisRefus)
	}
	if d.Carte != "carte-b" {
		t.Errorf("carte liée = %q, attendu « carte-b » : la réservation est posée sur la carte qui ne rend aucune mesure", d.Carte)
	}

	muetteApres := noeuudAvecVRAM("mixte", []*int{intPtr(12000), nil}, nil)

	renverse := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{muetteApres}, aucuneMemoireRetenue())
	if !allocationAcceptee(renverse) {
		t.Errorf("refus %s — %s : la carte sans mesure annoncée en second a fermé le nœud", renverse.Refus, renverse.AvisRefus)
	} else if renverse.Carte != "carte-a" {
		t.Errorf("carte liée = %q, attendu « carte-a »", renverse.Carte)
	}
}

// TestLaRAMDejaRetenueFermeLeNoeud : la même déduction côté RAM. Le nœud annonce
// 8 192 libres, le job demande 7 000, la marge 1 024 : ça passe sans bail. Avec
// 1 000 déjà retenus, il ne reste que 192 : le nœud est fermé.
func TestLaRAMDejaRetenueFermeLeNoeud(t *testing.T) {
	ramLibre := 8192
	hb := NodeHeartbeat{
		SchemaVersion: schemaVersion,
		NodeID:        "n1",
		Sante:         santeAgentVivant,
		RamLibreMiB:   &ramLibre,
	}
	job := ClusterJob{JobID: "job-ram", Etat: jobEnFile, Requirements: map[string]int{cleExigenceRamMib: 7000}}
	baux := []ResourceReservation{bailDeTest("vivant", "n1", "", "job-dautre", 0, 1000, time.Hour)}

	sans := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if !allocationAcceptee(sans) {
		t.Fatalf("refus sans bail : %s", sans.Refus)
	}

	avec := decideAllocation(job, []NodeHeartbeat{hb}, memoireRetenueParmiLesBaux(baux, ""))
	if allocationAcceptee(avec) {
		t.Errorf("placé alors que 1 000 Mio de RAM sont déjà retenus : motif %s", avec.Motif)
	}
	if avec.Refus != "ram_insuffisante" {
		t.Errorf("refus = %q, attendu ram_insuffisante", avec.Refus)
	}
}

// TestLeMotifNommeLaMemoireDejaRetenue : le Hub doit pouvoir dire POURQUOI il a
// choisi, pas seulement QUOI. Un motif qui garde sa forme d'avant la déduction
// laisserait croire que la place annoncée sort du seul battement.
func TestLeMotifNommeLaMemoireDejaRetenue(t *testing.T) {
	hb := noeuudAvecVRAM("n1", []*int{intPtr(12000)}, nil)
	baux := []ResourceReservation{bailDeTest("vivant", "n1", "carte-a", "job-dautre", 3000, 0, time.Hour)}

	avec := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{hb}, memoireRetenueParmiLesBaux(baux, ""))
	if !allocationAcceptee(avec) {
		t.Fatalf("refus : %s", avec.Refus)
	}
	if !strings.Contains(avec.Motif, "déduction faite de 3000 Mio déjà retenus") {
		t.Errorf("le motif ne nomme pas la mémoire déjà retenue : %s", avec.Motif)
	}

	sans := decideAllocation(jobDemandeVRAM(4096), []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if strings.Contains(sans.Motif, "déduction") {
		t.Errorf("le motif parle de déduction alors que rien n'est retenu : %s", sans.Motif)
	}
}

// TestLePlaceurDepuisLeMagasinNeRepartPasDeuxFoisSurLaMemeCarte : la voie réelle,
// magasin compris. Deux jobs qui se ressemblent, une carte qui n'en contient
// qu'un. Sans la déduction lue au magasin, le second se greffe sur la même carte.
// C'est le fait qui avait forcé le plafond d'UN placement par passe (mesure du
// 15/12) ; ici la passe complète, répasseur, est bornée à un par tour — le filet
// porte donc la voie du placeur, pas la politique de la veille.
func TestLePlaceurDepuisLeMagasinNeRepartPasDeuxFoisSurLaMemeCarte(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "placeur-riche", []*int{intPtr(6000)}, nil)

	premier := jobEnFileAvecPriorite(t, "aaa-premier", 0, 4096)
	if _, e := placeLeJob(premier); e != nil {
		t.Fatalf("placer le premier : %s", e.Code)
	}

	deuxieme := jobEnFileAvecPriorite(t, "bbb-deuxieme", 0, 4096)
	if _, e := placeLeJob(deuxieme); e == nil {
		t.Errorf("le second job placé sur une carte qui n'en tient qu'un (6 000 libres, 4 096 réservés + 4 096 demandés + 1 024 de marge) : le placeur n'a pas déduit la réservation du premier")
	} else if e.Code != "vram_insuffisante" {
		t.Errorf("refus = %q, attendu vram_insuffisante : la carte est mesurée, c'est la place qui manque depuis le magasin", e.Code)
	}

	if n := len(listeDesBaux()); n != 1 {
		t.Errorf("%d baux au magasin, attendu 1", n)
	}
}

// TestLeReplatDunJobDejaReserveNeSePenalisePasLuiMeme : la mémoire du job qu'on
// place ne compte pas contre lui. Sa réservation est déjà au magasin ; si elle
// entrait dans la déduction, un job replacé se trouverait privé de sa propre VRAM.
func TestLeReplatDunJobDejaReserveNeSePenalisePasLuiMeme(t *testing.T) {
	hb := noeuudAvecVRAM("n1", []*int{intPtr(6000)}, nil)
	baux := []ResourceReservation{bailDeTest("sa-propre-resa", "n1", "carte-a", "job-1", 4096, 0, time.Hour)}
	job := jobDemandeVRAM(4096)

	avecLui := decideAllocation(job, []NodeHeartbeat{hb}, memoireRetenueParmiLesBaux(baux, job.JobID))
	if !allocationAcceptee(avecLui) {
		t.Errorf("refus alors que la seule réservation est la sienne : %s — %s", avecLui.Refus, avecLui.AvisRefus)
	}

	sansLui := decideAllocation(job, []NodeHeartbeat{hb}, memoireRetenueParmiLesBaux(baux, "personne-dautre"))
	if allocationAcceptee(sansLui) {
		t.Error("placé alors que 4 096 sont retenus par un autre : l'exclusion ne doit pas être un blanc-seing")
	}
}

// TestLeNoeudLePlusLibreApresReservationGagneSansExigence : un job qui n'exige
// aucune ressource se classe quand même sur la place RESTANTE, pas sur la place
// annoncée. Le nœud A annonce 20 000 libres mais en a 19 000 de retenus ; le nœud
// B en annonce 9 000, rien de retenu. Sans la déduction au niveau du nœud, A
// gagne sur son annonce et s'enterre ; avec, B gagne.
func TestLeNoeudLePlusLibreApresReservationGagneSansExigence(t *testing.T) {
	proche := noeuudAvecVRAM("a-annonce-riche", []*int{intPtr(20000)}, intPtr(5))
	lointain := noeuudAvecVRAM("b-reellement-libre", []*int{intPtr(9000)}, intPtr(5))
	baux := []ResourceReservation{bailDeTest("sur-a", "a-annonce-riche", "a-annonce-riche-carte0", "job-dautre", 19000, 0, time.Hour)}

	d := decideAllocation(ClusterJob{JobID: "job-sans-exigence", Etat: jobEnFile},
		[]NodeHeartbeat{proche, lointain}, memoireRetenueParmiLesBaux(baux, ""))
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.Noeud != "b-reellement-libre" {
		t.Errorf("placé sur %q, attendu « b-reellement-libre » : A n'a plus que 1 000 libres une fois ses baux déduits, contre 9 000 à B", d.Noeud)
	}

	sansBail := decideAllocation(ClusterJob{JobID: "job-sans-exigence", Etat: jobEnFile},
		[]NodeHeartbeat{proche, lointain}, aucuneMemoireRetenue())
	if sansBail.Noeud != "a-annonce-riche" {
		t.Errorf("sans bail, placé sur %q, attendu « a-annonce-riche » : la matière de ce filet est jouée dans les deux sens", sansBail.Noeud)
	}
}

// TestLePlaceurAppelleBienLeDecisif : le placeur du magasin passe par la
// déduction. Sans ce filet, retirer memoireRetenueHorsDe de placeLeJob laisse
// toute la logique en place et donc tous les filets ci-dessus verts.
func TestLePlaceurAppelleBienLeDecisif(t *testing.T) {
	source := sourceFichierGo(t, "cluster_allocation_geste.go")
	if !strings.Contains(source, "decideAllocationDepuisLeMagasin(") {
		t.Error("le placeur n'appelle plus la voie qui lit le magasin : il rendrait une décision sans déduction, et la carte se réserverait deux fois")
	}
}

// TestLeNomCourtDeLaVRAMEstTolereALecture : la mesure du 16/12 sur le service.
// Neuf jobs portaient requirements.vram_mib, le placeur ne lisait que
// vram_reservee_mib : la demande était déclarée « aucune ressource exigée », le
// motif du 13/12 le disait noir sur blanc, et les baux posés ce matin portent
// vram_reservee_mib: 0 sur une carte vide. Le nom court se tolère à la lecture,
// le nom du dépôt reste celui qui s'écrit.
func TestLeNomCourtDeLaVRAMEstTolereALecture(t *testing.T) {
	riche := noeuudAvecVRAM("riche", []*int{intPtr(12000)}, intPtr(5))
	job := ClusterJob{JobID: "job-nom-court", Etat: jobEnFile, Requirements: map[string]int{cleExigenceVramCourte: 2048}}

	d := decideAllocation(job, []NodeHeartbeat{riche}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.VramReservee != 2048 {
		t.Errorf("VRAM réservée = %d, attendu 2048 : le nom court n'a pas été lu, le job partirait sans rien retenir", d.VramReservee)
	}
	if !strings.Contains(d.Motif, "(2048)") {
		t.Errorf("le motif ne nomme pas l'exigence lue (%q) : il dirait encore « aucune ressource exigée »", d.Motif)
	}
	if d.Carte == "" {
		t.Error("aucune carte retenue alors que la VRAM est exigée")
	}
}

// TestLeNomCourtDeLaRAMSeTolereAussi : le nom court de la RAM suit le même sort.
// Sans cette moitié, la VRAM seule serait tolérée et la demande resterait muette
// sur sa seconde exigence.
func TestLeNomCourtDeLaRAMSeTolereAussi(t *testing.T) {
	avecRAM := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "avec-ram", Sante: santeAgentVivant, RamLibreMiB: intPtr(16384)}
	job := ClusterJob{JobID: "job-ram-courte", Etat: jobEnFile, Requirements: map[string]int{cleExigenceRamCourte: 4096}}

	d := decideAllocation(job, []NodeHeartbeat{avecRAM}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.RamReservee != 4096 {
		t.Errorf("RAM réservée = %d, attendu 4096", d.RamReservee)
	}
}

// TestLeNomDuDepotGagneQuandLesDeuxSontLa : les deux noms sur le même job, avec
// des valeurs différentes. Le nom du dépôt commande ; le nom toléré ne se
// substitue pas, il ne sert que lorsque le premier est absent.
func TestLeNomDuDepotGagneQuandLesDeuxSontLa(t *testing.T) {
	riche := noeuudAvecVRAM("riche", []*int{intPtr(12000)}, intPtr(5))
	job := ClusterJob{JobID: "job-deux-noms", Etat: jobEnFile, Requirements: map[string]int{
		cleExigenceVramMib:    3072,
		cleExigenceVramCourte: 2048,
	}}

	d := decideAllocation(job, []NodeHeartbeat{riche}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.VramReservee != 3072 {
		t.Errorf("VRAM réservée = %d, attendu 3072 : le nom toléré a écrasé celui du dépôt", d.VramReservee)
	}
}

// TestUneExigenceInconnueSeRefuseEtSeNomme : une clé d'exigence que le placeur ne
// lit pas n'est pas un silence, c'est une demande qu'on n'a pas comprise. Le
// magasin refuse déjà une nature de relance inconnue (codeJobNatureInconnue) ;
// l'exigence inconnue se refuse de la même façon, en nommant le champ.
func TestUneExigenceInconnueSeRefuseEtSeNomme(t *testing.T) {
	if e := validationDuJob(jobDemandeVRAM(2048)); e != nil && e.Code != codeJobSansOperation {
		t.Errorf("le nom du dépôt se refuse pour un autre motif : %s — %s", e.Code, e.Message)
	}

	avecNomCourt := jobDeTest("job-nom-court-valide", "agent.relever_ressources")
	avecNomCourt.Requirements = map[string]int{cleExigenceVramCourte: 2048}
	if e := validationDuJob(avecNomCourt); e != nil {
		t.Errorf("le nom toléré se refuse : %s — %s", e.Code, e.Message)
	}

	inconnu := jobDeTest("job-exigence-bidon", "agent.relever_ressources")
	inconnu.Requirements = map[string]int{"vram_gb": 4}
	e := validationDuJob(inconnu)
	if e == nil {
		t.Fatal("une exigence que le placeur ne lit pas est passée sans refus")
	}
	if e.Code != codeJobExigenceInconnue {
		t.Errorf("code = %q, attendu %q", e.Code, codeJobExigenceInconnue)
	}
	if e.Champ != "requirements.vram_gb" {
		t.Errorf("champ refusé = %q, attendu « requirements.vram_gb »", e.Champ)
	}
	if !e.Remediable {
		t.Error("le refus ne se dit pas remédiable : l'agent peut renommer son job")
	}
	for _, attendue := range []string{cleExigenceVramMib, cleExigenceRamMib, cleExigenceVramCourte, cleExigenceRamCourte} {
		if !strings.Contains(e.Attendu, attendue) {
			t.Errorf("le refus ne nomme pas la clé %q parmi ce qu'il attend : %q", attendue, e.Attendu)
		}
	}
}

// TestLaListeDesClesExigenceEstStableEtComplete : le message d'attente se lit
// dans une liste triée, pas dans une map Go dont l'ordre est un tirage. Sans
// cela, le même refus écrit une liste différente d'une passe à l'autre. La
// stabilité est le garde ; les quatre clés sont la portée de la tolérance.
func TestLaListeDesClesExigenceEstStableEtComplete(t *testing.T) {
	lues := clesExigenceConnues()
	if len(lues) != 4 {
		t.Fatalf("%d clés connues, attendu 4 : %v", len(lues), lues)
	}
	if !sort.StringsAreSorted(lues) {
		t.Errorf("les clés ne sont pas triées (%v) : le message d'attente se tirerait au sort", lues)
	}
	vues := map[string]bool{}
	for _, cle := range lues {
		if vues[cle] {
			t.Errorf("la clé %q est nommée deux fois : le message d'attente répéterait la même clé", cle)
		}
		vues[cle] = true
	}
	if !cleExigenceEstConnue(cleExigenceVramCourte) || cleExigenceEstConnue("gpu") {
		t.Error("la liste des clés connues ne juge pas ce qu'elle nomme")
	}
}

// TestLeNomCourtDuVoisinPlaceEtReserveSaVRAM : le bout en bout qui manquait à la
// mesure du 16/12. Un job écrit comme ceux du service (nom court, 2 048 Mio)
// traverse le répasseur, placeLeJob, le décisif et le magasin : le bail doit
// nommer 2 048 Mio et la carte qui les porte. Avant la tolérance, ce même job
// obtenait un bail à 0 Mio sur une carte vide, exactement ce que la ligne du
// nœud rendait ce matin.
func TestLeNomCourtDuVoisinPlaceEtReserveSaVRAM(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "voisin-riche", []*int{intPtr(12000)}, nil)

	j := jobNeuf("tester", "demande-nom-court", "idem-nom-court")
	j.JobID = identifiantDuJob("job")
	j.TimeoutS = 600
	j.Requirements = map[string]int{cleExigenceVramCourte: 2048}
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job au nom court : %s", e.Code)
	}

	geste := passeDuRepasseur()
	if !geste.Place {
		t.Fatalf("la passe n'a pas placé le job au nom court : %s — %+v", geste.Motif, geste)
	}
	baux := listeDesBaux()
	if len(baux) != 1 {
		t.Fatalf("%d baux après la passe, attendu 1", len(baux))
	}
	if baux[0].VramReserveeMiB != 2048 {
		t.Errorf("le bail retient %d Mio, attendu 2048 : la demande au nom court est repartie sans retenir rien", baux[0].VramReserveeMiB)
	}
	if baux[0].GpuID == "" {
		t.Error("le bail ne nomme aucune carte : la réservation ne dit pas où elle retient la mémoire")
	}
}
