package aidros

import (
	"crypto/rand"
	"errors"
	"testing"
)

type lecteurHasardRefuseAidros struct{}

func (lecteurHasardRefuseAidros) Read([]byte) (int, error) {
	return 0, errors.New("hasard refusé")
}

func TestIdentifiantsRefusentUnHasardIndisponible(t *testing.T) {
	ancien := rand.Reader
	rand.Reader = lecteurHasardRefuseAidros{}
	defer func() { rand.Reader = ancien }()

	if got := empreinteHasardee(16); got != "" {
		t.Errorf("une empreinte ne doit pas être fabriquée sans hasard, elle rend %q", got)
	}
	if got := identifiantDuJob("job"); got != "" {
		t.Errorf("un identifiant de job ne doit pas être fabriqué sans hasard, il rend %q", got)
	}
	if got := newTaskID(); got != "" {
		t.Errorf("un identifiant de tâche ne doit pas être fabriqué sans hasard, il rend %q", got)
	}
	if got := toolResID("session"); got != "" {
		t.Errorf("un identifiant de résultat ne doit pas être fabriqué sans hasard, il rend %q", got)
	}
	if _, err := creeJetonAppairage(); err == nil {
		t.Fatal("le jeton d'appairage doit être refusé sans source aléatoire")
	}
	if e := enregistrerLEvenement(JobEvent{JobID: "job", Type: evenementAccepte}); e == nil || e.Code != codeJobSansIdentifiant {
		t.Fatalf("l'événement doit être refusé sans identifiant, il rend %+v", e)
	}
}
