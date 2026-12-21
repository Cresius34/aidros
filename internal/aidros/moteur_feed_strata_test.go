package aidros

import (
	"strings"
	"testing"
)

// (c) — le catalogue du fabricant comme PROPOSITION, l'embed en secours. Les filets
// jouent la MATIERE relue du feed 0.2.37 (descendu le 21/12, sha vérifié contre son
// SHA256SUMS), réduite aux paquets qui regardent ce poste : engine windows 0.1.84,
// shape_engines nemochonk 0.1.88 sur v0.2.36, control windows 0.1.89.

const matiereFeedStrata = `{
  "channel": "stable",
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
	if p.Shape != "nemochonk" || p.Version != "0.1.88" || p.Size != 610634182 {
		t.Errorf("forme retenue : %s %s %d o, nemochonk 0.1.88 610634182 o attendus", p.Shape, p.Version, p.Size)
	}
	if !strings.Contains(p.SHA256, "341e12bf") {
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
