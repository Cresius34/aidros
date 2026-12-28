package aidros

import "testing"

func TestLaVRAMEtLaRAMDoiventToutesDeuxEtreSuffisantes(t *testing.T) {
	hb := noeuudAvecVRAM("n", []*int{intPtr(12000)}, nil)
	hb.RamLibreMiB = intPtr(4096)
	job := ClusterJob{JobID: "job-vram-ram", Etat: jobEnFile, Requirements: map[string]int{
		cleExigenceVramMib: 4096,
		cleExigenceRamMib:  4096,
	}}

	d := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if allocationAcceptee(d) {
		t.Fatal("placé alors que la RAM libre ne laisse pas la marge de sécurité")
	}
	if d.Refus != "ram_insuffisante" {
		t.Errorf("refus = %q, attendu ram_insuffisante", d.Refus)
	}
}

func TestLaVRAMEtLaRAMSuffisantesSontReserveesEnsemble(t *testing.T) {
	hb := noeuudAvecVRAM("n", []*int{intPtr(12000)}, nil)
	hb.RamLibreMiB = intPtr(8192)
	job := ClusterJob{JobID: "job-vram-ram", Etat: jobEnFile, Requirements: map[string]int{
		cleExigenceVramMib: 4096,
		cleExigenceRamMib:  4096,
	}}

	d := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if !allocationAcceptee(d) {
		t.Fatalf("refus alors que VRAM et RAM suffisent : %s — %s", d.Refus, d.AvisRefus)
	}
	if d.VramReservee != 4096 || d.RamReservee != 4096 {
		t.Errorf("réservations VRAM/RAM = %d/%d, attendu 4096/4096", d.VramReservee, d.RamReservee)
	}
	if d.Carte == "" {
		t.Error("aucune carte nommée alors que la VRAM est exigée")
	}
}

func TestLaRAMAbsenteRefuseMemmeSiLaVRAMSuffit(t *testing.T) {
	hb := noeuudAvecVRAM("n", []*int{intPtr(12000)}, nil)
	job := ClusterJob{JobID: "job-vram-ram", Etat: jobEnFile, Requirements: map[string]int{
		cleExigenceVramMib: 4096,
		cleExigenceRamMib:  4096,
	}}

	d := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if allocationAcceptee(d) {
		t.Fatal("placé sans mesure de RAM alors que la VRAM suffit")
	}
	if d.Refus != "lecture_ram_absente" {
		t.Errorf("refus = %q, attendu lecture_ram_absente", d.Refus)
	}
}

func TestLaVRAMInsuffisanteRefuseMemmeSiLaRAMSuffit(t *testing.T) {
	hb := noeuudAvecVRAM("n", []*int{intPtr(5000)}, nil)
	hb.RamLibreMiB = intPtr(16384)
	job := ClusterJob{JobID: "job-vram-ram", Etat: jobEnFile, Requirements: map[string]int{
		cleExigenceVramMib: 4096,
		cleExigenceRamMib:  4096,
	}}

	d := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
	if allocationAcceptee(d) {
		t.Fatal("placé alors que la VRAM libre ne laisse pas la marge de sécurité")
	}
	if d.Refus != "vram_insuffisante" {
		t.Errorf("refus = %q, attendu vram_insuffisante", d.Refus)
	}
}
