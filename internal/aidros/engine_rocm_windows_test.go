package aidros

// engine_rocm_windows_test.go — la détection ROCm sous Windows, et la variante
// qu'elle ouvre. Écrit le 2/12/2026, le jour où la voie a été ajoutée : avant,
// detectEngineHW ne testait ROCm que dans sa branche « default » (Linux), et
// engineCandidates ne proposait aucune variante ROCm sous Windows.

import (
	"strings"
	"testing"
)

// La décision seule, sans dépendre de ce que le poste a dans C:\Program Files.
// Les deux chemins d'entrée comptent : hipcc AU PATH, et le dossier d'une
// version posée sans être au PATH (mesuré ici le 2/12 : ROCm 7.1 pose
// « C:\Program Files\AMD\ROCm\7.1\bin\hipcc.exe » sans le passer au PATH, où
// hipcc répond pour la 6.4 seule).
func TestROCmWindowsVu(t *testing.T) {
	cas := []struct {
		nom    string
		tool   bool
		dirs   []string
		attend bool
	}{
		{"rien", false, nil, false},
		{"hipcc au seul PATH", true, nil, true},
		{"dossier posé hors PATH", false, []string{`C:\Program Files\AMD\ROCm\7.1\bin`}, true},
		{"les deux", true, []string{`C:\Program Files\AMD\ROCm\6.4\bin`}, true},
		{"liste vide", false, []string{}, false},
	}
	for _, c := range cas {
		if got := rocmWindowsVu(c.tool, c.dirs); got != c.attend {
			t.Errorf("%s : rocmWindowsVu(%v, %v) = %v, attendu %v", c.nom, c.tool, c.dirs, got, c.attend)
		}
	}
}

// Le chemin réel du poste ne doit pas rendre une liste de dossiers qui n'existent
// pas : isDir filtre déjà, mais un test qui ne joue pas la collecte ne le sait pas.
func TestROCmWindowsRacinesQueDossiersReels(t *testing.T) {
	for _, p := range rocmWindowsRacines() {
		if !isDir(p) {
			t.Errorf("%s : proposé mais absent", p)
		}
		if !strings.HasSuffix(strings.ToLower(p), `\bin`) {
			t.Errorf("%s : la collecte doit rendre un dossier bin, pas un étage de version", p)
		}
	}
}

// La variante ROCm est proposée sous Windows x64 quand la détection l'a vue, et
// elle ferme le pas devant Vulkan : c'est ce que la table de engineCandidates
// vérifie déjà contre le vrai manifeste ; ici on joue un manifeste qui N'A PAS
// l'actif, pour que l'absence se voie.
func TestCandidatesRocmWindowsSansActif(t *testing.T) {
	assets := []engineAsset{
		{Name: "llama-b1-bin-win-vulkan-x64.zip"},
		{Name: "llama-b1-bin-win-cpu-x64.zip"},
	}
	hw := engineHW{OS: "windows", Arch: "amd64", ROCm: true, Vulkan: true}
	vs, err := engineCandidates(assets, hw, "")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range vs {
		ids = append(ids, v.ID)
	}
	if strings.Join(ids, ",") != "vulkan,cpu" {
		t.Errorf("manifeste sans l'actif ROCm : variantes %q, attendu vulkan,cpu (la variante ne doit pas être annoncée sans son archive)", strings.Join(ids, ","))
	}
	// Imposer rocm sur un manifeste qui ne l'a pas est une erreur nommée, pas un
	// silence : l'installateur doit dire ce qui manque.
	if _, err := engineCandidates(assets, hw, "rocm"); err == nil {
		t.Error("variante imposée sans archive acceptée sans erreur")
	}
}

// Avec l'actif, l'ordre compte : ROCm avant Vulkan, le CPU toujours en dernier.
func TestCandidatesRocmWindowsAvecActif(t *testing.T) {
	assets := []engineAsset{
		{Name: "llama-b1-bin-win-rocm-10.0-x64.zip"},
		{Name: "llama-b1-bin-win-vulkan-x64.zip"},
		{Name: "llama-b1-bin-win-cpu-x64.zip"},
		{Name: "llama-b1-bin-win-cpu-arm64.zip"},
	}
	hw := engineHW{OS: "windows", Arch: "amd64", ROCm: true, Vulkan: true}
	vs, err := engineCandidates(assets, hw, "")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range vs {
		ids = append(ids, v.ID)
	}
	if got := strings.Join(ids, ","); got != "rocm,vulkan,cpu" {
		t.Errorf("variantes %q, attendu rocm,vulkan,cpu", got)
	}
	// Windows arm64 : le fabricant ne publie pas d'archive ROCm arm64, la branche
	// CPU doit fermer la liste avant toute considération ROCm.
	hwArm := engineHW{OS: "windows", Arch: "arm64", ROCm: true, Vulkan: true}
	vs, err = engineCandidates(assets, hwArm, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ids2(vs), ","); got != "cpu" {
		t.Errorf("windows arm64 : variantes %q, attendu cpu", got)
	}
}

func ids2(vs []engineVariant) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.ID)
	}
	return out
}

// Le manifeste incrusté doit porter l'archive Windows ROCm : sans elle, la
// variante est silencieusement écartée (add ignore un actif nil), et un poste
// AMD à ROCm posé reste sur Vulkan sans que rien le dise.
func TestManifestePorteRocmWindows(t *testing.T) {
	m, err := engineAssets()
	if err != nil {
		t.Fatal(err)
	}
	var nom string
	for _, a := range m.Assets {
		if strings.Contains(a.Name, "-bin-win-rocm-") {
			nom = a.Name
			if a.Size <= 0 || len(a.SHA256) != 64 {
				t.Errorf("%s : taille ou empreinte manquante", a.Name)
			}
		}
	}
	if nom == "" {
		t.Error("le manifeste n'a aucune archive win-rocm : la variante ROCm de Windows ne peut pas s'installer")
	}
}
