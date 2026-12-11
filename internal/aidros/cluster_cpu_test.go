package aidros

import (
	"encoding/json"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// cluster_cpu_test.go — la rubrique « CPU » du cahier des missions (ligne 657).
// Écrit AVANT la mesure sur une machine réelle : les filets 8 et 9 jouent sur
// CETTE machine, les autres jugent la fabrication sans elle.

func TestCpuFabricueRienSurRien(t *testing.T) {
	if c := cpuFabricue(infoProcesseurLu{}, 0, ""); c != nil {
		t.Errorf("rien de lu, coeursRuntime = 0 : %v inventé, attendu nil", *c)
	}
}

func TestCpuFabricueDitCeQuiEstLu(t *testing.T) {
	mhz := 4200
	lu := infoProcesseurLu{
		Nom:                "AMD Ryzen 9 7950X3D 16-Core Processor",
		Identifiant:        "AMD64 Family 25 Model 97 Stepping 2",
		Vendeur:            "AuthenticAMD",
		FrequenceMHz:       mhz,
		Fournisseur:        fournisseurProcesseurRegistre,
		CoeursPhysiquesLus: 16,
	}
	c := cpuFabricue(lu, 32, "amd64")
	if c == nil {
		t.Fatal("un processeur lu ressort nil")
	}
	if c.Nom != lu.Nom {
		t.Errorf("le nom lu ne ressort pas : %q", c.Nom)
	}
	if c.JeuInstructions != "AMD64" {
		t.Errorf("le jeu d'instructions lu ne ressort pas : %q, attendu « AMD64 »", c.JeuInstructions)
	}
	if c.CoeursLogiques != 32 {
		t.Errorf("coeurs_logiques = %d, attendu 32", c.CoeursLogiques)
	}
	if c.FrequenceMHz == nil || *c.FrequenceMHz != mhz {
		t.Errorf("frequence_mhz = %v, attendu %d", c.FrequenceMHz, mhz)
	}
	if c.CoeursPhysiques == nil || *c.CoeursPhysiques != 16 {
		t.Errorf("coeurs_physiques = %v, attendu 16", c.CoeursPhysiques)
	}
	if c.Assurance != assuranceConstruitNonTeste {
		t.Errorf("assurance = %q, attendu %q : la voie n'est pas prouvée sur toute machine", c.Assurance, assuranceConstruitNonTeste)
	}
	if c.Fournisseur != fournisseurProcesseurRegistre+"+"+fournisseurProcesseurRuntime {
		t.Errorf("le fournisseur ne nomme pas les deux voies : %q", c.Fournisseur)
	}
	if c.Avis != "" {
		t.Errorf("tout est mesuré et l'avis parle quand même : %q", c.Avis)
	}
}

// TestLeJeuDInstructionsNeSInventePas : le registre ne rend pas toujours un
// Identifier. Le repli est le jeu du système qui compile, jamais une devinette.
func TestLeJeuDInstructionsNeSInventePas(t *testing.T) {
	if got := jeuDInstructions(""); got != "" {
		t.Errorf("identifier vide : %q rendu, attendu vide", got)
	}
	if got := jeuDInstructions("ARM family 8 Model 0"); got != "ARM" {
		t.Errorf("identifier ARM : %q rendu", got)
	}
	c := cpuFabricue(infoProcesseurLu{Nom: "sans identifiant", Fournisseur: fournisseurProcesseurLinux}, 4, "arm64")
	if c == nil {
		t.Fatal("nil")
	}
	if c.JeuInstructions != "arm64" {
		t.Errorf("pas d'identifier lu : %q rendu, attendu le repli %q", c.JeuInstructions, "arm64")
	}
}

// TestLesCoeursPhysiquesNeDepassentPasLesLogiques : une voie qui rend plus de
// physiques que de logiques raconte une autre histoire (une machine virtuelle
// publie des identifiants de cœurs sans être des cœurs). Elle ne se peint pas.
func TestLesCoeursPhysiquesNeDepassentPasLesLogiques(t *testing.T) {
	for _, cas := range []struct {
		nom        string
		physiques  int
		logiques   int
		attenduNil bool
	}{
		{"physiques sous logiques", 8, 16, false},
		{"physiques egaux a logiques", 16, 16, true},
		{"physiques au dessus de logiques", 24, 16, true},
		{"physiques absents", 0, 16, true},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			c := cpuFabricue(infoProcesseurLu{
				Nom:                "x",
				Fournisseur:        fournisseurProcesseurRegistre,
				CoeursPhysiquesLus: cas.physiques,
			}, cas.logiques, "amd64")
			if c == nil {
				t.Fatal("nil")
			}
			if cas.attenduNil && c.CoeursPhysiques != nil {
				t.Errorf("coeurs_physiques = %d rendu pour %d logiques : la valeur ne se peint pas", *c.CoeursPhysiques, cas.logiques)
			}
			if !cas.attenduNil && (c.CoeursPhysiques == nil || *c.CoeursPhysiques != cas.physiques) {
				t.Errorf("coeurs_physiques = %v, attendu %d", c.CoeursPhysiques, cas.physiques)
			}
		})
	}
}

func TestFournisseurSoudeDuProcesseur(t *testing.T) {
	if got := fournisseurSoude("", fournisseurProcesseurRegistre); got != fournisseurProcesseurRegistre {
		t.Errorf("voie seule : %q", got)
	}
	if got := fournisseurSoude(fournisseurProcesseurRegistre, ""); got != fournisseurProcesseurRegistre {
		t.Errorf("source vide : %q rendu, un nom ne se vole pas a une mesure absente", got)
	}
	if got := fournisseurSoude(fournisseurProcesseurRegistre, fournisseurProcesseurRegistre); got != fournisseurProcesseurRegistre {
		t.Errorf("doublon : %q rendu, attendu une seule fois", got)
	}
	if got := fournisseurSoude(fournisseurProcesseurRegistre, fournisseurProcesseurRuntime); got != fournisseurProcesseurRegistre+"+"+fournisseurProcesseurRuntime {
		t.Errorf("soudure : %q", got)
	}
}

// TestLesVoiesDeRelevePortentDesNomsDistincts : la phrase du cahier, ligne 680,
// portée au processeur. Sept voies, sept noms ; l'oublier ferait croire qu'un
// relevé vient d'un autre.
func TestLesVoiesDeRelevePortentDesNomsDistincts(t *testing.T) {
	toutes := []string{
		fournisseurProcesseurRegistre,
		fournisseurProcesseurRuntime,
		fournisseurProcesseurLinux,
		fournisseurProcesseurDarwin,
		fournisseurProcesseurInfoLogiques,
		fournisseurProcesseurTempsKernel32,
		fournisseurProcesseurProcStat,
	}
	vus := map[string]bool{}
	for _, s := range toutes {
		if strings.TrimSpace(s) == "" {
			t.Fatal("une voie de relevé du processeur est vide")
		}
		if vus[s] {
			t.Errorf("deux voies portent le même nom %q", s)
		}
		vus[s] = true
	}
	for _, carte := range []string{
		fournisseurCarteVram, fournisseurCarteNvidia, fournisseurCarteAmdSmi, fournisseurCarteRocmSmi,
		fournisseurCarteIoreg, fournisseurCarteStrata, fournisseurCarteLlama, fournisseurCompteursWindows,
		fournisseurAdlTemperature, fournisseurPiloteWmi,
	} {
		if vus[carte] {
			t.Errorf("la voie du processeur %q porte le nom d'une voie de carte GPU", carte)
		}
	}
}

// TestAvisDuProcesseurNommeLaVoieDuNom : l'avis doit dire QUELLE voie n'a pas su
// compter les cœurs physiques. La chaîne soudée (« registre-hardware +
// go-runtime ») ne le dirait pas : go-runtime n'a jamais été question.
func TestAvisDuProcesseurNommeLaVoieDuNom(t *testing.T) {
	c := cpuFabricue(infoProcesseurLu{Nom: "x", Fournisseur: fournisseurProcesseurDarwin}, 8, "arm64")
	if c == nil {
		t.Fatal("nil")
	}
	if !strings.Contains(c.Avis, fournisseurProcesseurDarwin) {
		t.Errorf("l'avis ne nomme pas la voie : %q", c.Avis)
	}
	if strings.Contains(c.Avis, fournisseurProcesseurRuntime) {
		t.Errorf("l'avis cite la voie soudée et non la voie du nom : %q", c.Avis)
	}
	if !strings.Contains(c.Avis, "cœurs physiques") {
		t.Errorf("l'avis ne dit pas ce qui manque : %q", c.Avis)
	}
}

// TestLeProcesseurDeCetteMachineEstLu : filet VIVANT, sur la machine qui joue.
// C'est la voie réelle, pas un cas d'école.
func TestLeProcesseurDeCetteMachineEstLu(t *testing.T) {
	lu := lisProcesseurDuSysteme()
	if strings.TrimSpace(lu.Fournisseur) == "" {
		t.Fatal("aucune voie de relevé n'a été tentée")
	}
	if strings.TrimSpace(lu.Nom) == "" && lu.CoeursLogiquesLus == 0 {
		t.Errorf("la voie %q n'a rien rendu : ni nom, ni compte de processeurs", lu.Fournisseur)
	}
	c := cpuDuNoeud("machette")
	if c == nil {
		t.Fatalf("cpuDuNoeud rend nil sur une machine qui a un processeur ; lu : %+v", lu)
	}
	if c.NodeID != "machette" {
		t.Errorf("le processeur est publié pour %q, l'Agent est « machette »", c.NodeID)
	}
	if c.CoeursLogiques != runtime.NumCPU() {
		t.Errorf("coeurs_logiques = %d, runtime.NumCPU() = %d", c.CoeursLogiques, runtime.NumCPU())
	}
	if c.Assurance != assuranceConstruitNonTeste {
		t.Errorf("assurance = %q", c.Assurance)
	}
	if c.CoeursPhysiques == nil {
		t.Logf("coeurs_physiques absent sur cette machine : la voie ne l'a pas compté")
	} else {
		if *c.CoeursPhysiques <= 0 {
			t.Errorf("coeurs_physiques = %d : la voie de comptage a rendu un nombre non physique", *c.CoeursPhysiques)
		}
		if *c.CoeursPhysiques > c.CoeursLogiques {
			t.Errorf("coeurs_physiques = %d pour %d logiques", *c.CoeursPhysiques, c.CoeursLogiques)
		}
	}
	frequence := "absente"
	if c.FrequenceMHz != nil {
		frequence = strconv.Itoa(*c.FrequenceMHz) + " MHz"
	}
	physiques := "non comptes"
	if c.CoeursPhysiques != nil {
		physiques = strconv.Itoa(*c.CoeursPhysiques) + " cœurs"
	}
	t.Logf("processeur lu sur cette machine : nom=%q jeu=%q logiques=%d physiques=%s frequence=%s voie=%q",
		c.Nom, c.JeuInstructions, c.CoeursLogiques, physiques, frequence, c.Fournisseur)
}

// TestLeBattementPorteSonProcesseur : le contrat est rempli par le battement,
// sinon la donnée ne quitte jamais la machine (la leçon du 10/12, unité ⑤ : le
// lecteur vivait, la source parlait, le fil n'existait pas).
func TestLeBattementPorteSonProcesseur(t *testing.T) {
	testHome(t)
	hb, e := battementDuNoeud("batteur")
	if e != nil {
		t.Fatal(e)
	}
	if hb.Cpu == nil {
		t.Fatal("le battement ne porte pas de processeur : la rubrique CPU du cahier reste à câbler")
	}
	if hb.Cpu.NodeID != "batteur" {
		t.Errorf("le processeur du battement est publié pour %q", hb.Cpu.NodeID)
	}
	if hb.Cpu.CoeursLogiques != runtime.NumCPU() {
		t.Errorf("le battement rend %d cœurs, runtime.NumCPU() = %d", hb.Cpu.CoeursLogiques, runtime.NumCPU())
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e)
	}
	relu, vu := battementConserve("batteur")
	if !vu {
		t.Fatal("le battement ne se relit pas dans le magasin")
	}
	if relu.Cpu == nil {
		t.Fatal("le processeur ne traverse pas le magasin")
	}
	if relu.Cpu.Nom != hb.Cpu.Nom || relu.Cpu.CoeursLogiques != hb.Cpu.CoeursLogiques {
		t.Errorf("le processeur ressort différent : %q/%d contre %q/%d",
			relu.Cpu.Nom, relu.Cpu.CoeursLogiques, hb.Cpu.Nom, hb.Cpu.CoeursLogiques)
	}
}

// TestLaVueDuHubRendLeProcesseurDuNoeud : chaque champ que la vue écrit doit
// sortir sous ce nom exact, joué comme du JSON (les types de la vue, pas Go).
func TestLaVueDuHubRendLeProcesseurDuNoeud(t *testing.T) {
	testHome(t)
	hb := battementDeTest("cpu-du-noeud", []*int{intPtr(6000)})
	hb.Cpu = &CPUResource{
		SchemaVersion:   schemaVersion,
		NodeID:          "cpu-du-noeud",
		Fournisseur:     fournisseurProcesseurRegistre + "+" + fournisseurProcesseurRuntime,
		Nom:             "AMD Ryzen 9 7950X3D",
		JeuInstructions: "AMD64",
		Assurance:       assuranceConstruitNonTeste,
		CoeursLogiques:  32,
		FrequenceMHz:    intPtr(4200),
		CoeursPhysiques: intPtr(16),
		Avis:            "avis de la voie",
	}
	mat := carteDuNoeud("cpu-du-noeud", hb)
	objet, ok := mat[cleCpu].(map[string]any)
	if !ok {
		t.Fatalf("la vue ne rend pas d'objet %q : %v", cleCpu, mat[cleCpu])
	}
	attendues := map[string]any{
		"nom":              "AMD Ryzen 9 7950X3D",
		"fournisseur":      fournisseurProcesseurRegistre + "+" + fournisseurProcesseurRuntime,
		"jeu_instructions": "AMD64",
		"assurance":        assuranceConstruitNonTeste,
		"coeurs_logiques":  32,
		"frequence_mhz":    4200,
		"coeurs_physiques": 16,
		"avis":             "avis de la voie",
	}
	for cle, valeur := range attendues {
		recu, presente := objet[cle]
		if !presente {
			t.Errorf("la vue ne rend pas %q", cle)
			continue
		}
		if recu != valeur {
			t.Errorf("%q = %v, attendu %v", cle, recu, valeur)
		}
	}
	if len(objet) != len(attendues) {
		t.Errorf("la vue rend %d clés de processeur, attendu %d : %v", len(objet), len(attendues), objet)
	}

	// La seconde passe joue le JSON PUBLIC : les pointeurs du contrat doivent
	// ressortir par le nom de leur clé, et un test qui ne jugerait que la table
	// Go ne prouverait rien sur ce que le navigateur reçoit (la règle du 1/11).
	brut, err := json.Marshal(mat)
	if err != nil {
		t.Fatalf("la matière ne se sérialise pas : %v", err)
	}
	var recu map[string]any
	if err := json.Unmarshal(brut, &recu); err != nil {
		t.Fatalf("la matière ne se relit pas : %v", err)
	}
	apres, ok := recu[cleCpu].(map[string]any)
	if !ok {
		t.Fatalf("après JSON, plus d'objet %q : %v", cleCpu, recu[cleCpu])
	}
	for cle := range attendues {
		if _, presente := apres[cle]; !presente {
			t.Errorf("après JSON, la clé %q a disparu du processeur", cle)
		}
	}
	if n, ok := apres["frequence_mhz"].(float64); !ok || int(n) != 4200 {
		t.Errorf("après JSON, frequence_mhz = %v, attendu 4200", apres["frequence_mhz"])
	}
	if n, ok := apres["coeurs_physiques"].(float64); !ok || int(n) != 16 {
		t.Errorf("après JSON, coeurs_physiques = %v, attendu 16", apres["coeurs_physiques"])
	}
}

// TestUnNoeudSansProcesseurGardeSaLigne : un nœud d'hier, qui n'a jamais envoyé
// de processeur, garde sa ligne SANS clé cpu. L'absence reste absence : la vue
// n'a pas à peindre un processeur vide.
func TestUnNoeudSansProcesseurGardeSaLigne(t *testing.T) {
	testHome(t)
	hb := battementDeTest("muet-du-cpu", []*int{intPtr(6000)})
	hb.Cpu = nil
	mat := carteDuNoeud("muet-du-cpu", hb)
	if _, presente := mat[cleCpu]; presente {
		t.Errorf("un nœud sans processeur publié rend une clé %q : %v", cleCpu, mat[cleCpu])
	}
	for _, cle := range []string{cleCartes, cleBaux, cleTaches, cleMoteurs} {
		if _, presente := mat[cle]; !presente {
			t.Errorf("la clé %q a disparu de la ligne d'un nœud sans processeur", cle)
		}
	}
	if v := vramDesCartes(cartesDuBattement(hb)); v == nil {
		t.Error("la VRAM de ce nœud est partie avec le processeur")
	}
}

// TestLAgregeDuClusterCompteLesProcesseurs : six nœuds, deux portant le MÊME
// processeur (le cluster est fait de machines pareilles), un sans nom, un muet,
// et un modèle qui trie AVANT les autres (posé en dernier : sans tri, la liste
// ressort dans l'ordre d'arrivée et le garde de tri ne mordrait pas).
func TestLAgregeDuClusterCompteLesProcesseurs(t *testing.T) {
	testHome(t)
	lignes := []map[string]any{
		ligneAvecProcesseur(t, "premier", "AMD Ryzen 9 7950X3D", 32),
		ligneAvecProcesseur(t, "deuxieme", "AMD Ryzen 9 7950X3D", 32),
		ligneAvecProcesseur(t, "troisieme", "Apple M2 Pro", 12),
		ligneAvecProcesseur(t, "quatrieme", "   ", 8),
		ligneAvecProcesseur(t, "cinquieme", "", 0),
		ligneAvecProcesseur(t, "sixieme", "AMD EPYC 7302", 4),
	}
	agregat := materielDuCluster(lignes)
	if n, _ := entierDeLaCle(agregat, cleCpuTotal); n != 6 {
		t.Errorf("%s = %d, attendu 6 nœuds", cleCpuTotal, n)
	}
	if n, _ := entierDeLaCle(agregat, cleCpuCoeurs); n != 88 {
		t.Errorf("%s = %d, attendu 88 cœurs logiques", cleCpuCoeurs, n)
	}
	modeles, ok := agregat[cleCpuModeles].([]string)
	if !ok {
		t.Fatalf("%s n'est pas une liste de chaînes : %T", cleCpuModeles, agregat[cleCpuModeles])
	}
	if len(modeles) != 3 {
		t.Errorf("%s = %v, attendu 3 modèles distincts sans doublon", cleCpuModeles, modeles)
	}
	assistees := []string{"AMD EPYC 7302", "AMD Ryzen 9 7950X3D", "Apple M2 Pro"}
	for i := range assistees {
		if i >= len(modeles) || modeles[i] != assistees[i] {
			t.Errorf("%s[%d] = %v, attendu l'ordre trié %v", cleCpuModeles, i, modeles, assistees)
			break
		}
	}
	if n, _ := entierDeLaCle(agregat, "cpu_modeles_total"); n != 3 {
		t.Errorf("cpu_modeles_total = %d, attendu 3", n)
	}
	if n, _ := entierDeLaCle(agregat, "cpu_nommes"); n != 4 {
		t.Errorf("cpu_nommes = %d, attendu 4 : «    » se vide donc ne compte pas", n)
	}
}

// ligneAvecProcesseur : une ligne de registre telle que le registre la construit
// AVANT de la publier. L'agrégat tourne sur ces objets en mémoire (c'est le
// chemin réel : carteDuNoeud puis materielDuCluster, la sérialisation vient
// après) — un aller-retour JSON ici changerait les types (int → float64) et
// ferait rougir un code juste, ce qui n'est pas une preuve.
func ligneAvecProcesseur(t *testing.T, nodeID, nom string, coeurs int) map[string]any {
	t.Helper()
	hb := NodeHeartbeat{
		SchemaVersion: schemaVersion,
		NodeID:        nodeID,
		Date:          "2026-12-11T08:00:00Z",
		Sante:         santeAgentVivant,
	}
	if coeurs > 0 || nom != "" {
		hb.Cpu = &CPUResource{
			SchemaVersion:   schemaVersion,
			NodeID:          nodeID,
			Fournisseur:     fournisseurProcesseurRegistre,
			Nom:             nom,
			JeuInstructions: "amd64",
			Assurance:       assuranceConstruitNonTeste,
			CoeursLogiques:  coeurs,
		}
	}
	mat := carteDuNoeud(nodeID, hb)
	return map[string]any{cleMateriel: mat}
}
