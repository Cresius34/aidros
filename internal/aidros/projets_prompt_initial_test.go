package aidros

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// La taille du prompt initial (la description du projet, fournie a l'IA en tete
// de chaque nouvelle conversation) n'est plus plafonnee par le dépôt : l'humain a
// demande l'avertissement, pas la coupe. Ce qui reste mesure, c'est la FENETRE du
// poste, rendue a l'interface pour qu'elle affiche le pourcentage.
//
// La fenetre se lit en JETONS (config.env CTX, 32768 par defaut), le texte en
// CARACTERES. Le facteur de conversion n'est pas invente ici : c'est celui que le
// depot applique deja a chat_compact.go pour plafonner une transcription avant de
// la resumer.

// caracteresAttendus : la formule, ecrite ici une deuxieme fois. Un test qui
// reutiliserait la fonction testee ne la prouverait pas.
func caracteresAttendus(jetons int) int {
	return int(float64(jetons) * 2.8)
}

// fenetrePosee regle la taille de contexte d'un poste et rend sa fenetre en
// caracteres. L'ancien reglage est rendu au poste a la fin du test.
func fenetrePosee(t *testing.T, ctx string) int {
	t.Helper()
	avant, avait := ReadConfig()["CTX"]
	if err := SetConfigKey("CTX", ctx); err != nil {
		t.Fatalf("regler CTX a %s : %v", ctx, err)
	}
	t.Cleanup(func() {
		if avait {
			_ = SetConfigKey("CTX", avant)
		} else {
			_ = SetConfigKey("CTX", "")
		}
	})
	return caracteresDuContexte()
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			t.Fatalf("%s n'est pas un nombre", s)
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// sansLesCommentaires : le nom d'une couleur ou d'un seuil ecrit dans un
// commentaire ne prouve rien. Sans ce retrait, mes propres commentaires satisferaient
// les filets qui les lisent.
func sansLesCommentaires(texte string) string {
	lignes := strings.Split(texte, "\n")
	for i, l := range lignes {
		if k := strings.Index(l, "//"); k >= 0 {
			lignes[i] = l[:k]
		}
	}
	return strings.Join(lignes, "\n")
}

// 1. La fenetre suit le reglage du poste, sans plancher ni plafond : un poste a
// grand contexte doit pouvoir afficher un petit pourcentage.
//
// Ces quatre filets reglent la configuration et creent des projets : ils ECRIVENT.
// Ils oubliaient d'isoler leur foyer, et ecrivaient donc dans la racine machine —
// rouge sous Linux, la ou Windows et macOS passent. Mesure du 15/12 : les quatre
// rougissaient en 0,00 s sur le runner ubuntu, journal a l'appui
// (« mkdir /etc/aidros: permission denied »), et passaient avec un foyer isole.
// La raison n'est pas le coureur : unixHome (sys_platform_unix.go:43-50) rend
// /etc/aidros sur Linux sans test d'ecriture (« il sera cree »), alors que le
// repli macOS est isWritableDir + ~/Library (lignes 55-64) et que Windows tombe
// sur %ProgramData%. Le meme repli etait deja nomme par
// home_preflight_cresius_test.go:79 (« le repli d'un runner, /etc/aidros »).
func TestLaFenetreSuitLeContexteDuPoste(t *testing.T) {
	testHome(t)
	petite := fenetrePosee(t, "8192")
	if want := caracteresAttendus(8192); petite != want {
		t.Fatalf("fenetre 8192 jetons : %d caracteres, attendu %d", petite, want)
	}
	for _, ctx := range []string{"32768", "262144", "1000000"} {
		got := fenetrePosee(t, ctx)
		if want := caracteresAttendus(mustAtoi(t, ctx)); got != want {
			t.Fatalf("fenetre %s jetons : %d caracteres, attendu %d", ctx, got, want)
		}
		if got <= petite {
			t.Fatalf("fenetre %s jetons : %d caracteres, a peine au-dessus de la plus petite (%d)", ctx, got, petite)
		}
	}
	if defaut := fenetrePosee(t, ""); defaut != caracteresAttendus(32768) {
		t.Fatalf("poste sans reglage : %d caracteres, attendu la fenetre de 32768 jetons", defaut)
	}
}

// 2. Rien ne tronque plus : le contrat d'avant coupait a 2000 caracteres, l'humain
// a demande l'avertissement a la place. Un texte long doit donc etre RANGEI EN
// TOTALITE — c'est exactement ce que le contrat d'avant refusait.
func TestLeTexteLongNestPlusTronque(t *testing.T) {
	testHome(t)
	projet, err := createProject("Limite de taille")
	if err != nil {
		t.Fatalf("créer le projet d'essai : %v", err)
	}
	t.Cleanup(func() { _ = deleteProject(projet.Slug) })

	long := strings.Repeat("a", 5000)
	if err := setProjectDesc(projet.Slug, long); err != nil {
		t.Fatalf("enregistrer une description de 5000 caracteres : %v", err)
	}

	got := projectDesc(projet.Slug)
	if len([]rune(got)) != 5000 {
		t.Fatalf("description de %d caracteres, attendu 5000 entiers : le projet tronque encore", len([]rune(got)))
	}
	if got != long {
		t.Fatal("la description relue n'est pas celle qui a ete fournie")
	}
}

// 3. La fenetre atteint l'interface : le JS ne la connait par aucune autre route,
// c'est /api/projects qui la rend. Le nom juge est celui que le JS LIT (lecon du
// 13/12 : une rubrique se juge par le nom que la vue lui donne).
func TestLaVueRendLaFenetreALInterface(t *testing.T) {
	testHome(t)
	fenetre := fenetrePosee(t, "32768")

	rec := httptest.NewRecorder()
	handleProjects(rec, httptest.NewRequest("GET", "/api/projects", nil))
	if rec.Code != 200 {
		t.Fatalf("la liste des projets rend %d", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la liste n'est pas du JSON : %v", err)
	}
	nombre, cle := rendu["contexte_caracteres"].(float64)
	if !cle {
		t.Fatalf("la vue ne rend pas contexte_caracteres : %v", rendu["contexte_caracteres"])
	}
	if int(nombre) != fenetre {
		t.Fatalf("la vue rend %d caracteres, attendu %d : le pourcentage serait faux", int(nombre), fenetre)
	}
}

// 4. La fenetre arrive a l'ecran : le texte est injecte a chaque conversation, et
// c'est le message envoye au modele qui le prouve. Le message doit sortir de
// l'assemblage SANS coupe.
func TestLeContexteDuProjetArriveEntierALIA(t *testing.T) {
	testHome(t)
	projet, err := createProject("Contexte entier")
	if err != nil {
		t.Fatalf("créer le projet d'essai : %v", err)
	}
	long := strings.Repeat("a", 5000)
	if err := setProjectDesc(projet.Slug, long); err != nil {
		t.Fatalf("enregistrer la description : %v", err)
	}
	avant := activeProjectSlug()
	if err := setActiveProject(projet.Slug); err != nil {
		t.Fatalf("poser le projet actif : %v", err)
	}
	t.Cleanup(func() {
		_ = setActiveProject(avant)
		_ = deleteProject(projet.Slug)
	})

	msg, ok := projectContextMessage()
	if !ok {
		t.Fatal("aucun contexte projet injecte alors que la description est pleine")
	}
	if msg.Role != "system" {
		t.Fatalf("le message injecte est role=%q, attendu system", msg.Role)
	}
	if !strings.HasPrefix(msg.Content.(string), projectContextPrefix) {
		t.Fatal("le message injecte ne porte pas la marque du contexte projet")
	}
	if !strings.Contains(msg.Content.(string), long) {
		t.Fatalf("le message de contexte ne porte pas la description entiere (%d caracteres)", len(long))
	}
}

// 5. Les quatre couleurs sont les quatre que la demande nomme, et chacune a sa
// regle CSS. Le JS les pose par concatenation (el.className = 'ask-pct ' + …),
// hors de portee du filet qui epelle les classList : renommer l'une d'elles
// laisserait l'avertissement sans couleur, sans qu'rien se plaigne.
func TestLesQuatreCouleursSontDefinies(t *testing.T) {
	css := litLaSource(t, "styles.css")
	js := sansLesCommentaires(sourceJs(t, "03-ui-kit.js"))

	for _, couleur := range []string{"vert", "jaune", "orange", "rouge"} {
		if !strings.Contains(js, "'"+couleur+"'") {
			t.Errorf("03-ui-kit.js ne nomme plus la couleur %q en littéral : %d seuils attendus", couleur, 4)
		}
		// La regle de base s'epelle en DEBUT DE LIGNE : sans l'ancre, la variante
		// sombre d'a cote la satisfaisait (mesure : retirer la regle claire laissait
		// le filet vert, la ligne [data-theme="dark"] portait le meme nom).
		if !strings.Contains(css, "\n.ask-pct."+couleur+"{") {
			t.Errorf("styles.css ne définit plus la règle de base .ask-pct.%s : l'avertissement sortirait sans couleur", couleur)
		}
	}
	// Les deux couleurs hors thème doivent avoir leur variante sombre : le poste
	// est en thème sombre par défaut, une couleur de thème clair y serait illisible.
	for _, couleur := range []string{"jaune", "orange"} {
		if !strings.Contains(css, `[data-theme="dark"] .ask-pct.`+couleur+"{") {
			t.Errorf("styles.css ne définit pas la variante sombre de .ask-pct.%s : illisible sur le thème par défaut", couleur)
		}
	}
}

// 6. Les quatre seuils, aux bornes pres : la demande dit « vert <10 %, jaune
// 10-25 %, orange 25-50 %, rouge >50 % ». Un < devenu <= ne ferait rougir aucun
// filet de couleur (ils ne nomment que les classes) : l'epeler est le seul filet
// qui attrape une borne deplacee.
func TestLesQuatreSeuilsSontCeuxDeLaDemande(t *testing.T) {
	js := sansLesCommentaires(sourceJs(t, "03-ui-kit.js"))

	for _, borne := range []string{
		"if(p < 10) return 'vert';",
		"if(p <= 25) return 'jaune';",
		"if(p <= 50) return 'orange';",
		"return 'rouge';",
	} {
		if !strings.Contains(js, borne) {
			t.Errorf("03-ui-kit.js ne contient plus %q : une couleur changerait de seuil sans que la demande le dise", borne)
		}
	}
}

// 7. La modale est UNE seule instance DOM reusee par toutes les fenetres du
// produit (confirmation, prompt court, description). Ce qui est pose pour la
// description doit donc etre OTE quand une autre fenetre s'ouvre, sinon une
// confirmation heriterait de la fenetre large et de son avertissement. Le filet
// ne compte pas les occurrences : il juge OU elles se trouvent, hors de la
// branche prompt.
func TestLaModaleNeHeritePasDeLaFenetrePrecedente(t *testing.T) {
	js := sourceJs(t, "03-ui-kit.js")

	finBranchePrompt := strings.Index(js, "} else { inp.style.display='none'; ta.style.display='none'; }")
	if finBranchePrompt < 0 {
		t.Fatal("la fin de la branche prompt n'est plus reconnaissable dans 03-ui-kit.js : le filet ne sait plus où juger")
	}
	for _, remiseALZero := range []struct{ motif, pourquoi string }{
		{"classList.toggle('wide'", "une confirmation ouvrirait une fenetre aussi large qu'une description"},
		{"ael.style.display='none'", "l'avertissement de la description resterait affiché sous une autre fenetre"},
	} {
		i := strings.Index(js, remiseALZero.motif)
		if i < 0 {
			t.Errorf("03-ui-kit.js ne contient plus %q : %s", remiseALZero.motif, remiseALZero.pourquoi)
			continue
		}
		if i < finBranchePrompt {
			t.Errorf("%q est posé DANS la branche prompt : ouverte pour autre chose, la modale %s",
				remiseALZero.motif, remiseALZero.pourquoi)
		}
	}
	// L'ecouteur est retire, pas ajoute : la modale reusee empilerait un ecouteur
	// par ouverture, et chaque frappe rendrait l'avertissement autant de fois.
	if strings.Contains(js, "addEventListener('input', _askPctRendre") {
		t.Error("l'avertissement s'installe par addEventListener : la modale reusee empilerait un ecouteur par ouverture")
	}
	if !strings.Contains(js, "ta.oninput = (_askMultiline && opts.contexte) ? _askPctRendre : null") {
		t.Error("l'avertissement ne se pose plus par affectation unique de oninput : rien ne le retire a l'ouverture d'une autre fenetre")
	}
}

// 8. L'interface demande l'avertissement et lit le nom que la vue rend. Sans l'un
// des deux, la mesure du Go reste dans le vide. Les motifs sont ANCRÉS (l'apostrophe
// du getElementById, l'accolade du CSS) : la sous-chaîne nue ne prouve rien — mesurer
// a montré qu'un element rebaptise ask-pct-x satisfaisait le motif non ancre.
func TestLInterfaceDemandeLavertissement(t *testing.T) {
	for _, besoin := range []struct{ fichier, motif, pourquoi string }{
		{"18-projects.js", "contexte_caracteres", "la fenetre rendue par la vue resterait sans emploi"},
		{"18-projects.js", "contexte:true", "la fenetre de description n'afficherait aucun avertissement"},
		{"03-ui-kit.js", "getElementById('ask-pct')", "l'avertissement ne serait pas rendu dans le gabarit"},
		{"03-ui-kit.js", "projects.pct_contexte", "l'avertissement serait rendu sans texte"},
	} {
		if !strings.Contains(sourceJs(t, besoin.fichier), besoin.motif) {
			t.Errorf("%s ne nomme plus %q : %s", besoin.fichier, besoin.motif, besoin.pourquoi)
		}
	}
	// Le gabarit porte l'element que le JS cherche, et le JS le cherche DEUX fois :
	// une pour rendre l'avertissement, une pour le masquer. Le nom est LU dans le
	// gabarit, pas repete ici : les deux moities se tiennent. Compter, et non
	// chercher une fois : le motif vit a deux endroits, et mesurer l'a montre —
	// renommer l'un des deux laissait le filet vert (lecon du 9/12).
	gabarit := litLaSource(t, "index.tmpl.html")
	const marque = `" class="ask-pct"`
	k := strings.Index(gabarit, marque)
	debut := strings.LastIndex(gabarit[:k], `<div id="`)
	if k < 0 || debut < 0 {
		t.Error(`le gabarit ne porte plus un element "ask-pct" : le JS le cherche et ne le trouve pas`)
	} else {
		id := gabarit[debut+9 : k]
		if n := strings.Count(sourceJs(t, "03-ui-kit.js"), "getElementById('"+id+"')"); n != 2 {
			t.Errorf("03-ui-kit.js cherche l'element %q %d fois, attendu 2 : rendre l'avertissement, et le masquer a l'ouverture d'une autre fenetre", id, n)
		}
	}
}
