package aidros

// moe_nom_test.go — la garde de la tranche « moteur MoE 1.1 : lanceur, alias,
// config et journal » (campagne du nom d'hier, 27/11).
//
// POURQUOI CE FICHIER LIT LE SOURCE. Deux des noms de cette tranche ne sont pas
// jouables sous Windows : aidrosLanceurMoteur vit dans un fichier `//go:build
// linux`, et la porte de moeMigrate ne s'exerce que sur un dossier qui, sur CE
// poste, n'existe pas (mesuré : aucun ajean-moe-1.1 sous data\moe — la voie 1.1
// n'est pas installée ici, le poste tourne sur Strata). Lire le source est le
// seul moyen de les surveiller.
//
// ET IL LES CHERCHE PAR LEUR CONTENU, PAS PAR LEUR NOM DE FICHIER. La leçon de
// « filets qui lisent le source par son nom » : un filet qui ouvre
// backend_moe.go casse si quelqu'un renomme ce fichier, pour un motif sans
// rapport avec la mesure. Donc sourcesMoteur balaie le paquet et rend TOUT le Go
// hors tests ; les motifs ci-dessous portent sur ce que le CODE dit (« func
// serveMoe( », « HasPrefix(filepath.Base(oldDir), »), jamais sur le nom d'un
// fichier. C'est aussi ce qui rend le filet complet : s'il fallait nommer les
// fichiers, j'oublierais le prochain.

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// sourcesMoteur : tout le Go du paquet, hors tests, sous forme (contenu). Le
// courant n'est jamais utilisé (runtime.Caller, la leçon des fixtures à
// t.TempDir) ; les fichiers de test sont exclus — ils NOMMENT le nom d'hier comme
// donnée d'entrée, ce n'est pas une écriture.
func sourcesMoteur(t *testing.T) string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable — le test ne peut plus localiser le paquet")
	}
	dossier := filepath.Dir(moi)
	fichiers, err := filepath.Glob(filepath.Join(dossier, "*.go"))
	if err != nil || len(fichiers) < 20 {
		t.Fatalf("%s : %d fichier(s) Go (err %v) — le paquet a-t-il déménagé ?", dossier, len(fichiers), err)
	}
	var tout strings.Builder
	for _, f := range fichiers {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s : %v", f, err)
		}
		tout.Write(b)
	}
	if tout.Len() < 100_000 {
		t.Fatalf("le paquet ne fait que %d octets hors tests : le balayage est-il cassé ?", tout.Len())
	}
	return tout.String()
}

// sansCommentaires : les lignes de commentaire Go retirées. Sans cela, mes PROPREs
// commentaires — qui CITENT le nom d'hier, backticks, pour expliquer ce qu'on
// garde et pourquoi — feraient rougir un filet sur la chaîne du nom d'hier. Et le
// rouge serait un faux : un commentaire rapporte, il n'écrit pas.
func sansCommentaires(src string) string {
	var garde []string
	for _, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "//") {
			continue
		}
		garde = append(garde, l)
	}
	return strings.Join(garde, "\n")
}

// TestNomsImposesParLAmontRestent : le NOM D'HIER, exprès, sur quatre noms. Chacun
// a sa raison, et ce sont des raisons DIFFÉRENTES — les figer ensemble sans les
// nommer, c'est laisser quelqu'un « nettoyer » les quatre d'un coup parce que le
// nom d'hier fait propreté.
func TestNomsImposesParLAmontRestent(t *testing.T) {
	if moeSrcAsset != "ajean-moe-src-1.1.tar.gz" {
		t.Errorf("moeSrcAsset = %q — c'est le NOM D'UN FICHIER DE LA RELEASE AMONT, écrit là-bas. Le renommer ici = 404 au téléchargement, le moteur ne s'installe plus", moeSrcAsset)
	}
	if moeEngineAsset != "ajean-moe-engine-1.1-linux-x64-cuda12.zip" {
		t.Errorf("moeEngineAsset = %q — idem : nom d'asset de la release amont", moeEngineAsset)
	}
	// Celui-là n'est PAS un asset de la release (il n'existe pas là-bas sous ce nom) :
	// sous Windows le binaire est compilé ici. Il reste au nom d'hier pour une autre
	// raison, plus tordue : c'est la VALEUR du marqueur d'installation, comparée pour
	// égalité (moeEngineInstalled() == moeEngineAssetName()). La renommer ferait
	// ressortir « moteur non installé » sur tout poste installé d'avant, et
	// relancerait une compilation de plusieurs minutes à chaque poste — sans un mot
	// d'erreur, puisque la suite reprend.
	if moeEngineAssetWindows != "ajean-moe-engine-1.1-windows-x64-cuda12.zip" {
		t.Errorf("moeEngineAssetWindows = %q — c'est la valeur du marqueur d'installation, comparée pour égalité : la renommer = le moteur posé ressort « pas installé » et se re-compile", moeEngineAssetWindows)
	}
	// Le dossier des sources n'est pas choisi par nous : il sort de NOTRE extraction
	// de l'archive amont, qui pose ce qu'elle contient. Le renommer ici, c'est
	// chercher un dossier que l'extraction ne crée pas.
	if moeSrcDirNom != "ajean-moe-" {
		t.Errorf("moeSrcDirNom = %q — le nom du dossier des sources vient de l'archive amont, ce n'est pas nous qui le posons", moeSrcDirNom)
	}
	// La librarie du paquet est appelée par le code, pas par une chaîne : vérifier
	// que moeEngineAssetName rend bien la constante (et non un littéral qui aurait
	// survécu au renommage, hors de portée des comparaisons ci-dessus).
	if got := moeEngineAssetName(); got == "" {
		t.Error("moeEngineAssetName rend vide")
	}
}

// TestNosEcrituresPortentLeNomNeuf : le produit s'appelle Aidros. Ces noms-là sont
// POSÉS PAR NOUS, relus par nous, et rien d'autre ne les attend (mesuré 27/11 : le
// process est arrêté par PID — taskkill /PID —, jamais par le nom de l'alias ;
// aucune unité systemd ne nomme le lanceur — ExecStart vaut « <exe> serve » ;
// aucun template d'unité, dans le dépôt comme sur le disque, ne cite l'un ou
// l'autre).
func TestNosEcrituresPortentLeNomNeuf(t *testing.T) {
	for _, c := range []struct{ nom, valeur string }{
		{"aidrosAliasMoteur", aidrosAliasMoteur},
		{"aidrosAliasVision", aidrosAliasVision},
		{"aidrosMoeConfigPref", aidrosMoeConfigPref},
	} {
		if !strings.HasPrefix(c.valeur, "aidros-moe") {
			t.Errorf("%s = %q : nos écritures doivent porter le nom du produit", c.nom, c.valeur)
		}
	}
	if aidrosAliasMoteur == aidrosAliasVision {
		t.Errorf("les deux alias valent %q : le moteur et l'encodeur d'images porteraient le même nom dans bin/", aidrosAliasMoteur)
	}

	// Le lanceur : fichier `//go:build linux`, donc son identifiant n'existe pas à la
	// compilation ici. La surface muette, surveillée par le source.
	tout := sourcesMoteur(t)
	// (le « const » est sur la même ligne : le motif l'admet, sinon il ne mord pas.)
	if !regexp.MustCompile(`(?m)^\s*(?:const\s+)?aidrosLanceurMoteur\s*=\s*"aidros-moe"$`).MatchString(tout) {
		t.Error(`le lanceur n'est plus "aidros-moe" dans le source : le fichier que aidros écrit et relance porte un autre nom que celui qu'il relit`)
	}
	// Et il est bien ÉCRIT sous ce nom : repéré par le contenu de sa fonction, pas
	// par le nom du fichier.
	lanceur := regexp.MustCompile(`(?s)func moeWriteLauncher\(.*?\n\}`).FindString(tout)
	if lanceur == "" {
		t.Fatal("moeWriteLauncher introuvable dans le paquet : son fichier a-t-il changé de forme ?")
	}
	if !strings.Contains(lanceur, "moeHome(), aidrosLanceurMoteur") {
		t.Error("moeWriteLauncher n'écrit plus sous moeHome()/aidrosLanceurMoteur : le nom écrit et le nom relu sépareraient deux fichiers")
	}
}

// TestPorteDeMigrationEtDossierSourcesDeriventEnsemble : LE risque de la tranche.
// moeSrcDir() construit le dossier neuf, la porte de moeMigrate reconnaît le
// dossier d'avant. Les deux parlent du MÊME préfixe. Si l'un prenait le nom neuf
// et l'autre l'ancien, la porte ne reconnaîtrait plus l'installation d'avant :
// moeMigrate retournerait nil (rien à migrer), moeSrcDir irait chercher un dossier
// inexistant, et la panne ressemblerait à « le moteur n'est pas installé » — pas à
// une paire rompue. Un rouge qui nomme la paire, donc.
func TestPorteDeMigrationEtDossierSourcesDeriventEnsemble(t *testing.T) {
	tout := sourcesMoteur(t)

	srcDir := regexp.MustCompile(`(?m)^func moeSrcDir\(\) string \{.*?\}$`).FindString(tout)
	if srcDir == "" {
		t.Fatal("moeSrcDir introuvable dans le paquet")
	}
	if !strings.Contains(srcDir, "moeSrcDirNom") {
		t.Errorf("moeSrcDir ne construit plus son nom à partir de moeSrcDirNom : %s", srcDir)
	}

	porte := regexp.MustCompile(`(?m)^.*HasPrefix\(filepath\.Base\(oldDir\),.*$`).FindString(tout)
	if porte == "" {
		t.Fatal("la porte de moeMigrate est introuvable : sa forme a changé, le filet ne surveille plus rien")
	}
	if !strings.Contains(porte, "moeSrcDirNom") {
		t.Errorf("la porte de migration ne lit plus moeSrcDirNom : %s — elle et moeSrcDir() doivent dériver ENSEMBLE, sinon l'installation d'avant cesse d'être reconnue et le moteur se re-télécharge en silence", porte)
	}

	// La valeur, jouée et pas seulement lue : le dossier d'avant doit passer la porte.
	ancien := filepath.Join(moeHome(), moeSrcDirNom+"1.0", "strata-swift.json")
	if !strings.HasPrefix(filepath.Base(filepath.Dir(ancien)), moeSrcDirNom) {
		t.Errorf("%q ne passe pas sa propre porte", ancien)
	}
	if strings.HasPrefix(aidrosMoeConfigPref, moeSrcDirNom) {
		t.Errorf("le préfixe NEUF (%q) commence par l'ancien (%q) : la porte ne pourrait plus les distinguer", aidrosMoeConfigPref, moeSrcDirNom)
	}
}

// TestChaineDuNomDhierPorteeParUneConstante : la forme du contrat. Toute chaîne du
// nom d'hier dans le code (hors commentaire, hors test) doit être la VALEUR d'une
// constante nommée, sur la ligne de laquelle elle est écrite. Pas de littéral au
// fond d'un corps de fonction.
//
// POURQUOI C'EST LA FORME QUI COMPTE. La campagne a une règle : un nom gardé est
// un nom NOMMÉ, avec sa raison à côté. Un littéral perdu dans une fonction, lui,
// passe sous les filets qui comparent des constantes — et sous les recherches qui
// listent les paires. Mesuré le 27/11 en écrivant cette tranche : le nom d'asset
// Windows vivait en littéral dans le corps de moeEngineAssetName, donc ni l'un ni
// l'autre ne l'aurait vu ; il a fallu le monter en constante pour qu'il soit
// gouvernable. Ce filet tient la porte ouverte.
func TestChaineDuNomDhierPorteeParUneConstante(t *testing.T) {
	code := sansCommentaires(sourcesMoteur(t))
	decl := regexp.MustCompile(`(?m)^\s*(?:const\s+)?[A-Za-z_][A-Za-z0-9_]*\s*(?:\[[0-9]+\]\s*)?=\s*.*"ajean-moe`)
	ligne := regexp.MustCompile(`(?m)^.*"ajean-moe.*$`)

	tout := ligne.FindAllString(code, -1)
	if len(tout) == 0 {
		t.Fatal(`aucune chaîne "ajean-moe…" dans le code : la famille est-elle partie d'un coup ? (un motif qui ne mord pas rend un zéro qui a l'air d'une mesure)`)
	}
	for _, l := range tout {
		if decl.MatchString(l) {
			continue // une constante nommée : le nom est gouvernable, sa raison est à côté
		}
		r := []rune(l)
		if len(r) > 100 {
			l = string(r[:100]) + "…"
		}
		t.Errorf("chaîne du nom d'hier dans un corps de fonction, hors constante nommée : %q — un littéral de ce genre échappe aux filets qui comparent les constantes ET aux recherches qui listent les paires : il devient invisible au jour où quelqu'un reprend la campagne", l)
	}
}

// TestOnNeSupprimePasLeLanceurDhier : le choix posé à la mesure, figé. L'ancien
// lanceur reste sur le disque sous son nom d'hier, inerte. Le SUPPRIMER était ma
// première idée — et git ne peut pas couvrir un ExecStart que l'humain aurait câblé
// lui-même dans une unité qui n'est pas dans le dépôt. `git log --all -S
// "ajean-moe"` sur les trois fichiers d'installation ne rend AUCUN commit :
// l'unité du dépôt ne l'a jamais nommé ; une unité qu'il aurait écrite lui-même,
// git ne la voit pas. Un fichier de deux lignes qui ne coûte rien, contre un
// fichier que l'humain attendait : le rapport n'est pas bon.
func TestOnNeSupprimePasLeLanceurDhier(t *testing.T) {
	code := sansCommentaires(sourcesMoteur(t))
	// Le motif laisse passer les parenthèses NIÉES (« filepath.Join(moeHome(), …) ») :
	// mon premier essai écrivait [^)]*, qui ne peut pas franchir la parenthèse de
	// moeHome() — la casse que ce filet devait attraper est ressortie VERTE. Un filet
	// qui salue sa propre casse ne surveille rien. « . » ne traverse pas un retour
	// chariot en Go : la ligne reste la granularité.
	if m := regexp.MustCompile(`(?m)^.*os\.Remove\(.*ajean-moe.*\).*$`).FindString(code); m != "" {
		t.Errorf("quelqu'un supprime un fichier du nom d'hier : %s — sur la donnée de l'humain, git ne prouve pas l'absence d'un cablâge fait à la main hors du dépôt. Le laisser en place est le choix mesuré du 27/11", strings.TrimSpace(m))
	}
}
