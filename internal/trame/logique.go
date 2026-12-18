package trame

import (
	"sort"
	"strings"
)

// Les nœuds de logique sont les équivalents des nœuds de tri, filtre, compte et
// rassemblement de n8n (Sort, Filter, RemoveDuplicates, Limit, Summarize,
// Aggregate, Merge, Split Out Items). Ils tissent sans sortir du poste : ni
// réseau, ni moteur, ni disque.
//
// Ils sont VoirLaListe pour la plupart : trier, dénombrer, regrouper ne se peut pas
// message par message. Un nœud qui ne voit qu'un message ne peut pas savoir qu'il
// écarte le dernier.
//
// EnregistrerLesTypesDeLaLogique se appelle à l'assemblage, jamais dans une
// fonction de rendu.

// EnregistrerLesTypesDeLaLogique déclare les huit nœuds de logique et leurs voies.
func EnregistrerLesTypesDeLaLogique() {
	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "trier",
		Categorie:   CategorieLogique,
		Intitule:    "Trier les messages",
		Description: "Range les messages qui arrivent, par un champ, par leur longueur, ou par leur texte. Un tri ne se peut pas message par message : il voit la liste entière.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "champ", Type: reglageTexte, Description: "nom du champ qui sert de clé, vide = le message entier"},
			{Nom: "croissant", Type: reglageBooleen, Defaut: true, Description: "du plus petit au plus grand"},
			{Nom: "par_longueur", Type: reglageBooleen, Defaut: false, Description: "ranger par nombre de caractères plutôt que par le texte"},
			{Nom: "limite", Type: reglageEntier, Defaut: 0, Description: "s'arrêter après ce nombre de messages, 0 = les rendre tous"},
		},
	}, jouerTrier)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "filtrer",
		Categorie:   CategorieLogique,
		Intitule:    "Filtrer et dédupliquer",
		Description: "Écarte les doublons et borne le nombre de messages. L'écarté sort par le port « rejetes », il ne disparaît pas : une trame peut le compter.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique, "rejetes"},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "par_champ", Type: reglageTexte, Description: "clé de doublon : ce champ égal fait doublon, vide = le message entier"},
			{Nom: "conserver", Type: reglageListe, Defaut: "tous", Description: "tous, premiers, derniers, un_seul"},
			{Nom: "limite", Type: reglageEntier, Defaut: 0, Description: "nombre maximum de messages rendus, 0 = sans plafond"},
			{Nom: "sans_casse", Type: reglageBooleen, Defaut: true, Description: "ignorer la casse en comparant les clés"},
		},
	}, jouerFiltrer)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "compter",
		Categorie:   CategorieLogique,
		Intitule:    "Compter et résumer",
		Description: "Dénombre les messages, tous ensemble ou groupés par un champ. Rend un message par groupe : le nombre, le premier et le dernier texte vus.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "par_champ", Type: reglageTexte, Description: "champ de regroupement, vide = un seul groupe pour toute la liste"},
			{Nom: "nommer_par", Type: reglageTexte, Description: "valeur de ce champ rendue dans le résumé, vide = le champ lui-même"},
		},
	}, jouerCompter)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "recueillir",
		Categorie:   CategorieLogique,
		Intitule:    "Rassembler en un message",
		Description: "Met les messages arriv dans un seul message : une liste, un texte joint, ou leur nombre. C'est la sortie d'une boucle qu'on veut rendre en une fois.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "forme", Type: reglageListe, Defaut: "une_liste", Description: "une_liste, un_texte, un_compte"},
			{Nom: "separateur", Type: reglageTexte, Defaut: "\n", Description: "entre deux textes, pour la forme un_texte"},
		},
	}, jouerRecueillir)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "separer",
		Categorie:   CategorieLogique,
		Intitule:    "Séparer une liste",
		Description: "Rend un message par élément de la liste que porte le message. C'est là qu'une réponse de modèle en JSON devient une boucle.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "champ", Type: reglageTexte, Description: "nom du champ tenant la liste, vide = le message est la liste"},
			{Nom: "separes_par", Type: reglageTexte, Description: "couper un texte par ce séparateur, vide = ne pas couper"},
		},
	}, jouerSeparer)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "ecrire_champ",
		Categorie:   CategorieLogique,
		Intitule:    "Écrire un champ",
		Description: "Pose ou remplace un champ dans chaque message, en gardant les autres. Un message qui n'était pas une liste le devient.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique},
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "champ", Type: reglageTexte, Obligatoire: true, Description: "le nom du champ"},
			{Nom: "valeur", Type: reglageTexte, Description: "la valeur posée, vide = le texte du message"},
		},
	}, jouerEcrireChamp)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "limiter",
		Categorie:   CategorieLogique,
		Intitule:    "Limiter la file",
		Description: "Rend au plus ce nombre de messages, les autres sortent par le port « rejetes ». C'est le garde-fou d'une trame qui lit une boîte mail pleine.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique, "rejetes"},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "au_plus", Type: reglageEntier, Defaut: 10, Description: "nombre de messages rendus"},
		},
	}, jouerLimiter)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:        "attendre_jusqu_a",
		Categorie:   CategorieLogique,
		Intitule:    "Attendre un nombre de messages",
		Description: "Ne rend la liste que quand elle est assez longue, sinon rend rien. C'est la porte d'une trame qui attend le lot complet.",
		Entrees:     []string{entreeUnique},
		Sorties:     []string{sortieUnique, "rejetes"},
		VoirLaListe: true,
		Assurance:   Assure,
		Reglages: []Reglage{
			{Nom: "au_moins", Type: reglageEntier, Defaut: 1, Description: "nombre minimal de messages pour rendre"},
		},
	}, jouerAttendreJusquA)
}

// trier rend les messages rangés ; la clé de tri est le texte du message, un de
// ses champs, ou la longueur de ce texte.
func jouerTrier(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	champ := trim(toString(reglages["champ"]))
	croissant, _ := versBooleen(reglages["croissant"])
	parLongueur, _ := versBooleen(reglages["par_longueur"])

	lu := make([]Message, len(recus))
	copy(lu, recus)

	cle := func(m Message) string {
		v := any(m.Donnees)
		if champ != "" {
			if trouve, ok := champDe(v, champ); ok {
				v = trouve
			} else {
				v = nil
			}
		}
		texte := toString(v)
		if parLongueur {
			return itoa(len([]rune(texte))) + "\x00" + texte
		}
		return texte
	}

	// Le rang d'arrivée départage deux clés pareilles : deux trames pareilles se
	// trient pareillement, un tri instable rendrait un ordre tiré.
	rang := make(map[string]int, len(lu))
	for i := range lu {
		rang[lu[i].Sortie+itoa(i)] = i
	}
	sort.SliceStable(lu, func(i, j int) bool {
		a, b := cle(lu[i]), cle(lu[j])
		if a == b {
			return i < j
		}
		if croissant {
			return a < b
		}
		return a > b
	})

	if n, ok := versEntier(reglages["limite"]); ok && n > 0 && n < len(lu) {
		lu = lu[:n]
	}
	return lu, nil
}

// jouerFiltrer écarte les doublons et borne le nombre de messages. L'écarté sort
// par « rejetes » : il reste lisible par la trame, il ne s'évapore pas.
func jouerFiltrer(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	champ := trim(toString(reglages["par_champ"]))
	conserver := strings.ToLower(trim(toString(reglages["conserver"])))
	if conserver == "" {
		conserver = "tous"
	}
	sansCasse, _ := versBooleen(reglages["sans_casse"])

	if !contient([]string{"tous", "premiers", "derniers", "un_seul"}, conserver) {
		return nil, &TrameErreur{
			Code:       codeReglageIlleisible,
			Message:    "que faut-il garder des doublons ?",
			Recu:       conserver,
			Attendu:    "tous, premiers, derniers ou un_seul",
			Champ:      "reglages.conserver",
			NoeudID:    "",
			Remediable: true,
		}
	}

	cle := func(m Message) string {
		v := any(m.Donnees)
		if champ != "" {
			if trouve, ok := champDe(v, champ); ok {
				v = trouve
			} else {
				v = nil
			}
		}
		texte := toString(v)
		if sansCasse {
			texte = strings.ToLower(texte)
		}
		return texte
	}

	var retenus, ecartes []Message
	verr := map[string]int{}
	for _, m := range recus {
		k := cle(m)
		verr[k]++
		switch {
		case verr[k] == 1, conserver == "tous":
			retenus = append(retenus, m)
		case conserver == "derniers":
			// Le dernier arrivé gagne : le retenu précédent repart dans les écartés,
			// et il part par le port des écartés. Le pousser sans son port le ferait
			// arriver à la branche principale, où la trame le lirait comme gardé.
			for i := len(retenus) - 1; i >= 0; i-- {
				if cle(retenus[i]) == k {
					evince := retenus[i]
					evince.Sortie = "rejetes"
					ecartes = append(ecartes, evince)
					retenus = append(retenus[:i], retenus[i+1:]...)
					break
				}
			}
			retenus = append(retenus, m)
		default:
			e := m
			e.Sortie = "rejetes"
			ecartes = append(ecartes, e)
		}
	}

	// Une limite à zéro est le défaut : elle ne borne rien. La lire comme « garder
	// zéro message » enverrait toute la file par le port des écartés.
	if n, ok := versEntier(reglages["limite"]); ok && n > 0 && n < len(retenus) {
		for _, m := range retenus[n:] {
			m.Sortie = "rejetes"
			ecartes = append(ecartes, m)
		}
		retenus = retenus[:n]
	}
	return append(retenus, ecartes...), nil
}

// jouerCompter dénombre les messages, tous ensemble ou groupés par un champ.
func jouerCompter(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	champ := trim(toString(reglages["par_champ"]))
	nommer := trim(toString(reglages["nommer_par"]))

	type groupe struct {
		nombre  int
		premier string
		dernier string
	}
	ordres := make([]string, 0, 4)
	parGroupe := map[string]*groupe{}

	for _, m := range recus {
		cle := "tous"
		if champ != "" {
			cle = ""
			if trouve, ok := champDe(m.Donnees, champ); ok {
				cle = toString(trouve)
			}
		}
		g, deja := parGroupe[cle]
		if !deja {
			g = &groupe{}
			parGroupe[cle] = g
			ordres = append(ordres, cle)
		}
		g.nombre++
		texte := toString(m.Donnees)
		if g.premier == "" {
			g.premier = texte
		}
		g.dernier = texte
	}

	lu := make([]Message, 0, len(ordres))
	for _, cle := range ordres {
		g := parGroupe[cle]
		lu = append(lu, Message{Donnees: map[string]any{
			"groupe":  cle,
			"nombre":  g.nombre,
			"premier": g.premier,
			"dernier": g.dernier,
		}})
	}
	if nommer != "" && len(lu) > 0 {
		// nommer_par ne change pas le compte, il ne fait que le rendre lisible sous
		// un nom que la trame a choisi.
		for i := range lu {
			if objet, ok := lu[i].Donnees.(map[string]any); ok {
				objet[nommer] = objet["groupe"]
			}
		}
	}
	return lu, nil
}

func jouerRecueillir(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	forme := strings.ToLower(trim(toString(reglages["forme"])))
	if forme == "" {
		forme = "une_liste"
	}
	if !contient([]string{"une_liste", "un_texte", "un_compte"}, forme) {
		return nil, &TrameErreur{
			Code:       codeReglageIlleisible,
			Message:    "sous quelle forme rendre la liste ?",
			Recu:       forme,
			Attendu:    "une_liste, un_texte ou un_compte",
			Champ:      "reglages.forme",
			Remediable: true,
		}
	}
	separateur, _ := reglages["separateur"].(string)

	switch forme {
	case "un_compte":
		return []Message{{Donnees: len(recus)}}, nil
	case "un_texte":
		textes := make([]string, 0, len(recus))
		for _, m := range recus {
			textes = append(textes, toString(m.Donnees))
		}
		return []Message{{Donnees: strings.Join(textes, separateur)}}, nil
	default:
		lu := make([]any, 0, len(recus))
		for _, m := range recus {
			lu = append(lu, m.Donnees)
		}
		return []Message{{Donnees: lu}}, nil
	}
}

// jouerSeparer rend un message par élément de la liste que porte le message. Il
// n'est pas VoirLaListe : chaque message d'entrée produit plusieurs sorties.
func jouerSeparer(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	champ := trim(toString(reglages["champ"]))
	sep, _ := reglages["separes_par"].(string)

	var lu []Message
	for _, m := range recus {
		var elements []any
		uneListe := false

		if sep != "" {
			parts := strings.Split(toString(m.Donnees), sep)
			elements = make([]any, 0, len(parts))
			for _, p := range parts {
				if trim(p) == "" {
					continue
				}
				elements = append(elements, p)
			}
			uneListe = true
		} else if liste, ok := versListe(m.Donnees); ok {
			elements, uneListe = liste, true
		} else if champ != "" {
			if trouve, ok := champDe(m.Donnees, champ); ok {
				if liste, ok := versListe(trouve); ok {
					elements, uneListe = liste, true
				}
			}
		}

		if !uneListe {
			lu = append(lu, m)
			continue
		}
		for i, e := range elements {
			nouveau := Message{Donnees: e, Meta: map[string]any{"rang": i, "sur": len(elements)}}
			lu = append(lu, nouveau)
		}
	}
	return lu, nil
}

func jouerEcrireChamp(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	champ := trim(toString(reglages["champ"]))
	if champ == "" {
		return nil, &TrameErreur{
			Code:       codeReglageManquant,
			Message:    "quel champ faut-il écrire ?",
			Attendu:    "un réglage « champ » non vide",
			Champ:      "reglages.champ",
			Remediable: true,
		}
	}
	valeur, _ := reglages["valeur"].(string)

	lu := make([]Message, 0, len(recus))
	for _, m := range recus {
		objet, ok := m.Donnees.(map[string]any)
		if !ok {
			objet = map[string]any{"valeur": m.Donnees}
		}
		objet[champ] = valeur
		lu = append(lu, Message{Donnees: objet, Meta: m.Meta})
	}
	return lu, nil
}

func jouerLimiter(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	n, ok := versEntier(reglages["au_plus"])
	if !ok || n < 0 {
		n = 10
	}
	if n >= len(recus) {
		return recus, nil
	}
	lu := make([]Message, 0, len(recus))
	lu = append(lu, recus[:n]...)
	for _, m := range recus[n:] {
		m.Sortie = "rejetes"
		lu = append(lu, m)
	}
	return lu, nil
}

func jouerAttendreJusquA(_ *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
	n, ok := versEntier(reglages["au_moins"])
	if !ok || n < 1 {
		n = 1
	}
	if len(recus) < n {
		lu := make([]Message, 0, len(recus))
		for _, m := range recus {
			m.Sortie = "rejetes"
			lu = append(lu, m)
		}
		return lu, nil
	}
	return recus, nil
}

// champDe lit un champ dans un message. Les deux formes de carte sont lues : le
// JSON d'une passe relue du magasin rend map[any]any, pas map[string]any.
func champDe(v any, nom string) (any, bool) {
	if objet, ok := v.(map[string]any); ok {
		trouve, existe := objet[nom]
		return trouve, existe
	}
	if objet, ok := v.(map[any]any); ok {
		trouve, existe := objet[nom]
		return trouve, existe
	}
	if liste, ok := v.([]any); ok {
		n, ok := versEntier(nom)
		if ok && n >= 0 && n < len(liste) {
			return liste[n], true
		}
	}
	return nil, false
}

// versListe admet les deux formes d'une liste lue : celle d'en mémoire et celle
// que le JSON rend après un aller-retour dans le magasin.
func versListe(v any) ([]any, bool) {
	if liste, ok := v.([]any); ok {
		return liste, true
	}
	if objet, ok := v.(map[string]any); ok {
		if trouve, existe := objet["liste"]; existe {
			return versListe(trouve)
		}
	}
	return nil, false
}
