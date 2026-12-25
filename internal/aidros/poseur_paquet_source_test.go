package aidros

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// TestPoseurDeplieLePaquetControl : l'installation neuve est morte deux fois chez
// l'humain (le 4/12 pour le sha du pip, le 4/12 aussi pour celle-ci) au même
// endroit : le wrapper aidros_setup.py, ligne 91, qui ouvre root/"setup.py".
//
// La cause, mesurée le 4/12 sur « Aidros proto » et sur mon propre poste :
//   - le manifeste épingle DEUX paquets. source = le zip du dépôt (codeload,
//     root "Strata-0.2.24/") ; control = le paquet du fabricant
//     (strata-control-0.1.72-windows-x86_64.zip, racine PLATE, 62 688 052 o,
//     sha fd3516d5…).
//   - le poseur ne téléchargeait QUE le codeload — git log -S '$manifest.control'
//     sur le poseur, en suivant les renommages de paquets : AUCUN commit. La
//     pièce control était épinglée, vérifiée par un filet, et jamais descendue.
//   - or à la racine du codeload la liste blanche ne retrouve QUE 2 noms sur 13
//     (LICENSE, tools — et ce tools-là est celui du dépôt, 190 fichiers, pas les
//     32 outils d'exécution). setup.py n'y est PAS au premier niveau : il est à
//     terminal/setup.py. Le déploiement écrivait 191 entrées, dont tools et
//     LICENSE, et s'arrêtait là. Le wrapper ne trouvait pas son setup.py.
//   - mon arbre à moi vient du paquet control, prouvé octet pour octet : le
//     fichier COMMIT du zip vaut 70ac2f24… comme celui de mon arbre, et
//     setup.py (800 606 o), VERSION, BUNDLE.json, README.txt sont identiques.
//     La liste blanche avait été écrite POUR ce paquet (8/13 noms au premier
//     niveau). Elle n'a jamais été vraie pour celui qu'on téléchargeait.
//   - le fabricant, dans son install.ps1 de v0.2.24, déplie le paquet control EN
//     ENTIER (« the archive of a release folder is rooted at the bundle itself
//     (control package) »). C'est la voie d'en face, lue avant d'écrire.
//
// Le filet ne peut pas ouvrir le zip (pas de réseau dans les tests) : il tient
// la CHAÎNE, manifeste → poseur → arbre. Si l'un des maillons bouge seul, il
// rougit, et c'est exactement le « bump fait à moitié » qui a déjà mordu.
func TestPoseurDeplieLePaquetControl(t *testing.T) {
	if len(strataInstallScript) == 0 {
		t.Fatal("le poseur incrusté est vide")
	}
	script := string(strataInstallScript)

	var m struct {
		Source struct {
			Name string `json:"name"`
			Root string `json:"root"`
		} `json:"source"`
		Control struct {
			Name   string `json:"name"`
			Root   string `json:"root"`
			SHA256 string `json:"sha256"`
		} `json:"control"`
	}
	if err := json.Unmarshal(strataWindowsManifest, &m); err != nil {
		t.Fatalf("le manifeste posé n'est pas du JSON : %v", err)
	}
	if m.Control.Name == "" {
		t.Fatal("le manifeste n'épingle plus la pièce control : le poseur retombe sur le zip du dépôt, qui n'a pas setup.py à sa racine")
	}

	// Le contrat du paquet control : racine PLATE. C'est ce qui fait atterrir
	// setup.py AU PREMIER NIVEAU du dossier source. Une racine qui bougerait
	// (ou un root laissé dans le JSON) replongerait dans la panne.
	if m.Control.Root != "" {
		t.Errorf("manifeste control.root = %q, attendu vide : le déploiement doit atterrir au premier niveau, sinon setup.py n'est pas là où le wrapper le cherche", m.Control.Root)
	}

	// Le poseur déploie la pièce qu'il a CHOISIE, pas une autre : racine et
	// empreinte lues sur ce même objet. Deux objets cités à la main, c'est le
	// air frais qui ment.
	for _, morceau := range []string{
		"$sourceZip=Get-Verified $sourceItem",
		"$sourceRacine=[string]$sourceItem.root",
		"[IO.File]::WriteAllText($marker,$sourceItem.sha256,[Text.Encoding]::ASCII)",
		"-ne $sourceItem.sha256",
	} {
		if !strings.Contains(script, morceau) {
			t.Errorf("le poseur ne lit plus %q sur la pièce choisie : racine, empreinte et marqueur se découplent, et un bump à moitié ressort vert", morceau)
		}
	}
	if !strings.Contains(script, "$manifest.control") {
		t.Error("le poseur ne considère plus la pièce control du manifeste : on retombe sur le zip du dépôt, setup.py reste à terminal/setup.py et le wrapper meurt en FileNotFoundError")
	}

	// Le paquet du fabricant contient son propre python embarqué (3 014 entrées,
	// 182,51 Mo) ; le poseur gère le python à part, avec son propre marqueur. Le
	// déplier deux fois écraserait la voie qu'il vient de poser.
	if !strings.Contains(script, "if($top -eq 'python'){continue}") {
		t.Error("le déploiement du paquet entier ne saute plus python : le python embarqué du fabricant écraserait celui que le poseur installe à part")
	}

	// Un arbre SANS setup.py est un arbre incomplet, pas un arbre d'un autre
	// temps : il faut le re-déplier. Sans cette clause, l'installation cassée
	// ne peut pas se réparer — le garde refusait « Dossier source non gere
	// conserve » sur un dossier qu'il avait lui-même laissé à moitié plein.
	if !strings.Contains(script, "$sourceIncomplet=(Test-Path -LiteralPath $source) -and -not(Test-Path -LiteralPath (Join-Path $source 'setup.py'))") {
		t.Error("le poseur ne juge plus l'arbre sur la présence de setup.py : un arbre à moitié déployé reste bloqué, et son installation n'est plus réparable par une reprise")
	}
	if !strings.Contains(script, "if(-not(Test-Path -LiteralPath $marker) -or $sourceIncomplet -or ([IO.File]::ReadAllText($marker).Trim()) -ne $sourceItem.sha256){") {
		t.Error("le bloc de déploiement ne s'ouvre plus quand le sha du control change : le control publié après la pose de l'arbre serait refusé, et le poste ne pourrait plus installer un modèle")
	}

	// Le refus qui reste juge l'arbre qu'on n'a PAS posé : un dossier COMPLET sans
	// notre marqueur est à quelqu'un d'autre (posé à la main, ou d'un autre temps),
	// le déploiement l'écraserait. Un arbre QUI PORTE notre marqueur est nôtre : il
	// se re-déplie, comme le moteur plus bas. Le 25/12/2026, la comparaison des sha
	// jetait « Sources d une autre version conservees. » sur notre propre arbre :
	// control 0.1.96 publié, marqueur 0.1.94 au poste, trois refus de suite.
	for _, refus := range []string{
		"Dossier source non gere conserve. Choisir un dossier TEST propre.",
		"Depliage des sources termine sans marqueur a jour.",
	} {
		if !strings.Contains(script, refus) {
			t.Errorf("le refus %q a disparu du poseur : un arbre posé à la main serait écrasé, ou un déploiement qui n'a pas écrit son marqueur passerait inaperçu", refus)
		}
	}
	// Le contrôle de FIN relit le marqueur que le déploiement vient d'écrire. Il ne
	// juge plus un millésime, il juge le geste : un déploiement qui n'aurait pas
	// écrit son marqueur doit crier. Exigé à la ligne, et non par la seule présence
	// de « -ne $sourceItem.sha256 » : cette forme vit aussi dans la condition du
	// bloc, et une chaîne qui vit à deux endroits satisfait un filet qui n'en vise
	// qu'un (mesure du 9/12/2026, rejouée ici par mon banc du 25/12).
	if !strings.Contains(script, "if(-not(Test-Path -LiteralPath $marker) -or [IO.File]::ReadAllText($marker).Trim() -ne $sourceItem.sha256){throw 'Depliage des sources termine sans marqueur a jour.'}") {
		t.Error("le poseur ne relit plus son marqueur après le déploiement : un déploiement qui n'a rien écrit passerait pour une installation réussie")
	}
	if strings.Contains(script, "Sources d une autre version conservees.") {
		t.Error("le poseur refuse toujours un arbre qui porte le sha d'un control d'avant : chaque publication du fabricant condamnerait le poste jusqu'à un ménage à la main")
	}
	// Nos fichiers de leviers ne sont dans aucun paquet du fabricant : le re-dépliage
	// du control ne doit donc rien promettre sur eux, et rien ne les écrase.
	if strings.Contains(script, "strata-iq3_s.json") || strings.Contains(script, "strata-swift-iq3_s.json") {
		t.Error("le poseur nomme un de nos fichiers strata-*.json : la table des leviers du poste n'est pas dans le paquet du fabricant, elle ne se re-déplie pas")
	}
	if !strings.Contains(script, "-and -not $sourceIncomplet -and -not(Test-Path -LiteralPath $marker)") {
		t.Error("le refus « Dossier source non gere conserve » ne distingue plus l'arbre marqué (le nôtre, qui se re-déplie) de l'arbre posé à la main (qui doit rester intact)")
	}
}

// TestManifesteControlEstLaPieceDeService : les quatre valeurs que le Go compile
// et que le poseur lit dans le JSON sont une paire. Ici le nom du paquet du
// fabricant, son empreinte, et le millésime de control que le Go épingle.
func TestManifesteControlEstLaPieceDeService(t *testing.T) {
	var m struct {
		ControlVer string `json:"control_version"`
		Control    struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"control"`
	}
	if err := json.Unmarshal(strataWindowsManifest, &m); err != nil {
		t.Fatalf("le manifeste posé n'est pas du JSON : %v", err)
	}
	if m.ControlVer != strataControlVersion {
		t.Errorf("manifeste control_version = %q, constant Go %q : le bump a été fait à moitié",
			m.ControlVer, strataControlVersion)
	}
	// Le nom du paquet porte le millésime : s'il divergeait de control_version,
	// le poseur descendrait le paquet d'un autre temps sous un sha d'un autre
	// temps, et le marqueur écrirait une valeur que la reprise refusera.
	if !strings.Contains(m.Control.Name, "-"+m.ControlVer+"-") {
		t.Errorf("piece control nommee %q, millésime %q attendu dedans : le nom et le millésime se contredisent", m.Control.Name, m.ControlVer)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(m.Control.SHA256) {
		t.Errorf("control.sha256 = %q, attendu 64 hexadécimaux en minuscules", m.Control.SHA256)
	}
	if m.Control.Size <= 0 {
		t.Errorf("control.size = %d, attendu positif : la taille se lit chez le fabricant, pas devinée", m.Control.Size)
	}
}

// TestPoseurSansLeZipDuDepot : le codeload reste la voie de repli (un manifeste
// sans pièce control), mais il ne doit plus être la voie nommée en dur pour le
// déploiement. Ce filet rougit si l'on remet manifest.source comme seule source
// du déploiement, la forme exacte de la panne du 4/12.
func TestPoseurSansLeZipDuDepot(t *testing.T) {
	script := string(strataInstallScript)
	if len(script) == 0 {
		t.Fatal("le poseur incrusté est vide")
	}
	for _, morceau := range []string{
		"StartsWith($sourceRacine)",
		"Substring($sourceRacine.Length)",
		"$sourceNoms",
	} {
		if !strings.Contains(script, morceau) {
			t.Errorf("le poseur ne lit plus %q : la racine et la liste blanche reviennent en dur sur le zip du dépôt", morceau)
		}
	}
	if strings.Contains(script, "StartsWith($manifest.source.root)") {
		t.Error("le poseur nomme à nouveau la racine du zip du dépôt en dur pour déplier : c'est la panne du 4/12, setup.py n'est pas au premier niveau de ce zip")
	}
}
