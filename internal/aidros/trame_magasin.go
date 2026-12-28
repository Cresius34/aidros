package aidros

import (
	"sort"
	"strings"

	"github.com/cresius34/aidros/internal/trame"
)

const (
	bkTrames        = "trames"
	bkTramePasses   = "trame_passes"
	bkTrameEmpreint = "trame_empreintes"
	bkTrameReglages = "trame_reglages"
)

const (
	cleTrame        = "trame"
	clePasse        = "passe"
	cleSecret       = "secret"
	cleEmpreinteTra = "empreinte"
)

const (
	codeTrameRefusee      = "trame_refusee"
	codeTrameSansCle      = "trame_sans_cle"
	codeTrameIllisible    = "trame_illisible"
	codePasseSansCle      = "passe_sans_cle"
	codeTrameReglageRefus = "reglage_refuse"
)

func cleDeLaTrame(trameID string) string {
	return cleTrame + cleSeparateur + trameID
}

func cleDeLaPasse(passeID string) string {
	return clePasse + cleSeparateur + passeID
}

func cleDeLEmpreinteDeLaTrame(empreinte string) string {
	return cleEmpreinteTra + cleSeparateur + empreinte
}

func cleDuSecret(nom string) string {
	return cleSecret + cleSeparateur + nom
}

func ecrireLaTrame(t *trame.Trame) *ClusterErreur {
	if t == nil || strings.TrimSpace(t.ID) == "" {
		return &ClusterErreur{Code: codeTrameSansCle, Message: "le magasin refuse une trame sans identifiant : elle n'aurait pas de clé", Champ: "id", Remediable: false}
	}
	if e := t.ValiderTrame(); e != nil {
		return &ClusterErreur{Code: codeTrameRefusee, Message: "la trame ne peut pas tourner telle quelle : " + e.Message + " (nœud " + e.NoeudID + ")", Recu: e.Recu, Attendu: e.Attendu, Champ: e.Champ, Remediable: e.Remediable}
	}
	if t.SchemaVersion == 0 {
		t.SchemaVersion = trame.SchemaVersion
	}
	if t.Version <= 0 {
		t.Version = 1
	}
	if t.CreeLe == "" {
		t.CreeLe = heureDuJob()
	}
	if ex, ok := trameDuMagasin(t.ID); ok && ex.Version > 0 && t.Version <= ex.Version {
		t.Version = ex.Version + 1
	}
	t.MisAJourLe = heureDuJob()
	if err := putJSON(bkTrames, cleDeLaTrame(t.ID), t); err != nil {
		return &ClusterErreur{Code: codeTrameIllisible, Message: "le magasin des trames n'a pas accepté l'écriture", Recu: t.ID, Attendu: "aucune erreur du magasin", Champ: "id", Remediable: true}
	}
	return nil
}

func trameDuMagasin(trameID string) (*trame.Trame, bool) {
	var t trame.Trame
	if strings.TrimSpace(trameID) == "" {
		return nil, false
	}
	if !getJSON(bkTrames, cleDeLaTrame(trameID), &t) {
		return nil, false
	}
	return &t, true
}

func listeDesTrames() []*trame.Trame {
	var lu []*trame.Trame
	for _, cle := range allKeys(bkTrames) {
		var t trame.Trame
		if !getJSON(bkTrames, cle, &t) || strings.TrimSpace(t.ID) == "" {
			continue
		}
		copie := t
		lu = append(lu, &copie)
	}
	sort.SliceStable(lu, func(i, j int) bool {
		if lu[i].Nom != lu[j].Nom {
			return lu[i].Nom < lu[j].Nom
		}
		return lu[i].ID < lu[j].ID
	})
	return lu
}

func ecrireLaPasse(x *trame.Execution) *ClusterErreur {
	if x == nil || strings.TrimSpace(x.ID) == "" {
		return &ClusterErreur{Code: codePasseSansCle, Message: "le magasin refuse une passe sans identifiant", Champ: "id", Remediable: false}
	}
	if x.SchemaVersion == 0 {
		x.SchemaVersion = trame.SchemaVersion
	}
	if err := putJSON(bkTramePasses, cleDeLaPasse(x.ID), x); err != nil {
		return &ClusterErreur{Code: codeTrameIllisible, Message: "le magasin des passes n'a pas accepté l'écriture", Recu: x.ID, Attendu: "aucune erreur du magasin", Champ: "id", Remediable: true}
	}
	return nil
}

func passesDeLaTrame(trameID string) []*trame.Execution {
	var lu []*trame.Execution
	for _, cle := range allKeys(bkTramePasses) {
		var x trame.Execution
		if !getJSON(bkTramePasses, cle, &x) {
			continue
		}
		if strings.TrimSpace(trameID) != "" && x.TrameID != trameID {
			continue
		}
		copie := x
		lu = append(lu, &copie)
	}
	sort.SliceStable(lu, func(i, j int) bool {
		if lu[i].DebutLe != lu[j].DebutLe {
			return lu[i].DebutLe > lu[j].DebutLe
		}
		return lu[i].ID > lu[j].ID
	})
	return lu
}

func trameParEmpreinte(empreinte string) (string, bool) {
	if strings.TrimSpace(empreinte) == "" {
		return "", false
	}
	var id string
	if !getJSON(bkTrameEmpreint, cleDeLEmpreinteDeLaTrame(empreinte), &id) || id == "" {
		return "", false
	}
	return id, true
}

func attacherLEmpreinteDeLaTrame(empreinte, trameID string) *ClusterErreur {
	if strings.TrimSpace(empreinte) == "" || strings.TrimSpace(trameID) == "" {
		return &ClusterErreur{Code: codeTrameReglageRefus, Message: "une empreinte sans trame ne rattache rien", Champ: "empreinte", Remediable: false}
	}
	if err := putJSON(bkTrameEmpreint, cleDeLEmpreinteDeLaTrame(empreinte), trameID); err != nil {
		return &ClusterErreur{Code: codeTrameIllisible, Message: "le registre d'empreintes n'a pas accepté l'écriture", Recu: empreinte, Champ: "empreinte", Remediable: true}
	}
	return nil
}

func reglagesDeLaTrame() map[string]string {
	lu := map[string]string{}
	for _, cle := range allKeys(bkTrameReglages) {
		nom := strings.TrimPrefix(cle, cleSecret+cleSeparateur)
		if nom == "" || nom == cle {
			continue
		}
		var valeur string
		if !getJSON(bkTrameReglages, cle, &valeur) {
			continue
		}
		lu[nom] = valeur
	}
	return lu
}

func nomDesReglages() []string {
	lu := make([]string, 0, 4)
	for _, cle := range allKeys(bkTrameReglages) {
		nom := strings.TrimPrefix(cle, cleSecret+cleSeparateur)
		if nom == "" || nom == cle {
			continue
		}
		lu = append(lu, nom)
	}
	sort.Strings(lu)
	return lu
}

func poserLeReglage(nom, valeur string) *ClusterErreur {
	nom = strings.TrimSpace(nom)
	if nom == "" {
		return &ClusterErreur{Code: codeTrameReglageRefus, Message: "un secret sans nom ne se retrouve jamais", Champ: "nom", Remediable: true}
	}
	if valeur == "" {
		if err := putJSON(bkTrameReglages, cleDuSecret(nom), ""); err != nil {
			return &ClusterErreur{Code: codeTrameIllisible, Message: "le magasin n'a pas effacé le secret", Recu: nom, Champ: "nom", Remediable: true}
		}
		return nil
	}
	if err := putJSON(bkTrameReglages, cleDuSecret(nom), valeur); err != nil {
		return &ClusterErreur{Code: codeTrameIllisible, Message: "le magasin n'a pas accepté le secret", Recu: nom, Champ: "nom", Remediable: true}
	}
	return nil
}

func tisserLaTrameDuMagasin(t *trame.Trame, entree any) *trame.Execution {
	opts := &trame.Options{Secrets: reglagesDeLaTrame()}
	empreinte, err := trame.EmpreinteDeLaDemande(t, entree)
	if err != nil {
		return trame.Tisser(t, entree, opts)
	}
	if deja, ok := trameParEmpreinte(empreinte); ok {
		if passees := passesDeLaTrame(deja); len(passees) > 0 {
			if passees[0].Empreinte == empreinte {
				return passees[0]
			}
		}
	}

	x := trame.Tisser(t, entree, opts)
	if x.Etat != trame.Echouee {
		_ = attacherLEmpreinteDeLaTrame(empreinte, t.ID)
	}
	return x
}
