package aidros

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// Filets de la double lecture des CLÉS D'ÉTAT qui ont quitté le nom d'hier
// (getStrLa / putStrLa, posés le 27/11). Ce qui est en jeu n'est pas une écriture
// moche : sur un poste où l'humain a réglé avant de changer de binaire, la valeur
// ne devient pas invalide, elle devient ABSENTE. Et chaque clé a son défaut propre,
// écrit sur ses constantes et rappelé ici par les valeurs jouées.

// La clé d'hier, seule dans la base (le cas du poste qui n'a jamais retouché le
// panneau depuis la bascule) : le réglage doit être LU.
func TestCleEtatAvanteResteLue(t *testing.T) {
	testHome(t)

	// Le poste d'avant : la valeur est sous l'orthographe d'hier, aucune sous celle
	// d'aujourd'hui. Les trois clés, une par une — une oubliée dans la branche de
	// lecture ne rougit aucun test d'exécution, elle rend juste le réglage absent.
	cas := []struct {
		nouveau, avant, valeur, reglage string
		lire                            func() string
		attendu                         string
	}{
		{aidrosSleepHourKey, jeanSleepHourKeyAvant, "21", "l'heure de consolidation",
			func() string { return strconv.Itoa(jeanSleepHour()) }, "21"},
		{aidrosSleepPresetKey, jeanSleepPresetKeyAvant, "FLASH NEXT GYRO-S HIP", "le preset de consolidation",
			jeanSleepPreset, "FLASH NEXT GYRO-S HIP"},
		{aidrosEmbedKey, jeanEmbedKeyAvant, "0", "l'encodeur coupé",
			func() string {
				if aidrosEmbedEnabled() {
					return "actif"
				}
				return "coupe"
			}, "coupe"},
	}

	for _, c := range cas {
		if err := putStr(bkState, c.avant, c.valeur); err != nil {
			t.Fatal(err)
		}
		if err := putStr(bkState, c.nouveau, ""); err != nil {
			t.Fatal(err)
		}
		if got := c.lire(); got != c.attendu {
			t.Errorf("%s réglée sous %q = %q : lu %q, attendu %q. La clé d'hier n'est pas relue ; "+
				"le réglage de l'humain est devenu absent, pas invalide",
				c.reglage, c.avant, c.valeur, got, c.attendu)
		}
		_ = putStr(bkState, c.avant, "")
	}

	// L'encodeur, son vrai contrat : « 0 » sous le nom d'hier doit COUPER. C'est le
	// seul des trois dont la perte INVERSE le sens — absent vaut ACTIF, donc la
	// recherche par le sens se rallume et l'encodage repart, sans un mot.
	testHome(t)
	if err := putStr(bkState, jeanEmbedKeyAvant, "0"); err != nil {
		t.Fatal(err)
	}
	if aidrosEmbedEnabled() {
		t.Errorf("encodeur coupé sous %q : il passe pour actif", jeanEmbedKeyAvant)
	}
}

// Le nom d'aujourd'hui GAGNE quand les deux existent : c'est ce qui rend la bascule
// suffisante seule, et ce qui empêche une valeur d'hier périmée de ressurgir après que
// l'humain a re-réglé.
func TestCleEtatLeNomDuJourGagne(t *testing.T) {
	testHome(t)
	if err := putStr(bkState, jeanSleepHourKeyAvant, "21"); err != nil { // hier
		t.Fatal(err)
	}
	if err := putStr(bkState, aidrosSleepHourKey, "4"); err != nil { // aujourd'hui
		t.Fatal(err)
	}
	if got := jeanSleepHour(); got != 4 {
		t.Errorf("les deux clés posées : lu %d, attendu 4 (le nom d'aujourd'hui doit gagner)", got)
	}
}

// Écrire retire l'ancienne : sans ce retrait, « effacer » n'efface rien. Le cas n'est
// pas théorique — l'interface envoie la chaîne vide pour « pas de preset particulier ».
func TestCleEtatEffacerEffaceSousLesDeuxNoms(t *testing.T) {
	testHome(t)
	// L'humain avait réglé sous le nom d'hier, puis a effacé aujourd'hui.
	if err := putStr(bkState, jeanSleepPresetKeyAvant, "FLASH NEXT GYRO-S HIP"); err != nil {
		t.Fatal(err)
	}
	if err := putStrLa(bkState, aidrosSleepPresetKey, jeanSleepPresetKeyAvant, ""); err != nil {
		t.Fatal(err)
	}
	if got := jeanSleepPreset(); got != "" {
		t.Errorf("effacement : lu %q, attendu vide. La valeur d'hier est revenue — la consolidation "+
			"ira chercher le moteur que l'humain a sélectionné pour lui (%q)", got, got)
	}

	// Et l'écriture d'une valeur sous le nom d'aujourd'hui ne laisse pas l'hier derrière.
	if err := putStrLa(bkState, aidrosSleepHourKey, jeanSleepHourKeyAvant, "7"); err != nil {
		t.Fatal(err)
	}
	if reste := getStr(bkState, jeanSleepHourKeyAvant); reste != "" {
		t.Errorf("après écriture, la clé d'hier porte encore %q : deux sources de vérité, et un futur "+
			"effacement sous le nom d'aujourd'hui laisserait %q ressurgir", reste, reste)
	}
}

// Le chemin de l'interface : POST vide, relire. C'est la route que l'UI joue, pas une
// approximation de sa logique.
func TestCleEtatViaLaRouteVide(t *testing.T) {
	testHome(t)
	if err := putStr(bkState, jeanSleepHourKeyAvant, "21"); err != nil {
		t.Fatal(err)
	}
	if got := jeanSleepHour(); got != 21 {
		t.Fatalf("la clé d'hier n'est pas relue avant même de passer par la route : %d", got)
	}

	// POST {"preset":""} : « pas de preset particulier ». Le corps n'embarque ni hour
	// ni now, donc seule la branche du preset court.
	req := httptest.NewRequest(http.MethodPost, "/api/aidros/sleep", strings.NewReader(`{"preset":""}`))
	w := httptest.NewRecorder()
	handleAidrosSleep(w, req)
	if w.Code != 200 {
		t.Fatalf("POST vide : code %d, corps %s", w.Code, w.Body.String())
	}
	if got := jeanSleepPreset(); got != "" {
		t.Errorf("POST {\"preset\":\"\"} : lu %q. La valeur d'hier survit à l'effacement", got)
	}
	if getStr(bkState, jeanSleepPresetKeyAvant) != "" {
		t.Errorf("la clé d'hier porte encore %q après l'effacement", getStr(bkState, jeanSleepPresetKeyAvant))
	}
	// L'heure réglée sous le nom d'hier n'a rien à voir avec ce POST : elle doit tenir.
	if got := jeanSleepHour(); got != 21 {
		t.Errorf("un POST sur le preset a fait perdre l'heure d'hier : %d", got)
	}
}
