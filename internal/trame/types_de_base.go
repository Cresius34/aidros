package trame

import (
	"strings"
	"time"
)

func EnregistrerLesTypesDeBase() {
	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "entree",
		Categorie:   CategorieDeclencheur,
		Intitule:    "Entrée",
		Description: "Le premier message de la passe : ce que l'appelant a donné. Sans ce nœud, la trame attend une entrée que personne ne pose.",
		Entrees:     nil,
		Sorties:     []string{sortieUnique},
		Assurance:   Assure,
	}, jouerEntree)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "transformer",
		Categorie:   CategorieBase,
		Intitule:    "Transformer",
		Description: "Applie un modèle à ce qui arrive, par le moteur qu'Aidros pilote déjà. La voie s'injecte depuis le paquet du moteur : le paquet trame n'appelle rien lui-même.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Assurance:   AnnonceSansExecuteur,
		Avis:        "annoncé, la voie vient du paquet du moteur d'inférence",
		Reglages: []Reglage{
			{Nom: "consigne", Type: reglageTexte, Description: "ce que le modèle doit faire du message"},
			{Nom: "modele", Type: reglageTexte, Description: "modèle demandé, vide = celui du poste"},
			{Nom: "temperature", Type: reglageEntier, Defaut: 0, Description: "dixièmes de degré, 0 = réglage du preset"},
		},
	}, nil)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "texte",
		Categorie:   CategorieBase,
		Intitule:    "Texte",
		Description: "Un message écrit à la main dans la trame. Utile pour poser une consigne fixe en tête d'une boucle.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "valeur", Type: reglageTexte, Obligatoire: true, Description: "le texte du message"},
		},
	}, jouerTexte)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "attendre",
		Categorie:   CategorieBase,
		Intitule:    "Attendre",
		Description: "Coupe une boucle et laisse passer le message. Un cycle sans ce nœud est refusé à la validation : la trame tournerait sans fin.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "secondes", Type: reglageEntier, Defaut: 1, Description: "durée d'attente, plafonnée par l'horloge injectée dans les tests"},
		},
	}, jouerAttendre)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "condition",
		Categorie:   CategorieBase,
		Intitule:    "Condition",
		Description: "Ne laisse passer le message que s'il contient ce qu'on cherche. C'est le tri d'une boîte mail sans écrire de code.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique, "rejetes"},
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "motif", Type: reglageTexte, Obligatoire: true, Description: "ce qui doit apparaître dans le message"},
			{Nom: "insensible_a_la_casse", Type: reglageBooleen, Defaut: true, Description: "ignorer la casse en cherchant"},
		},
	}, jouerCondition)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "sortie",
		Categorie:   CategorieBase,
		Intitule:    "Sortie",
		Description: "Le rendu de la passe : ce que l'appelant reçoit. Le dernier nœud joué rend la sortie, ce nœud le dit explicitement.",
		Entrees:     []string{entreeUnique},
		Sorties:     nil,
		Assurance:   Assure,
	}, jouerSortie)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "publier",
		Categorie:   CategorieBase,
		Intitule:    "Publier",
		Description: "Écrit une ligne au journal de la passe. Nœud à effet : il laisse une trace que la trame relit après coup.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Effet:       true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "etiquette", Type: reglageTexte, Description: "préfixe de la ligne"},
		},
	}, jouerPublier)
}

func jouerEntree(ctx *Contexte, _ map[string]any, recus []Message) ([]Message, *TrameErreur) {
	if ctx != nil && ctx.Entree != nil {
		if lu, ok := ctx.Entree.([]any); ok {
			if len(lu) == 0 {
				return []Message{{Donnees: nil}}, nil
			}
			lu2 := make([]Message, 0, len(lu))
			for i, v := range lu {
				lu2 = append(lu2, Message{Donnees: v, Meta: map[string]any{"rang": i}})
			}
			return lu2, nil
		}
		return []Message{{Donnees: ctx.Entree}}, nil
	}
	if len(recus) > 0 {
		return recus, nil
	}
	return []Message{{Donnees: nil}}, nil
}

func jouerTexte(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	valeur, _ := reglages["valeur"].(string)
	if trim(valeur) == "" {
		return nil, &TrameErreur{
			Code:       codeReglageManquant,
			Message:    "le nœud de texte n'a rien à écrire",
			Attendu:    "un réglage « valeur » non vide",
			Champ:      "reglages.valeur",
			Remediable: true,
		}
	}
	return []Message{{Donnees: valeur}}, nil
}

func attendreNoeud(ctx *Contexte, duree time.Duration) bool {
	if ctx == nil {
		return false
	}
	if ctx.Attendre != nil {
		return ctx.Attendre(duree, ctx.Annulee)
	}
	if ctx.Endort == nil {
		return false
	}
	if ctx.Annulee == nil {
		ctx.Endort(duree)
		return false
	}
	if ctx.Annulee() {
		return true
	}
	fini := make(chan struct{})
	go func() {
		ctx.Endort(duree)
		close(fini)
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-fini:
			return ctx.Annulee()
		case <-ticker.C:
			if ctx.Annulee() {
				return true
			}
		}
	}
}

func jouerAttendre(ctx *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	n := 1
	if v, existe := reglages["secondes"]; existe && v != nil {
		var ok bool
		n, ok = versEntier(v)
		if !ok || n < 0 {
			return nil, &TrameErreur{Code: codeReglageIlleisible, Message: "le délai d'attente doit être un nombre entier de secondes positif ou nul", Recu: toString(v), Attendu: "un entier dans la plage de time.Duration", Champ: "reglages.secondes", Remediable: true}
		}
	}
	duree, ok := DureeEnSecondes(n)
	if !ok {
		return nil, &TrameErreur{Code: codeReglageIlleisible, Message: "le délai d'attente dépasse la durée représentable", Recu: itoa(n), Attendu: "une durée dans la plage de time.Duration", Champ: "reglages.secondes", Remediable: true}
	}
	if ctx != nil && attendreNoeud(ctx, duree) {
		return nil, &TrameErreur{
			Code:       Annulee,
			Message:    "la passe a été annulée",
			Remediable: false,
		}
	}
	if len(recus) == 0 {
		return []Message{{Donnees: nil}}, nil
	}
	return recus, nil
}

func jouerCondition(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	motif := trim(toString(reglages["motif"]))
	if motif == "" {
		return nil, &TrameErreur{
			Code:       codeReglageManquant,
			Message:    "la condition cherche quoi ?",
			Attendu:    "un réglage « motif » non vide",
			Champ:      "reglages.motif",
			Remediable: true,
		}
	}
	sansCasse, _ := versBooleen(reglages["insensible_a_la_casse"])

	var retenus []Message
	for _, m := range recus {
		texte := toString(m.Donnees)
		a, b := texte, motif
		if sansCasse {
			a, b = strings.ToLower(a), strings.ToLower(b)
		}
		if strings.Contains(a, b) {
			retenus = append(retenus, m)
			continue
		}
		m.Sortie = "rejetes"
		retenus = append(retenus, m)
	}
	return retenus, nil
}

func jouerSortie(_ *Contexte, _ map[string]any, recus []Message) ([]Message, *TrameErreur) {
	return recus, nil
}

func jouerPublier(ctx *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	etiquette := trim(toString(reglages["etiquette"]))
	for _, m := range recus {
		ligne := toString(m.Donnees)
		if etiquette != "" {
			ligne = etiquette + " : " + ligne
		}
		if ctx != nil && ctx.Journalise != nil {
			ctx.Journalise(ligne)
		}
	}
	return recus, nil
}

func TisserUneTrameDeTest(typeNoeud, id string, reglages map[string]any, entree any, opts *Options) *Execution {
	t := &Trame{
		SchemaVersion: SchemaVersion,
		ID:            "test-" + id,
		Nom:           "trame de test " + id,
		Declencheur:   Declencheur{Type: "manuel"},
		Noeuds:        []Noeud{{ID: id, Type: typeNoeud, Reglages: reglages}},
	}
	return Tisser(t, entree, opts)
}
