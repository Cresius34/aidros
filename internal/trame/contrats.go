// Package trame tisse des procédures : un fichier, un graphe de nœuds, une
// exécution journalisée. Le paquet ne dépend que de la bibliothèque standard.
package trame

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const SchemaVersion = 1

const (
	nOctetsHasard       = 5
	defautBudgetEtapes  = 200
	plafondBudgetEtapes = 100000
	entreeUnique        = "entree"
	sortieUnique        = "sortie"
	ouvertureSecret     = "{{"
	fermetureSecret     = "}}"
	secretOcculte       = "***"
)

// États d'une exécution.
const (
	EnPreparation = "en_preparation"
	EnCours       = "en_cours"
	Achevee       = "achevee"
	Echouee       = "echouee"
	Annulee       = "annulee"
	BudgetEpuise  = "budget_epuise"
	Desactivee    = "desactivee"
	DejaConnue    = "deja_connu"
)

// Codes d'erreur rendus par la validation et par le moteur.
const (
	codeTrameSansNom         = "trame_sans_nom"
	codeNoeudSansIdentifiant = "noeud_sans_identifiant"
	codeNoeudDoublonne       = "noeud_doublonne"
	codeTypeInconnu          = "type_inconnu"
	codeLienSansExtrmite     = "lien_sans_extremite"
	codeLienVersInconnu      = "lien_vers_noeud_inconnu"
	codeSortieInconnue       = "sortie_inconnue"
	codeEntreeInconnue       = "entree_inconnue"
	codeCycleDansLaTrame     = "cycle_dans_la_trame"
	codeReglageInconnu       = "reglage_inconnu"
	codeReglageManquant      = "reglage_manquant"
	codeReglageIlleisible    = "reglage_illeisible"
	codeBudgetInvalide       = "budget_invalide"
	codeAucunExecuteur       = "aucun_executeur"
	codeEtapeRefusee         = "etape_refusee"
	codeTrameIlleisible      = "trame_illeisible"
)

// CodeReglageManquant est le seul code du paquet que les voies d'un autre paquet
// aient à rendre elles-mêmes : un nœud dont le réglage obligatoire est vide doit
// rendre le même motif que la validation du graphe, pas un motif inventé.
const CodeReglageManquant = codeReglageManquant

// TrameErreur porte assez de matière pour qu'un correctif se écrive sans rejouer
// l'appel : ce qui est arrivé, ce qui était attendu, le champ et le nœud fautifs.
type TrameErreur struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Recu       string `json:"recu,omitempty"`
	Attendu    string `json:"attendu,omitempty"`
	Champ      string `json:"champ,omitempty"`
	NoeudID    string `json:"noeud,omitempty"`
	Remediable bool   `json:"remediable"`
}

func (e *TrameErreur) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s : %s", e.Code, e.Message)
}

// TypeReglage est le vocabulaire des réglages, tel que l'interface le dessine.
const (
	reglageTexte   = "texte"
	reglageSecret  = "secret"
	reglageEntier  = "entier"
	reglageBooleen = "booleen"
	reglageListe   = "liste"
	reglageObjet   = "objet"
)

// Reglage déclare un réglage d'un type de nœud. C'est la seule source de vérité :
// la validation du graphe, l'interface à nœuds et l'outil du chat la lisent tous.
type Reglage struct {
	Nom         string   `json:"nom"`
	Type        string   `json:"type"`
	Defaut      any      `json:"defaut,omitempty"`
	Obligatoire bool     `json:"obligatoire,omitempty"`
	Description string   `json:"description,omitempty"`
	Source      string   `json:"source,omitempty"`
	EntreeVide  bool     `json:"entree_vide,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// Assurances d'un type de nœud, sur le modèle du cluster : un type qui n'a pas
// d'exécuteur le dit, il ne se fait pas passer pour un nœud qui tourne.
const (
	Assure               = "assure"
	AnnonceSansExecuteur = "annonce_sans_executeur"
	ConstruitNonTeste    = "construit_non_teste"
)

// Categories du registre : le rôle d'une brique dans une procédure. La palette de
// l'éditeur à nœuds les range dans cet ordre, et l'humain les nomme dans les sept
// langues (cat_declencheur, cat_base, cat_logique, cat_monde, cat_autre).
//
// Elles sont au registre, pas à l'interface : avant, la page les inventait dans
// son propre tableau, donc une brique ajoutée au registre sortait sous « autre »
// sans que personne le sache, et un autre client du registre (la carte, l'outil
// du chat) ne les voyait pas du tout.
const (
	CategorieDeclencheur = "declencheur"
	CategorieBase        = "base"
	CategorieLogique     = "logique"
	CategorieMonde       = "monde"
	CategorieAutre       = "autre"
)

// TypeNoeud est une entrée du registre : ce que le nœud sait faire, ce qu'on lui
// donne, ce qu'il rend, et s'il laisse une trace hors de la trame.
//
// Un nœud VoirLaListe voit la liste entière de ce qui arrive, d'un seul coup, au lieu
// d'être joué une fois par message. C'est la seule façon de trier, regrouper ou
// compter : un nœud de tri ne peut pas savoir qu'il écarte le dernier message s'il
// n'en voit qu'un. Il compte une étape, pas une par message.
type TypeNoeud struct {
	Type        string    `json:"type"`
	Categorie   string    `json:"categorie"`
	Intitule    string    `json:"intitule"`
	Description string    `json:"description"`
	Entrees     []string  `json:"entrees"`
	Sorties     []string  `json:"sorties"`
	Reglages    []Reglage `json:"reglages"`
	Effet       bool      `json:"effet"`
	VoirLaListe bool      `json:"voit_la_liste"`
	Assurance   string    `json:"assurance"`
	Avis        string    `json:"avis,omitempty"`
	executeur   executant `json:"-"`
}

// Position sert à l'interface à nœuds ; un nœud sans coordonnées dessinées arrive
// à (0, 0) et se range, il ne disparaît pas.
type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Noeud est une étape de la procédure.
type Noeud struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Intitule  string         `json:"intitule,omitempty"`
	Position  Position       `json:"position"`
	Reglages  map[string]any `json:"reglages,omitempty"`
	Desactive bool           `json:"desactive,omitempty"`
	Note      string         `json:"note,omitempty"`
}

// Lien relie une sortie d'un nœud à une entrée d'un autre.
type Lien struct {
	De     string `json:"de"`
	Sortie string `json:"sortie,omitempty"`
	Vers   string `json:"vers"`
	Entree string `json:"entree,omitempty"`
}

// Declencheur dit comment la trame se met en marche.
type Declencheur struct {
	Type     string         `json:"type"`
	Reglages map[string]any `json:"reglages,omitempty"`
}

// Trame est la procédure complète. Elle se lit et s'écrit en JSON, donc elle se
// versionne : deux trames identiques ont la même empreinte.
type Trame struct {
	SchemaVersion int         `json:"schema_version"`
	ID            string      `json:"id"`
	Nom           string      `json:"nom"`
	Description   string      `json:"description,omitempty"`
	Version       int         `json:"version"`
	Declencheur   Declencheur `json:"declencheur"`
	BudgetEtapes  int         `json:"budget_etapes,omitempty"`
	Noeuds        []Noeud     `json:"noeuds"`
	Liens         []Lien      `json:"liens,omitempty"`
	CreeLe        string      `json:"cree_le,omitempty"`
	MisAJourLe    string      `json:"mis_a_jour_le,omitempty"`
}

// Etape est une invocation d'un nœud, journalisée. Elle ne porte jamais la valeur
// d'un secret : seulement sa référence.
type Etape struct {
	NoeudID        string `json:"noeud"`
	Type           string `json:"type"`
	Etat           string `json:"etat"`
	DebutLe        string `json:"debut_le,omitempty"`
	FinLe          string `json:"fin_le,omitempty"`
	DureeMS        int64  `json:"duree_ms"`
	MessagesRecus  int    `json:"messages_recus"`
	MessagesRendus int    `json:"messages_rendus"`
	// Rendu porte ce que le nœud a rendu, ports compris. Il sert à la page de
	// supervision et au chat : sans lui, on sait qu'un nœud a rendu trois messages
	// sans savoir lesquels, ni par quel port ils sont partis. Il est omis du
	// magasin, qui ne garde que la trace, pas la matière.
	Rendu       any            `json:"rendu,omitempty"`
	ReglagesVus map[string]any `json:"reglages_vus,omitempty"`
	Motif       string         `json:"motif,omitempty"`
}

// Execution est le résultat d'une passe, avec son journal.
type Execution struct {
	SchemaVersion int          `json:"schema_version"`
	ID            string       `json:"id"`
	TrameID       string       `json:"trame"`
	Etat          string       `json:"etat"`
	Empreinte     string       `json:"empreinte"`
	DebutLe       string       `json:"debut_le,omitempty"`
	FinLe         string       `json:"fin_le,omitempty"`
	BudgetEtapes  int          `json:"budget_etapes"`
	Etapes        []Etape      `json:"etapes,omitempty"`
	Journal       []string     `json:"journal,omitempty"`
	Resultat      any          `json:"resultat,omitempty"`
	Erreur        *TrameErreur `json:"erreur,omitempty"`
}

// Options règle une passe. L'horloge et la nuit sont injectables pour que le
// moteur se teste sans dormir et sans attendre une heure.
type Options struct {
	BudgetEtapes int
	DejaVue      func(empreinte string) bool
	Horloge      func() time.Time
	Endort       func(duree time.Duration)
	Secrets      map[string]string
	Annulee      func() bool
	Journalise   func(ligne string)
}

func (o *Options) reglerDefaut() {
	if o.BudgetEtapes <= 0 {
		o.BudgetEtapes = defautBudgetEtapes
	}
	if o.BudgetEtapes > plafondBudgetEtapes {
		o.BudgetEtapes = plafondBudgetEtapes
	}
	if o.Horloge == nil {
		o.Horloge = func() time.Time { return time.Now().UTC() }
	}
	if o.Endort == nil {
		o.Endort = func(duree time.Duration) { time.Sleep(duree) }
	}
}

// ValiderTrame refuse une trame qui ne peut pas tourner, et nomme le nœud fautif.
func (t *Trame) ValiderTrame() *TrameErreur {
	if t == nil {
		return &TrameErreur{Code: codeTrameIlleisible, Message: "aucune trame à valider", Champ: "trame", Remediable: true}
	}
	if trim(t.Nom) == "" {
		return &TrameErreur{Code: codeTrameSansNom, Message: "la trame doit porter un nom, sinon aucune liste ne peut la nommer", Recu: t.Nom, Champ: "nom", Remediable: true}
	}
	if t.BudgetEtapes < 0 || t.BudgetEtapes > plafondBudgetEtapes {
		return &TrameErreur{Code: codeBudgetInvalide, Message: "le budget d'étapes doit tenir entre zéro et le plafond du moteur", Recu: itoa(t.BudgetEtapes), Attendu: "1…" + itoa(plafondBudgetEtapes), Champ: "budget_etapes", Remediable: true}
	}
	if len(t.Noeuds) == 0 {
		return &TrameErreur{Code: codeNoeudSansIdentifiant, Message: "une trame sans nœud ne tisse rien", Attendu: "au moins un nœud", Champ: "noeuds", Remediable: true}
	}

	vus := map[string]bool{}
	for i := range t.Noeuds {
		n := &t.Noeuds[i]
		if trim(n.ID) == "" {
			return &TrameErreur{Code: codeNoeudSansIdentifiant, Message: "deux nœuds sans identifiant ne se distinguent pas", Recu: fmt.Sprintf("noeud %d", i), Champ: "noeuds.id", Remediable: true}
		}
		nomDuNoeud := trim(n.ID)
		if vus[nomDuNoeud] {
			return &TrameErreur{Code: codeNoeudDoublonne, Message: "un identifiant de nœud doit être unique", Recu: nomDuNoeud, Attendu: "un identifiant par nœud", Champ: "noeuds.id", NoeudID: nomDuNoeud, Remediable: true}
		}
		vus[nomDuNoeud] = true

		if trim(n.Type) == "" {
			return &TrameErreur{Code: codeTypeInconnu, Message: "le nœud ne dit pas de quel type il est", Recu: n.Type, Attendu: listeDesTypes(), Champ: "noeuds.type", NoeudID: nomDuNoeud, Remediable: true}
		}
		tp, ok := typeDuRegistre(n.Type)
		if !ok {
			return &TrameErreur{Code: codeTypeInconnu, Message: "ce type de nœud n'est pas au registre", Recu: n.Type, Attendu: listeDesTypes(), Champ: "noeuds.type", NoeudID: nomDuNoeud, Remediable: true}
		}
		if e := validerLesReglages(tp, n); e != nil {
			return e
		}
	}

	for i := range t.Liens {
		l := &t.Liens[i]
		if trim(l.De) == "" || trim(l.Vers) == "" {
			return &TrameErreur{Code: codeLienSansExtrmite, Message: "un lien relie deux nœuds, il lui manque une extrémité", Recu: l.De + " -> " + l.Vers, Champ: "liens", Remediable: true}
		}
		if !vus[l.De] {
			return &TrameErreur{Code: codeLienVersInconnu, Message: "le lien part d'un nœud qui n'existe pas", Recu: l.De, Attendu: "un identifiant de nœud de la trame", Champ: "liens.de", NoeudID: l.De, Remediable: true}
		}
		if !vus[l.Vers] {
			return &TrameErreur{Code: codeLienVersInconnu, Message: "le lien va vers un nœud qui n'existe pas", Recu: l.Vers, Attendu: "un identifiant de nœud de la trame", Champ: "liens.vers", NoeudID: l.Vers, Remediable: true}
		}
		d, _ := typeDuNoeudDeLaTrame(t, l.De)
		v, _ := typeDuNoeudDeLaTrame(t, l.Vers)
		if e := validerLesExtrimites(d, sortieDe(l), v, entreeDe(l), l); e != nil {
			return e
		}
	}
	return nil
}

func validerLesReglages(tp *TypeNoeud, n *Noeud) *TrameErreur {
	declares := map[string]Reglage{}
	for _, r := range tp.Reglages {
		declares[r.Nom] = r
	}
	for nom := range n.Reglages {
		if _, ok := declares[nom]; !ok {
			return &TrameErreur{Code: codeReglageInconnu, Message: "ce réglage n'est pas déclaré par le type du nœud : la trame promettrait une option que le nœud ne lit pas", Recu: nom, Attendu: listeDesReglages(tp), Champ: "noeuds.reglages", NoeudID: n.ID, Remediable: true}
		}
	}
	for _, r := range tp.Reglages {
		if r.Obligatoire && !n.Desactive {
			if v, ok := n.Reglages[r.Nom]; !ok || trim(toString(v)) == "" {
				return &TrameErreur{Code: codeReglageManquant, Message: "ce réglage est obligatoire pour ce type de nœud", Recu: fmt.Sprintf("%v", n.Reglages[r.Nom]), Attendu: r.Description, Champ: "noeuds.reglages." + r.Nom, NoeudID: n.ID, Remediable: true}
			}
		}
	}
	return nil
}

func validerLesExtrimites(d *TypeNoeud, sortie string, v *TypeNoeud, entree string, l *Lien) *TrameErreur {
	if d != nil && !contient(d.Sorties, sortie) {
		return &TrameErreur{Code: codeSortieInconnue, Message: "cette sortie n'existe pas sur le nœud qui émet", Recu: sortie, Attendu: listeDesSorties(d), Champ: "liens.sortie", NoeudID: l.De, Remediable: true}
	}
	if v != nil && !contient(v.Entrees, entree) {
		return &TrameErreur{Code: codeEntreeInconnue, Message: "cette entrée n'existe pas sur le nœud qui reçoit", Recu: entree, Attendu: listeDesEntrees(v), Champ: "liens.entree", NoeudID: l.Vers, Remediable: true}
	}
	return nil
}

// Empreinte est la signature de la procédure : ce qu'elle fait, pas quand elle a
// été enregistrée. Elle sert à l'idempotence, comme au magasin des jobs.
func (t *Trame) Empreinte() string {
	corps := struct {
		SchemaVersion int         `json:"schema_version"`
		Nom           string      `json:"nom"`
		Version       int         `json:"version"`
		Declencheur   Declencheur `json:"declencheur"`
		BudgetEtapes  int         `json:"budget_etapes"`
		Noeuds        []Noeud     `json:"noeuds"`
		Liens         []Lien      `json:"liens"`
	}{
		SchemaVersion: t.SchemaVersion,
		Nom:           t.Nom,
		Version:       t.Version,
		Declencheur:   t.Declencheur,
		BudgetEtapes:  t.BudgetEtapes,
		Noeuds:        t.Noeuds,
		Liens:         t.Liens,
	}
	return empreinteDeLObjet(corps)
}

// EmpreinteDeLaDemande est la signature d'une demande : même trame, même entrée,
// même empreinte. Elle se joue devant le magasin, qui ne connaît pas l'entrée brute.
func EmpreinteDeLaDemande(t *Trame, entree any) string {
	return empreinteDeLObjet(struct {
		Trame  string `json:"trame"`
		Entree any    `json:"entree"`
	}{t.Empreinte(), entree})
}

func empreinteDeLObjet(objet any) string {
	octets, err := json.Marshal(objet)
	if err != nil {
		octets = []byte(fmt.Sprintf("%v", objet))
	}
	somme := sha256.Sum256(octets)
	return hex.EncodeToString(somme[:])
}

// identifiantDeLaTrame porte l'heure, donc deux passes lues à la même seconde se
// distinguent par les octets de hasard, comme au magasin des jobs.
func identifiantDeLaTrame(prefixe string, maintenant time.Time) string {
	return prefixe + "-" + maintenant.UTC().Format("20060102T150405Z") + "-" + octetsHasardeux(nOctetsHasard)
}

func octetsHasardeux(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		for i := range b {
			b[i] = byte(i)
		}
	}
	return hex.EncodeToString(b)
}
