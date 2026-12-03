package aidros

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Le thème sombre est la variante par défaut. Trois endroits en portent un, et
// un seul oublié fait clignoter l'autre variante au premier chargement : le
// script anti-flash du gabarit (joué avant toute feuille de style), initTheme()
// qui lit le localStorage au chargement du DOM, savePrefs() qui envoie la
// valeur au serveur. Le filet les vérifie ensemble, et vérifie aussi que le CSS
// n'a pas inversé le sens de son attribut.

const (
	cleStockeeTheme   = "aidros-theme"
	varianteSombre    = "dark"
	varianteClaire    = "light"
	gabaritAntiFlash  = "<script>try{var t="
	corpsInitTheme    = "function initTheme()"
	corpsSavePrefs    = "function savePrefs()"
	corpsAppliqueThee = "function applyTheme("
)

// litLaSource relit un fichier de l'interface par son chemin sous ui/src. Le
// dossier se déduit du fichier de test, comme le fait sourcesJavaScript : un
// chemin écrit en dur ne survivrait pas au déplacement de l'atelier.
func litLaSource(t *testing.T, sousChemin string) string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable")
	}
	chemin := filepath.Join(filepath.Dir(moi), "ui", "src", filepath.FromSlash(sousChemin))
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("lecture de %s : %v — l'interface a-t-elle déménagé ?", chemin, err)
	}
	if len(b) == 0 {
		t.Fatalf("%s est vide", chemin)
	}
	return string(b)
}

// extraitScriptAntiFlash rend le seul script qui pose data-theme avant toute
// feuille de style. L'index de la balise de fin se prend RELATIF au début du
// script : le lire comme une position dans tout le fichier découpe un tronçon
// vide, ou fait paniquer le découpage (mesuré sur ce filet).
func extraitScriptAntiFlash(t *testing.T) string {
	t.Helper()
	gabarit := litLaSource(t, "index.tmpl.html")
	i := strings.Index(gabarit, gabaritAntiFlash)
	if i < 0 {
		t.Fatalf("le script anti-flash (%q) est introuvable dans index.tmpl.html", gabaritAntiFlash)
	}
	fin := strings.Index(gabarit[i:], "</script>")
	if fin < 0 {
		t.Fatal("le script anti-flash n'a pas de balise de fin")
	}
	return gabarit[i : i+fin]
}

func TestThemeSombreParDefautAuxTroisEndroits(t *testing.T) {
	script := extraitScriptAntiFlash(t)

	if !strings.Contains(script, "getItem('"+cleStockeeTheme+"')||'"+varianteSombre+"'") {
		t.Errorf("le script anti-flash du gabarit ne retombe plus sur %q quand aucune préférence n'est enregistrée : un premier chargement partirait en %q. Il contient : %s",
			varianteSombre, varianteClaire, script)
	}

	initTheme := corpsFonction(t, litLaSource(t, "js/01-theme.js"), corpsInitTheme)
	if !strings.Contains(initTheme, "||'"+varianteSombre+"'") {
		t.Errorf("initTheme() ne retombe plus sur %q sans localStorage : %s", varianteSombre, initTheme)
	}
	if strings.Contains(initTheme, "='"+varianteClaire+"'") {
		t.Errorf("initTheme() porte encore %q comme valeur de départ : %s", varianteClaire, initTheme)
	}

	savePrefs := corpsFonction(t, litLaSource(t, "js/02-prefs.js"), corpsSavePrefs)
	if !strings.Contains(savePrefs, "||'"+varianteSombre+"'") {
		t.Errorf("savePrefs() n'envoie plus %q par défaut au serveur : %s", varianteSombre, savePrefs)
	}
	if strings.Contains(savePrefs, "='"+varianteClaire+"'") {
		t.Errorf("savePrefs() porte encore %q comme valeur de départ : %s", varianteClaire, savePrefs)
	}
}

func TestThemeSombreNeReniePasLaPrecedenteFaveur(t *testing.T) {
	// Un poste qui avait choisi le clair doit le garder : la valeur enregistrée
	// passe AVANT le défaut, aux trois endroits.
	script := extraitScriptAntiFlash(t)

	if !strings.Contains(script, "getItem('"+cleStockeeTheme+"')") {
		t.Error("le script anti-flash ne lit plus la valeur enregistrée : un choix explicite de l'humain serait écrasé")
	}
	if !strings.Contains(script, "?'"+varianteClaire+"':'"+varianteSombre+"'") {
		t.Errorf("le script anti-flash ne rend plus %q quand la valeur enregistrée le demande : %s",
			varianteClaire, script)
	}

	initTheme := corpsFonction(t, litLaSource(t, "js/01-theme.js"), corpsInitTheme)
	if !strings.Contains(initTheme, "getItem('"+cleStockeeTheme+"')") {
		t.Error("initTheme() ne lit plus la valeur enregistrée")
	}
	savePrefs := corpsFonction(t, litLaSource(t, "js/02-prefs.js"), corpsSavePrefs)
	if !strings.Contains(savePrefs, "getItem('"+cleStockeeTheme+"')") {
		t.Error("savePrefs() ne lit plus la valeur enregistrée")
	}
}

func TestAppliqueThemeTientLesAnciensIdentifiants(t *testing.T) {
	// Les versions d'avant écrivaient 'gpt-dark', 'soft-dark'… Le suffixe '-dark'
	// doit continuer de compter comme sombre, sinon un poste à jour perd sa
	// préférence sans rien dire.
	corps := corpsFonction(t, litLaSource(t, "js/01-theme.js"), corpsAppliqueThee)
	if !strings.Contains(corps, "endsWith('-"+varianteSombre+"')") {
		t.Errorf("applyTheme ne tolère plus les identifiants en suffixe '-%s' : %s", varianteSombre, corps)
	}
	if !strings.Contains(corps, "dark?'"+varianteSombre+"':'"+varianteClaire+"'") {
		t.Errorf("applyTheme ne pose plus l'attribut dans le sens sombre/clair : %s", corps)
	}
}

func TestLeCssGardeSesDeuxVariantes(t *testing.T) {
	// Le CSS est l'autre moitié du contrat : il suit l'attribut que le JS pose.
	// La variante sombre porte la palette de base, la claire ses correctifs en
	// :root:not(...). Si l'une des deux formes disparaît, le thème par défaut
	// sombre se retrouve sans palette, ou la claire sans ses correctifs.
	css := litLaSource(t, "styles.css")
	sombre := strings.Count(css, `[data-theme="`+varianteSombre+`"]`)
	if sombre < 4 {
		t.Errorf("%d règle(s) ciblent [data-theme=\"%s\"], attendu au moins 4 : la palette sombre a-t-elle changé d'attribut ?",
			sombre, varianteSombre)
	}
	clair := strings.Count(css, `:root:not([data-theme="`+varianteSombre+`"])`)
	if clair < 2 {
		t.Errorf("%d règle(s) ciblent :root:not([data-theme=\"%s\"]), attendu au moins 2 : la variante claire n'aurait plus ses correctifs",
			clair, varianteSombre)
	}
	if !strings.Contains(css, `[data-theme="`+varianteSombre+`"]{color-scheme:`+varianteSombre) {
		t.Errorf("la palette sombre ne déclare plus color-scheme:%s : les contrôles natifs du navigateur resteraient clairs sur un fond sombre",
			varianteSombre)
	}
}
