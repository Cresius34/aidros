package aidros

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// formeMillesime : la seule chose que ce filet fige sur un millésime lu sur le poste, sa
// FORME. Le chiffre, lui, bouge sous les pieds du test (voir TestLeMillesimeDuMoteurSeLitSurLaReference).
var formeMillesime = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func TestLaReferenceDuComposantTientSaPaireAvecLeFabricant(t *testing.T) {
	if strataReferenceComposant != "component:" {
		t.Errorf("le prefix Go a bouge : %q", strataReferenceComposant)
	}
	py := ""
	for _, m := range moteursStrataPoses() {
		candidat := filepath.Join(moeHome(), m.Dossier, "strata_control", "engine_component.py")
		if _, err := os.Stat(candidat); err == nil {
			py = candidat
			break
		}
	}
	if py == "" {
		t.Skip("le module du fabricant n'est pose sous aucun des moteurs du poste : rien a confronter")
	}
	brut, err := os.ReadFile(py)
	if err != nil {
		t.Skipf("le module du fabricant n'est pas pose : %v", err)
	}
	paire := "REFERENCE_PREFIX = \"" + strataReferenceComposant + "\""
	if !strings.Contains(string(brut), paire) {
		t.Errorf("le fabricant ne nomme plus sa reference ainsi : cherche %q dans %s", paire, py)
	}
}

func TestLaResoutExePythonPorteSesQuatrePieces(t *testing.T) {
	for _, piece := range []string{"is_reference(", "expand(", "full=False", "SystemExit(3)"} {
		if !strings.Contains(strataResoutExePython, piece) {
			t.Errorf("la piece %q a quitte le script du resolveur", piece)
		}
	}
	if strings.Contains(strataResoutExePython, "full=True") {
		t.Error("le resolveur replie tout au complet : le controle ne doit pas hacher 988 Mo")
	}
}

func TestLesDeuxControlesNommentLaReference(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Skipf("source du controle absent : %v", err)
	}
	source := string(brut)
	sites := strings.Count(source, "HasPrefix(exe, strataReferenceComposant)")
	if sites != 2 {
		t.Errorf("les controles de la reference sont %d, attendu 2 (preflight et millesime)", sites)
	}
	garde := strings.Count(source, "if !resolu {")
	if garde != 1 {
		t.Errorf("la garde qui saute l ecriture pour un chemin du fabricant est compte %d fois, attendu 1", garde)
	}
	iGarde := strings.Index(source, "if !resolu {")
	if iGarde < 0 || !strings.Contains(source[iGarde:iGarde+180], "parallelWritablePath(exe)") {
		t.Error("la garde sautee ne porte plus parallelWritablePath(exe) : le chemin du fabricant serait refuse")
	}
	for _, site := range []string{"moteur MoE absent : %s", "moteur MoE absent du disque"} {
		i := strings.Index(source, site)
		if i < 0 {
			t.Fatalf("le motif %q a quitte la source", site)
		}
		avant := source[max(0, i-700):i]
		if !strings.Contains(avant, "strataReferenceComposant") || !strings.Contains(avant, "strataResoutExeDuMoteur") {
			t.Errorf("le refus %q n'est plus precede de la resolution de la reference", site)
		}
	}
}

func TestLePreflightDuMoteurAPremiereFormePasse(t *testing.T) {
	dossier := filepath.Join(moeHome(), "strata-0.1.88-hip")
	config := filepath.Join(dossier, "strata-nemochonk-ultra.json")
	if !strataFileExists(filepath.Join(dossier, "serve", "server.py")) || !strataFileExists(config) {
		t.Skipf("le moteur a composant n'est pas pose : %s", config)
	}
	rel := func(p string) string { v, _ := filepath.Rel(AidrosHome(), p); return v }
	c := map[string]string{
		"ENGINE": "moe", "MOE_RUNTIME": "strata-windows", "MOE_BACKEND": "hip", "MOE_TOOLKIT": "13",
		"MOE_SOURCE": rel(dossier), "MOE_PYTHON": rel(filepath.Join(dossier, "python", "python.exe")),
		"MOE_CONFIG": rel(config), "MOE_VISION": "0", "MOE_VRAM_RESERVE": "1024", "CTX": "262144",
	}
	chemin, base, err := moeStrataPreflight(c)
	if err != nil {
		t.Fatalf("le preflight refuse le moteur a composant : %v", err)
	}
	if chemin != config {
		t.Errorf("le preflight rend une autre config : %q", chemin)
	}
	exe, _ := base["exe"].(string)
	if !strings.HasPrefix(exe, strataReferenceComposant) {
		t.Errorf("le preflight a remplace la reference du fabricant par %q : elle doit survivre jusqu'au moteur", exe)
	}
}

// TestLeMillesimeDuMoteurSeLitSurLaReference : ce qui est jugé ici, c'est que le millésime
// SE LIT au bout de la référence du composant, et sans refus. PAS sa valeur : le NOM d'un
// dossier de moteur n'est pas le millésime du moteur, le control du fabricant se pose DANS
// l'arbre. Le 25/12, « strata-0.1.88-hip » rendait 0.1.93 sans qu'aucun geste ait été raté,
// et le filet qui figeait 0.1.88 rougissait sur l'état du poste, pas sur le code.
//
// Ce qui doit avertir l'humain d'un millésime dépassé n'a rien d'un chiffre figé : c'est la
// comparaison du posé avec le dernier publié du fabricant, dans avisVeilleControlStrata.
func TestLeMillesimeDuMoteurSeLitSurLaReference(t *testing.T) {
	dossier := filepath.Join(moeHome(), "strata-0.1.88-hip")
	config := filepath.Join(dossier, "strata-nemochonk-ultra.json")
	if !strataFileExists(filepath.Join(dossier, "engine", "BUILD.json")) || !strataFileExists(config) {
		t.Skipf("le moteur a composant n'est pas pose : %s", config)
	}
	rel, _ := filepath.Rel(AidrosHome(), config)
	c := map[string]string{"ENGINE": "moe", "MOE_RUNTIME": "strata-windows", "MOE_BACKEND": "hip",
		"MOE_TOOLKIT": "13", "MOE_CONFIG": rel, "MOE_VISION": "0"}
	mille, avis := strataMillésimeDuMoteur(c)
	if avis != "" {
		t.Fatalf("le millésime refuse le moteur a composant : %s", avis)
	}
	if !formeMillesime.MatchString(mille) {
		t.Errorf("le millésime lu n'a pas la forme d'un millésime : %q — la forme est figée, aucun chiffre ne l'est", mille)
	}
}

func TestLeRefusDuResolveurNommeSaCause(t *testing.T) {
	dossier := t.TempDir()
	config := filepath.Join(dossier, "strata-nemochonk-ultra.json")
	if err := os.WriteFile(config, []byte(`{"exe":"component:strata-nemochonk","backend":"hip"}`), 0o600); err != nil {
		t.Fatalf("poser la config injectee : %v", err)
	}
	c := map[string]string{"ENGINE": "moe", "MOE_RUNTIME": "strata-windows", "MOE_BACKEND": "hip",
		"MOE_TOOLKIT": "13", "MOE_CONFIG": config, "MOE_VISION": "0"}
	mille, avis := strataMillésimeDuMoteur(c)
	if mille != "" {
		t.Errorf("un moteur sans python rend un millésime : %q", mille)
	}
	if avis == "" {
		t.Fatal("le refus du resolveur est devenu muet")
	}
	if !strings.Contains(avis, "python") {
		t.Errorf("le refus ne nomme pas sa cause : %q", avis)
	}
}

func TestResoudreLaReferenceDuComposantPose(t *testing.T) {
	dossier := filepath.Join(moeHome(), "strata-0.1.88-hip")
	if !strataFileExists(filepath.Join(dossier, "python", "python.exe")) {
		t.Skipf("le python du moteur n'est pas pose : %s", dossier)
	}
	for _, nom := range []string{"strata-nemochonk-ultra.json", "strata-nemochonk-compact.json"} {
		config := filepath.Join(dossier, nom)
		if !strataFileExists(config) {
			t.Skipf("le preset du moteur a composant n'est pas pose : %s", config)
		}
		chemin, err := demanderExeDuComposant(config)
		if err != nil {
			t.Fatalf("resoudre la reference de %s : %v", nom, err)
		}
		if !filepath.IsAbs(chemin) {
			t.Errorf("%s : le resolveur rend un chemin relatif : %q", nom, chemin)
		}
		if !strataFileExists(chemin) {
			t.Errorf("%s : le chemin du resolveur n'existe pas : %s", nom, chemin)
		}
		if !strings.Contains(strings.ToLower(chemin), "nemochonk") {
			t.Errorf("%s : le resolveur nomme un autre moteur : %s", nom, chemin)
		}
		if chemin2, err := demanderExeDuComposant(config); err != nil || chemin2 != chemin {
			t.Errorf("%s : le cache du resolveur rend un autre chemin : %q (%v)", nom, chemin2, err)
		}
	}
}
