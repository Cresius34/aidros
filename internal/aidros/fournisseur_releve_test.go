package aidros

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// Le cahier des missions, partie BACKENDS : « Chaque fournisseur de métriques doit
// être identifiable » et « Ne suppose pas qu'une même bibliothèque de détection
// fonctionne partout ». Ces filets tiennent les deux phrases : chaque carte rendue
// doit nommer l'outil qui l'a mesurée, et chaque outil a son propre nom.

func sourcesDesProducteursDeCartes(t *testing.T) map[string]string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable — le test ne peut plus localiser le paquet")
	}
	dossier := filepath.Dir(moi)
	noms := []string{
		"web_api.go",
		"backend_gpu_amd.go",
		"backend_gpu_rocm.go",
		"sys_gpu_apple.go",
		"web_devices.go",
	}
	out := map[string]string{}
	for _, nom := range noms {
		b, err := os.ReadFile(filepath.Join(dossier, nom))
		if err != nil {
			t.Fatalf("lecture de %s : %v — la télémétrie GPU a-t-elle déménagé ?", nom, err)
		}
		out[nom] = string(b)
	}
	return out
}

// litterauxDeMap rend le contenu de chaque littéral « map[string]any{…} » du
// fichier, accolades équilibrées. Un littéral qui mesure une carte se reconnaît à
// ses clés « used » ET « temp » : ce sont les cinq champs que l'interface lit.
func litterauxDeMap(source string) []string {
	const amorce = "map[string]any{"
	out := []string{}
	for i := 0; i < len(source); {
		k := strings.Index(source[i:], amorce)
		if k < 0 {
			break
		}
		debut := i + k + len(amorce) - 1
		profondeur := 0
		fin := debut
		for j := debut; j < len(source); j++ {
			switch source[j] {
			case '{':
				profondeur++
			case '}':
				profondeur--
				if profondeur == 0 {
					fin = j
					j = len(source)
					continue
				}
			}
		}
		if profondeur != 0 {
			break
		}
		out = append(out, source[debut+1:fin])
		i = fin + 1
	}
	return out
}

func TestChaqueCarteFabrieeNommeSaSource(t *testing.T) {
	for nom, source := range sourcesDesProducteursDeCartes(t) {
		cartes := 0
		for _, litt := range litterauxDeMap(source) {
			if !strings.Contains(litt, `"used"`) || !strings.Contains(litt, `"temp"`) {
				continue
			}
			cartes++
			if !strings.Contains(litt, `"provider"`) {
				t.Errorf("%s : une carte fabriquée ne nomme pas son fournisseur : %s",
					nom, strings.Join(strings.Fields(litt), " "))
			}
		}
		if cartes == 0 {
			t.Errorf("%s : plus aucune carte fabriquée (0 littéral avec « used » et « temp ») : le filet ne surveille plus rien", nom)
		}
	}
}

func TestLesSourcesDeRelevePortentDesNomsDistincts(t *testing.T) {
	toutes := []string{
		fournisseurCarteVram,
		fournisseurCarteNvidia,
		fournisseurCarteAmdSmi,
		fournisseurCarteRocmSmi,
		fournisseurCarteIoreg,
		fournisseurCarteStrata,
		fournisseurCarteLlama,
		fournisseurCompteursWindows,
		fournisseurAdlTemperature,
		fournisseurPiloteWmi,
		fournisseurModelesMoteur,
		fournisseurModelesPreset,
	}
	vus := map[string]bool{}
	for _, s := range toutes {
		if strings.TrimSpace(s) == "" {
			t.Fatal("une source de relevé est vide")
		}
		if vus[s] {
			t.Errorf("deux fournisseurs portent le même nom %q : la carte ne dirait plus lequel l'a mesurée", s)
		}
		vus[s] = true
	}
	if len(vus) != len(toutes) {
		t.Errorf("fournisseurs distincts : %d, attendu %d", len(vus), len(toutes))
	}
}

// TestLesCompteursWindowsNommentLeurPart : la voie de repli Windows melange deux
// fournisseurs — l'enumeration du moteur pour l'identite et la memoire totale, les
// compteurs systeme pour « used » et « util », l'ADL d'AMD pour la temperature.
// Le nom de la carte doit les dire tous, sinon le Hub croirait que llama.cpp a
// mesure l'occupation, ce qui est faux (issue #259 : amd-smi n'est jamais lance).
// Le corps est lu fonction par fonction : une seule des deux écritures satisferait
// un garde cherche dans tout le fichier, et les compteurs Windows mesurent a deux
// endroits (carte discrete puis carte integree).
func TestLesCompteursWindowsNommentLeurPart(t *testing.T) {
	// Les noms cherchés sont des IDENTIFIANTS Go, pas la valeur des constantes :
	// le source écrit « fournisseurAjoute(g, fournisseurCompteursWindows) », la
	// chaîne « compteurs-windows » n'y apparaît qu'au-dessus, dans le const.
	exigees := map[string][]string{
		"applyWindowsDedicatedUsage": {"fournisseurCompteursWindows", "fournisseurAdlTemperature"},
		"assignIntegratedUsage":      {"fournisseurCompteursWindows"},
	}
	for fonction, identifiants := range exigees {
		corps := corpsDeFonction(t, "web_devices.go", fonction)
		for _, identifiant := range identifiants {
			if !strings.Contains(corps, "fournisseurAjoute(g, "+identifiant+")") {
				t.Errorf("%s ne nomme plus %s : la carte rendrait une mesure pour une autre", fonction, identifiant)
			}
		}
	}
}

// TestLaVueDuHubNommeLeFournisseurDeChaqueCarte : le contrat porte la clé, la vue
// du Hub la rend — et ni le filet de la vue ni le JS de la carte ne la nommaient
// (mesure du 10/12 : « fournisseur » x0 dans cluster_vue_materielle_test.go et
// 13c-cluster.js). Sans ce filet, la vue pourrait cesser de la rendre et le Hub
// ne saurait plus lequel des outils d'un nœud a mesuré, malgré un contrat conforme.
func TestLaVueDuHubNommeLeFournisseurDeChaqueCarte(t *testing.T) {
	libre := 4957
	carte := carteDeLaGPU(GPUResource{
		SchemaVersion:   schemaVersion,
		GpuID:           "gpu-0",
		NodeID:          "n1",
		Fournisseur:     fournisseurCarteAmdSmi,
		Nom:             "AMD Radeon AI PRO R9700",
		Assurance:       assuranceConstruitNonTeste,
		VramTotaleMiB:   32624,
		VramUtiliseeMiB: 27300,
		VramLibreMiB:    &libre,
	})
	if got := carte["fournisseur"]; got != fournisseurCarteAmdSmi {
		t.Errorf("la vue du Hub ne rend pas le fournisseur de la carte : %v", got)
	}

	muet := carteDeLaGPU(GPUResource{GpuID: "gpu-1", NodeID: "n1"})
	if got, posee := muet["fournisseur"]; !posee {
		t.Error("la clé fournisseur disparaît de la vue quand la carte ne nomme rien : le JS n'aurait plus rien à lire")
	} else if got != "" {
		t.Errorf("une carte muette invente un fournisseur : %v", got)
	}
}

const sortieNvidiaSmi = `NVIDIA GeForce RTX 5060 Ti, 12288, 4096, 37, 61
NVIDIA GeForce RTX 4060, 8192, 1024, 12, 55
`

func TestCartesDeNvidiaSmiNommentLeurSource(t *testing.T) {
	cartes := cartesDeNvidiaSmi([]byte(sortieNvidiaSmi))
	if len(cartes) != 2 {
		t.Fatalf("2 cartes attendues, obtenu %d : %v", len(cartes), cartes)
	}
	for _, c := range cartes {
		if c["provider"] != fournisseurCarteNvidia {
			t.Errorf("la carte NVIDIA ne nomme pas son outil : %v", c["provider"])
		}
	}
}

func TestCartesDeNvidiaSmiVidesNeRienInventent(t *testing.T) {
	if c := cartesDeNvidiaSmi([]byte("")); len(c) != 0 {
		t.Errorf("sortie vide : %d carte(s) inventée(s)", len(c))
	}
	if c := cartesDeNvidiaSmi([]byte("nvidia-smi not found\n")); len(c) != 0 {
		t.Errorf("sorte inattendue : %d carte(s)", len(c))
	}
}

func TestLesDeuxEnumerationsDuMoteurNePortentPasLeMemeNom(t *testing.T) {
	dossier := t.TempDir()
	outil := filepath.Join(dossier, "strata-device")
	if err := os.WriteFile(outil, []byte("x"), 0o644); err != nil {
		t.Fatalf("outil d'énumération : %v", err)
	}
	moteur := filepath.Join(dossier, "strata")
	if err := os.WriteFile(moteur, []byte("x"), 0o644); err != nil {
		t.Fatalf("moteur : %v", err)
	}
	if got := sourceDEnumerationDuMoteur(moteur); got != fournisseurCarteStrata {
		t.Errorf("le moteur MoE doit nommer son énumérateur : %q", got)
	}

	sansOutil := t.TempDir()
	autre := filepath.Join(sansOutil, "strata")
	if err := os.WriteFile(autre, []byte("x"), 0o644); err != nil {
		t.Fatalf("moteur sans outil : %v", err)
	}
	if got := sourceDEnumerationDuMoteur(autre); got != fournisseurCarteLlama {
		t.Errorf("un moteur sans strata-device est énuméré par --list-devices : %q", got)
	}
	if got := sourceDEnumerationDuMoteur(""); got != fournisseurCarteLlama {
		t.Errorf("aucun moteur résolu : %q", got)
	}
}

func TestFournisseurAjouteSoudeLesSourcesSansLesDupliquer(t *testing.T) {
	carte := map[string]any{"provider": fournisseurCarteLlama}
	fournisseurAjoute(carte, fournisseurCompteursWindows)
	if got := carte["provider"]; got != fournisseurCarteLlama+"+"+fournisseurCompteursWindows {
		t.Errorf("les deux outils doivent être nommés ensemble : %v", got)
	}
	fournisseurAjoute(carte, fournisseurCompteursWindows)
	if got := carte["provider"]; got != fournisseurCarteLlama+"+"+fournisseurCompteursWindows {
		t.Errorf("le même outil nommé deux fois : %v", got)
	}
	fournisseurAjoute(carte, "")
	if got := carte["provider"]; got != fournisseurCarteLlama+"+"+fournisseurCompteursWindows {
		t.Errorf("une source vide a changé le nom : %v", got)
	}

	nu := map[string]any{}
	fournisseurAjoute(nu, fournisseurAdlTemperature)
	if nu["provider"] != fournisseurAdlTemperature {
		t.Errorf("une carte sans fournisseur doit recevoir la source qui la complète : %v", nu["provider"])
	}
}

// TestTouteCarteRendueSurCetteMachineNommeSaSource est la morsure de bout en bout :
// l'Agent publie ces cartes au Hub, et le Hub doit pouvoir dire lequel de ses outils
// les a mesurées. Mêmes gardes que vram_live_test.go : la télémétrie coupée ou
// l'absence de tout chemin d'échantillonnage ne sont pas des défauts.
func TestTouteCarteRendueSurCetteMachineNommeSaSource(t *testing.T) {
	if gpuTelemetryOff() {
		t.Skip("la télémétrie est coupée à la source : rien à échantillonner ici")
	}
	praticables := cheminsGPUPraticables()
	if len(praticables) == 0 {
		t.Skip("aucun chemin d'échantillonnage GPU praticable sur cette machine")
	}
	cartes := sampleVramGPUs()
	if len(cartes) == 0 {
		t.Skipf("aucune carte rendue alors que ces chemins sont praticables : %v", praticables)
	}
	noms := []string{}
	for _, c := range cartes {
		source, ok := c["provider"].(string)
		if !ok || strings.TrimSpace(source) == "" {
			t.Errorf("une carte rendue ne nomme pas son fournisseur : %v", c)
			continue
		}
		noms = append(noms, source)
	}
	sort.Strings(noms)
	t.Logf("%d carte(s), fournisseurs : %v", len(noms), noms)
}
