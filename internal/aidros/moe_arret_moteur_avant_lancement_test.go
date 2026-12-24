package aidros

import (
	"strings"
	"testing"
)

// La demande de Julien du 21/12 : « la bascule est commandee a postériori, il faudrait
// que ça soit avant le lancement de la commande ». SwitchToPreset etait en fin de flux,
// apres le telechargement et les 47 GiB. Le filet ne compte pas les appels, il les ORDONNE.

func TestLeMoteurEnPlaceSarreteAvantLeLancement(t *testing.T) {
	goSrc, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	corps := corpsFonction(t, goSrc, "func moeStrataInstall(")

	arret := strings.Index(corps, `serviceAction("stop")`)
	lancement := strings.Index(corps, "runStrataInstallStep(")
	bascule := strings.Index(corps, "SwitchToPreset(")

	if arret < 0 {
		t.Fatal("aucun serviceAction(\"stop\") dans moeStrataInstall : le moteur en place tient sa mémoire pendant le téléchargement et le chargement du nouveau")
	}
	if lancement < 0 {
		t.Fatal("aucun runStrataInstallStep dans moeStrataInstall : la commande n'est plus lancée depuis cette fonction, le filet ne juge plus rien")
	}
	if bascule < 0 {
		t.Fatal("aucun SwitchToPreset dans moeStrataInstall : la bascule a disparu du flux")
	}
	if arret > lancement {
		t.Errorf("serviceAction(\"stop\") à la position %d, runStrataInstallStep à %d : le moteur est arrêté après le lancement, la bascule reste commandée à postériori",
			arret, lancement)
	}
	if arret > bascule {
		t.Errorf("serviceAction(\"stop\") à la position %d, SwitchToPreset à %d : l'arrêt est après la bascule", arret, bascule)
	}

	if n := strings.Count(corps, `serviceAction("start")`); n != 1 {
		t.Errorf("serviceAction(\"start\") %d fois, 1 attendue : le moteur arrêté ne sera pas relancé si l'installation échoue entre les deux", n)
	}
	succes := strings.Count(corps, "lcDone(")
	marque := strings.Count(corps, "installe = true")
	if succes < 1 {
		t.Fatal("aucun lcDone dans moeStrataInstall : le filet ne juge plus aucune sortie")
	}
	if marque != succes-1 {
		t.Errorf("« installe = true » %d fois pour %d sorties lcDone : une sortie de succès sans marque relancerait le moteur d'avant par-dessus le modèle déjà chargé, et une marque de trop relance sans rien installé", marque, succes)
	}
	sansMarque := 0
	for _, avant := range sortiesAvantAppel(corps, "lcDone(") {
		if strings.Contains(avant, "installe = true") {
			continue
		}
		sansMarque++
		if !strings.Contains(avant, "est deja pose") {
			t.Errorf("une sortie lcDone sans « installe = true » ne nomme pas le moteur déjà posé : %q — cette sortie relancerait le moteur en place sans rien avoir posé", avant)
		}
	}
	if sansMarque != 1 {
		t.Errorf("%d sorties lcDone sans marque, 1 attendue : le moteur déjà posé est la seule sortie qui ne doive pas relancer le moteur en place", sansMarque)
	}
}

// sortiesAvantAppel rend, pour chaque appel de nom dans corps, le texte qui le précède
// immédiatement. Une marque posée trois sorties plus haut ne marque pas la sortie du bas.
func sortiesAvantAppel(corps, nom string) []string {
	const fenetre = 200
	var avant []string
	for i := 0; ; {
		k := strings.Index(corps[i:], nom)
		if k < 0 {
			return avant
		}
		k += i
		debut := k - fenetre
		if debut < 0 {
			debut = 0
		}
		avant = append(avant, corps[debut:k])
		i = k + len(nom)
	}
}
