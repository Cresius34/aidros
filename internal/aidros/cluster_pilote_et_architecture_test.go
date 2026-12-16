package aidros

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// Filets de l'unité « architecture et pilote » de la MISSION 07 du cahier,
// rubrique RESSOURCES À DÉTECTER (l.655-667) : « GPU », « VRAM », « backend de
// calcul », « versions de pilotes ». Le contrat portait les deux champs depuis
// le dépôt du cluster (contracts.go:127,134) et AUCUNE voie ne les remplissait :
// relu 11/12, `git grep -e "Pilote" -e "Architecture" -- internal` ne rendait
// que les deux lignes du contrat. Un contrat conforme et une donnée jamais née :
// le même trou que le fournisseur la veille (la source parlait, le fil
// n'existait pas).
//
// Ces filets jugent la CHAÎNE COMPLÈTE, pas un morceau : la fabrique de la carte
// (l'outil qui sait), le battement qui traverse (la ressource du contrat), la
// vue du Hub qui rend, la carte du poste réel qui nomme son pilote. Le 10/12 a
// montré que juger un seul de ces maillons laisse les autres libres.

func TestLeReleveDUnOutilQuiNeSaitPasNeDevientPasUneVersion(t *testing.T) {
	for _, dit := range []string{
		"N/A",
		"n/a",
		"Not Available",
		"[Not Supported]",
		"not supported",
		"Unknown",
		"   ",
		"",
	} {
		if got := texteDuReleve(dit); got != "" {
			t.Errorf("%q est une absence dans la langue de l'outil et ressort %q : l'écran peindrait une version de pilote inventée", dit, got)
		}
	}
	for _, dit := range []string{
		"32.0.32029.2010",
		"gfx1201",
		" 6.14.4 ",
		"26.20.1300.0",
	} {
		want := strings.TrimSpace(dit)
		if got := texteDuReleve(dit); got != want {
			t.Errorf("relevé %q rendu %q, attendu %q", dit, got, want)
		}
	}
}

// TestLesCartesAmdNommentLeurArchitectureEtLeurPilote : la sortie d'un
// `amd-smi static` réel (doc AMD, sections DRIVER et ASIC de l'exemple
// d'amd-smi static) joue les deux noms. La table est jouée DEUX FOIS parce que
// deux versions de l'outil écrivent l'absence avec deux mots différents, et que
// l'une des deux cartes la dit — une carte muette doit rester muette.
func TestLesCartesAmdNommentLeurArchitectureEtLeurPilote(t *testing.T) {
	const statiqueAvecTout = `[
	  {"gpu": 0, "asic": {"market_name": "AMD Instinct MI300A", "target_graphics_version": "gfx942"}, "driver": {"name": "amdgpu", "version": "6.14.4"}},
	  {"gpu": 1, "asic": {"market_name": "Radeon RX 7800 XT", "target_graphics_version": "gfx1101"}, "driver": {"name": "amdgpu", "version": "6.10.1"}}
	]`
	noms, statique := nomsEtStatiqueDeAmd(amdParseJSON([]byte(statiqueAvecTout)))
	if len(noms) != 2 {
		t.Fatalf("les noms de cartes ont été perdus en chemin : %v", noms)
	}
	if got := statique[0].arch; got != "gfx942" {
		t.Errorf("architecture de la carte 0 : %q, attendu gfx942", got)
	}
	if got := statique[0].pilote; got != "6.14.4" {
		t.Errorf("pilote de la carte 0 : %q, attendu 6.14.4", got)
	}
	if got := statique[1].arch; got != "gfx1101" {
		t.Errorf("la carte 1 ne rend pas sa propre architecture : %q", got)
	}
	if got := statique[1].pilote; got != "6.10.1" {
		t.Errorf("la carte 1 ne rend pas son propre pilote : %q", got)
	}

	// Deux versions de l'outil écrivent l'absence avec deux mots différents ;
	// une carte muette doit rester muette, et garder son nom.
	const sortieMuet = `[
	  {"gpu": 0, "asic": {"market_name": "Radeon Graphics", "target_graphics_version": "N/A"}, "driver": {"name": "amdgpu", "version": "Not Available"}}
	]`
	nomsMuet, statiqueMuet := nomsEtStatiqueDeAmd(amdParseJSON([]byte(sortieMuet)))
	if len(statiqueMuet) != 0 {
		t.Errorf("une carte dont amd-smi dit N/A reçoit quand même un relevé : %v", statiqueMuet)
	}
	if nom := nomsMuet[0]; nom != "Radeon Graphics" {
		t.Errorf("le nom de la carte a été perdu en chemin : %q", nom)
	}
}

// TestLArchitectureSortDeLEnumerationDuMoteur : strata-device annonce « arch
// gfx1201 » sur CE poste (joué 11/12 : `strata-device.exe --list-devices` rend
// « arch gfx1201, 31.9 GiB, wave32 »). C'est la seule voie d'architecture d'une
// machine AMD sous Windows, où amd-smi n'est jamais lancé (issue #259).
func TestLArchitectureSortDeLEnumerationDuMoteur(t *testing.T) {
	const sortie = "device 0: AMD Radeon AI PRO R9700\n  arch gfx1201, 31.9 GiB, wave32\ndevice 1: Radeon Graphics\n  arch gfx1151, 2.0 GiB, wave32\n"
	devs := parseStrataDevices(sortie)
	if len(devs) != 2 {
		t.Fatalf("2 devices attendus, obtenu %d", len(devs))
	}
	if got, _ := devs[0]["arch"].(string); got != "gfx1201" {
		t.Errorf("l'architecture du device 0 ne sort pas de l'énumération : %q", got)
	}
	if got, _ := devs[1]["arch"].(string); got != "gfx1151" {
		t.Errorf("l'architecture du device 1 ne sort pas de l'énumération : %q", got)
	}
	if got, _ := devs[0]["name"].(string); got != "AMD Radeon AI PRO R9700" {
		t.Errorf("le nom lu par l'énumération a bougé : %q", got)
	}
}

// TestLeBattementTraverseLePiloteEtLArchitecture : la ressource du contrat. Un
// map de relevé qui porte les deux clés doit donner un GPUResource qui les dit,
// et un map muet doit les laisser vides — pas « N/A », pas la valeur de la carte
// d'à côté.
func TestLeBattementTraverseLePiloteEtLArchitecture(t *testing.T) {
	pleine := ressourceGPUduBattement(0, "poste-1", map[string]any{
		"name":  "AMD Radeon AI PRO R9700",
		"total": 32624, "used": 27893, "util": 9, "temp": 0,
		"provider": fournisseurCarteStrata,
		"driver":   "32.0.32029.2010",
		"arch":     "gfx1201",
	}, nil)
	if pleine.Pilote != "32.0.32029.2010" {
		t.Errorf("le pilote du relevé n'atteint pas le contrat : %q", pleine.Pilote)
	}
	if pleine.Architecture != "gfx1201" {
		t.Errorf("l'architecture du relevé n'atteint pas le contrat : %q", pleine.Architecture)
	}

	muette := ressourceGPUduBattement(1, "poste-1", map[string]any{
		"name": "Carte sans releve", "total": 1024, "used": 0,
		"driver": "   ", "arch": "N/A",
	}, nil)
	if muette.Pilote != "" {
		t.Errorf("une carte muette reçoit un pilote : %q", muette.Pilote)
	}
	if muette.Architecture != "" {
		t.Errorf("une carte muette reçoit une architecture : %q", muette.Architecture)
	}
}

// TestLaVueDuHubRendLePiloteEtLArchitecture : la clé doit SORTIR, sinon la carte
// du Hub n'a rien à lire. « architecture » se lit toujours (le contrat la porte
// sans omitempty, contrats.go:127) ; « pilote » ne sort que mesuré, comme la
// charge et la température depuis le 10/12.
func TestLaVueDuHubRendLePiloteEtLArchitecture(t *testing.T) {
	avec := carteDeLaGPU(GPUResource{
		SchemaVersion: schemaVersion,
		GpuID:         "gpu-0",
		NodeID:        "n1",
		Nom:           "AMD Radeon AI PRO R9700",
		Architecture:  "gfx1201",
		Pilote:        "32.0.32029.2010",
	})
	if got := avec["architecture"]; got != "gfx1201" {
		t.Errorf("la vue du Hub ne rend pas l'architecture : %v", got)
	}
	if got := avec["pilote"]; got != "32.0.32029.2010" {
		t.Errorf("la vue du Hub ne rend pas le pilote : %v", got)
	}

	sans := carteDeLaGPU(GPUResource{GpuID: "gpu-1", NodeID: "n1"})
	if _, posee := sans["pilote"]; posee {
		t.Error("la vue rend un pilote pour une carte qui n'en a pas : l'écran peindrait une version inventée")
	}
	if got, posee := sans["architecture"]; !posee {
		t.Error("la clé architecture disparaît de la vue : le JS n'aurait plus rien à lire")
	} else if got != "" {
		t.Errorf("une carte muette invente une architecture : %v", got)
	}
}

// TestTouteCarteDeCePosteNommeSonPilote : la voie RÉELLE. Sur cette machine,
// c'est WMI qui connaît le pilote (les compteurs de performance ne nomment pas
// leur carte : PnpDeviceID et Description rendus vides, mesuré 11/12) et
// strata-device qui connaît l'architecture. Le filet saute quand la télémétrie
// est coupée ou qu'aucun chemin n'est praticable, comme vram_live_test.go.
func TestTouteCarteDeCePosteNommeSonPilote(t *testing.T) {
	if gpuTelemetryOff() {
		t.Skip("AJEAN_GPU_TELEMETRY=off : la télémétrie est coupée à la source")
	}
	if len(cheminsGPUPraticables()) == 0 {
		t.Skip("aucun chemin d'échantillonnage GPU praticable sur cette machine")
	}
	gpus := sampleVramGPUs()
	if len(gpus) == 0 {
		t.Skip("aucune carte rendue par les voies praticables de cette machine")
	}
	applyWindowsDedicatedUsage(gpus)
	for _, g := range gpus {
		donneSonPilote(g)
	}

	nommés := 0
	for _, g := range gpus {
		nom, _ := g["name"].(string)
		pilote, _ := g["driver"].(string)
		if strings.TrimSpace(pilote) == "" {
			t.Logf("la carte %q ne nomme pas son pilote", nom)
			continue
		}
		nommés++
		source, _ := g["provider"].(string)
		if !strings.Contains(source, fournisseurPiloteWmi) {
			t.Errorf("la carte %q rend un pilote (%s) sans nommer qui l'a lu : provider = %q", nom, pilote, source)
		}
	}
	if nommés == 0 {
		t.Skip("aucune carte de cette machine ne nomme son pilote : WMI n'a rien rendu, rien à juger")
	}
	if arches := cartesAvecArchitecture(gpus); arches == 0 {
		t.Logf("%d carte(s) nomment leur pilote, aucune ne nomme son architecture (voie d'énumération hors service)", nommés)
	} else {
		t.Logf("%d carte(s) : pilote et architecture nommés", nommés)
	}
}

// TestLaSixiemeColonneDeNvidiaSmiDevientLePilote : la requête demande
// driver_version en sixième position. Une sortie de six colonnes doit rendre le
// pilote, et une sortie de CINQ (un nvidia-smi d'avant, ou une version qui tait
// ce champ) doit rendre la carte sans rien inventer — la raison pour laquelle le
// parseur ne teste plus une longueur égale mais une longueur suffisante.
func TestLaSixiemeColonneDeNvidiaSmiDevientLePilote(t *testing.T) {
	const sixColonnes = "NVIDIA GeForce RTX 5060 Ti, 12288, 4096, 37, 61, 566.36\n"
	cartes := cartesDeNvidiaSmi([]byte(sixColonnes))
	if len(cartes) != 1 {
		t.Fatalf("une carte de six colonnes attendue, obtenu %v", cartes)
	}
	if got, _ := cartes[0]["driver"].(string); got != "566.36" {
		t.Errorf("le pilote ne sort pas de la sixième colonne : %v", cartes[0]["driver"])
	}

	const cinqColonnes = "NVIDIA GeForce RTX 4060, 8192, 1024, 12, 55\n"
	anciennes := cartesDeNvidiaSmi([]byte(cinqColonnes))
	if len(anciennes) != 1 {
		t.Fatalf("une sortie de cinq colonnes doit rester lisible, obtenu %v", anciennes)
	}
	if _, posee := anciennes[0]["driver"]; posee {
		t.Errorf("une carte dont nvidia-smi ne rend pas le pilote reçoit %v", anciennes[0]["driver"])
	}

	const nonPris = "NVIDIA GeForce RTX 4060, 8192, 1024, 12, 55, [Not Supported]\n"
	muettes := cartesDeNvidiaSmi([]byte(nonPris))
	if len(muettes) != 1 {
		t.Fatalf("la carte non prise en compte doit rester lisible, obtenu %v", muettes)
	}
	if got, _ := muettes[0]["driver"].(string); got != "" {
		t.Errorf("« [Not Supported] » ressort comme une version de pilote : %q", got)
	}
}

// TestLePiloteSortDeLaSortieDeRocmSmi : la voie Linux/ROCm. --showdriverversion
// est demandé pour ça. La clé de la sortie s'écrit avec un ESPACE
// (« driver version ») : un parseur qui chercherait « driver_version » rendrait
// une carte sans pilote, sans un mot de plainte.
func TestLePiloteSortDeLaSortieDeRocmSmi(t *testing.T) {
	const avecPilote = `{"card0": {"Driver Version": "6.14.1", "Vram Total Used Memory (B)": "1", "Vram Total Memory (B)": "2", "GPU use (%)": "3", "Temperature (Celsius)": "0 (label:1)"}}`
	cartes := rocmParseJSON([]byte(avecPilote))
	if len(cartes) != 1 {
		t.Fatalf("une carte attendue, obtenu %v", cartes)
	}
	if got, _ := cartes[0]["driver"].(string); got != "6.14.1" {
		t.Errorf("le pilote ne sort pas de la sortie de rocm-smi : %v", cartes[0]["driver"])
	}

	const muet = `{"card0": {"Driver Version": "N/A", "Vram Total Used Memory (B)": "1", "Vram Total Memory (B)": "2", "GPU use (%)": "3", "Temperature (Celsius)": "0 (label:1)"}}`
	muettes := rocmParseJSON([]byte(muet))
	if len(muettes) != 1 {
		t.Fatalf("la carte muette doit rester lisible, obtenu %v", muettes)
	}
	if _, posee := muettes[0]["driver"]; posee {
		t.Errorf("« N/A » de rocm-smi ressort comme un pilote : %v", muettes[0]["driver"])
	}
}

// TestLePiloteNeQuestEmpruntePasALaCarteDacote : la CLÉ d'appariement est le NOM
// de la carte. Le LUID des compteurs de performance ne porte aucun nom (mesuré
// 11/12 : PnpDeviceID et Description rendus vides), donc apparier par l'ordre
// d'énumération serait une coïncidence qui prêterait le pilote d'une carte à une
// autre. Le cache est semé à la main : le filet juge la règle, pas PowerShell.
func TestLePiloteNeQuestEmpruntePasALaCarteDacote(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("la voie WMI n'existe que sur Windows")
	}
	pilotesMu.Lock()
	avant, avantAt := pilotesParNom, pilotesAt
	pilotesParNom = map[string]string{"AMD Radeon AI PRO R9700": "32.0.32029.2010"}
	pilotesAt = time.Now()
	pilotesMu.Unlock()
	defer func() {
		pilotesMu.Lock()
		pilotesParNom, pilotesAt = avant, avantAt
		pilotesMu.Unlock()
	}()

	connue := map[string]any{"name": "AMD Radeon AI PRO R9700", "provider": fournisseurCarteStrata}
	donneSonPilote(connue)
	if got, _ := connue["driver"].(string); got != "32.0.32029.2010" {
		t.Errorf("la carte que WMI connaît ne reçoit pas son pilote : %v", connue["driver"])
	}
	if source, _ := connue["provider"].(string); !strings.Contains(source, fournisseurPiloteWmi) {
		t.Errorf("le pilote est posé sans que WMI soit nommé : provider = %q", source)
	}

	inconnue := map[string]any{"name": "Carte que WMI ne nomme pas", "provider": fournisseurCarteStrata}
	donneSonPilote(inconnue)
	if _, posee := inconnue["driver"]; posee {
		t.Errorf("une carte que WMI ne nomme pas emprunte le pilote d'une autre : %v", inconnue["driver"])
	}
	if source, _ := inconnue["provider"].(string); strings.Contains(source, fournisseurPiloteWmi) {
		t.Errorf("WMI est nommé comme source d'un pilote que cette carte n'a pas : %q", source)
	}
}

// TestChaqueVoieDemandeLePilote : les parseurs sont joués ci-dessus, la DEMANDE
// ne l'est nulle part. Retirer driver_version de la requête nvidia-smi, ou
// --showdriverversion de celle de rocm-smi, ferait disparaître le pilote de
// l'écran et laisserait tous les filets de parsing VERTS — ils ne voient que la
// sortie qu'on leur prête. Ce filet lit la commande, là où elle est écrite.
func TestChaqueVoieDemandeLePilote(t *testing.T) {
	for _, voie := range []struct {
		fichier, fonction, drapeau, nom string
	}{
		{"web_api.go", "sampleVramGPUs", "driver_version", "nvidia-smi"},
		{"backend_gpu_rocm.go", "rocmVramGPUs", "--showdriverversion", "rocm-smi"},
	} {
		corps := corpsDeFonction(t, voie.fichier, voie.fonction)
		if !strings.Contains(corps, voie.drapeau) {
			t.Errorf("%s ne demande plus %s : le pilote disparaîtra de l'écran sans qu'un seul filet de parsing le dise", voie.nom, voie.drapeau)
		}
	}
	corps := corpsDeFonction(t, "backend_gpu_amd.go", "amdLireLeStatique")
	if !strings.Contains(corps, `"static"`) {
		t.Error("amd-smi n'est plus lu en mode static : l'architecture et le pilote n'ont plus de source")
	}
}

// TestLEnumerationReelleDuMoteurDonneSonArchitecture : la voie d'architecture
// jouée sur le binaire VIVANT de ce poste. Le moteur résolu pour la télémétrie
// est llama-server (mesuré 11/12 : engineBin -> data\backends\engine\b12257\
// llama-server.exe), qui ne rend pas de ligne « arch » ; l'architecture ne sort
// donc que d'un strata-device. Sans ce filet, la chaîne de l'architecture serait
// verte sur une fixture et muette en production.
func TestLEnumerationReelleDuMoteurDonneSonArchitecture(t *testing.T) {
	if gpuTelemetryOff() {
		t.Skip("AJEAN_GPU_TELEMETRY=off : la télémétrie est coupée à la source")
	}
	bin := cheminDuMoteurMoEAvecOutil()
	if bin == "" {
		t.Skip("aucun moteur MoE avec strata-device sur cette machine : la voie d'architecture n'a rien à énumérer")
	}
	devs := listDevicesCached(bin)
	if len(devs) == 0 {
		t.Skipf("le moteur %s ne rend aucun appareil", bin)
	}
	nommées := 0
	for _, d := range devs {
		arch, _ := d["arch"].(string)
		if strings.TrimSpace(arch) == "" {
			t.Logf("le device %v de %s ne nomme pas son architecture", d["id"], bin)
			continue
		}
		nommées++
		if !strings.HasPrefix(arch, "gfx") && !strings.HasPrefix(arch, "sm_") {
			t.Errorf("%s rend une architecture qui n'a pas la forme d'une puce : %q", d["name"], arch)
		}
	}
	if nommées == 0 {
		t.Skipf("l'énumération de %s ne nomme l'architecture d'aucun appareil", bin)
	}
	t.Logf("%d appareil(s) nomment leur architecture depuis %s", nommées, bin)
}

// cheminDuMoteurMoEAvecOutil vit désormais dans web_devices.go : la production
// a besoin de la même résolution du moteur que le filet ci-dessus, et deux
// déclarations du même nom dans le même paquet Go ne compilent pas.

func cartesAvecArchitecture(cartes []map[string]any) int {
	n := 0
	for _, g := range cartes {
		if a, _ := g["arch"].(string); strings.TrimSpace(a) != "" {
			n++
		}
	}
	return n
}

// TestLeNomDuFournisseurDuPiloteSeLitPartout : le nom de la source est posé là
// où le pilote est posé. Lu dans le corps de la fonction, pas dans le fichier :
// une seule des voies satisferait un garde cherché à l'échelle du fichier.
func TestLeNomDuFournisseurDuPiloteSeLitPartout(t *testing.T) {
	corps := corpsDeFonction(t, "web_devices.go", "donneSonPilote")
	if !strings.Contains(corps, "fournisseurAjoute(g, fournisseurPiloteWmi)") {
		t.Error("donneSonPilote pose un pilote sans nommer WMI : le Hub croirait que le moteur l'a lu")
	}
	if strings.Contains(corps, "g[\"driver\"] = pilote") == false {
		t.Error("donneSonPilote ne pose plus la clé du pilote")
	}
}

// sentinelleDeFilet : une cle que le moteur ne peut pas rendre (aucune carte ne
// s'appelle ainsi). Elle juge si la table a ete RELUE : elle survit quand le
// cache tient, elle disparait quand il expire. Comparer deux longueurs ne jugeait
// rien — un cache qui relance le moteur a chaque appel gardait la meme taille.
const sentinelleDeFilet = "carte-de-filet-inexistante"

// rendsLesArches : la table nom → architecture semée à la main, pour que le filet
// juge la règle d'appariement sans payer une exécution de strata-device. Le garde
// de retour rend la table d'avant, comme celui du pilote.
func rendsLesArches(t *testing.T, table map[string]string) {
	t.Helper()
	archesMu.Lock()
	ancienne, avantAt, avantTrouvees := archesParNom, archesAt, archesTrouvees
	archesParNom, archesAt, archesTrouvees = table, time.Now(), true
	archesMu.Unlock()
	t.Cleanup(func() {
		archesMu.Lock()
		archesParNom, archesAt, archesTrouvees = ancienne, avantAt, avantTrouvees
		archesMu.Unlock()
	})
}

// TestLArchitectureDeLaCarteVientDeLEnumeration : la carte nommee par le moteur
// recoit sa puce, et la source la nomme. Sans le nom du fournisseur, le Hub
// croirait que la voie d'echantillonnage de la memoire connait la puce.
func TestLArchitectureDeLaCarteVientDeLEnumeration(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("la voie strata-device ne court que sur Windows")
	}
	rendsLesArches(t, map[string]string{"AMD Radeon AI PRO R9700": "gfx1201"})

	carte := map[string]any{"name": "AMD Radeon AI PRO R9700", "provider": fournisseurCarteLlama}
	donneSonArchitecture(carte)
	if got, _ := carte["arch"].(string); got != "gfx1201" {
		t.Errorf("la carte que le moteur nomme ne recoit pas son architecture : %v", carte["arch"])
	}
	source, _ := carte["provider"].(string)
	if !strings.Contains(source, fournisseurCarteStrata) {
		t.Errorf("l'architecture est posee sans nommer qui l'a lue : provider = %q", source)
	}
	if !strings.Contains(source, fournisseurCarteLlama) {
		t.Errorf("la voie d'echantillonnage est effacee du provider : %q", source)
	}
}

// TestUneCarteInconnueDuMoteurNEmpruntePasSonArchitecture : la cle d'appariement
// est le NOM. Apparier par l'ordre d'enumeration preterait la puce d'une carte a
// sa voisine — et sur un poste a deux puces differentes, le Hub placerait un job
// gfx1030 sur une gfx1201.
func TestUneCarteInconnueDuMoteurNEmpruntePasSonArchitecture(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("la voie strata-device ne court que sur Windows")
	}
	rendsLesArches(t, map[string]string{"AMD Radeon AI PRO R9700": "gfx1201"})

	inconnue := map[string]any{"name": "Carte que le moteur ne nomme pas", "provider": fournisseurCarteLlama}
	donneSonArchitecture(inconnue)
	if _, posee := inconnue["arch"]; posee {
		t.Errorf("une carte que le moteur ne nomme pas emprunte l'architecture d'une autre : %v", inconnue["arch"])
	}
	source, _ := inconnue["provider"].(string)
	if strings.Contains(source, fournisseurCarteStrata) {
		t.Errorf("strata-device est nomme comme source d'une architecture que cette carte n'a pas : %q", source)
	}
}

// TestUneArchitectureDejaLueNeSouscritPasALEmprunt : quand la voie d'echantillonnage
// rend elle-meme la puce (amd-smi, rocm-smi), c'est elle qui fait foi. L'emprunt
// par le nom ecraserait une mesure directe par une table plus vieille de dix minutes.
func TestUneArchitectureDejaLueNeSouscritPasALEmprunt(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("la voie strata-device ne court que sur Windows")
	}
	rendsLesArches(t, map[string]string{"AMD Radeon AI PRO R9700": "gfx1201"})

	carte := map[string]any{"name": "AMD Radeon AI PRO R9700", "arch": "gfx1201", "provider": fournisseurCarteStrata}
	donneSonArchitecture(carte)
	if got, _ := carte["arch"].(string); got != "gfx1201" {
		t.Errorf("l'architecture mesuree est remplacee : %q", got)
	}

	// La mesure directe gagne meme quand la table dit autre chose.
	rendsLesArches(t, map[string]string{"AMD Radeon AI PRO R9700": "gfx1030"})
	mesuree := map[string]any{"name": "AMD Radeon AI PRO R9700", "arch": "gfx1201"}
	donneSonArchitecture(mesuree)
	if got, _ := mesuree["arch"].(string); got != "gfx1201" {
		t.Errorf("l'architecture mesuree sur la carte a cede devant la table : %q", got)
	}
}

// TestLeNomDuFournisseurDeLArchitectureSeLitDansLaFonction : le nom de la source
// est pose la ou l'architecture est posee, lu dans le corps de la fonction.
func TestLeNomDuFournisseurDeLArchitectureSeLitDansLaFonction(t *testing.T) {
	corps := corpsDeFonction(t, "web_devices.go", "donneSonArchitecture")
	if !strings.Contains(corps, "fournisseurAjoute(g, fournisseurCarteStrata)") {
		t.Error("donneSonArchitecture pose une architecture sans nommer strata-device : le Hub croirait que la voie memoire la connait")
	}
	if !strings.Contains(corps, `g["arch"] = arch`) {
		t.Error("donneSonArchitecture ne pose plus la cle de l'architecture")
	}
	if !strings.Contains(corps, "architecturesWindowsParNom()") {
		t.Error("donneSonArchitecture ne lit plus la table : l'architecture n'a plus de source")
	}
}

// TestLaTableDEnumerationSeLitUneFoisParDixMinutes : la voie coute un moteur
// lance (vingt secondes de delai au pire) et l'interface relve toutes les trois
// secondes. Sans cache, chaque onglet ouvert paierait une enumeration. Deux etats
// se jugent, par une cle que le moteur ne peut pas rendre : une table FRAICHE ne
// se relit pas, une table EXPIREE se relit. Comparer les longueurs ne jugeait
// rien — trouver la lecon le 16/12 par la casse C12, pas par la lecture.
func TestLaTableDEnumerationSeLitUneFoisParDixMinutes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("la voie strata-device ne court que sur Windows")
	}
	archesMu.Lock()
	ancienne, avantAt, avantTrouvees := archesParNom, archesAt, archesTrouvees
	archesParNom, archesAt, archesTrouvees = nil, time.Time{}, false
	archesMu.Unlock()
	defer func() {
		archesMu.Lock()
		archesParNom, archesAt, archesTrouvees = ancienne, avantAt, avantTrouvees
		archesMu.Unlock()
	}()

	table := architecturesWindowsParNom()
	if !archesTrouvees {
		t.Fatal("la table n'a pas ete lue : archesTrouvees reste faux, chaque releve repaierait l'enumeration")
	}
	if table == nil {
		t.Fatal("la table est nil apres lecture : le cache ne retiendrait pas une absence")
	}
	if archesAt.IsZero() {
		t.Error("l'horodatage du releve n'est pas pose : le cache ne peut pas expirer")
	}

	// Une table FRAICHE ne se relit pas : la cle sentinelle doit survivre.
	archesMu.Lock()
	archesParNom = map[string]string{sentinelleDeFilet: "gfx-sentinelle"}
	archesAt = time.Now()
	archesTrouvees = true
	archesMu.Unlock()
	recharge := architecturesWindowsParNom()
	if _, tient := recharge[sentinelleDeFilet]; !tient {
		t.Error("une table fraiche a ete relue aupres du moteur : chaque releve de l'interface paierait une enumeration")
	}

	// Une table EXPIREE se relit : la cle sentinelle doit disparaitre. Sans cette
	// moitie, un cache qui ne rend jamais serait vert pour l'eternelle.
	archesMu.Lock()
	archesParNom = map[string]string{sentinelleDeFilet: "gfx-sentinelle"}
	archesAt = time.Now().Add(-dureeCacheDesArches - time.Minute)
	archesTrouvees = true
	archesMu.Unlock()
	apres := architecturesWindowsParNom()
	if _, tient := apres[sentinelleDeFilet]; tient {
		t.Error("une table expiree n'a pas ete relue : l'architecture ne se renouvelle jamais")
	}
}

// TestLaVoieDesCartesDemandeLArchitecture : les filets ci-dessus appellent
// donneSonArchitecture eux-memes. Retirer l'appel du cable ne laisserait donc
// rougir aucun d'eux, et l'architecture disparaitrait de l'ecran sans qu'un seul
// filet le dise. Miroir de TestChaqueVoieDemandeLePilote : la DEMANDE se lit la
// ou elle est ecrite.
func TestLaVoieDesCartesDemandeLArchitecture(t *testing.T) {
	corps := corpsDeFonction(t, "web_devices.go", "vulkanVramGPUs")
	if !strings.Contains(corps, "donneSonArchitecture(g)") {
		t.Error("vulkanVramGPUs ne demande plus l'architecture : la colonne restera vide et les filets qui appellent la fonction resteront verts")
	}
	if strings.Contains(corps, "donneSonPilote(g)") == false {
		t.Error("vulkanVramGPUs ne demande plus le pilote : la colonne pilote restera vide")
	}
	corpsTable := corpsDeFonction(t, "web_devices.go", "architecturesWindowsParNom")
	if !strings.Contains(corpsTable, "listDevicesCached(") {
		t.Error("architecturesWindowsParNom ne lit plus l'enumeration du moteur : la table n'a plus de source")
	}
	if !strings.Contains(corpsTable, "cheminDuMoteurMoEAvecOutil()") {
		t.Error("architecturesWindowsParNom ne resout plus le moteur : la table n'a plus rien a lire")
	}
}

// TestTouteCarteDeCePosteNommeAussiSonArchitecture : la voie REELLE, jouee sur ce
// poste. `strata-device --list-devices` rend « AMD Radeon AI PRO R9700 » et
// « arch gfx1201 » (joue 16/12), et la voie d'echantillonnage nomme la carte du
// meme nom : l'appariement doit donc aboutir ici, pas seulement sur une fixture.
func TestTouteCarteDeCePosteNommeAussiSonArchitecture(t *testing.T) {
	if gpuTelemetryOff() {
		t.Skip("AJEAN_GPU_TELEMETRY=off : la telemetrie est coupee a la source")
	}
	if cheminDuMoteurMoEAvecOutil() == "" {
		t.Skip("aucun moteur MoE a outil d'enumeration sur cette machine : rien a apparier")
	}
	gpus := sampleVramGPUs()
	if len(gpus) == 0 {
		t.Skip("aucune carte rendue par les voies praticables de cette machine")
	}
	applyWindowsDedicatedUsage(gpus)
	for _, g := range gpus {
		donneSonPilote(g)
		donneSonArchitecture(g)
	}
	if cartesAvecArchitecture(gpus) == 0 {
		noms := make([]string, 0, len(gpus))
		for _, g := range gpus {
			nom, _ := g["name"].(string)
			noms = append(noms, nom)
		}
		t.Fatalf("aucune carte de ce poste ne nomme son architecture alors que le moteur la rend : cartes %v", noms)
	}
}
