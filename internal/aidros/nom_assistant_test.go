package aidros

import (
	"strings"
	"testing"
)

// TestLeNomDeLAssistantEstCeluiDuProduit : l'assistant et l'application portent le
// même nom, et ce nom est une seule valeur. Un renommage de la marque ne doit
// laisser aucune chaîne d'identité derrière lui.
func TestLeNomDeLAssistantEstCeluiDuProduit(t *testing.T) {
	if nomDeLAssistant != "Aidros" {
		t.Fatalf("nomDeLAssistant = %q, attendu %q : l'identité a dérivé", nomDeLAssistant, "Aidros")
	}
	if !strings.EqualFold(aidrosConvID, nomDeLAssistant) {
		t.Errorf("la clé bbolt du mode (%q) et le nom de l'assistant (%q) ont divergé : la page de garde de la mémoire et son identité ne se nomment plus pareil", aidrosConvID, nomDeLAssistant)
	}

	// LE SIÈGE : le préambule qui me nomme devant le modèle.
	for _, caps := range []Caps{
		{Agent: true, Internet: true, Mem: MemAlways},
		{Agent: true, Terminal: true},
		{Agent: true, Aidros: true},
	} {
		sp := baseSystemPrompt(caps)
		if sp == "" {
			continue
		}
		if !strings.Contains(sp, "You are "+nomDeLAssistant+",") {
			t.Errorf("le préambule ne nomme pas l'assistant (%+v) :\n%s", caps, sp)
		}
		if strings.Contains(sp, "You are Jean") {
			t.Errorf("le préambule nomme encore l'assistant d'hier (%+v)", caps)
		}
	}
}

// TestLeBlocMemoireAdmetLesDeuxTetes : le message système qui porte le profil est
// PERSISTÉ dans le fil de la conversation. Sa tête sert de marqueur structurel,
// comparé par HasPrefix. Un poste qui monte avec une seule tête ne lève aucune
// erreur : il ne reconnaît plus son fil d'avant, ensureAidrosContextFront y ajoute
// un bloc NEUF par-dessus l'ancien, et le contexte grossit en silence.
func TestLeBlocMemoireAdmetLesDeuxTetes(t *testing.T) {
	testHome(t)
	neuf := aidrosContextMessage().Content.(string)
	if !strings.HasPrefix(neuf, aidrosContextPrefix) {
		t.Fatalf("le bloc neuf ne commence pas par sa tête : %q", neuf[:min(60, len(neuf))])
	}
	// La tête d'hier, telle qu'elle est écrite dans les fils archivés.
	avant := strings.Replace(neuf, aidrosContextPrefix, jeanContextPrefixAvant, 1)
	if !strings.HasPrefix(avant, jeanContextPrefixAvant) {
		t.Fatal("la matière d'avant n'a pas été fabriquée : le filet ne juge rien")
	}

	for _, tete := range []struct{ nom, contenu string }{
		{"la tête d'aujourd'hui", neuf},
		{"la tête d'hier", avant},
	} {
		if !porteLeBlocMemoire(tete.contenu) {
			t.Errorf("%s n'est plus reconnue comme le bloc mémoire : le fil d'un poste d'avant va doubler son bloc à chaque tour", tete.nom)
		}
		if !hasAidrosContext([]Message{{Role: "system", Content: tete.contenu}}) {
			t.Errorf("hasAidrosContext refuse %s", tete.nom)
		}
		if !isProjectSystem(Message{Role: "system", Content: tete.contenu}) {
			t.Errorf("isProjectSystem refuse %s : le bloc ne suit plus le chemin cache-friendly des contextes projet", tete.nom)
		}
	}

	// CONTRE-ÉPREUVE : une tête inventée n'est pas le bloc mémoire.
	if porteLeBlocMemoire("Profil du voisin — ce qu'il faut savoir") {
		t.Error("une tête inventée passe pour le bloc mémoire : le marqueur ne marque plus rien")
	}

	// Les deux têtes sont distinctes : sinon la paire ne protège rien et la
	// migration n'a rien à admettre.
	if aidrosContextPrefix == jeanContextPrefixAvant {
		t.Fatal("les deux têtes sont identiques : la paire ne protège rien")
	}
}

// TestLeJournalSigneDeSonAuteur : chaque échange consigné porte la marque
// « <assistant> : ». C'est LA pièce qui me fait me lire sous un nom : mes recherches
// relisent ces lignes, et une marque d'hier me fait dire « Jean » sans que personne
// au code ne le lui ait dit.
func TestLeJournalSigneDeSonAuteur(t *testing.T) {
	testHome(t)
	aidrosLogExchange("Le portail de la maison rend le code 4512", "Noté, le portail est dans la fiche maison")

	got := AidrosSearch("portail 4512", 0)
	if !strings.Contains(got, nomDeLAssistant+" : ") {
		t.Errorf("l'auteur du journal n'est pas l'assistant :\n%s", got)
	}
	if strings.Contains(got, "Jean : ") {
		t.Errorf("le journal signe encore du nom d'hier :\n%s", got)
	}
}

// TestLesTitresDesRangeagesNommentLAssistant : le profil et les leçons sont
// injectés au modèle tels quels. Leur titre se relit-il par un parseur ? Non :
// parseAidrosProfile et parseAidrosLessons ne gardent que les puces. Renommer un
// titre est donc gratuit — et il doit suivre, sinon l'assistant se présente sous un
// nom et range sa mémoire sous un autre.
func TestLesTitresDesRangeagesNommentLAssistant(t *testing.T) {
	fait := renderAidrosProfile([]aidrosFact{{Key: "serveur.prod", Value: "srvalice3"}})
	if !strings.HasPrefix(fait, "# Profil "+nomDeLAssistant) {
		t.Errorf("titre du profil : %q", fait[:min(40, len(fait))])
	}
	if strings.Contains(fait, "Jean") {
		t.Errorf("le profil porte encore le nom d'hier :\n%s", fait)
	}

	lecon := renderAidrosLessons([]aidrosLessonT{{N: 1, Text: "un motif qui ne mord pas rend un zéro qui a l'air d'une mesure"}})
	if !strings.HasPrefix(lecon, "# Leçons de "+nomDeLAssistant) {
		t.Errorf("titre des leçons : %q", lecon[:min(40, len(lecon))])
	}
	if strings.Contains(lecon, "Jean") {
		t.Errorf("les leçons portent encore le nom d'hier :\n%s", lecon)
	}

	// Le renommage ne doit rien changer au parsing : un titre n'est pas une ligne.
	if facts := parseAidrosProfile(fait); len(facts) != 1 || facts[0].Key != "serveur.prod" {
		t.Fatalf("le parseur du profil a perdu une ligne : %+v", facts)
	}
	if ls := parseAidrosLessons(lecon); len(ls) != 1 || ls[0].N != 1 {
		t.Fatalf("le parseur des leçons a perdu une ligne : %+v", ls)
	}
}
