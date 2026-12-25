package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le millésime du moteur ne REFUSE plus le lancement, il AVERTIT (ordre de
// l'humain du 21/11 : « prévoir avertissement + millésime sur presets en vert si
// endpoint = moteur installé sinon rouge »). Ces tests portent les trois états de
// la couleur, et le fait que le préflight passe.
//
// POURQUOI UN TEST SUR LE PRÉFLIGHT ET PAS SEULEMENT SUR LA COULEUR : baisser une
// garde sans la rendre lisible est pire qu'un refus. Un refus nommait le problème
// (« le moteur MoE ne déclare pas sa version dans engine/BUILD.json ») ; un silence
// l'enterre. Donc la couleur est testée POUR CHAQUE cas où le préflight laisse passer.

// strataMoteurFixture pose un moteur MoE au sol, avec le millésime de SON DOSSIER
// et celui de SON BUILD.json choisis séparément. C'est la distinction qui a coûté
// quatre tours chez la voisine le 17/11 : le dossier dit ce que le PRESET veut
// dire, le BUILD.json dit ce qui EST LÀ.
//
// Lecture seule pour le reste : aucun processus, aucun modèle de 74 Go, aucun
// réseau (même discipline que home_preflight_cresius_test.go).
func strataMoteurFixture(t *testing.T, dossier, versionMoteur string) map[string]string {
	t.Helper()
	parallelTestHome(t)
	return strataMoteurDansLeHome(t, dossier, versionMoteur)
}

// strataMoteurDansLeHome : pose un moteur SANS toucher au home. Séparé de la
// fixture parce que testHome (store_test.go:10) crée un NOUVEAU t.TempDir() à
// chaque appel, et que strataPortableJSON encode les chemins du moteur
// RELATIVEMENT À AjeanHome() AU MOMENT OÙ IL ÉCRIT. Poser deux moteurs en
// appelant la fixture deux fois préparerait donc un premier moteur dont la
// config ne se décode plus sous le second home : il passerait pour absent.
// Faute vue en relisant le code, avant de la jouer.
func strataMoteurDansLeHome(t *testing.T, dossier, versionMoteur string) map[string]string {
	t.Helper()
	home := moeHome()
	src := filepath.Join(home, "strata-"+dossier)
	exe := filepath.Join(src, "engine", "strata.exe")
	py := filepath.Join(src, "python", "python.exe")
	cfg := filepath.Join(src, "strata-swift-iq3_xxs.json")
	for _, p := range []string{exe, py, filepath.Join(src, "serve", "server.py")} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("fixture, jamais execute"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := map[string]any{"version": versionMoteur, "backend": "hip", "source": "release"}
	if err := strataWriteJSON(filepath.Join(filepath.Dir(exe), "BUILD.json"), meta); err != nil {
		t.Fatal(err)
	}
	base := map[string]any{"exe": exe, "args": []any{"--pack", filepath.Join(moeDataDir(), "packs", "swift-iq3_xxs"), "--max-context", "86016"}}
	encoded, err := strataPortableJSON(base, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = strataWriteJSON(cfg, encoded); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"ENGINE": "moe", "MOE_RUNTIME": "strata-windows", "MOE_BACKEND": "hip",
		"MOE_CONFIG": cfg, "MOE_SOURCE": src, "MOE_PYTHON": py,
		"CTX": "86016", "MOE_KV": "int8", "MOE_SPEC": "3", "MOE_VRAM_RESERVE": "4096", "MOE_VISION": "0",
	}
}

// TestPreflightAccepteMillésimeDivergent : un moteur dont le BUILD.json ne porte
// pas le millésime que l'application connaît doit DEMARRER QUAND MÊME, et sa
// couleur doit être VERTE. L'ordre du 25/12 retire la dernière confrontation :
// ce que GitHub publie avertit, ce que l'application embarque n'a rien à imposer.
// Sans ceci, un poste qui pose un moteur plus récent que son manifeste resterait
// rouge alors que tout fonctionne.
func TestPreflightAccepteMillésimeDivergent(t *testing.T) {
	// Le cas Bekka, mesuré le 17/11 : son preset pointait strata-0.1.48-hip alors
	// que l'exe épinglait 0.1.57. Ici dans sa forme de 2026-12 : preset ET moteur
	// d'accord sur un millésime que CETTE application ne connaît pas.
	c := strataMoteurFixture(t, "0.1.57-hip", "0.1.57")
	if _, _, err := moeStrataPreflight(c); err != nil {
		t.Fatalf("le millésime refuse encore le lancement : %v", err)
	}
	mv, ok, avis := strataMillésimePreset(c)
	if !ok {
		t.Fatalf("vert attendu pour un moteur posé d'accord avec son preset : %q", avis)
	}
	if mv != "0.1.57" {
		t.Errorf("millésime rendu %q, attendu 0.1.57 (le nom du moteur posé, pas celui demande)", mv)
	}
	if avis != "" {
		t.Errorf("aucun avis attendu, rendu : %q — la comparaison avec le millésime de l'application est retirée, celle avec le fabricant a sa propre voie", avis)
	}
}

// TestLAvisDuPosteNeNommePlusLEpinglage : la phrase du tableau de bord et la
// confrontation de la constante sont retirées, et se prouvent au texte source.
// La notification, elle, a ses propres filets (moteur_veille_control_test.go).
func TestLAvisDuPosteNeNommePlusLEpinglage(t *testing.T) {
	for _, nom := range []string{"web_api.go", "backend_moe_strata.go"} {
		src, err := sourceGo(nom)
		if err != nil {
			t.Fatalf("lire %s : %v", nom, err)
		}
		if strings.Contains(src, "épinglée") {
			t.Errorf("%s écrit encore « épinglée » : le tableau de bord nommerait le millésime de l'application au lieu de celui que le fabricant publie", nom)
		}
	}
	src, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	if corps := corpsFonction(t, src, "func strataMillésimePreset("); strings.Contains(corps, "strataVersion") {
		t.Error("strataMillésimePreset se confronte encore à la constante : un moteur posé plus récent que le manifeste redeviendrait rouge")
	}
	if !strings.Contains(src, "demande != pose") {
		t.Error("la confrontation du preset avec le moteur posé a disparu : un preset qui pointe un moteur absent redeviendrait vert")
	}
	// Le câble du contrôle, pas seulement sa phrase : l'avis doit RELIRE le
	// composant du poste. Sans ces deux appels, le contrôle reste dans le
	// préflight et l'interface n'en dit rien, là où le journal du poste disait long.
	for _, câble := range []string{
		"moteurDossierDuComposant(moteurDuPoste(), backend, dossier)",
		"moteurComposantInstallé(dossierDuComposant)",
	} {
		if !strings.Contains(src, câble) {
			t.Errorf("l'avis ne branche plus %s : le défaut mesuré du 24/12 ne remonterait plus à l'écran", câble)
		}
	}
}

// TestMillésimePresetVert : le VERT de l'humain, « si endpoint = moteur installé ».
// Les trois millésimes d'accord : celui que le preset demande, celui que le moteur
// posé déclare, celui qu'a épinglé cette application.
func TestMillésimePresetVert(t *testing.T) {
	c := strataMoteurFixture(t, strataVersion+"-hip", strataVersion)
	if _, _, err := moeStrataPreflight(c); err != nil {
		t.Fatalf("meme millésime refuse : %v", err)
	}
	mv, ok, avis := strataMillésimePreset(c)
	if !ok {
		t.Fatalf("vert attendu, rendu rouge : %q", avis)
	}
	if mv != strataVersion {
		t.Errorf("millésime %q, attendu %q", mv, strataVersion)
	}
	if avis != "" {
		t.Errorf("aucun avis attendu sur un preset vert, rendu : %q", avis)
	}
}

// TestMillésimePresetRougePresetContreMoteur : le rouge qui a fait perdre quatre
// tours — le PRESET nomme un millésime que le dossier posé ne déclare pas.
func TestMillésimePresetRougePresetContreMoteur(t *testing.T) {
	c := strataMoteurFixture(t, strataVersion+"-hip", "0.1.48")
	mv, ok, avis := strataMillésimePreset(c)
	if ok {
		t.Fatalf("preset %s contre moteur posé 0.1.48 : doit être rouge", strataVersion)
	}
	if mv != "0.1.48" {
		t.Errorf("millésime rendu %q, attendu 0.1.48 : la couleur doit dire ce qui EST LÀ", mv)
	}
	for _, veut := range []string{strataVersion, "0.1.48"} {
		if !strings.Contains(avis, veut) {
			t.Errorf("l'avis doit nommer %q, rendu : %q", veut, avis)
		}
	}
}

// TestMillésimePresetMoteurAbsent : rouge, et l'avis doit nommer la pièce qui
// manque — le piège du 14/11 était un refus qui ne disait pas QUOI.
func TestMillésimePresetMoteurAbsent(t *testing.T) {
	c := strataMoteurFixture(t, strataVersion+"-hip", strataVersion)
	exe := filepath.Join(c["MOE_SOURCE"], "engine", "strata.exe")
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if _, _, err := moeStrataPreflight(c); err == nil {
		t.Fatal("moteur absent accepte : la garde-la (piece manquante) ne joue plus")
	}
	_, ok, avis := strataMillésimePreset(c)
	if ok {
		t.Fatal("moteur absent : doit etre rouge")
	}
	if avis == "" {
		t.Fatal("rouge sans avis : la couleur ne dirait rien")
	}
}

// TestMillésimePresetNonMoE : un preset llama.cpp ou externe n'est NI vert NI
// rouge. Une couleur sur un preset sans rapport ferait mentir la légende.
func TestMillésimePresetNonMoE(t *testing.T) {
	c := map[string]string{"ENGINE": "llamacpp", "BIN": "x", "MODEL": "y"}
	if mv, _, avis := strataMillésimePreset(c); mv != "" || avis != "" {
		t.Errorf("preset non MoE juge : millésime %q avis %q", mv, avis)
	}
}
