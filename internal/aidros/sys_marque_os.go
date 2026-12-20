package aidros

import "fmt"

func libellesTray() (titre, infobulle, ouvrir, quitter, avisQuitter string) {
	nom := uiBadgeLabel
	if nom == "" {
		nom = "Aidros"
	}
	return nom, nom,
		"Ouvrir " + nom,
		"Quitter " + nom,
		fmt.Sprintf("Arrêter %s et décharger le modèle", nom)
}
