package aidros

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// Filet de la page SATELLITE « Mémoire sémantique ».
//
// Elle échappe au validateur i18n : son dictionnaire est EN DUR dans le fichier,
// sept blocs (fr, en, es, de, it, nl, pt), et non dans 00a-i18n-data.js. Donc
// verify-i18n ne dit RIEN quand elle dérive, et aucun des filets de la carte du
// menu latéral ne la regarde.
//
// Ce qui l'a rendue visible : les octets de l'exécutable posé. Les motifs NON
// ANCRÉS y mordaient à l'octet 9 942 126, dans <select id="provider"> et
// <select id="device"> — deux fois le même mot, sous deux orthographes de langue.
// Autrement dit un humain qui ouvre cette page lisait encore « Moteur mémoire »,
// « Placement », « Threads CPU » alors que le menu latéral les avait perdus depuis
// la carte refondue.
//
// Le filet juge la PAIRITÉ (sept blocs, trois clés chacun, aucun mot d'avant), pas
// une valeur isolée : une seule langue corrigée à la main passe partout ailleurs.

// pageSatellitaire relit semantic-memory.html. Le chemin se déduit du fichier de
// test, comme litLaSource le fait pour ui/src : cette page vit dans ui/, pas dans
// ui/src — un chemin écrit en dur ne survivrait pas au déplacement de l'atelier.
func pageSatellitaire(t *testing.T) string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable")
	}
	chemin := filepath.Join(filepath.Dir(moi), "ui", "semantic-memory.html")
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("lecture de %s : %v — la page satellite a-t-elle déménagé ?", chemin, err)
	}
	if len(b) == 0 {
		t.Fatalf("%s est vide", chemin)
	}
	return string(b)
}

// blocDeLangue isole un des sept dictionnaires. Juger tout le fichier, c'est
// laisser une langue satisfaire le motif à la place d'une autre : c'est exactement
// ainsi que la 1.4.0 a pu publier sept langues dont une seule disait le mot neuf.
func blocDeLangue(t *testing.T, page, langue string) string {
	t.Helper()
	debut := strings.Index(page, "\n"+langue+": {")
	if debut < 0 {
		t.Fatalf("le bloc de langue %q est introuvable : la page satellite a perdu une langue", langue)
	}
	fin := strings.Index(page[debut:], "\n}")
	if fin < 0 {
		t.Fatalf("le bloc %q n'a pas de fin", langue)
	}
	return page[debut : debut+fin]
}

// TestLaPageSatellitaireANommesSesTroisReglagesDansLesSeptLangues : la parité des
// mots, langue par langue.
func TestLaPageSatellitaireANommesSesTroisReglagesDansLesSeptLangues(t *testing.T) {
	page := pageSatellitaire(t)

	for _, langue := range []string{"fr", "en", "es", "de", "it", "nl", "pt"} {
		bloc := blocDeLangue(t, page, langue)
		for _, cle := range []string{"cfg_provider", "cfg_device", "cfg_threads"} {
			if n := strings.Count(bloc, `"`+cle+`":`); n != 1 {
				t.Errorf("bloc %s : la clé %s apparaît %d fois, attendu 1 : le réglage serait sans nom, ou nommé deux fois", langue, cle, n)
			}
		}
		for _, mot := range motsDavantDeLaSatellitaire {
			if strings.Contains(bloc, mot) {
				t.Errorf("bloc %s porte encore le mot d'avant %q : la page satellite a son dictionnaire EN DUR, verify-i18n ne la regarde pas", langue, mot)
			}
		}
	}

	for _, etiquette := range []string{
		`>Moteur d'encodage<select id="provider"`,
		`>Encodage par<select id="device"`,
		`>Cœurs CPU<input id="threads"`,
	} {
		if !strings.Contains(page, etiquette) {
			t.Errorf("l'étiquette %q est absente de la page : le texte de repli (hors dictionnaire) afficherait un mot d'avant avant même que la langue soit résolue", etiquette)
		}
	}
}

// motsDavantDeLaSatellitaire : les formes que le menu latéral a perdues et que la
// page satellite pourrait avoir gardées. Nommer la liste, et non une valeur, est
// ce qui rend le filet utile : une langue sur sept qui dérive le fait rougir.
var motsDavantDeLaSatellitaire = []string{
	"Moteur mémoire", "Memory engine", "Motor de memoria", "Gedächtnismotor",
	"Motore di memoria", "Geheugenmotor", "Motor de memória",
	"Threads CPU", "CPU threads", "Subprocesos CPU", "CPU-Threads", "Thread CPU", "CPU-threads",
}

// TestLaPageSatellitaireGardeSesSelecteurs : le filet nomme les identifiants que
// le JS de la page manipule. Un renommage d'identifiant y ferait rougir le test du
// masque ET rendrait la page muette, sans un mot à l'écran.
func TestLaPageSatellitaireGardeSesSelecteurs(t *testing.T) {
	page := pageSatellitaire(t)

	for _, selecteur := range []string{
		`<select id="provider"`, `<select id="device"`, `<input id="threads"`,
		`id="gpu_device"`,
	} {
		if !strings.Contains(page, selecteur) {
			t.Errorf("%s absent de la page satellite : selectProvider, selectMemoryDevice et tr le manipulent par ce nom", selecteur)
		}
	}
	for _, fonction := range []string{"selectProvider", "selectMemoryDevice"} {
		if n := regexp.MustCompile(`function `+fonction+`\s*\(`).FindAllString(page, -1); len(n) != 1 {
			t.Errorf("la fonction %s est définie %d fois, attendu 1", fonction, len(n))
		}
	}
}
