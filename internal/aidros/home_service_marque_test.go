package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le contrat home/service : la variable d'environnement qui dit où vivent les
// données et quel service les sert. Filet du lot « home et service » du 26/11.
//
// ⭐ POURQUOI CE FICHIER EXISTE. Ces deux variables ne sont PAS nôtres seules :
//   AJEAN_HOME est posée par l'humain lui-même (mesuré chez Bekka : variable User ET
//   Machine), AJEAN_SERVICE par les postes installés. Les retirer rend chaque poste
//   amnésique — sa racine, donc sa mémoire. D'où le patron du lot : ÉCRIRE le neuf
//   partout où nous posons, ADMETTRE l'ancien partout où nous lisons.
//
// ⚠ Ce que la mesure a détruit avant d'écrire : mon commit du pont affirmait que ces
//   noms « n'existent dans le code qu'en VALEURS de chaînes passées à os.Getenv, jamais
//   en identifiants Go ». Faux, recopié sans relire. La variable vit sur CINQ surfaces,
//   et la surface 4 est celle qui impose la lecture double : le jeton ${AJEAN_HOME}/ est
//   GRAVÉ DANS CHAQUE PRESET .env portable, que migrate_noms.go ne migrate pas.

// TestHomeAdmetLesDeuxNoms : la variable, dans l'ordre. Le neuf gagne, l'ancien est lu.
func TestHomeAdmetLesDeuxNoms(t *testing.T) {
	// Les deux absents : le défaut plateforme, pas le vide. Une racine vide enverrait
	// chaque chemin relatif à la racine du disque.
	t.Setenv(aidrosHomeEnv, "")
	t.Setenv(ajeanHomeAvant, "")
	if h := AidrosHome(); h == "" || h != defaultAidrosHome() {
		t.Errorf("ni AIDROS_HOME ni AJEAN_HOME : AidrosHome() rend %q, veut le défaut %q", h, defaultAidrosHome())
	}

	noveux := t.TempDir()
	ancien := t.TempDir()

	// Un seul nom posé : c'est lui. Les deux cas, car un poste d'avant ne pose que
	// celui d'hier et ne doit surtout pas retomber sur un défaut.
	t.Setenv(aidrosHomeEnv, noveux)
	t.Setenv(ajeanHomeAvant, "")
	if h := AidrosHome(); h != noveux {
		t.Errorf("%s posé seul : AjeanHome() rend %q", aidrosHomeEnv, h)
	}
	t.Setenv(aidrosHomeEnv, "")
	t.Setenv(ajeanHomeAvant, ancien)
	if h := AidrosHome(); h != ancien {
		t.Errorf("%s posé seul (le poste d'avant) : AjeanHome() rend %q, veut %q — la racine "+
			"de sa mémoire serait perdue sans un mot", ajeanHomeAvant, h, ancien)
	}

	// Les deux posés à deux valeurs : le neuf gagne, SUR CHAQUE PLATEFORME. Mesuré le
	// 26/11 avant d'écrire ce filet : ce que j'avais pris pour une collision de noms
	// n'est qu'une insensibilité à la CASSE (« ajean_home » = « AJEAN_HOME »), les deux
	// orthographes sont deux entrées distinctes et leurs valeurs coexistent. Le cas est
	// donc réel chez l'humain — un t.Skipf ici aurait rendu un vert qui ne prouve rien.
	t.Setenv(aidrosHomeEnv, noveux)
	t.Setenv(ajeanHomeAvant, ancien)
	if h := AidrosHome(); h != noveux {
		t.Errorf("les deux posés : AjeanHome() rend %q, veut le nom neuf %q", h, noveux)
	}
}

// TestServiceAdmetLesDeuxNoms : même patron pour le nom du service moteur. Le repli
// reste le nom d'hier, volontairement : c'est celui que les unités systemd, launchd et
// Windows portent sur le disque. Le changer en repli laisserait un poste installé sans
// service — l'unité existerait, le binaire ne la nommerait plus.
func TestServiceAdmetLesDeuxNoms(t *testing.T) {
	t.Setenv(aidrosServiceEnv, "")
	t.Setenv(ajeanServiceAvant, "")
	if got := serviceName(); got != ajeanServiceNomAvant {
		t.Errorf("aucune variable posée : serviceName() rend %q, veut le repli %q (le nom que "+
			"les unités déjà installées portent sur le disque)", got, ajeanServiceNomAvant)
	}

	t.Setenv(ajeanServiceAvant, "mon-moteur")
	if got := serviceName(); got != "mon-moteur" {
		t.Errorf("%s posée : serviceName() rend %q — un poste d'avant perdrait son service", ajeanServiceAvant, got)
	}
	t.Setenv(ajeanServiceAvant, "")
	t.Setenv(aidrosServiceEnv, "neuf-moteur")
	if got := serviceName(); got != "neuf-moteur" {
		t.Errorf("%s posée : serviceName() rend %q", aidrosServiceEnv, got)
	}
	t.Setenv(aidrosServiceEnv, "neuf-moteur")
	t.Setenv(ajeanServiceAvant, "vieux-moteur")
	if got := serviceName(); got != "neuf-moteur" {
		t.Errorf("les deux posées : serviceName() rend %q, veut le nom neuf", got)
	}
}

// TestJetonPresetsLitLesDeuxNoms : LA surface que la mesure a révélée et que je
// comptais mal. Le jeton est écrit dans le preset .env sur le disque. Un poste d'avant
// porte ${AJEAN_HOME}/ ; un poste d'aujourd'hui porte ${AIDROS_HOME}/. Les deux doivent
// se décoder sur la MÊME racine, sinon le preset ne retrouve plus son moteur — et
// migrate_noms.go ne migre pas les presets, il n'y a pas de rattrapage possible.
func TestJetonPresetsLitLesDeuxNoms(t *testing.T) {
	home := t.TempDir()
	t.Setenv(aidrosHomeEnv, home)
	t.Setenv(ajeanHomeAvant, "")

	moteur := filepath.Join(home, "moe", "strata", "engine")
	if err := os.MkdirAll(moteur, 0o755); err != nil {
		t.Fatal(err)
	}

	pourUnJeton := func(jeton string) string {
		v, err := strataPortableJSON(jeton+"moe/strata/engine", false)
		if err != nil {
			t.Fatalf("décodage du jeton %q : %v", jeton, err)
		}
		s, ok := v.(string)
		if !ok {
			t.Fatalf("jeton %q : le décodage rend %T", jeton, v)
		}
		return s
	}
	lu := pourUnJeton(strataLitJeton)
	if filepath.Clean(lu) != filepath.Clean(moteur) {
		t.Errorf("jeton d'avant %q décodé : %q, veut %q — le preset d'un poste d'avant ne "+
			"retrouverait pas son moteur", strataLitJeton, lu, moteur)
	}
	neuf := pourUnJeton(strataEcritJeton)
	if filepath.Clean(neuf) != filepath.Clean(moteur) {
		t.Errorf("jeton neuf %q décodé : %q, veut %q", strataEcritJeton, neuf, moteur)
	}

	// L'ÉCRITURE produit le nom neuf, et lui seul. Écrire l'ancien ferait survivre le
	// vieux jeton indéfiniment sur tout poste qui n'a pas encore basculé.
	enc, err := strataPortableJSON(moteur, true)
	if err != nil {
		t.Fatal(err)
	}
	s := enc.(string)
	if !strings.HasPrefix(s, strataEcritJeton) {
		t.Errorf("encodage : %q ne commence pas par le jeton neuf %q — un preset écrit "+
			"aujourd'hui parlerait encore le nom d'hier", s, strataEcritJeton)
	}
	if strings.Contains(s, strataLitJeton) {
		t.Errorf("encodage : %q porte encore le jeton d'hier", s)
	}

	// ⚠ La garde anti-évasion vaut pour les DEUX jetons : sinon le nom neuf ouvre une
	//   porte que le nom d'hier fermait.
	for _, jeton := range []string{strataLitJeton, strataEcritJeton} {
		for _, v := range []string{jeton + "../production/secret", jeton + "../../outside"} {
			if _, err := strataPortableJSON(v, false); err == nil {
				t.Errorf("%q accepté : un preset peut sortir de la racine sous le jeton %q", v, jeton)
			}
		}
	}
}

// TestPaireHomeServiceFigee : les valeurs en DUR, pas une comparaison de constantes
// entre elles. Un filet qui ne fait que comparer deux constantes ne voit pas qu'on les
// a toutes deux renommées — la règle de TestPairesDeNomsMarque, rejouée ici.
func TestPaireHomeServiceFigee(t *testing.T) {
	if aidrosHomeEnv != "AIDROS_HOME" || ajeanHomeAvant != "AJEAN_HOME" {
		t.Fatalf("variable de racine : %q / %q", aidrosHomeEnv, ajeanHomeAvant)
	}
	if aidrosServiceEnv != "AIDROS_SERVICE" || ajeanServiceAvant != "AJEAN_SERVICE" {
		t.Fatalf("variable de service : %q / %q", aidrosServiceEnv, ajeanServiceAvant)
	}
	if ajeanServiceNomAvant != "ajean-engine" {
		t.Fatalf("repli du nom de service : %q", ajeanServiceNomAvant)
	}
	if strataEcritJeton != "${AIDROS_HOME}/" || strataLitJeton != "${AJEAN_HOME}/" {
		t.Fatalf("jeton des chemins portables : %q / %q", strataEcritJeton, strataLitJeton)
	}
	// Le jeton d'écriture porte bien la variable d'environnement neuve, sinon les deux
	// surfaces se contredisent sans que rien ne le dise.
	if !strings.Contains(strataEcritJeton, aidrosHomeEnv) {
		t.Errorf("jeton d'écriture %q ne nomme pas %q", strataEcritJeton, aidrosHomeEnv)
	}
	if !strings.Contains(strataLitJeton, ajeanHomeAvant) {
		t.Errorf("jeton de lecture %q ne nomme pas %q", strataLitJeton, ajeanHomeAvant)
	}
}
