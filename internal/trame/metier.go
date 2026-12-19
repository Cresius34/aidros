package trame

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tisser joue la procédure. Le moteur est petit exprès : il range les nœuds,
// applique chaque nœud à chaque message qui lui arrive, et journalise. Toute la
// matière est dans les types de nœuds, donc dans les paquets qui les déclarent.
//
// Trois choses qu'il ne fait pas, et qui le gardent MIT et sans dépendance :
// il n'appelle rien par lui-même (chaque voie est injectée), il ne dérive aucune
// intention d'un texte (une arête qui n'existe pas ne se joue pas), et il ne
// redémarre pas ce qui a déjà rendu (l'empreinte de la demande le lui dit).
func Tisser(t *Trame, entree any, opts *Options) *Execution {
	if opts == nil {
		opts = &Options{}
	}
	opts.reglerDefaut()
	maintenant := opts.Horloge()

	x := &Execution{
		SchemaVersion: SchemaVersion,
		ID:            identifiantDeLaTrame("x", maintenant),
		TrameID:       t.ID,
		Etat:          EnPreparation,
		Empreinte:     EmpreinteDeLaDemande(t, entree),
		BudgetEtapes:  opts.BudgetEtapes,
		DebutLe:       maintenant.UTC().Format(time.RFC3339),
	}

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

		// Les deux gardes se lisent avant chaque appel d'une voie, qu'elle voie un
		// message ou la liste entière : le budget et l'annulation ne se négocient
		// pas selon la forme du nœud. Elles rangent l'étape et closent la passe.
		arreter := func(motif, etat string) {
			etape.Etat = etat
			etape.Motif = motif
			etape.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
			x.Etapes = append(x.Etapes, etape)
			x.Etat = etat
			x.FinLe = opts.Horloge().UTC().Format(time.RFC3339)
		}

		if tp.VoirLaListe {
			// Un nœud d'agrégation voit la liste entière d'un seul coup : trier,
			// regrouper, compter ne se peut pas message par message. Il compte UNE
			// étape, quel que soit le nombre de messages : le budget juge des voies
			// jouées, pas des messages.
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
		} else {
			// Un nœud s'applique à chaque message qui arrive : parcourir une liste ne
			// demande aucun nœud de boucle dédié.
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
		Journalise: opts.Journalise,
	}
}

// renduDesEtapes montre ce qu'un nœud a rendu, ports et rang compris. Un seul
// message nu, sans port énommé ni métadonnée, se rend nu comme la sortie de la
// passe : une trame qui pose un texte rend un texte.
//
// Dès qu'un port ou une métadonnée existe, le rendu se nomme. Sans cela, le rang
// qu'un nœud de séparation pose sur chaque message ne se lirait nulle part : la
// page de supervision saurait qu'il y a trois messages, jamais lequel est le
// deuxième. La sortie de la passe, elle, reste nue : son contrat est d rendre la
// matière, pas la mécanique de la trame.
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

// distribuer envoie chaque message rendu sur les entrées des nœuds reliés AU PORT
// D'OÙ LE MESSAGE SORT. Sans ce tri par port, un nœud à embranchement rendrait sur
// toutes ses sorties : une condition qui écarte la moitié des messages les enverrait
// quand même dans la branche des écartés, et l'embranchement ne serait décoratif.
//
// Un message qui ne nomme pas son port sort par le port unique, comme un lien qui
// ne le nomme pas se branche sur le port unique. Sans lien, le rendu n'atteint
// personne : c'est la règle de la machine à états du dépôt, ce qui n'est pas écrit
// ne se joue pas.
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

// sortieDuMessage nomme le port d'où sort un message. Le moteur ne devine pas :
// une voie qui rend sur un port énommé doit le dire, sinon le message part par le
// port unique.
func sortieDuMessage(m Message) string {
	if trim(m.Sortie) == "" {
		return sortieUnique
	}
	return trim(m.Sortie)
}

// rendreLaSortie : zéro message rendu rend rien, un seul se rend nu, plusieurs se
// rendent en liste. La trame du dernier nœud joue est donc la sortie de la passe.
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

// ordreDeTissage range les nœuds dans l'ordre où ils peuvent se jouer. Un cycle
// sans nœud d'attente se joue à l'infini : le graphe est refusé avant la première
// étape, pas après une heure de boucle.
func ordreDeTissage(t *Trame) ([]string, *TrameErreur) {
	// pour[n] compte les arêtes qui ENTRENT dans n : un nœud ne se joue qu'une
	// fois la dernière arrivée reçue.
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
	// Le plan de la trame est lu dans l'ordre où elle a été écrite, pas dans un
	// ordre de carte : deux trames pareilles se tissent pareillement.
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

func versEntier(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case float64:
		return int(t), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	default:
		return 0, false
	}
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
