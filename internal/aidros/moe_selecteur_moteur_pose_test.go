package aidros

import (
	"strings"
	"testing"
)

// Le sélecteur de moteur posé : trois filets, un par contract.
//
// La clé `moteurs` de /api/moe porte ce que le DISQUE contient. Le titre de la
// modale doit donc nommer le moteur LU, plus le millésime compilé dans l'exe :
// c'est le défaut que Julien a signalé (« l'en-tête nomme l'épinglée au lieu de la
// servie »). Un filet qui ne regarderait que la présence d'un select ne verrait pas
// le titre repartir vers s.version.

// TestLeSelecteurOffreLesMoteursPoses : la modale doit proposer chaque moteur que
// l'API rend, avec son millésime et sa forme, et doit le faire depuis le TABLEAU
// recu — pas depuis un nom écrit à la main dans le JS.
func TestLeSelecteurOffreLesMoteursPoses(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")
	gabarit := sourceGabaritDeLInterface(t)

	if n := strings.Count(gabarit, `id="moe-moteur"`); n != 1 {
		t.Errorf("la liste des moteurs pose %d exemplaire(s) de moe-moteur dans le gabarit, 1 attendue", n)
	}
	if n := strings.Count(gabarit, `onchange="moeChoisirMoteur()"`); n != 1 {
		t.Errorf("l'appel au choix du moteur apparait %d fois, 1 attendue", n)
	}

	corps := corpsFonction(t, js, "function moeRenderMoteurs(")
	for _, attendu := range []string{
		"s.moteurs",
		"m.mill",
		"m.forme",
		"m.complet",
		"moeEngineLabel(m.mill)",
		"m.defaut",
	} {
		if !strings.Contains(corps, attendu) {
			t.Errorf("moeRenderMoteurs ne contient plus %q : le selecteur cesserait de nommer les moteurs que le disque possede", attendu)
		}
	}

	choix := corpsFonction(t, js, "function moeMoteurChoisi(")
	if !strings.Contains(choix, "moeMoteur") || !strings.Contains(choix, "m.mill") {
		t.Error("moeMoteurChoisi ne retrouve plus le moteur par son millésime : la note et le titre parleraient d'un moteur que personne n'a choisi")
	}
}

// TestLeTitreNommeLeMoteurChoisi : openMoe doit passer par moeTitre, et moeTitre doit
// lire le moteur choisi avant de retomber sur s.version. Sans cet ordre, le titre
// revient au millésime épinglé et le défaut revient, silencieux.
func TestLeTitreNommeLeMoteurChoisi(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	ouvre := corpsFonction(t, js, "async function openMoe(")
	if !strings.Contains(ouvre, "moeRenderMoteurs()") {
		t.Error("openMoe ne remplit plus la liste des moteurs posés")
	}
	if !strings.Contains(ouvre, "moeTitre()") {
		t.Error("openMoe ne rafraichit plus le titre depuis le moteur choisi")
	}
	if strings.Contains(ouvre, "mt.textContent") {
		t.Error("openMoe ecrit encore le titre lui-meme : deux maitres ecriraient la meme ligne")
	}

	titre := corpsFonction(t, js, "function moeTitre(")
	iChoisi := strings.Index(titre, "moeMoteurChoisi()")
	iVersion := strings.Index(titre, "s.version")
	if iChoisi < 0 {
		t.Fatal("moeTitre ne consulte plus le moteur choisi")
	}
	if iVersion < 0 {
		t.Fatal("moeTitre n'a plus de repli sur la version de l'API")
	}
	if iChoisi > iVersion {
		t.Error("moeTitre consulte le moteur choisi apres s.version : le repli gagnerait et le titre nommerait l'epinglee")
	}
	if !strings.Contains(titre, "moeEngineLabel(m.mill)") {
		t.Error("moeTitre ne nomme plus le millésime du moteur choisi")
	}
}

// TestLeChoixDuMoteurTientDansLaNote : la note doit distinguer le moteur complet du
// moteur incomplet, avec la cle d'avertissement. Un selecteur qui dirait « pret » pour
// un moteur ampute enverrait installer 47 Go pour rien.
func TestLeChoixDuMoteurTientDansLaNote(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")
	i18n := sourceJs(t, "00a-i18n-data.js")

	note := corpsFonction(t, js, "function moeNoteMoteur(")
	for _, attendu := range []string{"m.complet", "'moe.moteur_pret'", "'moe.moteur_incomplet_note'", "m.mill"} {
		if !strings.Contains(note, attendu) {
			t.Errorf("moeNoteMoteur ne contient plus %q", attendu)
		}
	}

	for _, cle := range []string{"moe.moteur_label", "moe.moteur_incomplet", "moe.moteur_pret", "moe.moteur_incomplet_note"} {
		if n := strings.Count(i18n, `"`+cle+`"`); n != 7 {
			t.Errorf("cle %s : %d exemplaire(s), 7 langues attendues", cle, n)
		}
	}
}
