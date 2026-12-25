package aidros

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// shaPipMesure est l'empreinte de get-pip.py MESURÉE par téléchargement. Trois
// valeurs en vingt et un jours, sous la même url : fb24e693… (épingle du 16/11),
// 356e0d0d… (mesurée le 4/12, 2 397 294 octets), 5e94c07a… (mesurée le 25/12,
// 2 397 416 octets — la pièce a grossi de 122 octets en même temps qu'elle changeait).
//
// bootstrap.pypa.io sert ce fichier sous la MEME url et le réédite sans changer
// d'adresse. Ce n'est pas une précaution de trop : l'installeur ne télécharge
// get-pip.py que si le Python posé n'a pas déjà pip (moe_portable_install.ps1), donc
// sur un poste qui l'a le sha ne sert à rien et l'incident ne paraît jamais ; sur une
// installation NEUVE il tombe sur la DERNIÈRE pièce descendue. Le 25/12, l'installateur
// nemochonk de Julien a refusé là, après le control, le moteur et python.
//
// ⚠ CE FILET ÉTAIT VERT LE 25/12 ALORS QUE L'INSTALLATION CASCAIT. Il apparie le
// manifeste posé et une constante Go : deux valeurs que NOUS avons écrites le 4/12.
// Une réédition chez le fournisseur ne se lit que en descendant la pièce ; un appariement
// ne la sent pas. La valeur se RE-LIT, elle ne se poursuit pas.
//
// Ce filet existe parce que la correction du 16/11 (6c686f35, branche bekka-rdna2)
// n'a jamais été fusionnée dans main : le 4/12, 18 jours plus tard, la même panne a
// frappé une installation neuve, au même endroit, avec le même message muet.
const shaPipMesure = "5e94c07a6edd97b0253953e677990add4f01a9ae5a56ee3ff00fbfa17156985f"

// TestManifesteStrataTientSesPropresValeurs : le manifeste que l'installeur LIT est
// un fichier posé ; les constantes que le Go lit sont compilées. Les deux mondes ne
// se recoupent pas, et quatre d'entre eux se citent l'un l'autre. Un « bump » fait à
// moitié — l'un des deux seulement rajeuni — ressort avec l'air frais et ment.
// C'est le piège que ma propre règle a déjà mordu (BUILD.json à moitié rajeuni, 16/11).
func TestManifesteStrataTientSesPropresValeurs(t *testing.T) {
	if len(strataWindowsManifest) == 0 {
		t.Fatal("le manifeste incrusté est vide : le //go:embed ne trouve plus son fichier")
	}
	var m struct {
		Version       string `json:"version"`
		Commit        string `json:"commit"`
		EngineVersion string `json:"engine_version"`
		ControlVer    string `json:"control_version"`
		Source        struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"source"`
		Control struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"control"`
		Python struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"python"`
		Pip struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"pip"`
		Engines map[string]struct {
			Name    string `json:"name"`
			URL     string `json:"url"`
			SHA256  string `json:"sha256"`
			Backend string `json:"backend"`
		} `json:"engines"`
	}
	// Le poseur le déplie avec ConvertFrom-Json : s'il n'est pas analysable,
	// l'installation meurt à sa première ligne, chez l'humain.
	if err := json.Unmarshal(strataWindowsManifest, &m); err != nil {
		t.Fatalf("le manifeste posé n'est pas du JSON : %v", err)
	}

	paires := []struct {
		champ, dansManifeste, dansLeGo string
	}{
		{"version", m.Version, strataSourceVersion},
		{"engine_version", m.EngineVersion, strataVersion},
		{"control_version", m.ControlVer, strataControlVersion},
		{"commit", m.Commit, strataSourceCommit},
	}
	for _, p := range paires {
		if p.dansManifeste != p.dansLeGo {
			t.Errorf("manifeste %s = %q, constant Go %q : le bump a été fait à moitié",
				p.champ, p.dansManifeste, p.dansLeGo)
		}
	}

	if m.Pip.SHA256 != shaPipMesure {
		t.Errorf("sha-256 de get-pip.py = %q, valeur mesurée %q : bootstrap.pypa.io a réédité "+
			"la pièce sous la même url. Sur une installation neuve l'installation se brise à la "+
			"dernière pièce, après des centaines de Mio descendus. Mesurer et reposer la valeur.",
			m.Pip.SHA256, shaPipMesure)
	}

	// Les pièces que l'installeur télécharge et somme. Le poseur compare le sha et
	// refuse ; une empreinte tronquée ou vide ferait refuser toute installation.
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	pieces := []struct {
		nom, url, sha string
	}{
		{"source", m.Source.URL, m.Source.SHA256},
		{"control", m.Control.URL, m.Control.SHA256},
		{"python", m.Python.URL, m.Python.SHA256},
		{"pip", m.Pip.URL, m.Pip.SHA256},
	}
	for nom, e := range m.Engines {
		pieces = append(pieces, struct{ nom, url, sha string }{"engines." + nom, e.URL, e.SHA256})
	}
	for _, p := range pieces {
		if !hex64.MatchString(p.sha) {
			t.Errorf("%s : empreinte %q, attendu 64 hexadécimaux en minuscules", p.nom, p.sha)
		}
		if !strings.HasPrefix(p.url, "https://") {
			t.Errorf("%s : url %q, attendu https", p.nom, p.url)
		}
	}
}

// TestPoseurNommeLeShaRecu : le refus d'empreinte est tombé sur un humain deux fois
// (16/11, 4/12) avec pour tout texte « SHA-256 incorrect : get-pip.py ». Sans le sha
// reçu, la panne oblige à re-telecharger à la main pour savoir ce que le serveur rend.
// Le poseur doit donc nommer l'attendu, le reçu, et la pièce qu'il garde sur disque.
func TestPoseurNommeLeShaRecu(t *testing.T) {
	if len(strataInstallScript) == 0 {
		t.Fatal("le poseur incrusté est vide")
	}
	script := string(strataInstallScript)
	for _, morceau := range []string{"attendu '+$item.sha256+", "recu '+$recu+", "piece gardee '+$part"} {
		if !strings.Contains(script, morceau) {
			t.Errorf("le refus d'empreinte du poseur ne nomme plus %q : la panne ressort muette, %s",
				morceau, "comme le 16/11 et le 4/12")
		}
	}
	// Le refus du pip, deuxième lieu du même aveu.
	if !strings.Contains(script, "sha recu '+$shaRecu+") {
		t.Error("le refus d'initialisation pip ne nomme plus le sha reçu")
	}
	if !strings.Contains(script, "sha epingle '+$manifest.pip.sha256+") {
		t.Error("le refus d'initialisation pip ne nomme plus le sha épinglé")
	}
}
