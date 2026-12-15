package aidros

import (
	"strings"
	"testing"
)

// La limite du prompt initial (la description du projet, fournie a l'IA en tete de
// chaque nouvelle conversation) n'est plus un chiffre fixe : elle vaut le PLUS GRAND
// des deux, de sa valeur actuelle (2000) et de 5 % de la taille du contexte.
//
// Le contexte se lit en JETONS (config.env CTX, 32768 par defaut), la description en
// CARACTERES. Le facteur de conversion n'est pas invente ici : c'est celui que le
// depot applique deja a chat_compact.go pour plafonner une transcription
// (« ~0,7 x contexte en tokens ~ 2,8 caracteres/token »).
//
// Ce filet porte la FORMULE, pas un chiffre recopie : chaque cas calcule son attendu
// depuis la fenetre, donc un changement de reglage fait bouger l'attendu avec lui.

// limiteAttendue calcule hors du compilateur : Go refuse int() sur une constante
// flottante non entiere (32768 x 0,05 x 2,8 = 4 587,52). Un parametre n'est pas une
// constante, la conversion passe.
func limiteAttendue(jetons float64) int {
	return int(jetons * 0.05 * 2.8)
}

// reglePose la fenetre de contexte et rend la limite qu'elle doit produire.
func reglePose(t *testing.T, ctx string) int {
	t.Helper()
	if err := SetConfigKey("CTX", ctx); err != nil {
		t.Fatal(err)
	}
	return limitePromptInitial()
}

func TestPromptInitialSuitLeContexte(t *testing.T) {
	testHome(t)

	// Le plancher est la VALEUR ACTUELLE que la demande nomme : elle se relit en
	// LITTERAL, pas par la constante. Un filet qui ne nomme que la constante laisse
	// vert un changement de sa valeur (le trou paye le 13/12).
	if promptInitialPlancher != 2000 {
		t.Fatalf("le plancher vaut %d, attendu 2000 : la valeur actuelle demandee a bouge",
			promptInitialPlancher)
	}

	// La fenetre par defaut : 5 % de 32768 jetons ~ 1638 jetons ~ 4587 caracteres,
	// au-dessus du plancher de 2000 -> c'est le contexte qui decide.
	if got := reglePose(t, ""); got != limiteAttendue(float64(ctxWindow())) {
		t.Fatalf("fenetre par defaut %d : limite %d, attendue %d",
			ctxWindow(), got, limiteAttendue(float64(ctxWindow())))
	}
	if got := limitePromptInitial(); got <= promptInitialPlancher {
		t.Fatalf("a %d de contexte, la limite %d ne depasse pas le plancher %d : le reglage demande ne servirait a rien",
			ctxWindow(), got, promptInitialPlancher)
	}

	// Petite fenetre : 5 % de 8192 = 409 jetons ~ 1146 caracteres, sous le plancher
	// -> le plancher gagne, la limite ne descend JAMAIS plus bas qu'aujourd'hui.
	if got := reglePose(t, "8192"); got != promptInitialPlancher {
		t.Fatalf("fenetre 8192 : limite %d, attendu le plancher %d", got, promptInitialPlancher)
	}

	// Grande fenetre : la limite suit le contexte, sans plafond (aucun n'est demande,
	// et 5 % du contexte est deja la garantie que la description ne deborde pas).
	if got := reglePose(t, "1000000"); got != limiteAttendue(1000000) {
		t.Fatalf("fenetre 1M : limite %d, attendue %d", got, limiteAttendue(1000000))
	}

	// CTX illisible : la fenetre retombe sur 32768 (le defaut de ctxWindow), et la
	// limite reste au-dessus du plancher.
	if got := reglePose(t, "pas-un-nombre"); got != limiteAttendue(32768) {
		t.Fatalf("CTX illisible : limite %d, attendue celle de la fenetre par defaut %d",
			got, limiteAttendue(32768))
	}

	reglePose(t, "")
}

// La limite n'est pas affichee que sur le papier : setProjectDesc tronque a cette
// limite, et projectContextMessage rend la description entiere jusqu'ici.
func TestPromptInitialSeTronqueALaLimite(t *testing.T) {
	testHome(t)
	reglePose(t, "8192") // petite fenetre : le plancher decide, 2000 caracteres

	list := append(listProjects(), Project{Slug: "limite", Name: "Limite", CreatedAt: 1})
	if err := saveProjects(list); err != nil {
		t.Fatal(err)
	}

	long := strings.Repeat("a", promptInitialPlancher+500)
	if err := setProjectDesc("limite", long); err != nil {
		t.Fatal(err)
	}
	if got := projectDesc("limite"); len([]rune(got)) != promptInitialPlancher {
		t.Fatalf("description tronquee a %d caracteres, attendu %d", len([]rune(got)), promptInitialPlancher)
	}

	// La meme description, sous une grande fenetre, doit tenir EN ENTIER : c'est la
	// demande. L'enregistrement est rejoue, et la description est relue depuis le
	// magasin, pas depuis la variable appelee.
	reglePose(t, "1000000")
	if err := setProjectDesc("limite", long); err != nil {
		t.Fatal(err)
	}
	if got := projectDesc("limite"); len([]rune(got)) != len([]rune(long)) {
		t.Fatalf("sous grande fenetre, la description fait %d caracteres, attendu %d : la limite n'a pas suivi le contexte",
			len([]rune(got)), len([]rune(long)))
	}

	// Et l'injection porte bien la description entiere, sans seconde troncature.
	if err := setActiveProject("limite"); err != nil {
		t.Fatal(err)
	}
	m, ok := projectContextMessage()
	if !ok {
		t.Fatal("le contexte projet est absent alors que la description est pleine")
	}
	msg, estTexte := m.Content.(string)
	if !estTexte {
		t.Fatalf("le contexte projet n'est pas du texte simple : %T", m.Content)
	}
	if !strings.Contains(msg, long) {
		t.Fatalf("le message de contexte ne porte pas la description entiere (%d caracteres)", len(long))
	}
}
