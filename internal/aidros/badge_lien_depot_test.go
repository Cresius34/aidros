package aidros

// badge_lien_depot_test.go — la ligne sous le logo porte le lien du dépôt dans
// les DEUX builds.
//
// La demande de l'humain, le 17/12/2026 : « la version installateur n'affiche
// pas l'hyperlien "Dépôt GitHub ici" alors que la version portable oui ». Mesuré
// avant d'écrire : le badge était posé sous `if parallelBuild()`
// (web_server.go), donc l'installateur renvoyait le gabarit avec son
// <div id="memory-test-build" hidden></div> — le lien n'était pas cassé, il
// était né sous une condition de millésime.
//
// Ce que ce fichier garde, et qu'aucun filet ne tenait avant lui :
//
//   1. la page servie par le build NORMAL porte le lien, pas seulement celle du
//      portable — c'est précisément la demande ;
//   2. le marqueur `hidden` ne SURVIT PAS dans la page. Le remplacement peut
//      échouer sans que le lien disparaisse : le <div hidden> resterait en place
//      et l'humain ne verrait toujours rien. « Le lien est dans la page » ne
//      suffit donc pas à dire « l'humain le voit » ;
//   3. la clé de traduction existe dans les SEPT langues. Le filet voisin
//      (badge_portable_test.go) ne lit que fr et en ; la règle du dépôt est
//      sept langues, et une clé absente d'une langue rend un libellé anglais qui
//      a l'air d'un choix.
//
// Les noms de tests sont en ASCII pur : un -run accentué joué depuis un .bat ne
// sélectionne rien, et un test non joué rend un vert qui ne vérifie rien.

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// pageServieAvecSaveur sert la page embarquée sous une saveur de build posée
// explicitement. Le posage n'est jamais hérité : dix-sept endroits du paquet
// touchent déjà BuildFlavor, donc sa valeur au moment où un test tourne dépend
// de l'ordre des tests.
func pageServieAvecSaveur(t *testing.T, saveur string) string {
	t.Helper()
	parallelTestHome(t)
	avant := BuildFlavor
	BuildFlavor = saveur
	t.Cleanup(func() { BuildFlavor = avant })

	w := httptest.NewRecorder()
	handleIndex(w, httptest.NewRequest("GET", "http://127.0.0.1/", nil))
	if w.Code != 200 {
		t.Fatalf("page non servie : %d", w.Code)
	}
	return w.Body.String()
}

// TestLienDuDepotServiParLesDeuxEntrees : le cas que l'humain montrait du doigt.
// Les deux saveurs, la même exigence, et le marqueur caché vérifié ABSENT.
func TestLienDuDepotServiParLesDeuxEntrees(t *testing.T) {
	for _, saveur := range []string{"embedding-test", ""} {
		page := pageServieAvecSaveur(t, saveur)

		i := strings.Index(page, uiBadgeMarker)
		if i < 0 {
			t.Errorf("saveur %q : la ligne sous le logo est absente de la page servie", saveur)
			continue
		}
		fin := strings.Index(page[i:], "</div>")
		if fin < 0 {
			t.Errorf("saveur %q : la ligne n'est pas refermée : %s", saveur, page[i:i+200])
			continue
		}
		ligne := page[i : i+fin]

		if !strings.Contains(ligne, "https://github.com/"+updateRepo) {
			t.Errorf("saveur %q : la ligne ne mène pas au dépôt (%q) : %s", saveur, updateRepo, ligne)
		}
		if !strings.Contains(ligne, `target="_blank"`) || !strings.Contains(ligne, `rel="noopener"`) {
			t.Errorf("saveur %q : la ligne n'ouvre pas un onglet isolé : %s", saveur, ligne)
		}
		if !strings.Contains(ligne, `data-i18n="sidebar.repo_link"`) {
			t.Errorf("saveur %q : la ligne ne porte pas sa clé de traduction : %s", saveur, ligne)
		}

		// ⭐ Le filet est là. Le <div hidden> du gabarit est ce que le
		// remplacement doit DÉTRUIRE : s'il survit, le lien est présent dans le
		// source et invisible à l'écran, soit exactement le défaut rapporté.
		if strings.Contains(page, `id="memory-test-build" hidden`) {
			t.Errorf("saveur %q : le marqueur caché du gabarit survit, la ligne reste invisible à l'écran", saveur)
		}
		if n := strings.Count(page, `id="memory-test-build"`); n != 1 {
			t.Errorf("saveur %q : %d lignes sous le logo, attendu 1", saveur, n)
		}
	}
}

// TestLienDuDepotTraduitDansLesSeptLangues : le libellé est posé par le
// navigateur, donc la page servie ne prouve qu'une langue (l'anglaise, la
// défaut). Le dictionnaire, lui, se lit : la règle du dépôt est sept langues.
func TestLienDuDepotTraduitDansLesSeptLangues(t *testing.T) {
	ch, err := os.ReadFile("ui/src/js/00a-i18n-data.js")
	if err != nil {
		t.Fatalf("dictionnaire de traduction illisible : %v", err)
	}
	texte := string(ch)

	traduits := map[string]string{}
	for _, langue := range languesDuDictionnaire {
		ou := strings.Index(texte, "\n"+langue+": {")
		if ou < 0 {
			t.Errorf("le bloc de langue %q est introuvable dans le dictionnaire", langue)
			continue
		}
		apres := texte[ou:]
		cle := `"sidebar.repo_link": "`
		k := strings.Index(apres, cle)
		if k < 0 {
			t.Errorf("la clé sidebar.repo_link manque en %s", langue)
			continue
		}
		depuis := apres[k+len(cle):]
		fin := strings.Index(depuis, `"`)
		if fin <= 0 {
			t.Errorf("la clé sidebar.repo_link est vide en %s", langue)
			continue
		}
		traduits[langue] = depuis[:fin]
	}

	if n := len(traduits); n != len(languesDuDictionnaire) {
		t.Errorf("%d langues sur %d portent le libellé", n, len(languesDuDictionnaire))
	}

	// L'anglais écrit dans le badge est celui du dictionnaire : si les deux
	// divergeaient, le libellé changerait à la première passe du moteur.
	page := pageServieAvecSaveur(t, "")
	if anglais := traduits["en"]; anglais != "" && !strings.Contains(page, ">"+anglais+"<") {
		t.Errorf("la page n'écrit pas le libellé anglais du dictionnaire (%q)", anglais)
	}

	// Le français est lu, pas supposé : c'est le libellé que l'humain verra.
	if fr := traduits["fr"]; fr == "" {
		t.Error("le français ne porte pas le libellé")
	} else if fr == traduits["en"] {
		t.Errorf("le libellé n'est pas traduit, identique en fr et en : %q", fr)
	}
}

// TestLienDuDepotAssembleDepuisSaSourceUnique : l'URL du dépôt a une adresse qui
// a déjà menti deux fois — l'exécutable de la voisine portait l'URL ARCHIVÉE
// Cresius34/ajean et son /api/update répondait 404. C'est pour ça que le lien se
// assemble depuis updateRepo (sys_update.go), la source déjà utilisée pour la
// mise à jour.
//
// ⭐ Ce filet lit le SOURCE, et c'est le seul qui puisse le faire : updateRepo
// est une CONSTANTE (sys_update.go:54). Écrire « https://github.com/Cresius34/
// aidros » en dur dans le badge rendrait la page identique octet pour octet —
// tous les filets qui comparent la page servie resteraient VERTS, et le jour où
// le dépôt déménage, la mise à jour suivrait et l'écran non. Un test qui compare
// une valeur à une constante ne peut pas distinguer la valeur de sa source :
// mesuré le 12/12, une assertion sur une constante ne mord pas (leçon du filet
// qui vérifie la table Go et non le JSON reçu).
func TestLienDuDepotAssembleDepuisSaSourceUnique(t *testing.T) {
	brut, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("source illisible : %v", err)
	}
	source := string(brut)

	debut := strings.Index(source, "func badgeDuDepot()")
	if debut < 0 {
		t.Fatal("badgeDuDepot introuvable dans web_server.go : la ligne sous le logo a changé d'endroit")
	}
	fin := strings.Index(source[debut:], "\n}")
	if fin < 0 {
		t.Fatal("badgeDuDepot non refermée")
	}
	corps := source[debut : debut+fin]

	if !strings.Contains(corps, "updateRepo") {
		t.Errorf("le lien du dépôt n'assemble plus son URL depuis updateRepo, il l'écrit en dur : %s", corps)
	}
	// Le corps ne doit pas porter l'adresse complète : ce serait une seconde
	// vérité, même juste aujourd'hui.
	if strings.Contains(corps, "github.com/Cresius34") {
		t.Errorf("l'adresse du dépôt est écrite en dur dans le badge, elle fera deux vérités avec updateRepo : %s", corps)
	}
}
