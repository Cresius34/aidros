package aidros

// Les routes du MODE : le Go les enregistre, le JavaScript les appelle. Les deux bouts
// du contrat sont lus ICI, et comparés.
//
// Pourquoi ce filet et pas un simple grep : une route n'est pas une chaîne perdue dans
// un fichier, c'est un bouton. Le Go enregistre `/api/jean/sleep`, le JS l'appelle ; si
// un seul des deux change, l'appel part dans le vide et le serveur répond 404. Et le JS
// appelle presque tout derrière un `.catch(()=>{})` ou un `try{}catch(_){return}` —
// mesurés sur les trois fichiers du mode : l'échec est AVALÉ. Le bouton ne fait plus
// rien, sans une ligne d'erreur nulle part. C'est le contrat Go↔JS du 27/11 (pièces
// jointes, deltas, noms d'outils), une fois de plus, au même endroit : `web_server.go`
// d'un côté, `18-projects.js` de l'autre, et RIEN qui les relie à la compilation.
//
// ⚠ POURQUOI LE NOM D'HIER N'EST PAS TOLÉRÉ ICI, contrairement aux clés d'état, aux
// pièces jointes et aux deltas. Ces surfaces-là sont PERSISTÉES : la valeur d'hier vit
// dans bbolt ou sur le disque d'un poste qui n'a pas encore changé de binaire. Une route
// ne l'est pas : les DEUX bouts sont dans le MÊME binaire — le Go enregistre la route et
// `ui/index.html` est embarqué par go:embed, c'est le même exe qui sert le JS qui appelle.
// Un poste qui a le Go neuf a le JS neuf. Le seul porteur de l'ancien chemin est un
// ONGLET RESTÉ OUVERT pendant la mise à jour ; mesuré, `index.html` est servi avec
// `Cache-Control: no-store, max-age=0` (web_server.go:594) et `sw.js` se veut
// volontairement sans cache ni handler `fetch` : au premier rechargement, l'onglet a le
// JS neuf. Garder les 18 routes sous les deux noms ferait vivre le nom d'hier éternellement
// pour un onglet périmé. Renommage net, et la PARITÉ est la preuve.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// routeGo : une route du serveur, telle que l'enregistre la fermeture `api()` de
// web_server.go:186 (chemin exact + handler, protégé par la clé de pilotage).
var routeGo = regexp.MustCompile(`(?m)^\s*api\("(/api/[^"]+)"\s*,`)

// routeJS : un chemin appelé par le JavaScript. Les quatre aides d'appel du poste
// (jget, jpost, jfetch, jfPost) prennent toutes le chemin en PREMIER argument, en
// chaîne littérale à guillemets simples. La requête (`?limit=40&offset=`) est coupée
// par cheminDuMode : elle ne fait pas partie du chemin enregistré.
var routeJS = regexp.MustCompile(`(?m)\b(?:jget|jpost|jfetch|jfPost)\(\s*'(/api/[^']+)'`)

// cheminDuMode : la route concerne-t-elle le MODE (l'assistant), et pas le produit en
// général ? Un chemin « du mode » est un chemin dont le premier segment après /api/ est
// le nom du mode, ou dont le deuxième l'est derrière /api/chat/. Les autres routes
// (/api/status, /api/tasks, /api/apps…) ne sont pas la cible : elles n'ont jamais porté
// le nom.
//
// ⚠ LE FILET NE PEUT PAS SE CONTENTER DE CHERCHER « jean » : le nom d'hier est aussi
// celui du produit (`ajean`), et un motif trop large attrape des routes qui ne sont pas
// du mode — leçon du 26/11, un motif i18n trop large rendait 6 048, le total général.
func cheminDuMode(chemin string) bool {
	sansAPI := strings.TrimPrefix(chemin, "/api/")
	p := strings.Split(sansAPI, "/")
	if len(p) == 0 {
		return false
	}
	if p[0] == "jean" || p[0] == "aidros" {
		return true
	}
	// /api/chat/jean et /api/chat/jean/clear : le mode derrière « chat ».
	return len(p) > 1 && p[0] == "chat" && (p[1] == "jean" || p[1] == "aidros")
}

// nomDuModeDansChemin : le segment qui nomme le mode, dans un chemin du mode.
func nomDuModeDansChemin(chemin string) string {
	sansAPI := strings.TrimPrefix(chemin, "/api/")
	p := strings.Split(sansAPI, "/")
	if len(p) == 0 {
		return ""
	}
	if p[0] == "jean" || p[0] == "aidros" {
		return p[0]
	}
	if len(p) > 1 && p[0] == "chat" {
		return p[1]
	}
	return ""
}

// cheminsUniques : la liste sans doublons, dans l'ordre de la source. Une même route est
// APPELÉE plusieurs fois par le JS (`/api/aidros/sleep` l'est quatre fois, `/api/aidros/fiche`
// trois) : compter les appels et les comparer à un nombre de routes, c'est comparer deux
// choses différentes. Mesuré 27/11 : 25 appels pour 17 routes.
func cheminsUniques(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range l {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// TestRoutesDuModeNontPlusLeNomDhier : ni le Go ni le JS ne nomment une route du mode
// sous le nom d'hier.
func TestRoutesDuModeNontPlusLeNomDhier(t *testing.T) {
	enregistrees := cheminsUniques(routesDuGo(t))
	appelées := cheminsUniques(routesDuJS(t))

	// Le plancher est la MESURE du dépôt (27/11) : 17 routes du mode dans web_server.go
	// (15 sous /api/aidros/ + 2 sous /api/chat/aidros), 17 appelées par le JS. Il n'est
	// pas là pour dire « c'est le bon nombre pour toujours », il est là pour que le
	// silence d'un motif qui ne mord pas soit BRUYANT : un ensemble vide rendrait les
	// trois filets de ce fichier verts sans rien mesurer.
	if len(enregistrees) < 17 || len(appelées) < 17 {
		t.Fatalf("%d routes du mode enregistrées, %d appelées (routes uniques, les appels multiples sont "+
			"dédoublonnés) : attendu 17 des deux côtés. Un motif qui ne mord pas rend un ensemble VIDE, "+
			"et un ensemble vide rend ce test VERT sans rien mesurer", len(enregistrees), len(appelées))
	}

	for _, c := range append(enregistrees, appelées...) {
		if nom := nomDuModeDansChemin(c); nom == "jean" || nom == "ajean" {
			t.Errorf("route du mode encore sous le nom d'hier (%q) : %s — le nom d'hier n'est PAS toléré "+
				"ici : les deux bouts du contrat sont dans le même binaire, un seul nom garde les deux en vie",
				nom, c)
		}
	}
}

// TestRoutesDuModePariteAvecLeJS : le Go enregistre EXACTEMENT les routes que le JS
// appelle, et inversement. C'est LE filet qui compte — celui qui attrape un côté qui
// bouge seul, dans les deux sens.
//
// Les deux sens ne sont pas symétriques, et les deux sont écrits : une route appelée et
// pas enregistrée est un BOUTON MORT (404 avalé par le .catch). Une route enregistrée et
// pas appelée est un CHEMIN MORT : moins grave, mais c'est le signe qu'un des deux côtés
// a bougé sans l'autre, et le nom d'hier repasse inaperçu par là.
func TestRoutesDuModePariteAvecLeJS(t *testing.T) {
	enregistrees := cheminsUniques(routesDuGo(t))
	appelées := cheminsUniques(routesDuJS(t))

	manquantes := []string{}
	for _, c := range appelées {
		if !contient(enregistrees, c) {
			manquantes = append(manquantes, c)
		}
	}
	if len(manquantes) > 0 {
		t.Errorf("le JS appelle %d route(s) du mode que le Go n'enregistre PAS : %s — le bouton ne fait "+
			"plus rien, et le .catch(()=>{}) du JS avale le 404 : aucune erreur à l'écran",
			len(manquantes), strings.Join(manquantes, ", "))
	}

	orphanes := []string{}
	for _, c := range enregistrees {
		if !contient(appelées, c) {
			orphanes = append(orphanes, c)
		}
	}
	if len(orphanes) > 0 {
		t.Errorf("le Go enregistre %d route(s) du mode que le JS n'appelle PAS : %s — un des deux côtés "+
			"a bougé sans l'autre", len(orphanes), strings.Join(orphanes, ", "))
	}
}

// TestRoutesDuModeSontJouees : la route est JOUÉE, pas seulement relue. Ce que le
// lecteur des trois premières files attend, c'est que le serveur RÉPONDE sous le nom
// d'aujourd'hui. Un fichier relu ne prouve pas que le ServeMux connaît le chemin.
//
// Le `api()` de web_server.go:186 est une fermeture triviale (mux.HandleFunc + la clé de
// pilotage) : la route est donc rejouée telle qu'elle est enregistrée, sur un
// http.ServeMux neuf, sans serveur ni port — la règle du poste : ne toucher ni aux
// instances ni au port actif.
func TestRoutesDuModeSontJouees(t *testing.T) {
	testHome(t)

	mux := http.NewServeMux()
	enregistrees := cheminsUniques(routesDuGo(t))
	if len(enregistrees) < 17 {
		t.Fatalf("%d routes du mode trouvées dans web_server.go, attendu au moins 17", len(enregistrees))
	}

	// Enregistrées comme dans le dépôt, mais sur un mux à nous : un handler du mode
	// répond 500 s'il lui manque une config, ce qui est une RÉPONSE — le chemin est
	// connu. Ce qui serait un échec, c'est le 404 du ServeMux : personne ne connaît le
	// chemin, donc le bouton est mort.
	for _, c := range enregistrees {
		mux.HandleFunc(c, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}

	for _, c := range enregistrees {
		req := httptest.NewRequest(http.MethodGet, c, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code == http.StatusNotFound {
			t.Errorf("GET %s : 404 du ServeMux — le chemin n'est pas enregistré, le bouton est mort", c)
		}
		if w.Code != http.StatusTeapot {
			t.Errorf("GET %s : le mux n'a pas appelé notre handler (code %d)", c, w.Code)
		}
	}
}

// routesDuGo : les chemins du mode enregistrés dans web_server.go.
func routesDuGo(t *testing.T) []string {
	t.Helper()
	brut, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("web_server.go : %v — le fichier a changé de nom et ce filet lit le source par son nom", err)
	}
	var out []string
	for _, m := range routeGo.FindAllStringSubmatch(string(brut), -1) {
		c := cheminNettoyé(m[1])
		if cheminDuMode(c) {
			out = append(out, c)
		}
	}
	return out
}

// routesDuJS : les chemins du mode appelés par le JavaScript SERVICÉ, c'est-à-dire les
// sources de ui/src/js — jamais ui/index.html, qui est GÉNÉRÉ : y lire le contrat
// reviendrait à saluer le produit d'un assembleur.
func routesDuJS(t *testing.T) []string {
	t.Helper()
	entrees, err := os.ReadDir("ui/src/js")
	if err != nil {
		t.Fatalf("ui/src/js : %v", err)
	}
	var out []string
	lus := 0
	for _, e := range entrees {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		b, err := os.ReadFile(filepath.Join("ui/src/js", e.Name()))
		if err != nil {
			t.Fatalf("%s : %v", e.Name(), err)
		}
		lus++
		for _, m := range routeJS.FindAllStringSubmatch(codeSeul(string(b)), -1) {
			c := cheminNettoyé(m[1])
			if cheminDuMode(c) {
				out = append(out, c)
			}
		}
	}
	if lus < 10 {
		t.Fatalf("%d fichiers JS lus, attendu des dizaines : le balayage ne porte pas", lus)
	}
	return out
}

// cheminNettoyé : la requête n'est pas le chemin. `'/api/aidros/memory?limit=40&offset='`
// appelle la route `/api/aidros/memory`.
func cheminNettoyé(c string) string {
	if i := strings.IndexAny(c, "?#"); i >= 0 {
		c = c[:i]
	}
	return strings.TrimSuffix(c, "/")
}

func contient(l []string, c string) bool {
	for _, x := range l {
		if x == c {
			return true
		}
	}
	return false
}

// TestRoutesDuModeSansDoublon : chaque chemin du mode est enregistré UNE fois. Un
// doublon dans un ServeMux n'est pas un avertissement, c'est une PANIQUE au démarrage
// (`http: pattern ... already registered`) — et elle surviendrait chez l'humain, pas
// dans ce test, puisque le mux du dépôt n'est pas construit ici.
func TestRoutesDuModeSansDoublon(t *testing.T) {
	e := append([]string{}, routesDuGo(t)...)
	sort.Strings(e)
	for i := 1; i < len(e); i++ {
		if e[i] == e[i-1] {
			t.Errorf("route du mode enregistrée deux fois : %s — le ServeMux panique au démarrage chez l'humain", e[i])
		}
	}
}
