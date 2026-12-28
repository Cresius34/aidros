package trame

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

const (
	codeTrameSansNom          = "trame_sans_nom"
	codeNoeudSansIdentifiant  = "noeud_sans_identifiant"
	codeNoeudDoublonne        = "noeud_doublonne"
	codeTypeInconnu           = "type_inconnu"
	codeLienSansExtrmite      = "lien_sans_extremite"
	codeLienVersInconnu       = "lien_vers_noeud_inconnu"
	codeSortieInconnue        = "sortie_inconnue"
	codeEntreeInconnue        = "entree_inconnue"
	codeCycleDansLaTrame      = "cycle_dans_la_trame"
	codeReglageInconnu        = "reglage_inconnu"
	codeReglageManquant       = "reglage_manquant"
	codeReglageIlleisible     = "reglage_illeisible"
	codeBudgetInvalide        = "budget_invalide"
	codeAucunExecuteur        = "aucun_executeur"
	codeEtapeRefusee          = "etape_refusee"
	codeTrameIlleisible       = "trame_illeisible"
	codeEmpreinteIlleisible   = "empreinte_illeisible"
	codeIdentifiantIlleisible = "identifiant_illeisible"
)

const CodeReglageManquant = codeReglageManquant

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

const (
	reglageTexte   = "texte"
	reglageSecret  = "secret"
	reglageEntier  = "entier"
	reglageBooleen = "booleen"
	reglageListe   = "liste"
	reglageObjet   = "objet"
)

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

const (
	Assure               = "assure"
	AnnonceSansExecuteur = "annonce_sans_executeur"
	ConstruitNonTeste    = "construit_non_teste"
)

const (
	CategorieDeclencheur = "declencheur"
	CategorieBase        = "base"
	CategorieLogique     = "logique"
	CategorieMonde       = "monde"
	CategorieAutre       = "autre"
)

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

type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Noeud struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Intitule  string         `json:"intitule,omitempty"`
	Position  Position       `json:"position"`
	Reglages  map[string]any `json:"reglages,omitempty"`
	Desactive bool           `json:"desactive,omitempty"`
	Note      string         `json:"note,omitempty"`
}

type Lien struct {
	De     string `json:"de"`
	Sortie string `json:"sortie,omitempty"`
	Vers   string `json:"vers"`
	Entree string `json:"entree,omitempty"`
}

type Declencheur struct {
	Type     string         `json:"type"`
	Reglages map[string]any `json:"reglages,omitempty"`
}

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

type Etape struct {
	NoeudID        string         `json:"noeud"`
	Type           string         `json:"type"`
	Etat           string         `json:"etat"`
	DebutLe        string         `json:"debut_le,omitempty"`
	FinLe          string         `json:"fin_le,omitempty"`
	DureeMS        int64          `json:"duree_ms"`
	MessagesRecus  int            `json:"messages_recus"`
	MessagesRendus int            `json:"messages_rendus"`
	Rendu          any            `json:"rendu,omitempty"`
	ReglagesVus    map[string]any `json:"reglages_vus,omitempty"`
	Motif          string         `json:"motif,omitempty"`
}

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

type Options struct {
	BudgetEtapes int
	DejaVue      func(empreinte string) bool
	Horloge      func() time.Time
	Endort       func(duree time.Duration)
	Attendre     func(duree time.Duration, annulee func() bool) bool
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
		if o.Attendre == nil {
			o.Attendre = attendreAvecCallback
		}
	}
}

func attendreAvecCallback(duree time.Duration, annulee func() bool) bool {
	if annulee == nil {
		time.Sleep(duree)
		return false
	}
	if annulee() {
		return true
	}
	timer := time.NewTimer(duree)
	defer timer.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-timer.C:
			return annulee()
		case <-ticker.C:
			if annulee() {
				return true
			}
		}
	}
}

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
		if r.Type == reglageEntier {
			v, existe := n.Reglages[r.Nom]
			if !existe && r.Defaut != nil {
				v, existe = r.Defaut, true
			}
			if existe {
				if _, ok := versEntier(v); !ok {
					return &TrameErreur{Code: codeReglageIlleisible, Message: "ce réglage entier doit être un nombre entier sans fraction ni dépassement", Recu: toString(v), Attendu: "un entier dans la plage de l'entier de la machine", Champ: "noeuds.reglages." + r.Nom, NoeudID: n.ID, Remediable: true}
				}
			}
		}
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

func (t *Trame) Empreinte() (string, error) {
	if t == nil {
		return "", fmt.Errorf("aucune trame à hacher")
	}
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

func EmpreinteDeLaDemande(t *Trame, entree any) (string, error) {
	if t == nil {
		return "", fmt.Errorf("aucune trame à hacher")
	}
	empreinte, err := t.Empreinte()
	if err != nil {
		return "", err
	}
	return empreinteDeLObjet(struct {
		Trame  string `json:"trame"`
		Entree any    `json:"entree"`
	}{empreinte, entree})
}

func empreinteDeLObjet(objet any) (string, error) {
	octets, err := json.Marshal(objet)
	if err != nil {
		return "", fmt.Errorf("empreinte illisible : %w", err)
	}
	somme := sha256.Sum256(octets)
	return hex.EncodeToString(somme[:]), nil
}

func identifiantDeLaTrame(prefixe string, maintenant time.Time) (string, error) {
	hasard, err := octetsHasardeux(nOctetsHasard)
	if err != nil {
		return "", err
	}
	return prefixe + "-" + maintenant.UTC().Format("20060102T150405Z") + "-" + hasard, nil
}

func octetsHasardeux(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("source aléatoire indisponible : %w", err)
	}
	return hex.EncodeToString(b), nil
}
