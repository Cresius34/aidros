package aidros

// Le preset doit commander les réglages STRATA_* de SON moteur. Jusqu'ici,
// moeStrataBuildConfig ne lisait du preset que CTX, MOE_KV, MOE_SPEC,
// MOE_VRAM_RESERVE, MOE_VISION, HOST et PORT : une clé STRATA_* écrite dans le
// preset .env par la personne n'atteignait pas le moteur, seule la table « env »
// du .json du fabricant gagnait. Mesuré le 23/12/2026 sur le poste : les six
// leviers joués au banc venaient du .json, que j'avais édité à la main — donc
// c'est MOI qui tenais les leviers, pas le preset que l'application affiche et
// que la personne édite. Ordre de Julien : « les presets doivent commander les
// moteurs qui leurs sont rattachés, n'écris pas les variables en dur dans
// strata ».
//
// Ces filets figent la règle ET ce qu'elle ne doit pas faire : une clé du preset
// qui n'est pas un réglage ne devient pas une variable d'environnement, et une
// clé du .json que le preset ne nomme pas garde sa valeur.

import (
	"encoding/json"
	"reflect"
	"testing"
)

func strataEnvFixture() map[string]any {
	return map[string]any{
		"exe":  "/x/engine-hip/strata.exe",
		"args": []any{"--pack", "/p", "--max-context", "86016", "--spec", "4"},
		"env": map[string]any{
			"STRATA_R9700_Q4":     "1",
			"STRATA_RESIDENT_PIN": "0",
		},
	}
}

func strataEnvDe(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	env, ok := out["env"].(map[string]any)
	if !ok {
		t.Fatalf("la configuration écrite ne porte pas de table « env » : %v", out["env"])
	}
	return env
}

// 1. La clé que le preset nomme gagne, contre le .json du fabricant.
func TestStrataPresetEnvCommandeContreLePaquet(t *testing.T) {
	base := strataEnvFixture()
	c := map[string]string{"MOE_BACKEND": "hip", "STRATA_R9700_Q4": "0"}

	out, err := moeStrataBuildConfig(base, c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strataEnvDe(t, out)["STRATA_R9700_Q4"]; got != "0" {
		t.Fatalf("STRATA_R9700_Q4 = %v, attendu 0 : le preset ne commande pas", got)
	}
}

// 2. Une clé que le .json ne connaît pas entre quand même : le preset n'est pas
// borné à une liste de clés connue de l'application.
func TestStrataPresetEnvAjouteUneCleInconnue(t *testing.T) {
	base := strataEnvFixture()
	c := map[string]string{"MOE_BACKEND": "hip", "STRATA_VERIFY_ASYNC_LAUNCH": "0"}

	out, err := moeStrataBuildConfig(base, c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strataEnvDe(t, out)["STRATA_VERIFY_ASYNC_LAUNCH"]; got != "0" {
		t.Fatalf("STRATA_VERIFY_ASYNC_LAUNCH = %v, attendu 0 : la clé neuve du preset est perdue", got)
	}
}

// 3. Une clé du .json que le preset ne nomme pas garde sa valeur : le preset
// règle, il ne vide pas le paquet.
func TestStrataPresetEnvLaisseLesClesDuPaquet(t *testing.T) {
	base := strataEnvFixture()
	c := map[string]string{"MOE_BACKEND": "hip", "STRATA_R9700_Q4": "0"}

	out, err := moeStrataBuildConfig(base, c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strataEnvDe(t, out)["STRATA_RESIDENT_PIN"]; got != "0" {
		t.Fatalf("STRATA_RESIDENT_PIN = %v, attendu 0 : une clé du paquet a été effacée", got)
	}
}

// 4. Une clé du preset qui n'est pas un réglage du moteur ne devient pas une
// variable d'environnement : sinon MOE_SPEC, le chemin du python et la clé API
// entreraient dans « env » par la même porte.
func TestStrataPresetEnvNeclePasLesAutresCles(t *testing.T) {
	base := strataEnvFixture()
	c := map[string]string{
		"MOE_BACKEND": "hip",
		"MOE_SPEC":    "3",
		"MOE_PYTHON":  "/x/python/python.exe",
		"CTX":         "86016",
	}

	out, err := moeStrataBuildConfig(base, c, "")
	if err != nil {
		t.Fatal(err)
	}
	env := strataEnvDe(t, out)
	for _, cle := range []string{"MOE_SPEC", "MOE_PYTHON", "CTX"} {
		if _, lu := env[cle]; lu {
			t.Errorf("« env » porte %s = %v : une clé de réglage n'est pas une variable du moteur", cle, env[cle])
		}
	}
	// MOE_SPEC gouverne bien l'argument, sa voie d'avant est intacte.
	if got := argAfter(moeArgs(t, out), "--spec"); got != "3" {
		t.Fatalf("--spec = %q, attendu 3 : la voie d'argument a bougé", got)
	}
}

// 5. Une clé mal formée ne passe pas : « STRATA_ » seul, ni une minuscule, ni un
// nom à espace. Sans cette garde, une faute de frappe dans le preset deviendrait
// une variable d'environnement du moteur.
func TestStrataPresetEnvRejetteLesClesMalFormees(t *testing.T) {
	for _, c := range []map[string]string{
		{"MOE_BACKEND": "hip", "STRATA_": "0"},
		{"MOE_BACKEND": "hip", "STRATA_r9700_q4": "0"},
		{"MOE_BACKEND": "hip", "STRATA_R9700 Q4": "0"},
		{"MOE_BACKEND": "hip", "R9700_Q4": "0"},
	} {
		out, err := moeStrataBuildConfig(strataEnvFixture(), c, "")
		if err != nil {
			t.Fatal(err)
		}
		env := strataEnvDe(t, out)
		for cle := range c {
			if cle == "MOE_BACKEND" {
				continue
			}
			if _, lu := env[cle]; lu {
				t.Errorf("« env » accepte %q : la forme de clé n'est pas gardée", cle)
			}
		}
		if got := env["STRATA_R9700_Q4"]; got != "1" {
			t.Errorf("STRATA_R9700_Q4 = %v, attendu 1 : une clé mal formée a écrasé celle du paquet", got)
		}
	}
}

// 6. Un paquet sans table « env » du tout : le preset doit quand même commander.
func TestStrataPresetEnvCreeLaTableAbsente(t *testing.T) {
	base := strataEnvFixture()
	delete(base, "env")
	c := map[string]string{"MOE_BACKEND": "hip", "STRATA_SCORES_THREAD": "0"}

	out, err := moeStrataBuildConfig(base, c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strataEnvDe(t, out)["STRATA_SCORES_THREAD"]; got != "0" {
		t.Fatalf("STRATA_SCORES_THREAD = %v, attendu 0 : la table absente a avalé le preset", got)
	}
}

// 7. La table « base » de l'appelant ne doit pas être touchée : la fabrique
// travaille sur une copie, et un appelant qui relirait sa base après l'appel
// verrait la valeur du preset au lieu de celle du paquet.
func TestStrataPresetEnvNeMutePasLaBase(t *testing.T) {
	base := strataEnvFixture()
	avant, _ := json.Marshal(base)
	c := map[string]string{"MOE_BACKEND": "hip", "STRATA_R9700_Q4": "0"}

	if _, err := moeStrataBuildConfig(base, c, ""); err != nil {
		t.Fatal(err)
	}
	if base["env"].(map[string]any)["STRATA_R9700_Q4"] != "1" {
		t.Fatalf("la base de l'appelant a été modifiée : %v", base["env"])
	}
	apres, _ := json.Marshal(base)
	if !reflect.DeepEqual(avant, apres) {
		t.Fatalf("la base de l'appelant a bougé\navant %s\naprès %s", avant, apres)
	}
}
