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
    {"shape":"q4_lite","version":"0.1.89","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-q4-lite-0.1.89-windows-x86_64-hip.tar.gz","sha256":"ed787a50c714c7f2b7a191548d62dcd8ad63e4f8665c5a7df0aaeed24374efde","size":855035499,"archs":["gfx1200","gfx1201"],"notes":"AMD halo Qwen4 build: engine, CPU picture reader, GPU picture reader"},
    {"shape":"hy4","version":"0.1.83","backend":"hip","variant":"rdna2","platform":"windows-x86_64","format":"tar.gz","url":"strata-hy4-0.1.83-windows-x86_64-hip-rdna2.tar.gz","sha256":"1abeea92927bd23e9fc434193fb758765fc1a2ea28b2a2dbb44d85ca30a8747d","size":56331929,"archs":["gfx1030","gfx1031","gfx1032"],"notes":"Hy4-Flash runner for AMD RX 6000 / RDNA2 (gfx1030/1031/1032)"},
    {"shape":"hy4","version":"0.1.83","backend":"hip","variant":"rx9070","platform":"windows-x86_64","format":"tar.gz","url":"strata-hy4-0.1.83-windows-x86_64-hip-rx9070.tar.gz","sha256":"a8664c3b13605b78a5fade02abde3be570a2874b00777e8bef4d07a2552a79b4","size":57653780,"archs":["gfx1200","gfx1201"],"notes":"Hy4-Flash runner for AMD RX 9000 / RDNA4 (gfx1200/gfx1201)"},
    {"shape":"inkling2","version":"0.1.83","backend":"hip","variant":"rx9070","platform":"windows-x86_64","format":"tar.gz","url":"strata-inkling2-0.1.83-windows-x86_64-hip-rx9070.tar.gz","sha256":"7eaca0a40287d47952b29e23001c5392e446c693ce1ac2c46a5cf6cead3e799a","size":60581883,"archs":["gfx1200","gfx1201"],"notes":"Inkling-2-Mini runner for AMD RX 9000 / RDNA4 (gfx1200/gfx1201)"},
    {"shape":"ling32","version":"0.1.83","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-ling32-0.1.83-windows-x86_64-hip.tar.gz","sha256":"d3654feb364a9917645989b9cc472df42cb0b4d513b2f9efc0723c69f4a451e5","size":16518050,"archs":["gfx1030","gfx1031","gfx1032","gfx1100","gfx1200","gfx1201"]},
    {"shape":"glimmer","version":"0.1.90","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-glimmer-0.1.90-windows-x86_64-hip.tar.gz","sha256":"b20b9d70a8f820b182b2cc26c980098750057de4a463044585961a7537d0392a","size":15322192,"archs":["gfx1030","gfx1100","gfx1200","gfx1201"],"notes":"Glimmer build: engine, the small one"},
    {"shape":"glimmer","version":"0.1.89","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-glimmer-0.1.89-windows-x86_64-hip.tar.gz","sha256":"c90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90fc90f","size":14900000,"archs":["gfx1030","gfx1200","gfx1201"]},
    {"shape":"verre","version":"0.1.90","backend":"hip","variant":"rx9070","platform":"linux-x86_64","format":"tar.gz","url":"strata-verre-0.1.90-linux-x86_64-hip-rx9070.tar.gz","sha256":"f00df00df00df00df00df00df00df00df00df00df00df00df00df00df00df00d","size":12000000,"archs":["gfx1200","gfx1201"]},
    {"shape":"--","version":"0.1.90","backend":"hip","variant":"","platform":"windows-x86_64","format":"tar.gz","url":"strata-0.1.90-windows-x86_64-hip.tar.gz","sha256":"a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1a1b1","size":9000000,"archs":["gfx1200","gfx1201"]}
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
	brut, installeur, avis := manifesteSelonLeFeed(nil, embedDeTest(), "windows-x86_64", "hip", "13", "gfx1201", "0.1.88", "nemochonk")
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
	brut, installeur, avis = manifesteSelonLeFeed(f, embedDeTest(), "windows-x86_64", "hip", "13", "gfx1201", "0.1.84", "swift")
	if avis != "" {
		t.Errorf("le feed nomme ce moteur et un avis est tombé quand même : %q", avis)
	}
	if string(brut) == string(embedDeTest()) {
		t.Error("le manifeste rendu est l'embed : le feed n'aurait rien changé")
	}
	if moteurDuManifeste(brut) != "0.1.84" {
		t.Errorf("engine_version du manifeste rendu : %s", moteurDuManifeste(brut))
	}

	brut, _, avis = manifesteSelonLeFeed(f, embedDeTest(), "windows-x86_64", "hip", "13", "gfx1201", "0.1.90", "swift")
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

// TestLaFamilleDuCatalogueTrouveLeMoteurDeSaForme : le catalogue du moteur nomme ses
// familles dans son vocabulaire (hy4-flash, inkling-2-mini, qwen4-35b-a3b), le feed nomme
// ses formes dans le sien (hy4, inkling2, q4_lite). Sans jointure, choisirPaquetMoteur
// retombait sur la section engine : le manifeste posait le moteur général 0.1.84 sous le
// nom d'une famille qui a son propre moteur, SANS LE DIRE. La jointure se joue par
// préfixe normalisé, puis par le mot que le fabricant met dans ses notes.
func TestLaFamilleDuCatalogueTrouveLeMoteurDeSaForme(t *testing.T) {
	f := feedDeTest(t)
	cas := []struct {
		famille, forme, mill, variante string
	}{
		{"hy4-flash", "hy4", "0.1.83", "rx9070"},
		{"inkling-2-mini", "inkling2", "0.1.83", "rx9070"},
		{"ling-3.2-air", "ling32", "0.1.83", ""},
		{"glimmer", "glimmer", "0.1.90", ""},
		{"nemochonk", "nemochonk", "0.1.88", ""},
		{"qwen4-35b-a3b", "q4_lite", "0.1.89", ""},
	}
	for _, c := range cas {
		d := demandeDeTest()
		d.Famille = c.famille
		d.Moteur = c.mill
		d.Arch = "gfx1201"
		if formes := formesDuCatalogue(f, "windows-x86_64", "hip", c.famille); len(formes) != 1 || formes[0] != c.forme {
			t.Errorf("%s joint %v : une famille ne doit joindre qu'une forme, %s attendue", c.famille, formes, c.forme)
		}
		p, err := choisirPaquetMoteur(f, d)
		if err != nil {
			t.Errorf("%s : %v — la famille n'a pas joint son moteur de forme", c.famille, err)
			continue
		}
		if p.Shape != c.forme || p.Version != c.mill {
			t.Errorf("%s : paquet %s %s, %s %s attendu", c.famille, p.Shape, p.Version, c.forme, c.mill)
		}
		if p.Variant != c.variante {
			t.Errorf("%s : variante %q, %q attendue", c.famille, p.Variant, c.variante)
		}
	}
}

// TestLesFamillesGeneralesNeJoignentRien : huit familles du catalogue vivent sur le moteur
// général. Une jointure trop large (le mot « contenu dans » plutôt que « préfixe ») ferait
// joindre qwen au q4_lite par le mot « Qwen4 » des notes du fabricant, et poserait un moteur
// de forme sous le nom de Qwen3.8. Le préfixe seul est ce qui les tient à l'écart.
func TestLesFamillesGeneralesNeJoignentRien(t *testing.T) {
	f := feedDeTest(t)
	for _, famille := range []string{"qwen", "swift", "coder", "unsloth", "gyro", "nvfp4", "qwen36", "ornith"} {
		if formes := formesDuCatalogue(f, "windows-x86_64", "hip", famille); len(formes) != 0 {
			t.Errorf("%s joint %v : une famille générale doit rester sur le moteur général", famille, formes)
		}
		d := demandeDeTest()
		d.Famille = famille
		d.Arch = "gfx1201"
		p, err := choisirPaquetMoteur(f, d)
		if err != nil {
			t.Errorf("%s : %v", famille, err)
			continue
		}
		if p.Shape != "" || p.Version != "0.1.84" || p.Variant != "rx9070" {
			t.Errorf("%s : retombée sur %s %s variante %q, moteur général 0.1.84 rx9070 attendu",
				famille, p.Shape, p.Version, p.Variant)
		}
	}
}

// TestLesMillésimesCompatiblesTrientDuPlusRecent : la liste proposee sous un modele est
// celle que l'installateur peut poser, du plus recent au plus ancien. La matiere porte
// le cas du poste : le moteur general windows hip ne se pose qu'en 0.1.84, tandis que
// glimmer se pose en 0.1.90. Sans ce tri, le selecteur proposerait un millésime que le
// catalogue rejette, et l'erreur vue sur le poste se reproduirait.
func TestLesMillésimesCompatiblesTrientDuPlusRecent(t *testing.T) {
	f := feedDeTest(t)
	for _, c := range []struct {
		famille string
		attendu string
	}{
		{"qwen", "0.1.84"},
		{"nemochonk", "0.1.88,0.1.87,0.1.84"},
		{"glimmer", "0.1.90,0.1.89,0.1.84"},
		{"hy4-flash", "0.1.84,0.1.83"},
		{"inkling-2-mini", "0.1.84,0.1.83"},
		{"qwen4-35b-a3b", "0.1.89,0.1.84"},
	} {
		got := strings.Join(millésimesStrataDuFeed(f, "windows-x86_64", "hip", "gfx1201", c.famille), ",")
		if got != c.attendu {
			t.Errorf("%s : %q, %q attendu", c.famille, got, c.attendu)
		}
	}

	if got := strings.Join(millésimesStrataDuFeed(f, "windows-x86_64", "hip", "gfx1030", "hy4-flash"), ","); !strings.Contains(got, "0.1.83") {
		t.Errorf("gfx1030 : %q, le hy4 rdna2 0.1.83 attendu", got)
	}
	if got := millésimesStrataDuFeed(nil, "windows-x86_64", "hip", "gfx1201", "qwen"); got != nil {
		t.Errorf("feed nil : %v, l'absence attendue", got)
	}
	if got := millésimesStrataDuFeed(f, "", "hip", "gfx1201", "qwen"); got != nil {
		t.Errorf("plateforme vide : %v, l'absence attendue", got)
	}
}

// TestLePaquetSansEmpreinteNestJamaisPropose : le 0.1.89 windows de la section engine est
// nomme par le feed mais sans sha256. L'installateur le refuse : la liste ne doit pas
// promettre un moteur qu'elle ne saurait pas verifier.
func TestLePaquetSansEmpreinteNestJamaisPropose(t *testing.T) {
	f := feedDeTest(t)
	for _, famille := range []string{"qwen", "swift", "gyro"} {
		if got := strings.Join(millésimesStrataDuFeed(f, "windows-x86_64", "hip", "gfx1201", famille), ","); strings.Contains(got, "0.1.89") {
			t.Errorf("%s : %q, le 0.1.89 windows sans empreinte ne doit pas etre propose", famille, got)
		}
	}
}

// TestLeMoteurPoseNeSajouteQueSiSaFamilleLaPublie : le catalogue du fabricant et le
// catalogue deja lu du moteur choisi sont joints. Un moteur pose dont le catalogue ne
// publie pas la famille du modele reste hors de la liste.
func TestLeMoteurPoseNeSajouteQueSiSaFamilleLaPublie(t *testing.T) {
	f := feedDeTest(t)
	const fixture = `{"families":[{"family":"qwen","sizes":[{"model":"IQ3_S","id":"iq3_s"}]}]}`
	var cat strataCatalogue
	if err := json.Unmarshal([]byte(fixture), &cat); err != nil {
		t.Fatalf("fixture du catalogue : %v", err)
	}

	if got := strings.Join(millésimesCompatibles(f, &cat, "0.1.88", "windows-x86_64", "hip", "gfx1201", "qwen"), ","); got != "0.1.88,0.1.84" {
		t.Errorf("qwen pose en 0.1.88 : %q, [0.1.88 0.1.84] attendu", got)
	}
	if got := strings.Join(millésimesCompatibles(f, &cat, "0.1.88", "windows-x86_64", "hip", "gfx1201", "nemochonk"), ","); got != "0.1.88,0.1.87,0.1.84" {
		t.Errorf("nemochonk : %q, le moteur pose ne publie pas cette famille, il ne doit pas y entrer", got)
	}
	if got := millésimesCompatibles(nil, nil, "", "windows-x86_64", "hip", "gfx1201", "qwen"); len(got) != 0 {
		t.Errorf("aucune source : %v, l'absence attendue", got)
	}
	if got := strings.Join(millésimesCompatibles(nil, &cat, "0.1.88", "windows-x86_64", "hip", "gfx1201", "qwen"), ","); got != "0.1.88" {
		t.Errorf("feed injoignable, moteur pose qui publie la famille : %q, [0.1.88] attendu", got)
	}
}

// TestLaFormeSeFiltreSurLaCarteDuPoste : le feed nomme la même forme en plusieurs variantes
// triées par carte. Sans le filtre, le premier paquet du feed était posé : sur ce poste
// (gfx1201) le hy4 rdna2 passait avant le rx9070, et le moteur ne aurait rien su.
func TestLaFormeSeFiltreSurLaCarteDuPoste(t *testing.T) {
	f := feedDeTest(t)
	for _, c := range []struct{ arch, variante string }{
		{"gfx1201", "rx9070"},
		{"gfx1030", "rdna2"},
	} {
		p, err := choisirFormeStrata(f, "windows-x86_64", "hip", "hy4", "", c.arch)
		if err != nil {
			t.Errorf("%s : %v", c.arch, err)
			continue
		}
		if p.Variant != c.variante {
			t.Errorf("%s : variante %q, %q attendue", c.arch, p.Variant, c.variante)
		}
	}

	if _, err := choisirFormeStrata(f, "windows-x86_64", "hip", "glimmer", "", "gfx1150"); err == nil {
		t.Error("gfx1150 accepté pour glimmer : le feed ne nomme pas cette carte pour cette forme")
	} else if !strings.Contains(err.Error(), "gfx1150") {
		t.Errorf("le refus ne nomme pas la carte : %q", err.Error())
	}
}

// TestLaFormeRefuseLeMillésimeEtLaCarteNommee : un millésime que le feed ne nomme pas pour
// la forme reste un refus nommé, et la carte doit être dite quand elle est la seule raison.
func TestLaFormeRefuseLeMillésimeEtLaCarteNommee(t *testing.T) {
	f := feedDeTest(t)
	if _, err := choisirFormeStrata(f, "windows-x86_64", "hip", "hy4", "0.1.99", "gfx1201"); err == nil {
		t.Error("hy4 0.1.99 accepté : le feed ne le nomme pas")
	} else if !strings.Contains(err.Error(), "0.1.83") {
		t.Errorf("le refus ne nomme pas le millésime vu : %q", err.Error())
	}
	if _, err := choisirFormeStrata(nil, "windows-x86_64", "hip", "hy4", "", "gfx1201"); err == nil {
		t.Error("feed nil accepté comme un verdict")
	}
	if _, err := choisirFormeStrata(f, "windows-x86_64", "hip", "inconnue", "", "gfx1201"); err == nil {
		t.Error("une forme que le feed ne nomme pas du tout a été acceptée")
	}
}

// TestLaFormeQuiNeJoignePasRetombeNommee : une famille que le feed ne marie à aucune forme
// part sur le moteur général, et le refus de la forme nomme la carte si c'est elle qui a
// écarté les millésimes. Un refus muet sur la carte laisserait croire au millésime.
func TestLaFormeQuiNeJoignePasRetombeNommee(t *testing.T) {
	f := feedDeTest(t)
	d := demandeDeTest()
	d.Famille = "swift"
	d.Moteur = "0.1.84"
	d.Arch = "gfx1201"
	if formes := formesDuCatalogue(f, "windows-x86_64", "hip", "swift"); len(formes) != 0 {
		t.Fatalf("swift joint %v", formes)
	}
	p, err := choisirPaquetMoteur(f, d)
	if err != nil {
		t.Fatalf("la retombée sur le moteur général : %v", err)
	}
	if p.Shape != "" || p.Version != "0.1.84" {
		t.Errorf("retombée : %s %s, moteur général 0.1.84 attendu", p.Shape, p.Version)
	}

	p, err = choisirFormeStrata(f, "windows-x86_64", "hip", "hy4", "", "gfx1150")
	if err == nil {
		t.Errorf("gfx1150 accepté pour hy4 (%s %s) : le feed ne nomme pas cette carte", p.Shape, p.Version)
	} else if !strings.Contains(err.Error(), "gfx1150") {
		t.Errorf("le refus ne nomme pas la carte : %q", err.Error())
	}
}

// TestLaFamilleDeLaRouteTraverseJusquauManifeste : la carte du poste et la famille du
// catalogue entrent par manifesteSelonLeFeed. Si la carte n'est pas transmise a la jointure,
// le premier paquet de la forme part au manifeste : ici le hy4 rdna2 de Bekka, pose sous le
// nom d'un poste en rx9070. Le filet joue la route, pas la fonction de jointure seule.
func TestLaFamilleDeLaRouteTraverseJusquauManifeste(t *testing.T) {
	f := feedDeTest(t)
	brut, installeur, avis := manifesteSelonLeFeed(f, embedDeTest(), "windows-x86_64", "hip", "13", "gfx1201", "0.1.83", "hy4-flash")
	if avis != "" {
		t.Fatalf("la famille de forme est tombee au secours : %q", avis)
	}
	if installeur.Arch != "gfx1201" {
		t.Errorf("la carte transmise a la jointure : %q, gfx1201 attendu", installeur.Arch)
	}
	if moteurDuManifeste(brut) != "0.1.83" {
		t.Errorf("engine_version : %s, 0.1.83 attendu", moteurDuManifeste(brut))
	}
	var m manifesteAdapte
	if err := json.Unmarshal(brut, &m); err != nil {
		t.Fatalf("relire le manifeste rendu : %v", err)
	}
	moteur := m.Engines["hip-rx9070"]
	if moteur.Name != "strata-hy4-0.1.83-windows-x86_64-hip-rx9070.tar.gz" {
		t.Errorf("paquet moteur rendu pour hy4-flash sur gfx1201 : %q — le rdna2 de la voisine ne vaut rien ici", moteur.Name)
	}
	if moteur.SHA256 != "a8664c3b13605b78a5fade02abde3be570a2874b00777e8bef4d07a2552a79b4" {
		t.Errorf("sha256 du paquet hy4 rx9070 : %q", moteur.SHA256)
	}

	brut, _, avis = manifesteSelonLeFeed(f, embedDeTest(), "windows-x86_64", "hip", "13", "gfx1030", "0.1.83", "hy4-flash")
	if avis != "" {
		t.Fatalf("hy4-flash sur gfx1030 : %q", avis)
	}
	if err := json.Unmarshal(brut, &m); err != nil {
		t.Fatalf("relire le manifeste rendu pour gfx1030 : %v", err)
	}
	if m.Engines["hip-rdna2"].Name != "strata-hy4-0.1.83-windows-x86_64-hip-rdna2.tar.gz" {
		t.Errorf("paquet moteur rendu pour hy4-flash sur gfx1030 : %q", m.Engines["hip-rdna2"].Name)
	}
}

// TestLaNormalisationDesNoms : la jointure ne garde que lettres et chiffres, en minuscules.
// Les deux vocabulaires du fabricant (hy4-flash / hy4, inkling-2-mini / inkling2,
// q4_lite / Qwen4) se rejoignent là, et un nom vide ne joint rien.
func TestLaNormalisationDesNoms(t *testing.T) {
	cas := map[string]string{
		"hy4-flash":      "hy4flash",
		"inkling-2-mini": "inkling2mini",
		"q4_lite":        "q4lite",
		"Q4_Lite":        "q4lite",
		"  ling32  ":     "ling32",
		"":               "",
		"   ":            "",
		"é-ç":            "",
	}
	for brut, attend := range cas {
		if got := normaliseForme(brut); got != attend {
			t.Errorf("%q normalisé en %q, %q attendu", brut, got, attend)
		}
	}
	if formesDuCatalogue(feedDeTest(t), "windows-x86_64", "hip", "") != nil {
		t.Error("une famille vide joint des formes : toutes les installations partiraient sur une forme")
	}
	if formesDuCatalogue(nil, "windows-x86_64", "hip", "hy4-flash") != nil {
		t.Error("feed nil : des formes sont sorties de rien")
	}

	// La matiere du feed porte une forme dont le nom normalise est vide ("--"). Un
	// HasPrefix sur une forme vide est toujours vrai : sans la garde, cette forme
	// joindrait TOUTES les familles, generales comprises.
	for _, famille := range []string{"hy4-flash", "qwen", "glimmer"} {
		for _, forme := range formesDuCatalogue(feedDeTest(t), "windows-x86_64", "hip", famille) {
			if normaliseForme(forme) == "" {
				t.Errorf("%s joint la forme %q au nom vide : un prefixe vide est toujours satisfait", famille, forme)
			}
		}
	}
}
