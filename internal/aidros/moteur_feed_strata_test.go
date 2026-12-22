package aidros

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// (c) — le catalogue du fabricant comme PROPOSITION, l'embed en secours. Les filets
// jouent la MATIERE relue du feed 0.2.37 (descendu le 21/12, sha vérifié contre son
// SHA256SUMS), réduite aux paquets qui regardent ce poste : engine windows 0.1.84,
// shape_engines nemochonk 0.1.88 sur v0.2.36, control windows 0.1.89.

const matiereFeedStrata = `{
  "channel": "stable",
  "app": { "version": "0.2.37" },
  "engine": { "packages": [
    {"version":"0.1.84","backend":"hip","variant":"rx9070","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-engine-0.1.84-windows-x86_64-hip-rx9070.tar.gz","sha256":"6c6cfa17c67e821261fb91fa4be3eb6167fe6f1c62060d6f3eb71f986c681873","size":558588232,"archs":["gfx1200","gfx1201"]},
    {"version":"0.1.84","backend":"hip","variant":"rdna2","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-engine-0.1.84-windows-x86_64-hip-rdna2.tar.gz","sha256":"bc11fb60bd608b840652493de0d0b51e5bd355a19ec1ceafba6676a04b49f217","size":191979376,"archs":["gfx1030","gfx1031","gfx1032"]},
    {"version":"0.1.84","backend":"hip","variant":"rdna3","platform":"windows-x86_64","format":"tar.gz","url":"strata-engine-0.1.84-windows-x86_64-hip-rdna3.tar.gz","sha256":"","size":0,"archs":["gfx1100","gfx1101","gfx1102","gfx1151"]},
    {"version":"0.1.84","backend":"cuda","variant":"cuda12","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-engine-0.1.84-windows-x86_64-cuda-cuda12.tar.gz","sha256":"3ba08df873a650918499527719ae262a6207fe8896b120d956f7eb32b4582d09","size":796672299,"archs":["sm_75","sm_86","sm_89"]},
    {"version":"0.1.84","backend":"sycl","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-engine-0.1.84-windows-x86_64-sycl.tar.gz","sha256":"a1aaaa","size":55087123,"archs":["bmg-g31"]},
    {"version":"0.1.89","backend":"hip","variant":"rx9070","platform":"linux-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-engine-0.1.89-linux-x86_64-hip-rx9070.tar.gz","sha256":"b2bbbb","size":685144730,"archs":["gfx1200","gfx1201"]},
    {"version":"0.1.89","backend":"hip","variant":"rx9070","platform":"windows-x86_64","format":"tar.gz","url":"strata-engine-0.1.89-windows-x86_64-hip-rx9070.tar.gz","sha256":"","size":0,"archs":["gfx1200","gfx1201"]}
  ]},
  "control": { "version": "0.1.89", "packages": [
    {"platform":"windows-x86_64","format":"zip","entry":"strata.py","url":"strata-control-0.1.89-windows-x86_64.zip","sha256":"c3cccc","size":64031496}
  ]},
  "shape_engines": { "packages": [
    {"shape":"nemochonk","version":"0.1.87","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.35/strata-nemochonk-0.1.87-windows-x86_64-hip.tar.gz","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size":585679801,"archs":["gfx1200","gfx1201"]},
    {"shape":"nemochonk","version":"0.1.88","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"https://github.com/Niko1221/Strata/releases/download/v0.2.36/strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz","sha256":"341e12bfa0c3eab1f691df4c83454ed41dc9e285f6da81089a185a48e9831806","size":610634182,"archs":["gfx1200","gfx1201"]},
    {"shape":"q4_lite","version":"0.1.89","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-q4-lite-0.1.89-windows-x86_64-hip.tar.gz","sha256":"ed787a50c714c7f2b7a191548d62dcd8ad63e4f8665c5a7df0aaeed24374efde","size":855035499,"archs":["gfx1200","gfx1201"]}
  ]}
}`

func feedDeTest(t *testing.T) *feedStrata {
	t.Helper()
	f, err := lireFeedStrata([]byte(matiereFeedStrata))
	if err != nil {
		t.Fatalf("lire la matière du feed : %v", err)
	}
	return f
}

// TestLaPlateformeDuPosteEstNommee : le feed nomme des plateformes, pas des GOOS.
func TestLaPlateformeDuPosteEstNommee(t *testing.T) {
	cas := map[string]string{
		"windows/amd64": "windows-x86_64",
		"linux/amd64":   "linux-x86_64",
		"darwin/arm64":  "macos-arm64",
		"linux/arm64":   "",
		"windows/386":   "",
	}
	for paire, attend := range cas {
		var goos, goarch string
		if i := strings.IndexByte(paire, '/'); i > 0 {
			goos, goarch = paire[:i], paire[i+1:]
		}
		if got := plateformeStrata(goos, goarch); got != attend {
			t.Errorf("%s : plateforme %q, %q attendue", paire, got, attend)
		}
	}
}

// TestLaVarianteDuPaquetVientDeLaCarte : la table Go et celle de l'installateur doivent
// dire la même chose, sinon Go choisit un paquet que r6 n'irait pas chercher. Le filet
// relit r6 dans sa propre matière embarquée, il ne recopie pas la table.
func TestLaVarianteDuPaquetVientDeLaCarte(t *testing.T) {
	r6 := string(strataInstallScript)
	cas := map[string]string{
		"gfx1201": "rx9070",
		"gfx1200": "rx9070",
		"gfx1151": "rdna3",
		"gfx1100": "rdna3",
		"gfx1030": "rdna2",
		"gfx1150": "",
		"sm_89":   "",
		"":        "",
	}
	for arch, attend := range cas {
		if got := variantePaquetStrata(arch); got != attend {
			t.Errorf("%s : variante %q, %q attendue", arch, got, attend)
		}
		if attend == "" {
			continue
		}
		if ligne := "'" + arch + "'{'hip-" + attend + "'}"; !strings.Contains(r6, ligne) {
			t.Errorf("l'installateur ne marie pas %s à hip-%s (%q absent de r6) : Go proposerait un paquet que r6 ne chargerait pas",
				arch, attend, ligne)
		}
	}
}

// TestLePaquetDuMoteurEstChoisiPourLaCarte : la sélection croise plateforme, backend et
// variante. Les trois rejets sont nommés, un refus muet ne dit pas au poste pourquoi.
func TestLePaquetDuMoteurEstChoisiPourLaCarte(t *testing.T) {
	f := feedDeTest(t)

	p, err := choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "hip", "rx9070")
	if err != nil {
		t.Fatalf("moteur windows hip rx9070 : %v", err)
	}
	if p.Version != "0.1.84" || p.Size != 558588232 {
		t.Errorf("moteur windows hip rx9070 : %s %d o, 0.1.84 558588232 o attendus", p.Version, p.Size)
	}
	if nom := nomPaquetStrata(p.URL); nom != "strata-engine-0.1.84-windows-x86_64-hip-rx9070.tar.gz" {
		t.Errorf("nom du paquet moteur : %q", nom)
	}

	if p, err = choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "hip", "rdna2"); err != nil {
		t.Fatalf("moteur windows hip rdna2 : %v", err)
	} else if p.Version != "0.1.84" || p.Size != 191979376 {
		t.Errorf("moteur rdna2 : %s %d o attendu 0.1.84 191979376 o", p.Version, p.Size)
	}

	if _, err = choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "hip", "strixpoint"); err == nil {
		t.Error("variante strixpoint : acceptée alors que le feed ne la nomme pas pour windows-x86_64")
	} else if !strings.Contains(err.Error(), "strixpoint") {
		t.Errorf("refus strixpoint : %q — le refus doit nommer la variante qui manque", err.Error())
	}

	if p, err = choisirPaquetStrata(f, feedSectionMoteur, "linux-x86_64", "hip", "rx9070"); err != nil {
		t.Fatalf("moteur linux hip rx9070 : %v", err)
	}
	if p.Version != "0.1.89" {
		t.Errorf("moteur linux : %s, 0.1.89 attendu — le poste a pris le paquet d'un autre plateau", p.Version)
	}

	if _, err = choisirPaquetStrata(f, feedSectionMoteur, "", "hip", "rx9070"); err == nil {
		t.Error("plateforme vide : acceptée, le feed serait traversé sans filtre")
	}

	if _, err = choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "sycl", ""); err != nil {
		t.Errorf("sycl à variante vide : %v — une variante vide doit se sélectionner par le backend seul", err)
	}

	if _, err = choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "hip", "rdna3"); err == nil {
		t.Error("le paquet rdna3 sans sha256 est passé : rien ne serait vérifié avant de poser 256 Mo")
	} else if !strings.Contains(err.Error(), "sha256") {
		t.Errorf("refus sans sha : %q", err.Error())
	}
}

// TestLeControlANomVersionDeSection : le control n'a ni backend ni variante, sa version
// est celle de la SECTION. C'est la deuxieme source d'appariement, mesurée sur le feed
// 0.2.37 : control 0.1.89 pendant que son moteur Windows est 0.1.84.
func TestLeControlANomVersionDeSection(t *testing.T) {
	f := feedDeTest(t)
	p, version, err := controlDuFeedStrata(f, "windows-x86_64")
	if err != nil {
		t.Fatalf("control windows : %v", err)
	}
	if version != "0.1.89" {
		t.Errorf("version du control : %q, 0.1.89 attendu", version)
	}
	if p.Size != 64031496 || p.Format != "zip" {
		t.Errorf("control windows : %d o %s, 64031496 o zip attendus", p.Size, p.Format)
	}
	if _, _, err = controlDuFeedStrata(f, "macos-arm64"); err == nil {
		t.Error("control macos : accepté alors que le feed n'en nomme aucun ici")
	}
}

// TestLaFormeDeMoteurSeChoisitSansVariante : NemoChonk est windows-hip a variante VIDE.
// Imposer la variante de la carte le rejetterait ; c'est le paquet que Julien veut poser.
func TestLaFormeDeMoteurSeChoisitSansVariante(t *testing.T) {
	f := feedDeTest(t)
	p, err := choisirPaquetStrata(f, feedSectionForme, "windows-x86_64", "hip", "")
	if err != nil {
		t.Fatalf("shape_engines windows hip : %v", err)
	}
	if p.Shape != "nemochonk" || p.Version != "0.1.87" || p.Variant != "" || p.Size != 585679801 {
		t.Errorf("forme retenue : %s %s variante %q %d o, le premier nemochonk attendu (0.1.87, variant vide)", p.Shape, p.Version, p.Variant, p.Size)
	}
	if !strings.Contains(p.SHA256, "aaaaaaaa") {
		t.Errorf("sha256 du paquet nemochonk : %q", p.SHA256)
	}
}

// TestLesURLNuesDuFeedSontResolues : le feed melange URL completes et noms nus, selon la
// release d'ou vient le paquet. Une URL nue envoyee telle quelle a Invoke-WebRequest
// telecharge une page d'erreur et le sha refuse a l'arrivee.
func TestLesURLNuesDuFeedSontResolues(t *testing.T) {
	nue := "strata-control-0.1.89-windows-x86_64.zip"
	if got := resoudreURLStrata(nue, "v0.2.37"); got != "https://github.com/Niko1221/Strata/releases/download/v0.2.37/"+nue {
		t.Errorf("url nue : %q", got)
	}
	absolue := "https://github.com/Niko1221/Strata/releases/download/v0.2.36/strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz"
	if got := resoudreURLStrata(absolue, "v0.2.37"); got != absolue {
		t.Errorf("url absolue modifiee : %q", got)
	}
	if got := resoudreURLStrata(nue, ""); got != "" {
		t.Errorf("sans etiquette : %q — une url inventee ne vaut pas un telechargement", got)
	}
	if got := resoudreURLStrata("", "v0.2.37"); got != "" {
		t.Errorf("url vide : %q", got)
	}
	if got := nomPaquetStrata(absolue); got != "strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz" {
		t.Errorf("nom du paquet : %q", got)
	}
}

// TestLeFeedIllisibleEstNomme : un feed vide ou casse n'est pas un verdict, c'est un
// secours a prendre. Le message doit le dire, sinon l'installateur accuse le millésime.
func TestLeFeedIllisibleEstNomme(t *testing.T) {
	for _, brut := range []string{"", "{", "[1,2]", "null"} {
		if _, err := lireFeedStrata([]byte(brut)); err == nil {
			t.Errorf("matiere %q : acceptee", brut)
		}
	}
	f, err := lireFeedStrata([]byte(`{"engine":{"packages":[]}}`))
	if err != nil {
		t.Fatalf("feed a section vide : %v", err)
	}
	if _, err = choisirPaquetStrata(f, feedSectionMoteur, "windows-x86_64", "hip", "rx9070"); err == nil {
		t.Error("section vide acceptée : le secours de l'embed ne se déclencherait pas")
	}
	if _, err = choisirPaquetStrata(nil, feedSectionMoteur, "windows-x86_64", "hip", "rx9070"); err == nil {
		t.Error("feed nil accepté")
	}
}

func embedDeTest() []byte {
	return []byte(`{
  "version": "0.2.34",
  "commit": "eb6613fa",
  "engine_version": "0.1.84",
  "control_version": "0.1.84",
  "python": {"name":"python-3.12.10-embed-amd64.zip","url":"https://www.python.org/ftp/python/3.12.10/python-3.12.10-embed-amd64.zip","sha256":"4acbed6d"},
  "pip": {"name":"get-pip.py","url":"https://bootstrap.pypa.io/get-pip.py","sha256":"356e0d0d"},
  "engines": {
    "hip-rx9070": {"backend":"hip","dir":"engine","archs":["gfx1200","gfx1201"]},
    "cuda12": {"backend":"cuda","dir":"engine-cuda12","archs":["sm_75"]}
  }
}`)
}

func demandeDeTest() demandeMoteurStrata {
	return demandeMoteurStrata{Plateforme: "windows-x86_64", Backend: "hip", Variante: "rx9070", ClePaquet: "hip-rx9070"}
}

// TestLeManifesteSeRefaitAutourDuMoteurChoisi : le feed nomme le moteur et le control,
// l'embed garde python et pip.
func TestLeManifesteSeRefaitAutourDuMoteurChoisi(t *testing.T) {
	f := feedDeTest(t)
	d := demandeDeTest()
	d.Moteur = "0.1.84"
	brut, mill, err := manifesteDepuisLeFeed(f, embedDeTest(), d)
	if err != nil {
		t.Fatalf("manifeste pour le moteur épinglé : %v", err)
	}
	if mill != "0.1.84" {
		t.Errorf("millésime rendu : %s, 0.1.84 attendu", mill)
	}
	var m manifesteAdapte
	if err = json.Unmarshal(brut, &m); err != nil {
		t.Fatalf("relire le manifeste rendu : %v", err)
	}
	if m.Version != "0.2.37" {
		t.Errorf("version du manifeste : %q, 0.2.37 attendu", m.Version)
	}
	if m.EngineVersion != "0.1.84" || m.ControlVersion != "0.1.89" {
		t.Errorf("engine_version=%s control_version=%s, 0.1.84 et 0.1.89 attendus", m.EngineVersion, m.ControlVersion)
	}
	moteur := m.Engines["hip-rx9070"]
	if moteur == nil {
		t.Fatalf("la cle hip-rx9070 a disparu du manifeste : r6 rejetterait avant de rien telecharger")
	}
	if moteur.Name != "strata-engine-0.1.84-windows-x86_64-hip-rx9070.tar.gz" || moteur.Size != 558588232 {
		t.Errorf("paquet moteur : %s %d o", moteur.Name, moteur.Size)
	}
	if moteur.Dir != "engine" || moteur.Backend != "hip" {
		t.Errorf("le paquet moteur perd dir=%q backend=%q : r6 deplierait au mauvais endroit", moteur.Dir, moteur.Backend)
	}
	if len(moteur.Archs) != 2 {
		t.Errorf("archs du paquet moteur : %v", moteur.Archs)
	}
	if m.Python == nil || m.Python.SHA256 != "4acbed6d" || m.Pip == nil || m.Pip.SHA256 != "356e0d0d" {
		t.Error("python ou pip ne viennent plus de l'embed : le feed ne les nomme pas, l'embed seul les connaît")
	}
	if m.Control == nil || m.Control.Name != "strata-control-0.1.89-windows-x86_64.zip" || m.Control.SHA256 != "c3cccc" {
		t.Errorf("control : %+v", m.Control)
	}
	if m.Control.URL != "https://github.com/Niko1221/Strata/releases/download/v0.2.37/strata-control-0.1.89-windows-x86_64.zip" {
		t.Errorf("url du control : %q", m.Control.URL)
	}
	for _, champ := range []string{"$manifest.control", "$manifest.engine_version", "$manifest.engines", "$manifest.pip", "$manifest.python", "$manifest.version"} {
		if !strings.Contains(string(strataInstallScript), champ) {
			t.Errorf("l'installateur ne lit plus %q : la fabrique doit suivre", champ)
		}
	}
}

// TestLaFormeDuMoteurANomPropre : la famille nommée du catalogue désigne le paquet de
// forme, et son moteur doit rester celui qui a été demandé.
func TestLaFormeDuMoteurANomPropre(t *testing.T) {
	f := feedDeTest(t)
	d := demandeDeTest()
	d.Famille = "nemochonk"
	d.Moteur = "0.1.88"
	brut, mill, err := manifesteDepuisLeFeed(f, embedDeTest(), d)
	if err != nil {
		t.Fatalf("manifeste pour nemochonk 0.1.88 : %v", err)
	}
	if mill != "0.1.88" {
		t.Errorf("millésime rendu : %s, 0.1.88 attendu", mill)
	}
	var m manifesteAdapte
	if err = json.Unmarshal(brut, &m); err != nil {
		t.Fatalf("relire le manifeste rendu : %v", err)
	}
	moteur := m.Engines["hip-rx9070"]
	if moteur.Name != "strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz" {
		t.Errorf("paquet moteur rendu pour nemochonk : %q", moteur.Name)
	}
	if moteur.SHA256 != "341e12bfa0c3eab1f691df4c83454ed41dc9e285f6da81089a185a48e9831806" {
		t.Errorf("sha256 du paquet nemochonk : %q", moteur.SHA256)
	}
	if moteur.URL != "https://github.com/Niko1221/Strata/releases/download/v0.2.36/strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz" {
		t.Errorf("url du paquet nemochonk : %q — le feed la nomme sous v0.2.36, la réécrire serait une adresse inventée", moteur.URL)
	}
	if m.EngineVersion != "0.1.88" {
		t.Errorf("engine_version : %s, 0.1.88 attendu — c'est le nom du dossier que r6 va créer", m.EngineVersion)
	}

	d.Moteur = "0.1.90"
	if _, _, err = manifesteDepuisLeFeed(f, embedDeTest(), d); err == nil {
		t.Error("le feed nomme 0.1.88 et le poste demande 0.1.90 : accepté, un autre millésime serait posé sous l'étiquette demandée")
	} else if !strings.Contains(err.Error(), "0.1.90") {
		t.Errorf("refus de millésime : %q", err.Error())
	}
}

// TestLeManifesteRefuseUneAdresseInventee : le feed ne dit rien de python ni de pip, et ne
// nomme sa release que dans app.version. Sans elle, les paquets dont il ne donne que le
// nom sont introuvables : mieux vaut le secours de l'embed qu'une adresse devinée.
func TestLeManifesteRefuseUneAdresseInventee(t *testing.T) {
	f := feedDeTest(t)
	f.App.Version = ""
	if _, _, err := manifesteDepuisLeFeed(f, embedDeTest(), demandeDeTest()); err == nil {
		t.Error("release du feed inconnue : le manifeste s'est fait quand même, avec une adresse inventée")
	} else if !strings.Contains(err.Error(), "release") {
		t.Errorf("refus sans release : %q", err.Error())
	}

	sansControl := feedDeTest(t)
	sansControl.Control.Packages = nil
	if _, _, err := manifesteDepuisLeFeed(sansControl, embedDeTest(), demandeDeTest()); err == nil {
		t.Error("le feed ne nomme aucun control : le manifeste s'est fait sans la pièce")
	}

	if _, _, err := manifesteDepuisLeFeed(nil, embedDeTest(), demandeDeTest()); err == nil {
		t.Error("feed nil : le secours de l'embed doit être annoncé, pas un manifeste vide")
	}

	if _, _, err := manifesteDepuisLeFeed(feedDeTest(t), []byte(`{"python":null,"pip":null,"engines":{}}`), demandeDeTest()); err == nil {
		t.Error("un embed sans python ni pip accepté : r6 jetterait sur une pièce sans adresse")
	} else if !strings.Contains(err.Error(), "python") {
		t.Errorf("le refus ne nomme pas la pièce manquante : %q", err.Error())
	}
}

// TestLeSecoursNommeCeQuiEstPose : un feed injoignable laisse l'installation d'hier
// possible, et le poste l'entend. Le feed est une proposition, l'embed en secours : un
// refus aurait tué une installation qui marchait la veille.
func TestLeSecoursNommeCeQuiEstPose(t *testing.T) {
	brut, installeur, avis := manifesteSelonLeFeed(nil, embedDeTest(), "hip", "13", "gfx1201", "0.1.88", "nemochonk")
	if string(brut) != string(embedDeTest()) {
		t.Error("le secours n'est pas l'embed : l'installation d'hier ne serait plus possible")
	}
	if avis == "" || !strings.Contains(avis, "moteur figé") {
		t.Errorf("le secours est silencieux (%q) : le poste ne saurait pas qu'il pose le millésime épinglé", avis)
	}
	if installeur.ClePaquet != "hip-rx9070" || installeur.Variante != "rx9070" {
		t.Errorf("la clé de l'installateur : %q variante %q", installeur.ClePaquet, installeur.Variante)
	}
	if installeur.Moteur != "0.1.88" || installeur.Famille != "nemochonk" {
		t.Errorf("la demande transmise : %+v", installeur)
	}

	f := feedDeTest(t)
	brut, installeur, avis = manifesteSelonLeFeed(f, embedDeTest(), "hip", "13", "gfx1201", "0.1.84", "swift")
	if avis != "" {
		t.Errorf("le feed nomme ce moteur et un avis est tombé quand même : %q", avis)
	}
	if string(brut) == string(embedDeTest()) {
		t.Error("le manifeste rendu est l'embed : le feed n'aurait rien changé")
	}
	if moteurDuManifeste(brut) != "0.1.84" {
		t.Errorf("engine_version du manifeste rendu : %s", moteurDuManifeste(brut))
	}

	brut, _, avis = manifesteSelonLeFeed(f, embedDeTest(), "hip", "13", "gfx1201", "0.1.90", "swift")
	if string(brut) != string(embedDeTest()) {
		t.Error("le feed ne nomme pas 0.1.90 et le secours n'est pas l'embed")
	}
	if avis == "" || !strings.Contains(avis, "0.1.90") {
		t.Errorf("le refus du feed ne nomme pas le millésime demandé : %q", avis)
	}
}

// TestLaCleDeInstallateurVientDeLaCarte : CUDA se dérive du toolkit sans lire la carte,
// HIP de l'architecture de la carte. Une architecture inconnue laisse l'installateur
// choisir lui-même ('auto'), comme il l'a toujours fait : le Go n'invente pas de paquet.
func TestLaCleDeInstallateurVientDeLaCarte(t *testing.T) {
	cas := []struct {
		backend, toolkit, arch, cle, variante string
	}{
		{"hip", "13", "gfx1201", "hip-rx9070", "rx9070"},
		{"hip", "13", "gfx1030", "hip-rdna2", "rdna2"},
		{"hip", "13", "gfx1100", "hip-rdna3", "rdna3"},
		{"hip", "13", "gfx1150", "hip-rdna3", "auto"},
		{"hip", "13", "", "hip-rdna3", "auto"},
		{"cuda", "12", "gfx1201", "cuda12", ""},
		{"cuda", "13", "", "cuda13", ""},
	}
	for _, c := range cas {
		cle, variante := clePaquetInstalleur(c.backend, c.toolkit, c.arch)
		if cle != c.cle || variante != c.variante {
			t.Errorf("%s toolkit %s carte %q : cle %q variante %q, attendu %q %q",
				c.backend, c.toolkit, c.arch, cle, variante, c.cle, c.variante)
		}
	}
}

// TestLeWrapperRetrouveLePaquetParSaCle : le wrapper Go du setup retrouve l'archive dans
// manifest['engines'] par son nom et préfixe lui-même le v de la release. Le filet relit
// le wrapper dans sa matière embarquée : changer l'un sans l'autre casse une installation
// téléchargée pour rien.
func TestLeWrapperRetrouveLePaquetParSaCle(t *testing.T) {
	wrapper := string(strataSetupWrapper)
	for _, contrat := range []string{
		"manifest['engines']",
		"expected['sha256']",
		"releases/download/v'+manifest['version']+'/'",
	} {
		if !strings.Contains(wrapper, contrat) {
			t.Errorf("le wrapper ne lit plus %q : la forme du manifeste rendu doit suivre", contrat)
		}
	}
}

// TestLeManifesteAdaptePasseAuFlux : la garde doit lire le manifeste adapté, pas
// l'embed, et l'installateur doit recevoir la clé du paquet choisi. Sans l'une des deux,
// le poste redescendrait le millésime épinglé sous l'étiquette du moteur demandé.
func TestLeManifesteAdaptePasseAuFlux(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	src := string(brut)
	debut := strings.Index(src, "func moeStrataInstall(")
	if debut < 0 {
		t.Fatal("moeStrataInstall introuvable")
	}
	corps := src[debut:]
	for _, voie := range []string{
		"manifesteDuMoteurDemande(r)",
		"gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))",
		"os.WriteFile(filepath.Join(moeHome(), \"windows-manifest.json\"), manifeste, 0o600)",
		"if installeur.Variante != \"\" {\n\t\targs = append(args, \"-HipVariant\", installeur.Variante)\n\t}",
		"lcPhase(fmt.Sprintf(\"Strata %s",
	} {
		if !strings.Contains(corps, voie) {
			t.Errorf("le flux ne contient plus %q : le manifeste du feed n'atteindrait pas l'installateur", voie)
		}
	}
	if n := strings.Count(corps, "moteurDuManifeste(manifeste)"); n < 2 {
		t.Errorf("moteurDuManifeste(manifeste) appelé %d fois dans le flux, 2 attendus : la ligne d'étape et la garde doivent nommer le millésime réellement posé, pas la constante épinglée", n)
	}
	garde := strings.Index(corps, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))")
	script := strings.Index(corps, "runStrataInstallStep(moeHome(), script, args...)")
	if garde < 0 || script < 0 {
		t.Fatal("la garde ou l'appel au script est introuvable : resserrer le filet")
	}
	if garde > script {
		t.Errorf("la garde parle après le script (%d > %d) : le message de r6 masquerait le refus", garde, script)
	}
	if n := strings.Count(corps, "windows-manifest.json"); n != 1 {
		t.Errorf("windows-manifest.json écrit %d fois dans le flux, attendu 1", n)
	}
}

// TestLeModeMoteurSeulAtteintLeScript : le drapeau du script ne sert à rien si
// aucune voie Go ne le passe. Le filet relit les deux bords — la porte Go et la
// garde r6 qu'il recule — et exige que ce mode s'arrête avant d'écrire un preset :
// un preset posé sur des poids non préparés prétend un modèle prêt.
func TestLeModeMoteurSeulAtteintLeScript(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	corps := string(brut)[strings.Index(string(brut), "func moeStrataInstall("):]

	porte := strings.Index(corps, "if r.MoteurSeul {\n\t\targs = append(args, \"-EngineOnly\")\n\t}")
	if porte < 0 {
		t.Error("le flux ne passe plus -EngineOnly : le mode moteur seul resterait dans le script seul")
	}
	script := strings.Index(corps, "runStrataInstallStep(moeHome(), script, args...)")
	if porte < 0 || script < 0 {
		t.Fatal("la porte ou l'appel au script introuvable : resserrer le filet")
	}
	if porte > script {
		t.Errorf("la porte est posée après le script (%d > %d) : l'argument n'y arriverait pas", porte, script)
	}

	sortie := strings.Index(corps, "if r.MoteurSeul {\n\t\tinstalle = true")
	if sortie < 0 {
		t.Fatal("le mode moteur seul ne s'arrête plus après le script : il écrirait un preset sur des poids non préparés")
	}
	if sortie < script {
		t.Errorf("le mode moteur seul s'arrête avant le script (%d < %d) : le moteur ne serait pas posé", sortie, script)
	}
	preset := strings.Index(corps, "SavePreset(id,")
	if preset < sortie {
		t.Errorf("SavePreset appelé avant la sortie du mode moteur seul (%d < %d)", preset, sortie)
	}

	r6 := string(strataInstallScript)
	for _, voie := range []string{
		"[switch]$EngineOnly",
		"if(-not $EngineOnly){\nif(-not(Test-Path -LiteralPath $marker)",
		"if($EngineOnly){\n    $sourceItem=$null",
		"if($EngineOnly){\n    $buildPath=Join-Path $enginePath 'BUILD.json'",
	} {
		if !strings.Contains(r6, voie) {
			t.Errorf("r6 ne tient plus %q : le mode moteur seul paierait la source, ou s'arrêterait trop tôt", voie)
		}
	}
	if n := strings.Count(r6, "Dossier source non gere conserve"); n != 1 {
		t.Errorf("le refus de la source apparaît %d fois dans r6, attendu 1", n)
	}
	garde := strings.Index(r6, "Dossier source non gere conserve")
	seul := strings.Index(r6, "if(-not $EngineOnly){\nif(-not(Test-Path -LiteralPath $marker)")
	if garde < seul {
		t.Errorf("le refus de la source (%d) précède la porte du mode seul (%d) : la garde passerait avant", garde, seul)
	}
}
