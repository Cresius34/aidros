package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLesLibellesDistinguentLesDeuxFormes(t *testing.T) {
	modeles := sourceJs(t, "07-models.js")

	libelle := corpsFonction(t, modeles, "function moeLibelleMoteur(")
	cle := corpsFonction(t, modeles, "function moeCleLibelleMoteur(")
	if !strings.Contains(libelle, "moeCleLibelleMoteur(m)") {
		t.Error("moeLibelleMoteur ne passe plus par la cle : les deux moteurs poses porteraient le meme mot")
	}
	if !strings.Contains(cle, "moe.engine_classic") || !strings.Contains(cle, "moe.engine_nemochonk") {
		t.Error("une des deux cles de libelle a disparu : une forme de moteur perd son nom")
	}
	if !strings.Contains(libelle, "m.mill") {
		t.Error("le libelle ne nomme plus le millesime : l'humain ne saurait plus quelle piece son preset va demarrer")
	}

	recent := corpsFonction(t, modeles, "function moePlusRecentParForme(")
	for _, attendu := range []string{"moeFormeDuMoteur(m)", "String(m.mill)", "beMoePoses"} {
		if !strings.Contains(recent, attendu) {
			t.Errorf("moePlusRecentParForme ne contient plus %q : la couleur ne saurait plus designer le plus recent de sa forme", attendu)
		}
	}
	estRecent := corpsFonction(t, modeles, "function moeEstLePlusRecentPose(")
	if !strings.Contains(estRecent, "moePlusRecentParForme()") {
		t.Error("moeEstLePlusRecentPose ne consulte plus la table par forme : la couleur serait la meme pour deux formes differentes")
	}

	for _, fichier := range []string{"07-models.js", "10b-moe.js"} {
		js := sourceJs(t, fichier)
		if !strings.Contains(js, "moe-moteur-recent") {
			t.Errorf("%s : la classe de couleur a disparu du selecteur, la couleur ne suivrait plus le millesime", fichier)
		}
	}

	css := litLaSource(t, "styles.css")
	if n := strings.Count(css, ".moe-moteur-recent"); n < 2 {
		t.Errorf(".moe-moteur-recent definie %d fois, 2 attendues : un des deux selecteurs resterait gris", n)
	}
	if !strings.Contains(css, ".moe-moteur-recent{color:var(--c-tools)}") {
		t.Error("la couleur ne vient plus d'une variable de theme : elle serait illisible dans l'autre theme")
	}

	i18n := sourceJs(t, "00a-i18n-data.js")
	for _, cle := range []string{
		`"moe.engine_classic": "Strata · Classique (Qwen)"`,
		`"moe.engine_nemochonk": "Strata · NemoChonk (Mistral)"`,
		`"moe.moteur_plus_recent_pose": "Une version plus récente est installée"`,
	} {
		if !strings.Contains(i18n, cle) {
			t.Errorf("introuvable dans les langues : %s", cle)
		}
	}
	for _, cle := range []string{"moe.engine_classic", "moe.engine_nemochonk", "moe.moteur_plus_recent_pose",
		"moe.catalogue_plus_recent", "moe.catalogue_control_plus_recent"} {
		if n := strings.Count(i18n, `"`+cle+`"`); n != 7 {
			t.Errorf("%s : %d langues, 7 attendues", cle, n)
		}
	}
}

func TestLEngrenageOuvreLEditeurDeReglages(t *testing.T) {
	js := sourceJs(t, "06-settings.js")
	lignes := strings.Split(js, "\n")
	touchees := 0
	for _, l := range lignes {
		if !strings.Contains(l, "edit.onclick") {
			continue
		}
		touchees++
		if strings.Contains(l, "openMoe(") {
			t.Errorf("l'engrenage ouvre encore l'installateur : %s", strings.TrimSpace(l))
		}
		if !strings.Contains(l, "openPreset(") {
			t.Errorf("l'engrenage n'ouvre plus l'editeur de reglages : %s", strings.TrimSpace(l))
		}
		if !strings.Contains(l, "e.stopPropagation()") {
			t.Errorf("l'engrenage ne stoppe plus la propagation : %s", strings.TrimSpace(l))
		}
	}
	if touchees == 0 {
		t.Fatal("aucun edit.onclick dans 06-settings.js : le filet ne juge plus rien")
	}
	if n := strings.Count(js, "openMoe("); n != 0 {
		t.Errorf("openMoe encore appele %d fois dans la carte : l'installateur resterait branche sur l'engrenage", n)
	}

	publie, err := os.ReadFile(filepath.Join("ui", "index.html"))
	if err != nil {
		t.Fatalf("ui/index.html : %v", err)
	}
	genere := string(publie)
	for _, attendu := range []string{
		`"moe.engine_classic": "Strata · Classique (Qwen)"`,
		`"moe.engine_nemochonk": "Strata · NemoChonk (Mistral)"`,
		`"moe.moteur_plus_recent_pose": "Une version plus récente est installée"`,
		"moeCleLibelleMoteur",
		"moe-moteur-recent",
		"openPreset(x.id)",
	} {
		if !strings.Contains(genere, attendu) {
			t.Errorf("l'interface publiee ne contient plus %q : l'assemblage UI n'a pas rejoue, la cle reste hors du binaire", attendu)
		}
	}
	if n := strings.Count(genere, "moe.engine_classic"); n < 7 {
		t.Errorf("moe.engine_classic apparait %d fois dans l'interface publiee, 7 langues attendues", n)
	}
}
