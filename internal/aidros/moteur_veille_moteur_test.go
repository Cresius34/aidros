package aidros

import (
	"strings"
	"testing"
)

// TestLavisDuMoteurPublieNommeLesDeuxMillésimes : l'humain doit voir le chiffres qui
// manquent et celui qui est là, pas un « mets à jour » sans contenu. Le millésime posé se
// relit sur l'arbre, le publié se lit au feed du fabricant.
func TestLavisDuMoteurPublieNommeLesDeuxMillésimes(t *testing.T) {
	avis := avisVeilleMoteurStrata("0.1.93", "0.1.94")
	if !strings.Contains(avis, "moteur Strata 0.1.94") {
		t.Errorf("le millésime publié n'est pas nommé : %q", avis)
	}
	if !strings.Contains(avis, "le poste pose le 0.1.93") {
		t.Errorf("le millésime posé n'est pas nommé : %q", avis)
	}
	if strings.Contains(avis, "control Strata") {
		t.Errorf("l'avis du moteur a pris la phrase du control : %q — ce ne sont pas les mêmes paquets, ni les mêmes millésimes", avis)
	}
}

// TestLavisDuMoteurSeTaitQuandLePosteNaRienAApprendre : la consigne du 25/12 est une
// comparaison, pas une alarme. À égalité, et quand le poste est en avance, rien.
func TestLavisDuMoteurSeTaitQuandLePosteNaRienAApprendre(t *testing.T) {
	for _, c := range []struct{ pose, dernier, nom string }{
		{"0.1.94", "0.1.94", "à égalité"},
		{"0.1.95", "0.1.94", "le poste est en avance"},
	} {
		if got := avisVeilleMoteurStrata(c.pose, c.dernier); got != "" {
			t.Errorf("%s : avis %q, le silence attendu", c.nom, got)
		}
		if got := avisVeilleControlStrata(c.pose, c.dernier); got != "" {
			t.Errorf("%s : l'avis du control dit %q, le silence attendu — la paire doit tenir", c.nom, got)
		}
	}
	if got := avisVeilleControlStrata("0.1.93", "0.1.94"); !strings.Contains(got, "control Strata 0.1.94") {
		t.Errorf("l'avis du control a cessé de nommer : %q", got)
	}
}

// TestLavisDuMoteurSeTaitSurUneAbsence : un millésime qu'on n'a pas pu lire ne devient
// jamais un zéro, ni un « publié inconnu ».
func TestLavisDuMoteurSeTaitSurUneAbsence(t *testing.T) {
	for _, c := range []struct{ pose, dernier, nom string }{
		{"", "0.1.94", "posé inconnu"},
		{"0.1.93", "", "feed injoignable"},
		{"", "", "les deux absents"},
	} {
		if got := avisVeilleMoteurStrata(c.pose, c.dernier); got != "" {
			t.Errorf("%s : avis %q, le silence attendu", c.nom, got)
		}
	}
}

// TestLeDernierMoteurDuFeedSuitLaCarte : « à jour » se juge pour LA carte du poste. Une
// version plus récente d'une autre carte, ou d'un autre système, n'est pas une mise à jour.
// Le feed est injecté : le filet ne dépend pas de ce que le poste pose aujourd'hui.
func TestLeDernierMoteurDuFeedSuitLaCarte(t *testing.T) {
	f := &feedStrata{}
	f.Engine.Packages = []paquetStrata{
		{Version: "0.1.93", Backend: "hip", Platform: "windows-x86_64", Archs: []string{"gfx1030", "gfx1201"}},
		{Version: "0.1.94", Backend: "hip", Platform: "windows-x86_64", Variant: "rx9070", Archs: []string{"gfx1201"}},
		{Version: "0.1.99", Backend: "hip", Platform: "windows-x86_64", Variant: "rdna3", Archs: []string{"gfx1100"}},
		{Version: "0.2.00", Backend: "hip", Platform: "linux-x86_64", Archs: []string{"gfx1201"}},
		{Version: "0.3.00", Backend: "cuda", Platform: "windows-x86_64", Archs: []string{"gfx1201"}},
	}

	if got := moteurDernierDuFeed(f, "windows-x86_64", "hip", "gfx1201"); got != "0.1.94" {
		t.Errorf("gfx1201 : %q, 0.1.94 attendu — le 0.1.99 d'une autre carte et le 0.2.00 d'un autre système ne doivent pas passer", got)
	}
	if got := moteurDernierDuFeed(f, "windows-x86_64", "hip", "gfx1030"); got != "0.1.93" {
		t.Errorf("gfx1030 : %q, 0.1.93 attendu — la carte de Bekka a son propre sommet", got)
	}
	if got := moteurDernierDuFeed(f, "windows-x86_64", "cuda", "gfx1201"); got != "0.3.00" {
		t.Errorf("backend cuda : %q, 0.3.00 attendu — un paquet hip ne doit pas se lire pour cuda", got)
	}

	for _, c := range []struct {
		f                              *feedStrata
		plateforme, backend, arch, nom string
	}{
		{nil, "windows-x86_64", "hip", "gfx1201", "feed absent"},
		{f, "", "hip", "gfx1201", "plateforme inconnue"},
		{f, "windows-x86_64", "", "gfx1201", "backend inconnu"},
		{f, "windows-x86_64", "hip", "", "carte inconnue"},
	} {
		if got := moteurDernierDuFeed(c.f, c.plateforme, c.backend, c.arch); got != "" {
			t.Errorf("%s : %q rendu, l'absence attendue — une absence ne devient pas un millésime", c.nom, got)
		}
	}
}

// TestLesDeuxAvisSeRejoignentSansCoudreUneAbsence : la veille rend une phrase, pas une
// ponctuation orpheline quand l'un des deux relevés est vide.
func TestLesDeuxAvisSeRejoignentSansCoudreUneAbsence(t *testing.T) {
	if got := assemblerAvisVeilleStrata("a", ""); got != "a" {
		t.Errorf("avis du moteur absent : %q, la phrase du control seule attendue", got)
	}
	if got := assemblerAvisVeilleStrata("", "b"); got != "b" {
		t.Errorf("avis du control absent : %q, la phrase du moteur seule attendue", got)
	}
	if got := assemblerAvisVeilleStrata("", ""); got != "" {
		t.Errorf("les deux absents : %q, le silence attendu", got)
	}
	if got := assemblerAvisVeilleStrata("a", "b"); got != "a · b" {
		t.Errorf("les deux rendu : %q, « a · b » attendu", got)
	}
}

// TestLaVeilleCompareAussiLeMoteurPosé : le relevé ne doit pas s'arrêter au control. Sans
// ce branchement, la comparaison du moteur serait calculée et jamais montrée — le 22/12 a
// laissé « le sélecteur ne s'affiche jamais » pour exactement cette forme de trou.
func TestLaVeilleCompareAussiLeMoteurPosé(t *testing.T) {
	goSrc := goDuPaquet(t, "moteur_veille_control.go")
	releve := corpsFonction(t, goSrc, "func releverControlStrata(")
	for _, want := range []string{"moteurDernierDuFeed(", "avisVeilleMoteurStrata(", "assemblerAvisVeilleStrata("} {
		if !strings.Contains(releve, want) {
			t.Errorf("le relevé n'appelle plus %s : l'avis du moteur ne serait jamais calculé ni assemblé", want)
		}
	}
	if !strings.Contains(releve, "veilleControlStrata.MoteurPose") || !strings.Contains(releve, "veilleControlStrata.MoteurDernier") {
		t.Error("les deux millésimes du moteur ne sont pas tenus dans le relevé : l'avis ne daterait de rien")
	}
}
