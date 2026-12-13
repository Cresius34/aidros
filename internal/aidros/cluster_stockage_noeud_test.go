package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

// Filets de l'unite "capacite de stockage" de la MISSION 07 du cahier, rubrique
// RESSOURCES A DETECTER (l.667) : « capacite de stockage ». Le contrat portait le
// champ depuis le depot du cluster (contracts.go:261) et AUCUNE voie ne le
// remplissait : relu 13/12, `git grep -e "StockageLibreOctets" -- internal` ne
// rendait que la ligne du contrat. Le lecteur, lui, vivait deja sous les deux
// systemes (sys_disk_windows.go GetDiskFreeSpaceExW, sys_disk_other.go statfs(2)),
// et le depot s'en sert deja pour juger une installation (backend_moe.go:305,
// web_upload.go:679). Un contrat conforme et une donnee jamais nee : le trou du
// 10/12 et du 11/12, joue une troisieme fois.
//
// Ces filets jugent la CHAINE COMPLETE : la fabrique (sa sentinelle lue a la
// sonde, pas devinee), le battement qui la porte, le magasin qui la garde, la
// ligne du registre qui la rend. Juger un seul maillon laisse les autres libres.

// ecartDe : la distance entre deux lectures du MEME volume. L'espace libre bouge
// entre deux appels — mesure 13/12, 32 768 octets d'ecart sur le volume du noeud
// entre le battement et la relecture. Un filet qui compare a l'octet pres se fige
// sur une ecriture d'un autre processus.
func ecartDe(a, b int64) int64 {
	if a < b {
		return b - a
	}
	return a - b
}

// TestLaFabriqueDuStockageNeDevineJamaisUneMesure : la convention, pas un chemin.
// Ce qui rend une absence depend du systeme de fichiers — mesure 13/12 sous Linux,
// `Z:\` et un chemin reseau sont des chemins RELATIFS : diskFree remonte les
// parents, trouve le courant, et MESURE (370 976 550 912 octets). Le cahier le
// dit a sa facon (l.678) : « Ne suppose pas qu'une meme bibliotheque de detection
// fonctionne partout. » Le filet donc ne leve pas un chemin : il confronte la
// fabrique a ce que le disque rend sur le systeme qui joue, et exige nil sur une
// sentinelle, une mesure la ou il y en a une.
func TestLaFabriqueDuStockageNeDevineJamaisUneMesure(t *testing.T) {
	for _, chemin := range []string{`Z:\`, `\\serveur-inexistant-de-sonde\part`, `C:\`, "/"} {
		brut := diskFree(chemin)
		got := stockageLibreDuNoeud(chemin)
		switch {
		case brut < 0 && got != nil:
			t.Errorf("chemin %q : le disque rend %v (sentinelle) et la fabrique publie %v octets, attendu nil",
				chemin, brut, *got)
		case brut >= 0 && got == nil:
			t.Errorf("chemin %q : le disque mesure %v octets et la fabrique rend nil, attendu la mesure", chemin, brut)
		case brut >= 0 && ecartDe(*got, brut) > 1<<30:
			t.Errorf("chemin %q : la fabrique rend %v octets, le disque en mesure %v : ecart %v",
				chemin, *got, brut, ecartDe(*got, brut))
		default:
			t.Logf("chemin %q : disque %v, fabrique muette %v", chemin, brut, got == nil)
		}
	}

	dossier := t.TempDir()
	got := stockageLibreDuNoeud(dossier)
	if got == nil {
		t.Fatalf("dossier existant %q : la fabrique rend nil, attendu une mesure", dossier)
	}
	if *got <= 0 {
		t.Errorf("dossier existant : la mesure ressort %v octets, attendu un volume positif", *got)
	}
}

// TestLeCheminVideNestPasUnVolume : diskFree("") rend le volume du courant de
// travail — une mesure pour un chemin jamais nomme. Mesure 13/12 sur ce poste :
// 371 442 671 616 octets. La fabrique le refuse.
func TestLeCheminVideNestPasUnVolume(t *testing.T) {
	if brut := diskFree(""); brut < 0 {
		t.Skipf("diskFree d'un chemin vide rend %v sur ce poste : rien a juger", brut)
	}
	if got := stockageLibreDuNoeud(""); got != nil {
		t.Errorf("chemin vide : la fabrique publie %v octets, attendu nil — un battement sans chemin ne doit pas publier le volume du courant", *got)
	}
	for _, vide := range []string{"   ", "\t", "  \n "} {
		if got := stockageLibreDuNoeud(vide); got != nil {
			t.Errorf("chemin %q : la fabrique publie %v octets, attendu nil (aucun chemin nomme)", vide, *got)
		}
	}
}

// TestLeBattementPorteSaCapaciteDeStockage : le contrat est rempli par le
// battement, et la donnee traverse le magasin. Sans ce maillon la capacite ne
// quitte jamais la machine.
func TestLeBattementPorteSaCapaciteDeStockage(t *testing.T) {
	testHome(t)
	hb, e := battementDuNoeud("stockeur")
	if e != nil {
		t.Fatal(e)
	}
	if hb.StockageLibreOctets == nil {
		t.Fatal("le battement ne porte aucune capacite de stockage : la rubrique du cahier reste a cabler")
	}
	if *hb.StockageLibreOctets <= 0 {
		t.Fatalf("le battement publie %v octets, attendu un volume positif", *hb.StockageLibreOctets)
	}

	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e)
	}
	relu, vu := battementConserve("stockeur")
	if !vu {
		t.Fatal("le battement ne se relit pas dans le magasin")
	}
	if relu.StockageLibreOctets == nil {
		t.Fatal("la capacite de stockage ne traverse pas le magasin")
	}
	if *relu.StockageLibreOctets != *hb.StockageLibreOctets {
		t.Errorf("la capacite ressort differente apres le magasin : %v contre %v",
			*relu.StockageLibreOctets, *hb.StockageLibreOctets)
	}
}

// TestLeBattementNommeLeVolumeDuNoeud : la capacite annoncee est celle du volume
// qui porte la racine de l'installation, pas celle d'un dossier de passage. La
// tolerance est large : l'espace libre bouge entre les deux lectures.
func TestLeBattementNommeLeVolumeDuNoeud(t *testing.T) {
	testHome(t)
	hb, e := battementDuNoeud("volume-du-noeud")
	if e != nil {
		t.Fatal(e)
	}
	if hb.StockageLibreOctets == nil {
		t.Fatal("aucune capacite publiee")
	}
	attendu := diskFree(AidrosHome())
	if attendu < 0 {
		t.Skipf("le volume du noeud ne se lit pas sur ce poste : %v", attendu)
	}
	ecart := *hb.StockageLibreOctets - attendu
	if ecart < 0 {
		ecart = -ecart
	}
	if ecart > 1<<30 {
		t.Errorf("la capacite du battement (%v) n'est pas celle du volume du noeud (%v) : ecart %v octets",
			*hb.StockageLibreOctets, attendu, ecart)
	}
	t.Logf("capacite publiee %v octets, volume du noeud %v octets", *hb.StockageLibreOctets, attendu)
}

// TestLaLigneDuRegistreRendLaCapaciteDeStockage : la cle sort de la route sous le
// nom du contrat, jouee comme du JSON (les types du JSON, pas ceux de Go).
func TestLaLigneDuRegistreRendLaCapaciteDeStockage(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	octets := int64(42_000_000_000)
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("stockeur-du-registre", roleAgent)); e != nil {
		t.Fatal(e)
	}
	hb := battementDeTest("stockeur-du-registre", []*int{intPtr(4096)})
	hb.StockageLibreOctets = &octets
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e)
	}

	ligne := ligneDe(t, carteDuRegistre(t), "stockeur-du-registre")
	recu, presente := ligne["stockage_libre_octets"]
	if !presente {
		t.Fatalf("la ligne du noeud ne rend pas %q : la capacite detectee ne sortirait pas a l'ecran", "stockage_libre_octets")
	}
	if n, entier := recu.(float64); !entier || int64(n) != octets {
		t.Errorf("la ligne rend %v, attendu %v", recu, octets)
	}
}

// TestLaLigneDuRegistreSeTaitSurUneAbsence : un noeud qui n'a pas pu mesurer ne
// publie rien. Un zero a l'ecran se lirait « plus aucun espace libre ».
func TestLaLigneDuRegistreSeTaitSurUneAbsence(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("muet-du-disque", roleAgent)); e != nil {
		t.Fatal(e)
	}
	hb := battementDeTest("muet-du-disque", []*int{intPtr(4096)})
	hb.StockageLibreOctets = nil
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e)
	}

	ligne := ligneDe(t, carteDuRegistre(t), "muet-du-disque")
	if recu, presente := ligne["stockage_libre_octets"]; presente {
		t.Errorf("l'absence ressort sous %v : un noeud muet se lirait un disque plein", recu)
	}
}

// TestLeContratDistigueAbsenceEtZeroDuStockage : la convention que ma fabrique
// utilise. Une absence disparait du JSON, une mesure a zero reste lisible.
func TestLeContratDistigueAbsenceEtZeroDuStockage(t *testing.T) {
	brutAbsente, e := json.Marshal(NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "n1", Sante: santeAgentVivant})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(brutAbsente), "stockage_libre_octets") {
		t.Errorf("une capacite non mesuree doit disparaitre du JSON, elle est restee : %s", brutAbsente)
	}

	zero := int64(0)
	brutZero, e := json.Marshal(NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "n1",
		Sante: santeAgentVivant, StockageLibreOctets: &zero})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(brutZero), `"stockage_libre_octets":0`) {
		t.Errorf("une mesure a zero doit rester lisible comme zero, elle a disparu : %s", brutZero)
	}

	var relu NodeHeartbeat
	if e := json.Unmarshal(brutZero, &relu); e != nil {
		t.Fatalf("relire le zero : %v", e)
	}
	if relu.StockageLibreOctets == nil {
		t.Fatal("le zero est revenu nil : absence et zero sont devenus la meme chose")
	}
}

// TestLaCapaciteDeStockageNestPasUnSecret : la cle neuve traverse
// clusterSansSecrets. Un filtre muet viderait la ligne sans un bruit.
func TestLaCapaciteDeStockageNestPasUnSecret(t *testing.T) {
	if !porteUnNomDeSecret("cle_api") {
		t.Fatal("le garde des secrets ne mord plus sur cle_api : le filet ne garde plus rien")
	}
	releve := clusterSansSecrets(map[string]any{"stockage_libre_octets": int64(42)})
	if _, presente := releve["stockage_libre_octets"]; !presente {
		t.Error("clusterSansSecrets jette la capacite de stockage : le champ serait filtre avant l'ecran")
	}
}
