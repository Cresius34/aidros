package aidros

// engine_rocm_divergence_test.go — la divergence de version entre le ROCm posé
// et le ROCm que le paquet du moteur vise. Écrit le 3/12/2026, le jour où
// l'avis a été branché : la mesure du poste porte ROCm 6.4 et 7.1, le paquet
// s'appelle « bin-win-rocm-10.0 » (relu à l'API du fabricant sur b12257,
// b12937, b12938, b12939). La comparaison alphabétique met « 10.0 » avant
// « 6.4 » : c'est le piège que joue ce fichier.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestROCmPaquetVersionDansLeNom(t *testing.T) {
	cas := []struct {
		nom    string
		attend string
	}{
		{"llama-b12257-bin-win-rocm-10.0-x64.zip", "10.0"},
		{"llama-b12939-bin-ubuntu-rocm-10.0-x64.tar.gz", "10.0"},
		{"llama-b8407-bin-win-rocm-7.2.1-gfx120X-x64.zip", "7.2.1"},
		{"llama-b12257-bin-win-vulkan-x64.zip", ""},
		{"llama-b12257-bin-win-cpu-x64.zip", ""},
		{"", ""},
		{"rocm", ""},
	}
	for _, c := range cas {
		if got := rocmPaquetVersion(c.nom); got != c.attend {
			t.Errorf("%q : version %q, attendu %q", c.nom, got, c.attend)
		}
	}
}

// Le piège nominal : « 10.0 » lexicalement précède « 6.4 ». Si la comparaison
// redevenait une chaîne, ce fichier rougit sur la ligne qui compte.
func TestROCmVersionEcarteEnNombres(t *testing.T) {
	cas := []struct {
		nom    string
		vue    string
		vise   string
		attend bool
	}{
		{"6.4 sous 10.0", "6.4", "10.0", true},
		{"7.1 sous 10.0", "7.1", "10.0", true},
		{"10.0 egal a 10.0", "10.0", "10.0", false},
		{"10.1 sur 10.0", "10.1", "10.0", false},
		{"11.0 sur 10.0", "11.0", "10.0", false},
		{"7.2.1 sous 10.0", "7.2.1", "10.0", true},
		{"10.0.1 sur 10.0", "10.0.1", "10.0", false},
		{"6 sous 10.0", "6", "10.0", true},
		{"10.0 sur 10.0.1", "10.0", "10.0.1", true},
		{"vide sur 10.0", "", "10.0", true},
		{"6.10 sur 6.9", "6.10", "6.9", false},
		{"6.9 sur 6.10", "6.9", "6.10", true},
	}
	for _, c := range cas {
		if got := rocmVersionEcarte(c.vue, c.vise); got != c.attend {
			t.Errorf("%s : rocmVersionEcarte(%q, %q) = %v, attendu %v", c.nom, c.vue, c.vise, got, c.attend)
		}
	}
}

func TestROCmWindowsDivergence(t *testing.T) {
	paquet := "llama-b12257-bin-win-rocm-10.0-x64.zip"

	if avis := rocmWindowsDivergence([]string{"6.4", "7.1"}, paquet); avis == "" {
		t.Error("6.4 et 7.1 sous un paquet 10.0 : avis vide, la divergence devait se dire")
	} else if !strings.Contains(avis, "6.4") || !strings.Contains(avis, "7.1") {
		t.Errorf("l'avis doit nommer les versions posées : %s", avis)
	} else if !strings.Contains(avis, "10.0") {
		t.Errorf("l'avis doit nommer la version visée par le paquet : %s", avis)
	}

	if avis := rocmWindowsDivergence([]string{"6.4", "10.1"}, paquet); avis != "" {
		t.Errorf("une version au-dessus de la cible fait taire l'avis, rendu : %s", avis)
	}
	if avis := rocmWindowsDivergence([]string{"10.0"}, paquet); avis != "" {
		t.Errorf("la version égale à la cible fait taire l'avis, rendu : %s", avis)
	}
	if avis := rocmWindowsDivergence(nil, paquet); avis != "" {
		t.Errorf("aucune version lue : rien à affirmer, rendu : %s", avis)
	}
	if avis := rocmWindowsDivergence([]string{}, paquet); avis != "" {
		t.Errorf("liste vide : rien à affirmer, rendu : %s", avis)
	}
	if avis := rocmWindowsDivergence([]string{"6.4"}, "llama-b12257-bin-win-vulkan-x64.zip"); avis != "" {
		t.Errorf("un paquet sans version ROCm ne doit rien dire, rendu : %s", avis)
	}
}

// L'avis ne doit pas promettre ce qu'Aidros ne fait pas : il télécharge le
// paquet, il n'installe pas ROCm. La leçon du filet du 2/12 rejouée ici.
func TestROCmWindowsDivergencePrometPeu(t *testing.T) {
	avis := rocmWindowsDivergence([]string{"6.4", "7.1"}, "llama-b12257-bin-win-rocm-10.0-x64.zip")
	if avis == "" {
		t.Fatal("pas d'avis obtenu")
	}
	for _, interdit := range []string{"Aidros installe", "installé pour vous", "téléchargement automatique"} {
		if strings.Contains(avis, interdit) {
			t.Errorf("l'avis promet ce qu'Aidros ne fait pas (%q) : %s", interdit, avis)
		}
	}
	if !strings.Contains(avis, "sonde") {
		t.Errorf("l'avis doit dire que la sonde tranche, pas que la variante est refusée : %s", avis)
	}
	if n := strings.Count(avis, " ; "); n > 2 {
		t.Errorf("l'avis doit rester sobre, %d segments : %s", n+1, avis)
	}
}

// Un dossier qui n'est pas un millésime ne doit rien rendre, et l'ordre rendu
// est numérique : « 10.0 » doit suivre « 7.1 », ce que le tri de chaînes refuse.
// La casse « tri-des-versions-en-chaines » (sort.Strings) rougit ce filet.

// racineRocm joint une racine au lieu d'écrire ses anti-slash en dur : filepath.Dir et
// filepath.Base suivent le séparateur du système qui exécute, et une racine Windows
// écrite en dur se lit « . » sous Linux et macOS — le anti-slash n'y est pas un
// séparateur. Jointe, la même table de cas se joue sous les trois systèmes.
func racineRocm(segments ...string) string { return filepath.Join(segments...) }

func TestROCmWindowsVersionsLisentLesDossiers(t *testing.T) {
	cas := []struct {
		nom     string
		racines []string
		attend  string
	}{
		{"rang alphabetique", []string{
			racineRocm("C:", "Program Files", "AMD", "ROCm", "7.1", "bin"),
			racineRocm("C:", "Program Files", "AMD", "ROCm", "6.4", "bin")}, "6.4,7.1"},
		{"le piege des dizaines", []string{
			racineRocm("C:", "AMD", "ROCm", "10.0", "bin"),
			racineRocm("C:", "AMD", "ROCm", "7.1", "bin")}, "7.1,10.0"},
		{"dossier sans millésime", []string{
			racineRocm("C:", "Program Files", "AMD", "ROCm", "SDK", "bin")}, ""},
		{"dossier a trois chiffres", []string{
			racineRocm("C:", "AMD", "ROCm", "7.2.1", "bin")}, "7.2.1"},
		{"doublons", []string{
			racineRocm("C:", "AMD", "ROCm", "6.4", "bin"),
			racineRocm("D:", "ROCm", "6.4", "bin")}, "6.4"},
		{"rien", nil, ""},
		{"liste vide", []string{}, ""},
	}

	// Un anti-slash sur un système qui ne le connaît pas, ou une racine sans séparateur,
	// ferait rendre « » à toute la table : le test se croirait vérifié sur des zéros.
	sep := string(filepath.Separator)
	for _, c := range cas {
		for _, r := range c.racines {
			if strings.Contains(r, `\`) && sep != `\` {
				t.Fatalf("%s : racine %q porte un anti-slash sous un OS qui ne le connaît pas ; la table doit être jointe par racineRocm", c.nom, r)
			}
			if !strings.Contains(r, sep) {
				t.Fatalf("%s : racine %q ne porte pas le séparateur %q ; Dir et Base n'en tireraient rien", c.nom, r, sep)
			}
		}
	}

	for _, c := range cas {
		got := strings.Join(rocmWindowsVersions(c.racines), ",")
		if got != c.attend {
			t.Errorf("%s : versions %q, attendu %q", c.nom, got, c.attend)
		}
	}
}

// Un symbole écrit et jamais appelé est du code mort : la branche doit être
// jouée, sinon l'avis ne sortira jamais de /api/status.
func sourceGo(nom string) (string, error) {
	b, err := os.ReadFile(nom)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func TestROCmWindowsDivergenceBranchesSurAvis(t *testing.T) {
	src, err := sourceGo("engine_rocm.go")
	if err != nil {
		t.Fatalf("lire engine_rocm.go : %v", err)
	}
	corps := corpsFonction(t, src, `func rocmWindowsAProposer() string {`)
	for _, aide := range []string{"rocmWindowsEcarteLecture(", "engineInstalled()", "rocmWindowsProposer("} {
		if !strings.Contains(corps, aide) {
			t.Errorf("rocmWindowsAProposer ne appelle plus %s : la voie ROCm n'est plus branchée", aide)
		}
	}
	if strings.Contains(corps, "strataWindowsCards()") && strings.Contains(corps, "rocmWindowsEcarteLecture()") {
		avant := strings.Index(corps, "rocmWindowsEcarteLecture()")
		apres := strings.Index(corps, "strataWindowsCards()")
		if avant > apres {
			t.Error("la lecture des versions doit passer AVANT le coût de strataWindowsCards (PowerShell, 12 s)")
		}
	}
	corpsEcarte := corpsFonction(t, src, `func rocmWindowsEcarteLecture() string {`)
	for _, aide := range []string{"engineMachine()", "engineAssets()", `"-bin-win-rocm-"`, "rocmWindowsDivergence("} {
		if !strings.Contains(corpsEcarte, aide) {
			t.Errorf("rocmWindowsEcarteLecture ne lit plus %s : l'avis deviendrait une supposition", aide)
		}
	}
}

// L'avis doit arriver jusqu'à la réponse de /api/status : c'est la seule
// surface que l'humain lit.
func TestROCmWindowsDivergenceJointLeStatut(t *testing.T) {
	src, err := sourceGo("web_api.go")
	if err != nil {
		t.Fatalf("lire web_api.go : %v", err)
	}
	corps := corpsFonction(t, src, `func handleStatus(w http.ResponseWriter, r *http.Request) {`)
	if !strings.Contains(corps, "rocmWindowsAProposer()") {
		t.Error("handleStatus ne joint plus l'avis ROCm : la divergence ne se lirait nulle part")
	}
}

// La voie jouée sur CE poste, et non sur des valeurs écrites ici : les dossiers
// réellement posés sous C:\Program Files\AMD\ROCm, le manifeste réellement
// incrusté. Un poste sans ROCm posé n'a rien à dire — il passe, il ne échoue pas.
func TestROCmWindowsDivergencePosteReel(t *testing.T) {
	vues := rocmWindowsVersions(rocmWindowsRacines())
	if len(vues) == 0 {
		t.Skip("aucun ROCm posé sur ce poste : rien à mesurer")
	}
	m, err := engineAssets()
	if err != nil {
		t.Fatalf("manifeste : %v", err)
	}
	paquet := ""
	for _, a := range m.Assets {
		if strings.Contains(a.Name, "-bin-win-rocm-") {
			paquet = a.Name
			break
		}
	}
	if paquet == "" {
		t.Skip("le manifeste n'a pas d'archive ROCm Windows : rien à comparer")
	}
	vise := rocmPaquetVersion(paquet)
	if vise == "" {
		t.Fatalf("%s : aucune version lisible dans le nom du paquet", paquet)
	}
	avis := rocmWindowsDivergence(vues, paquet)
	t.Logf("poste : ROCm %v · paquet %s vise %s · avis : %q", vues, paquet, vise, avis)
	if avis == "" {
		return
	}
	if !strings.Contains(avis, vise) {
		t.Errorf("l'avis doit nommer la version visée (%s) : %s", vise, avis)
	}
	for _, v := range vues {
		if !strings.Contains(avis, v) {
			t.Errorf("l'avis doit nommer la version posée %q : %s", v, avis)
		}
	}
}
