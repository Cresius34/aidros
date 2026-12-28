package trame

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func Tisser(t *Trame, entree any, opts *Options) *Execution {
	if opts == nil {
		opts = &Options{}
	}
	opts.reglerDefaut()
	maintenant := opts.Horloge()
	identifiant, err := identifiantDeLaTrame("x", maintenant)

	x := &Execution{
		SchemaVersion: SchemaVersion,
		ID:            identifiant,
		Etat:          EnPreparation,
		BudgetEtapes:  opts.BudgetEtapes,
		DebutLe:       maintenant.UTC().Format(time.RFC3339),
	}
	if err != nil {
		x.Etat = Echouee
		x.Erreur = &TrameErreur{Code: codeIdentifiantIlleisible, Message: "la passe ne peut pas porter un identifiant sans source aléatoire", Recu: err.Error(), Champ: "id", Remediable: true}
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}

	if t == nil {
		x.Etat = Echouee
		x.Erreur = t.ValiderTrame()
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}
	x.TrameID = t.ID
	empreinte, err := EmpreinteDeLaDemande(t, entree)
	if err != nil {
		x.Etat = Echouee
		x.Erreur = &TrameErreur{Code: codeEmpreinteIlleisible, Message: "la demande ne peut pas être hachée sans représentation ambiguë", Recu: err.Error(), Champ: "entree", Remediable: true}
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}
	x.Empreinte = empreinte

	if e := t.ValiderTrame(); e != nil {
		x.Etat = Echouee
		x.Erreur = e
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}

	if opts.DejaVue != nil && opts.DejaVue(x.Empreinte) {
		x.Etat = DejaConnue
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}

	ordre, e := ordreDeTissage(t)
	if e != nil {
		x.Etat = Echouee
		x.Erreur = e
		x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		return x
	}

	if t.BudgetEtapes > 0 && t.BudgetEtapes < opts.BudgetEtapes {
		x.BudgetEtapes = t.BudgetEtapes
	}

	x.Etat = EnCours
	file := map[string][]Message{"": {{Donnees: entree}}}
	var renduFinal any
	jouees := 0

	for _, id := range ordre {
		n := noeudDeLaTrame(t, id)

		if n.Desactive {
			traversent := file[id]
			etape := Etape{
				NoeudID:        n.ID,
				Type:           n.Type,
				Etat:           Desactivee,
				MessagesRecus:  len(traversent),
				MessagesRendus: len(traversent),
				Motif:          "le nœud est désactivé, rien ne le joue",
			}
			etape.DebutLe = opts.Horloge().UTC().Format(time.RFC3339)
			etape.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
			etape.DureeMS = dureeMS(etape.DebutLe, etape.FinLe)
			rendus := rendreLesTraversants(traversent)
			etape.Rendu = renduDesEtapes(rendus)
			x.Etapes = append(x.Etapes, etape)
			if opts.Journalise != nil {
				opts.Journalise(fmt.Sprintf("%s désactivé, %d message(s) traversent", n.ID, len(rendus)))
			}
			x.Journal = append(x.Journal, fmt.Sprintf("%s désactivé, %d message(s) traversent", n.ID, len(rendus)))
			distribuer(t, file, id, rendus)
			renduFinal = rendreLaSortie(rendus)
			continue
		}

		tp, _ := typeDuRegistre(n.Type)
		voie, executable := voieDuType(n.Type)
		fondus := reglagesFondus(tp, n)

		etape := Etape{
			NoeudID:     n.ID,
			Type:        n.Type,
			Etat:        Achevee,
			ReglagesVus: masquerLesReglages(tp, fondus),
		}

		if !executable {
			etape.Etat = Echouee
			etape.Motif = "le type « " + n.Type + " » est au registre sans voie : rien ne l'exécute sur ce poste"
			x.Etapes = append(x.Etapes, etape)
			x.Etat = Echouee
			x.Erreur = &TrameErreur{
				Code:       codeAucunExecuteur,
				Message:    "ce nœud est annoncé mais personne ne le joue ici",
				Recu:       n.Type,
				Attendu:    "une voie enregistrée",
				Champ:      "noeuds.type",
				NoeudID:    n.ID,
				Remediable: true,
			}
			x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
			return x
		}

		recus := file[id]
		if len(recus) == 0 {
			recus = []Message{{Donnees: nil}}
		}

		etape.DebutLe = opts.Horloge().UTC().Format(time.RFC3339)
		var rendus []Message
		var erreurNoeud *TrameErreur

		arreter := func(motif, etat string) {
			etape.Etat = etat
			etape.Motif = motif
			etape.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
			x.Etapes = append(x.Etapes, etape)
			x.Etat = etat
			x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		}

		if tp.VoirLaListe {
			if jouees >= x.BudgetEtapes {
				etape.MessagesRecus = len(recus)
				arreter(fmt.Sprintf("budget de %d étapes atteint avant la fin du nœud", x.BudgetEtapes), BudgetEpuise)
				return x
			}
			if opts.Annulee != nil && opts.Annulee() {
				etape.MessagesRecus = len(recus)
				arreter("la passe a été annulée", Annulee)
				return x
			}
			rendus, erreurNoeud = voie(ctxDe(opts, entree), fondus, recus)
			jouees++
			if opts.Annulee != nil && opts.Annulee() {
				etape.MessagesRecus = len(recus)
				etape.MessagesRendus = len(rendus)
				arreter("la passe a été annulée", Annulee)
				return x
			}
		} else {
			for _, msg := range recus {
				if jouees >= x.BudgetEtapes {
					etape.MessagesRecus = len(recus)
					etape.MessagesRendus = len(rendus)
					arreter(fmt.Sprintf("budget de %d étapes atteint avant la fin du nœud", x.BudgetEtapes), BudgetEpuise)
					return x
				}
				if opts.Annulee != nil && opts.Annulee() {
					etape.MessagesRecus = len(recus)
					etape.MessagesRendus = len(rendus)
					arreter("la passe a été annulée", Annulee)
					return x
				}

				un, e := voie(ctxDe(opts, entree), fondus, []Message{msg})
				jouees++
				if opts.Annulee != nil && opts.Annulee() {
					etape.MessagesRecus = len(recus)
					etape.MessagesRendus = len(rendus)
					arreter("la passe a été annulée", Annulee)
					return x
				}
				if e != nil {
					erreurNoeud = e
					break
				}
				rendus = append(rendus, un...)
			}
		}

		etape.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		etape.DureeMS = dureeMS(etape.DebutLe, etape.FinLe)
		etape.MessagesRecus = len(recus)
		etape.MessagesRendus = len(rendus)
		etape.Rendu = renduDesEtapes(rendus)

		if erreurNoeud != nil {
			etape.Etat = Echouee
			etape.Motif = erreurNoeud.Message
			if erreurNoeud.Code == Annulee {
				etape.Etat = Annulee
				x.Etapes = append(x.Etapes, etape)
				x.Etat = Annulee
				x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
				return x
			}
			x.Etapes = append(x.Etapes, etape)
			x.Etat = Echouee
			x.Erreur = erreurNoeud
			x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
			return x
		}

		x.Etapes = append(x.Etapes, etape)
		if opts.Journalise != nil {
			opts.Journalise(fmt.Sprintf("%s rendu %d message(s)", n.ID, len(rendus)))
		}
		x.Journal = append(x.Journal, fmt.Sprintf("%s rendu %d message(s)", n.ID, len(rendus)))

		distribuer(t, file, id, rendus)
		renduFinal = rendreLaSortie(rendus)
	}

	x.Resultat = renduFinal
	x.Etat = Achevee
	x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
	return x
}

func ctxDe(opts *Options, entree any) *Contexte {
	return &Contexte{
		Entree:     entree,
		Secrets:    opts.Secrets,
		Horloge:    opts.Horloge,
		Endort:     opts.Endort,
		Attendre:   opts.Attendre,
		Annulee:    opts.Annulee,
		Journalise: opts.Journalise,
	}
}

func renduDesEtapes(rendus []Message) any {
	if len(rendus) == 0 {
		return nil
	}
	if len(rendus) == 1 && trim(rendus[0].Sortie) == "" && len(rendus[0].Meta) == 0 {
		return rendus[0].Donnees
	}
	lu := make([]any, 0, len(rendus))
	for _, m := range rendus {
		porteUnPort := trim(m.Sortie) != "" || len(m.Meta) > 0
		if !porteUnPort {
			lu = append(lu, m.Donnees)
			continue
		}
		vu := map[string]any{"donnees": m.Donnees, "sortie": sortieDuMessage(m)}
		if len(m.Meta) > 0 {
			vu["rang"] = m.Meta["rang"]
			vu["sur"] = m.Meta["sur"]
		}
		lu = append(lu, vu)
	}
	return lu
}

func distribuer(t *Trame, file map[string][]Message, id string, rendus []Message) {
	for i := range t.Liens {
		l := &t.Liens[i]
		if l.De != id {
			continue
		}
		port := sortieDe(l)
		for _, m := range rendus {
			if sortieDuMessage(m) == port {
				file[l.Vers] = append(file[l.Vers], m)
			}
		}
	}
}

func rendreLesTraversants(recus []Message) []Message {
	lu := make([]Message, 0, len(recus))
	for _, m := range recus {
		traversant := m
		traversant.Sortie = ""
		lu = append(lu, traversant)
	}
	return lu
}

func sortieDuMessage(m Message) string {
	if trim(m.Sortie) == "" {
		return sortieUnique
	}
	return trim(m.Sortie)
}

func rendreLaSortie(rendus []Message) any {
	if len(rendus) == 0 {
		return nil
	}
	if len(rendus) == 1 {
		return rendus[0].Donnees
	}
	lu := make([]any, 0, len(rendus))
	for _, m := range rendus {
		lu = append(lu, m.Donnees)
	}
	return lu
}

func ordreDeTissage(t *Trame) ([]string, *TrameErreur) {
	pour := map[string]int{}
	for i := range t.Noeuds {
		pour[t.Noeuds[i].ID] = 0
	}
	for i := range t.Liens {
		l := &t.Liens[i]
		pour[l.Vers]++
	}

	var sansAttente []string
	for i := range t.Noeuds {
		if pour[t.Noeuds[i].ID] == 0 {
			sansAttente = append(sansAttente, t.Noeuds[i].ID)
		}
	}
	ordre := make([]string, 0, len(t.Noeuds))
	for len(sansAttente) > 0 {
		id := sansAttente[0]
		sansAttente = sansAttente[1:]
		ordre = append(ordre, id)
		for i := range t.Liens {
			l := &t.Liens[i]
			if l.De != id {
				continue
			}
			pour[l.Vers]--
			if pour[l.Vers] == 0 {
				sansAttente = append(sansAttente, l.Vers)
			}
		}
	}
	if len(ordre) != len(t.Noeuds) {
		boucles := make([]string, 0, len(t.Noeuds)-len(ordre))
		dans := map[string]bool{}
		for _, id := range ordre {
			dans[id] = true
		}
		for i := range t.Noeuds {
			if !dans[t.Noeuds[i].ID] {
				boucles = append(boucles, t.Noeuds[i].ID)
			}
		}
		return nil, &TrameErreur{
			Code:       codeCycleDansLaTrame,
			Message:    "ces nœuds s'attendent les uns les autres : la trame tournerait sans fin",
			Recu:       strings.Join(boucles, ", "),
			Attendu:    "un graphe sans cycle, ou un nœud d'attente qui coupe la boucle",
			Champ:      "liens",
			Remediable: true,
		}
	}
	return ordre, nil
}

func noeudDeLaTrame(t *Trame, id string) *Noeud {
	for i := range t.Noeuds {
		if t.Noeuds[i].ID == id {
			return &t.Noeuds[i]
		}
	}
	return &Noeud{ID: id}
}

func typeDuNoeudDeLaTrame(t *Trame, id string) (*TypeNoeud, bool) {
	n := noeudDeLaTrame(t, id)
	return typeDuRegistre(n.Type)
}

func sortieDe(l *Lien) string {
	if trim(l.Sortie) == "" {
		return sortieUnique
	}
	return trim(l.Sortie)
}

func entreeDe(l *Lien) string {
	if trim(l.Entree) == "" {
		return entreeUnique
	}
	return trim(l.Entree)
}

func dureeMS(debut, fin string) int64 {
	d, e1 := time.Parse(time.RFC3339, debut)
	f, e2 := time.Parse(time.RFC3339, fin)
	if e1 != nil || e2 != nil {
		return 0
	}
	return f.Sub(d).Milliseconds()
}

func contient(lu []string, cherche string) bool {
	for _, x := range lu {
		if x == cherche {
			return true
		}
	}
	return false
}

func trim(s string) string { return strings.TrimSpace(s) }

func itoa(n int) string { return strconv.Itoa(n) }

func toString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func VersEntier(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || math.Trunc(t) != t {
			return 0, false
		}
		n := int(t)
		if float64(n) != t {
			return 0, false
		}
		return n, true
	case float32:
		return VersEntier(float64(t))
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	default:
		return 0, false
	}
}

func versEntier(v any) (int, bool) {
	return VersEntier(v)
}

func DureeEnSecondes(secondes int) (time.Duration, bool) {
	const maximum = int64(^uint64(0)>>1) / int64(time.Second)
	if secondes < 0 || int64(secondes) > maximum {
		return 0, false
	}
	return time.Duration(secondes) * time.Second, true
}

func versBooleen(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(t))
		return b, err == nil
	default:
		return false, false
	}
}
