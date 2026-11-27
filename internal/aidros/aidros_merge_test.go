package aidros

import (
	"strings"
	"testing"
)

func TestAidrosMergeKeepsAllAndTriggers(t *testing.T) {
	testHome(t)
	if _, err := AidrosSave("newsletter", "Toute demande sur la newsletter", "# Envoi\n- envoyer avec send.py"); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosSave("desinscription-newsletter", "Retirer des adresses avant un envoi", "# Liste\n- lire unsub.csv avant chaque envoi"); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosMerge("desinscription-newsletter", "newsletter"); err != nil {
		t.Fatal(err)
	}
	s, _ := aidrosRead(ficheFile("newsletter"))
	for _, want := range []string{"lire unsub.csv avant chaque envoi", "envoyer avec send.py", "## desinscription newsletter", "aussi : Retirer des adresses"} {
		if !strings.Contains(s, want) {
			t.Errorf("fiche fusionnée sans %q :\n%s", want, s)
		}
	}
	if got, _ := aidrosRead(ficheFile("desinscription-newsletter")); got != "" {
		t.Error("la fiche absorbée devait être archivée")
	}
	if got, _ := aidrosRead(archiveFile("desinscription-newsletter")); got == "" {
		t.Error("archive absente")
	}
}

// Une fiche fusionnée plus grande que la limite ordinaire reste retouchable.
func TestAidrosMergedFicheStaysEditable(t *testing.T) {
	testHome(t)
	big := "PASSAGE UNIQUE A RETIRER\n" + strings.Repeat("ligne de procédure utile numéro x\n", 400) // ~14 000 car.
	if _, err := AidrosSave("grosse", "Faire la grosse tâche", big); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosSave("autre-morceau", "Une partie annexe du travail", strings.Repeat("détail annexe à garder\n", 330)); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosMerge("autre-morceau", "grosse"); err != nil {
		t.Fatal(err)
	}
	s, _ := aidrosRead(ficheFile("grosse"))
	if n := len([]rune(parseFiche("grosse", s).Content)); n <= aidrosFicheMaxChars {
		t.Fatalf("le test veut une fiche fusionnée au-delà de %d car., elle en fait %d", aidrosFicheMaxChars, n)
	}
	if _, err := AidrosPatch("grosse", "PASSAGE UNIQUE A RETIRER", ""); err != nil {
		t.Fatalf("retouche qui raccourcit refusée : %v", err)
	}
	s, _ = aidrosRead(ficheFile("grosse"))
	f := parseFiche("grosse", s)
	if _, err := AidrosSave("grosse", f.When, f.Content); err != nil {
		t.Fatalf("réécriture à l'identique refusée : %v", err)
	}
}
