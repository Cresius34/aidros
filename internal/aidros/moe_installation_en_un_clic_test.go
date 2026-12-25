package aidros

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// La porte d'entree de l'installation (moeInstalleCeChoix, normalizeStrataInstall) ne
// connait que les familles de moeFamilies : swift et qwen. Une famille que cette table
// ne nomme pas n'est acceptee que si son moteur est DEJA pose sur le disque, lu a son
// catalogue. Le millésime publié par le fabricant restait donc inatteignable au clic
// pour nemochonk, meme quand le panneau de reglages le proposait : il fallait poser le
// moteur a la main pour que l'application accepte de le poser elle-meme. Le catalogue
// du fabricant repond a la place du disque.

func TestLeFeedNommeLeMoteurDuneFormeQueLaTableNeConnaitPas(t *testing.T) {
	f := feedDeTest(t)
	const plate = "windows-x86_64"
	for _, c := range []struct {
		famille, carte, moteur string
		attendu                bool
		pourquoi               string
	}{
		{"nemochonk", "gfx1201", "0.1.88", true, "la forme nemochonk est nommee pour gfx1201"},
		{"nemochonk", "gfx1201", "0.1.87", true, "le millésime d'avant reste nomme par le feed"},
		{"nemochonk", "gfx1150", "0.1.88", false, "nemochonk ne nomme pas gfx1150 : la carte du poste decide"},
		{"nemochonk", "gfx1201", "0.1.86", false, "le feed ne nomme pas ce millésime"},
		{"qwen", "gfx1201", "0.1.84", true, "la famille generale lit la section du moteur"},
		{"qwen", "gfx1201", "0.1.90", false, "le 0.1.90 appartient a une forme : une famille generale ne doit pas le joindre"},
		{"hy4", "gfx1030", "0.1.83", true, "le hy4 rdna2 est nomme pour gfx1030"},
		{"nemochonk", "gfx1201", "  ", false, "un millésime blanc n'est pas un millésime"},
	} {
		if got := moteurNommeParLeFeed(f, plate, "hip", c.carte, c.famille, c.moteur); got != c.attendu {
			t.Errorf("%s en %s sur %s : %v, %v attendu (%s)", c.famille, c.moteur, c.carte, got, c.attendu, c.pourquoi)
		}
	}
	if moteurNommeParLeFeed(nil, plate, "hip", "gfx1201", "nemochonk", "0.1.88") {
		t.Error("feed absent : un moteur est sorti de rien")
	}
	if moteurNommeParLeFeed(f, "", "hip", "gfx1201", "nemochonk", "0.1.88") {
		t.Error("plateforme vide : un moteur est sorti de rien")
	}
}

// TestLaGardeAccepteLeMillésimePublieSansQuIlSoitPose joue la porte d'entree avec le
// catalogue du fabricant en cache. nemochonk n'est dans aucune table embarquee et le
// millésime demande n'est pas sur le disque : la porte doit malgre tout s'ouvrir.
func TestLaGardeAccepteLeMillésimePublieSansQuIlSoitPose(t *testing.T) {
	f := feedDeTest(t)
	cacheFeedStrata.Lock()
	feed, at, enCours := cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours
	cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours = f, time.Now(), false
	cacheFeedStrata.Unlock()
	defer func() {
		cacheFeedStrata.Lock()
		cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours = feed, at, enCours
		cacheFeedStrata.Unlock()
	}()

	plate := plateformeStrata(runtime.GOOS, runtime.GOARCH)
	if plate == "" {
		t.Skipf("%s/%s n'est pas dans le catalogue du fabricant : rien a jouer", runtime.GOOS, runtime.GOARCH)
	}
	arch := archDuMoteurHIP()
	if !moteurNommeParLeFeed(f, plate, "hip", arch, "nemochonk", "0.1.87") {
		t.Skipf("la matiere du feed ne nomme nemochonk 0.1.87 ni pour %s ni pour la carte %s : l'etat du poste ne permet pas de juger", plate, arch)
	}

	moteurSeul := moeInstallReq{Family: "nemochonk", Quant: "Ultra", Moteur: "0.1.87", Backend: "hip", MoteurSeul: true}
	if !leFeedNommeLeMoteurDemande(moteurSeul) {
		t.Errorf("nemochonk 0.1.87 publie pour %s %s : la voie du fabricant ne le nomme pas", plate, arch)
	}
	if !moeInstalleCeChoix(moteurSeul) {
		t.Error("la porte d'entree refuse nemochonk 0.1.87 que le fabricant nomme : le clic ne peut pas poser ce moteur, il faut le poser a la main")
	}
	if _, err := normalizeStrataInstall(moteurSeul); err != nil {
		t.Errorf("normalizeStrataInstall refuse nemochonk 0.1.87 que le fabricant nomme : %v", err)
	}

	if leFeedNommeLeMoteurDemande(moeInstallReq{Family: "nemochonk", Quant: "Ultra", Moteur: "0.1.87", Backend: "hip"}) {
		t.Error("installation complete acceptee par le feed seul : la taille du modele n'est plus verifiee avant de preparer les poids")
	}
	if leFeedNommeLeMoteurDemande(moeInstallReq{Family: "nemochonk", Quant: "Ultra", Backend: "hip", MoteurSeul: true}) {
		t.Error("aucun millésime demande et la voie du fabricant parle quand meme")
	}
	if leFeedNommeLeMoteurDemande(moeInstallReq{Family: "nemochonk", Quant: "Ultra", Moteur: "0.1.86", Backend: "hip", MoteurSeul: true}) {
		t.Error("0.1.86 n'est dans aucune section du feed : la voie l'a invente")
	}

	cacheFeedStrata.Lock()
	cacheFeedStrata.feed = nil
	cacheFeedStrata.Unlock()
	if leFeedNommeLeMoteurDemande(moteurSeul) {
		t.Error("cache du feed vide et la voie du fabricant parle quand meme : la garde invente sans catalogue")
	}
}

// TestLEpelDesDeuxPortesNePerdAucunRepli : les deux portes doivent garder la table
// embarquee, le catalogue du fabricant et le catalogue du moteur demande. Une porte qui
// ne consulterait plus que l'un des trois accepterait ce qu'elle ne verifie plus.
func TestLEpelDesDeuxPortesNePerdAucunRepli(t *testing.T) {
	cas := []struct {
		fichier, fonction string
	}{
		{"backend_moe.go", "moeInstalleCeChoix"},
		{"backend_moe_strata.go", "normalizeStrataInstall"},
	}
	for _, c := range cas {
		goSrc, err := sourceGo(c.fichier)
		if err != nil {
			t.Fatalf("lire %s : %v", c.fichier, err)
		}
		corps := corpsFonction(t, goSrc, "func "+c.fonction+"(")
		for _, voie := range []string{"moeKnowsChoice(", "leFeedNommeLeMoteurDemande(", "strataCatalogueDuMoteurDans("} {
			if !strings.Contains(corps, voie) {
				t.Errorf("%s ne contient plus %s : une des trois voies de verification est perdue, la porte jugera moins qu'elle ne le dit", c.fonction, voie)
			}
		}
	}
}
