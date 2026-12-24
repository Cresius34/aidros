package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func ecrisFichier(t *testing.T, chemin, contenu string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(chemin), 0o755); err != nil {
		t.Fatalf("dossier %s : %v", filepath.Dir(chemin), err)
	}
	if err := os.WriteFile(chemin, []byte(contenu), 0o644); err != nil {
		t.Fatalf("ecriture %s : %v", chemin, err)
	}
}

func moteurInstalle(t *testing.T, dir, tag, variant, label, bin string) {
	t.Helper()
	ecrisFichier(t, filepath.Join(dir, bin), "binaire")
	marqueur, err := json.Marshal(map[string]string{
		"tag": tag, "variant": variant, "label": label, "bin": bin,
		"installed_at": "2026-12-01T00:00:00+01:00",
	})
	if err != nil {
		t.Fatalf("manifeste du moteur : %v", err)
	}
	ecrisFichier(t, filepath.Join(dir, engineMarker), string(marqueur))
}

func TestEngineDetecteListeLesMoteursDuDossier(t *testing.T) {
	testHome(t)
	bin := filepath.Base(engineBinaryRels()[0])
	moteurDir := engineDir(enginePin())
	moteurInstalle(t, moteurDir, enginePin(), "vulkan", "Vulkan (Windows x64)", bin)

	ecrisFichier(t, filepath.Join(backendsDir(), "mon-fork", bin), "mon propre build")
	ecrisFichier(t, filepath.Join(backendsDir(), "fork-dossier-bin", filepath.Join("bin", bin)), "range sous bin")
	ecrisFichier(t, filepath.Join(backendsDir(), "sans-binaire", "README.md"), "rien d'executable ici")

	liste := engineDetectedList()
	if len(liste) != 3 {
		t.Fatalf("moteurs trouves : %d, voulu 3 (le livre, mon-fork, fork-dossier-bin) — %+v", len(liste), liste)
	}
	if liste[0].Name != enginePin() {
		t.Errorf("le moteur en service doit etre premier, nomme de son millésime : obtenu %q", liste[0].Name)
	}
	if !liste[0].Current {
		t.Errorf("le moteur en service doit porter current : %+v", liste[0])
	}
	if liste[0].Tag != enginePin() || liste[0].Variant != "vulkan" || liste[0].Label != "Vulkan (Windows x64)" {
		t.Errorf("ce que Aidros sait est perdu : %+v", liste[0])
	}
	if liste[0].Path != filepath.Join(moteurDir, bin) {
		t.Errorf("chemin du moteur livre : obtenu %q, voulu %q", liste[0].Path, filepath.Join(moteurDir, bin))
	}

	fork := moteurNomme(t, liste, "mon-fork")
	if fork.Current {
		t.Errorf("mon-fork n'est pas le moteur en service : %+v", fork)
	}
	if fork.Variant != "" || fork.Tag != "" || fork.Label != "" {
		t.Errorf("rien n'est su sur mon-fork, rien ne doit etre devine : %+v", fork)
	}
	if fork.Path != filepath.Join(backendsDir(), "mon-fork", bin) {
		t.Errorf("chemin de mon-fork : obtenu %q", fork.Path)
	}

	sousBin := moteurNomme(t, liste, "fork-dossier-bin")
	if sousBin.Path != filepath.Join(backendsDir(), "fork-dossier-bin", "bin", bin) {
		t.Errorf("un moteur range sous bin/ doit etre trouve : obtenu %q", sousBin.Path)
	}
}

// TestSameBinPathCI : le drapeau current se pose en comparant deux chemins. La casse
// ne doit jamais l'éteindre, sur aucun système : c'est ce que la fonction promet, et la
// mesure est la même partout. La tolérance aux séparateurs mélangés est propre a
// Windows, ou « \ » et « / » désignent la meme entrée ; l'écrire avec des antislashes
// pour tous les systemes faisait rougir ce filet sous Linux, ou Clean ne les convertit
// pas. Les chemins viennent donc de filepath, et la partie Windows est sous garde.
func TestSameBinPathCI(t *testing.T) {
	bin := filepath.Base(engineBinaryRels()[0])
	moteur := filepath.Join(string(filepath.Separator), "Moteurs", "b12257", bin)

	if !sameBinPathCI(moteur, strings.ToUpper(moteur)) {
		t.Errorf("le meme binaire écrit en majuscules passe pour un autre moteur : %q", moteur)
	}
	if !sameBinPathCI(moteur, strings.ToLower(moteur)) {
		t.Errorf("le meme binaire écrit en minuscules passe pour un autre moteur : %q", moteur)
	}
	if !sameBinPathCI(moteur, moteur) {
		t.Errorf("un chemin compare a lui-meme doit etre le meme moteur : %q", moteur)
	}

	if autre := filepath.Join(string(filepath.Separator), "Moteurs", "b12258", bin); sameBinPathCI(moteur, autre) {
		t.Errorf("deux millésimes différents passent pour le même moteur : %q et %q", moteur, autre)
	}
	if vide := filepath.Join(string(filepath.Separator), "Moteurs", bin); sameBinPathCI(moteur, vide) {
		t.Errorf("deux chemins différents passent pour le même moteur : %q et %q", moteur, vide)
	}

	if sameBinPathCI("", moteur) || sameBinPathCI(moteur, "") {
		t.Errorf("un chemin absent doit rester comparé a rien : le drapeau current ne doit pas s'allumer")
	}

	if filepath.Separator == '\\' {
		if !sameBinPathCI(`C:\Moteurs\ENGINE\b12257\`+bin, `c:/moteurs/engine/b12257/`+bin) {
			t.Errorf("le meme moteur Windows, écrit avec l'autre séparateur et une autre casse, n'est pas reconnu")
		}
	}
}

// moteurNomme : l'enregistrement qui porte ce nom. Le tri est Current puis Name : un
// index ne dit rien d'un dossier ajoute, et l'indexer aurait fait rougir ce filet pour
// une raison sans rapport avec ce qu'il garde.
func moteurNomme(t *testing.T, liste []engineDetected, nom string) engineDetected {
	t.Helper()
	for _, d := range liste {
		if d.Name == nom {
			return d
		}
	}
	t.Fatalf("le moteur %q n'est pas rendu : %+v", nom, liste)
	return engineDetected{}
}

func TestEngineDetecteDossierAbsence(t *testing.T) {
	testHome(t)
	if got := engineDetectedList(); len(got) != 0 {
		t.Fatalf("aucun moteur pose, liste rendue : %+v", got)
	}
}

func TestHandleBackendsRendUnTableau(t *testing.T) {
	testHome(t)
	bin := filepath.Base(engineBinaryRels()[0])
	ecrisFichier(t, filepath.Join(backendsDir(), "mon-fork", bin), "mon propre build")

	rec := httptest.NewRecorder()
	handleBackends(rec, httptest.NewRequest(http.MethodGet, "/api/backends", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code : %d, voulu 200", rec.Code)
	}
	var rendu []engineDetected
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la reponse n'est pas un tableau nu : %v (%s)", err, rec.Body.String())
	}
	if len(rendu) != 1 || rendu[0].Path != filepath.Join(backendsDir(), "mon-fork", bin) {
		t.Fatalf("corps : %s", rec.Body.String())
	}

	testHome(t)
	rec = httptest.NewRecorder()
	handleBackends(rec, httptest.NewRequest(http.MethodGet, "/api/backends", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code sans dossier backends : %d, voulu 200", rec.Code)
	}
	if rec.Body.String() != "[]\n" {
		t.Errorf("un poste sans moteur rend %q, voulu un tableau vide", rec.Body.String())
	}
}

func TestHandleEngineRendLesCheminsQueLInterfaceLit(t *testing.T) {
	testHome(t)
	bin := filepath.Base(engineBinaryRels()[0])
	moteurInstalle(t, engineDir(enginePin()), enginePin(), "vulkan", "Vulkan (Windows x64)", bin)

	rec := httptest.NewRecorder()
	handleEngine(rec, httptest.NewRequest(http.MethodGet, "/api/engine", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code : %d", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("reponse : %v", err)
	}

	for _, cle := range []string{"backends_dir", "prebuilt", "compiled", "variants", "variants_detail"} {
		if _, ok := rendu[cle]; !ok {
			t.Errorf("/api/engine ne rend pas %q : l'editeur de presets a un trou au lieu d'un choix", cle)
		}
	}
	if rendu["backends_dir"] != backendsDir() {
		t.Errorf("backends_dir : obtenu %v, voulu %q", rendu["backends_dir"], backendsDir())
	}
	prebuilt, ok := rendu["prebuilt"].(map[string]any)
	if !ok {
		t.Fatalf("prebuilt n'est pas un objet : %v", rendu["prebuilt"])
	}
	if prebuilt["bin"] != filepath.Join(engineDir(enginePin()), bin) {
		t.Errorf("prebuilt.bin : obtenu %v, voulu le moteur installe", prebuilt["bin"])
	}
	if prebuilt["dir"] != engineRoot() {
		t.Errorf("prebuilt.dir : obtenu %v, voulu %q", prebuilt["dir"], engineRoot())
	}
	compiled, ok := rendu["compiled"].(map[string]any)
	if !ok {
		t.Fatalf("compiled n'est pas un objet : %v", rendu["compiled"])
	}
	if compiled["bin"] != "" {
		t.Errorf("aucun moteur n'est compile ici, compiled.bin rend %v", compiled["bin"])
	}

	details, ok := rendu["variants_detail"].([]any)
	if !ok {
		t.Fatalf("variants_detail n'est pas un tableau : %v", rendu["variants_detail"])
	}
	identifiants, ok := rendu["variants"].([]any)
	if !ok {
		t.Fatalf("variants n'est pas un tableau : %v", rendu["variants"])
	}
	if len(details) != len(identifiants) {
		t.Fatalf("variants rend %d identifiants, variants_detail %d variantes", len(identifiants), len(details))
	}
	for i, v := range details {
		dv, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("variante %d : %v", i, v)
		}
		if dv["id"] != identifiants[i] {
			t.Errorf("variante %d : variants_detail dit %v, variants dit %v", i, dv["id"], identifiants[i])
		}
		if dv["label"] == nil || dv["label"] == "" {
			t.Errorf("variante %v rend un libelle vide : l'editeur ne saurait pas la nommer", dv["id"])
		}
	}
}

// TestEngineContratAvecLEditeurDePresets : l'editeur de presets lit lc.prebuilt.bin,
// lc.prebuilt.dir, lc.compiled.bin, lc.backends_dir. Le Go doit les rendre. Le contrat
// est lu dans le JS servi (ui/src/js), jamais dans ui/index.html qui est genere.
// Le plancher est la MESURE du 1er/12 : six cles (trois feuilles, trois objets). Sans
// lui, un motif qui ne mord plus rend un vert qui a l'air d'une mesure.
func TestEngineContratAvecLEditeurDePresets(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("ui", "src", "js", "07-models.js"))
	if err != nil {
		t.Fatalf("07-models.js : %v — le fichier a change de nom et ce filet lit le source par son nom", err)
	}
	lues := map[string]bool{}
	for _, m := range regexp.MustCompile(`\blc\.([a-z_]+)(?:\.([a-z_]+))?`).FindAllStringSubmatch(string(js), -1) {
		if m[2] != "" {
			lues[m[1]+"."+m[2]] = true
			lues[m[1]] = true
			continue
		}
		lues[m[1]] = true
	}
	if len(lues) < 6 {
		t.Fatalf("%d clefs lues par l'editeur dans /api/engine, attendu au moins 6 : %v", len(lues), lues)
	}

	testHome(t)
	bin := filepath.Base(engineBinaryRels()[0])
	moteurInstalle(t, engineDir(enginePin()), enginePin(), "vulkan", "Vulkan (Windows x64)", bin)
	// La cle catalogue ne se rend que quand le feed du fabricant est connu : le JS
	// la lit sous lc.catalogue et tolere son absence. Le cache du poste n'est pas une
	// matiere de test : il se pose ici, et se retire apres, pour que la route soit
	// jouee avec un feed connu au lieu de dependre de l'etat du poste.
	cacheFeedStrata.Lock()
	feedAvant, atAvant, enCoursAvant := cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours
	cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours = feedDeTest(t), time.Now(), false
	cacheFeedStrata.Unlock()
	defer func() {
		cacheFeedStrata.Lock()
		cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours = feedAvant, atAvant, enCoursAvant
		cacheFeedStrata.Unlock()
	}()
	rec := httptest.NewRecorder()
	handleEngine(rec, httptest.NewRequest(http.MethodGet, "/api/engine", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code : %d", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("reponse : %v", err)
	}

	for cle := range lues {
		premier, seconde, _ := strings.Cut(cle, ".")
		v, ok := rendu[premier]
		if !ok {
			t.Errorf("/api/engine ne rend pas %q, que l'editeur de presets lit — le champ reste vide", cle)
			continue
		}
		if seconde == "" {
			continue
		}
		obj, ok := v.(map[string]any)
		if !ok {
			t.Errorf("%s n'est pas un objet : %v", premier, v)
			continue
		}
		if _, ok := obj[seconde]; !ok {
			t.Errorf("/api/engine ne rend pas %q, que l'editeur de presets lit", cle)
		}
	}

	// Le catalogue rendu porte les deux rubriques que l'editeur annonce. Une cle
	// presente mais vide laisserait l'editeur sans rien a nommer.
	cat, ok := rendu["catalogue"].(map[string]any)
	if !ok {
		t.Errorf("catalogue rendu %v, un objet attendu avec moteurs et control", rendu["catalogue"])
	} else {
		for _, rubrique := range []string{"moteurs", "control"} {
			if _, ok := cat[rubrique]; !ok {
				t.Errorf("catalogue sans la cle %s : le feed du fabricant est connu et la route ne le nomme pas", rubrique)
			}
		}
	}

	// Le contrat du 23 decembre a deux branches : le feed connu rend la cle, le feed
	// inconnu l'omet. Sans ce temoin, une route qui rendrait un catalogue vide en
	// toute circonstance satisferait la premiere branche et tromperait l'editeur.
	cacheFeedStrata.Lock()
	cacheFeedStrata.feed = nil
	cacheFeedStrata.Unlock()
	nu := httptest.NewRecorder()
	handleEngine(nu, httptest.NewRequest(http.MethodGet, "/api/engine", nil))
	var renduNu map[string]any
	if err := json.Unmarshal(nu.Body.Bytes(), &renduNu); err != nil {
		t.Fatalf("reponse sans feed : %v", err)
	}
	if _, present := renduNu["catalogue"]; present {
		t.Error("catalogue rendu alors que le feed du fabricant est inconnu : l'editeur annoncerait un paquet vide")
	}
}

func TestEngineCompileTrouveAuxDispositionsCMake(t *testing.T) {
	testHome(t)
	repo := defaultRepoDir()
	ext := ""
	if os.PathSeparator == '\\' {
		ext = ".exe"
	}
	rel := filepath.Join("build", "bin", "Release", "llama-server"+ext)
	ecrisFichier(t, filepath.Join(repo, rel), "construit ici")

	if got := engineCompiledChoice()["bin"]; got != filepath.Join(repo, rel) {
		t.Errorf("compiled.bin : obtenu %v, voulu %q", got, filepath.Join(repo, rel))
	}

	ecrisFichier(t, filepath.Join(backendsDir(), "mon-fork", "build", "bin", "llama-server"+ext), "construit la")
	if got := engineDetectedList(); len(got) != 0 {
		t.Errorf("un moteur range sous build/bin n'est pas au rang des dossiers de backends : %+v", got)
	}
}
