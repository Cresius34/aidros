package aidros

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestClesEtIdentifiantsAPIRefusentUnHasardIndisponible(t *testing.T) {
	ancien := rand.Reader
	rand.Reader = lecteurHasardRefuseAidros{}
	defer func() { rand.Reader = ancien }()

	if key, err := genAPIKey(); err == nil || key != "" {
		t.Fatalf("la clé API doit être refusée sans hasard, elle rend %q, %v", key, err)
	}
	if id, err := antID("msg_"); err == nil || id != "" {
		t.Fatalf("l'identifiant API doit être refusé sans hasard, il rend %q, %v", id, err)
	}
}

func TestClesEtIdentifiantsAPIPortentLePrefixeAttendu(t *testing.T) {
	key, err := genAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key, "sk-ajean-") || len(key) != len("sk-ajean-")+48 {
		t.Fatalf("clé API inattendue : %q", key)
	}
	id, err := antID("msg_")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "msg_") || len(id) != len("msg_")+24 {
		t.Fatalf("identifiant API inattendu : %q", id)
	}
}
