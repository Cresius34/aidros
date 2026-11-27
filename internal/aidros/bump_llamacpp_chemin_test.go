package aidros

// bump_llamacpp_chemin_test.go — l'outil qui épingle la version du moteur nomme-t-il
// encore un dossier qui existe ?
//
// POURQUOI CE FILET. Le 26/11, en renommant internal/ajean en internal/aidros, j'ai
// cassé tools/bump-llamacpp sans m'en apercevoir : son main() passait
// filepath.Join("internal", "ajean") à run(), qui y écrit LLAMA_CPP_VERSION et
// llama_cpp_assets.json. `go build ./...` est resté MUET (il compile l'outil, il ne
// l'exécute pas), `go vet` aussi, et la suite entière aussi : aucun test ne lançait
// l'outil. Le chemin ne se révélait mort qu'en jouant le bump, c'est-à-dire au moment
// où il fallait publier.
//
// La leçon déborde de ce fichier : un CHEMIN EN DUR dans un outil que le compilateur
// ne parcourt pas est invisible à toute la chaîne de preuve. La seule façon de le
// tenir est de LIRE l'outil depuis un test, comme le font déjà marque_os_test.go et
// nom_raccourci_windows_test.go avec les fichiers de marque.
//
// ⚠ Ce filet lit un fichier PAR SON NOM. Si tools/bump-llamacpp bouge un jour, ce n'est
// pas le filet qui est faux : c'est son t.Fatalf qui doit dire le chemin obtenu, pas
// seulement le chemin attendu (la leçon du 26/11 sur les messages de test en dur).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBumpLlamacppNommeLePaquetVivant : le dossier que l'outil écrit existe, et il est
// nommé là où le code du moteur lit ses deux fichiers.
func TestBumpLlamacppNommeLePaquetVivant(t *testing.T) {
	chemin := filepath.Join("..", "..", "tools", "bump-llamacpp", "main.go")
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("l'outil est introuvable : %s : %v", chemin, err)
	}
	src := string(b)

	// 1. L'outil ne doit plus nommer le paquet sous son nom d'hier dans son chemin
	// d'écriture. La chaîne est cherchée TELLE QUE L'ÉCRIT filepath.Join : le fichier
	// source porte filepath.Join("internal", "ajean"), avec l'espace après la virgule.
	for _, ancien := range []string{`"internal", "ajean"`, `"internal/ajean"`} {
		if i := strings.Index(src, ancien); i >= 0 {
			t.Errorf("%s écrit encore dans le paquet d'hier (%s, ligne %d du fichier) : le dossier n'existe plus, l'outil échouerait à écrire sa version épinglée",
				chemin, ancien, 1+strings.Count(src[:i], "\n"))
		}
	}

	// 2. Le dossier qu'il nomme doit exister, avec SES DEUX FICHIERS. Vérifié sur le
	// disque, pas sur ce que dit le commentaire du fichier : le commentaire disait déjà
	// internal/aidros pendant que le code disait internal/ajean.
	dir := filepath.Join("..", "..", "internal", "aidros")
	for _, nom := range []string{"LLAMA_CPP_VERSION", "llama_cpp_assets.json"} {
		p := filepath.Join(dir, nom)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("l'outil écrit dans %s : %v — le filet ne peut pas savoir si l'outil est juste, si la cible est morte", p, err)
		}
	}

	// 3. L'affirmation POSITIVE, la seule qui tienne si l'outil change d'écriture un
	// jour : il doit nommer le paquet neuf. Le 1 et le 3 se recouvrent aujourd'hui, et
	// c'est voulu : le 1 rugit si le nom d'hier revient, le 3 rugit si le nom neuf
	// disparaît sous une autre forme (un chemin relatif, une variable).
	if !strings.Contains(src, `filepath.Join("internal", "aidros")`) {
		t.Errorf("%s ne nomme pas filepath.Join(\"internal\", \"aidros\") : son chemin d'écriture n'est plus celui du paquet", chemin)
	}
}
