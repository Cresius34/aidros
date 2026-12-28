package trame

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"
)

func horlogeFigee() func() time.Time {
	n := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	return func() time.Time {
		n = n.Add(time.Second)
		return n
	}
}

func optsTest() *Options {
	return &Options{Horloge: horlogeFigee(), Endort: func(time.Duration) {}}
}

func empreinteDeTest(t *testing.T, trame *Trame) string {
	t.Helper()
	empreinte, err := trame.Empreinte()
	if err != nil {
		t.Fatalf("l'empreinte de la trame doit être lisible : %v", err)
	}
	return empreinte
}

func empreinteDemandeDeTest(t *testing.T, trame *Trame, entree any) string {
	t.Helper()
	empreinte, err := EmpreinteDeLaDemande(trame, entree)
	if err != nil {
		t.Fatalf("l'empreinte de la demande doit être lisible : %v", err)
	}
	return empreinte
}

func trameSimple(noeuds []Noeud, liens []Lien) *Trame {
	return &Trame{
		SchemaVersion: SchemaVersion,
		ID:            "trame-essai",
		Nom:           "la trame d'essai",
		Declencheur:   Declencheur{Type: "manuel"},
		Noeuds:        noeuds,
		Liens:         liens,
	}
}

// noeudTexte pose un nœud de texte valide. Un nœud « texte » sans valeur est
// d'abord refusé pour son réglage obligatoire : écrit nu dans une fixture, il
// ferait rougir le filet pour une autre raison que celle qu'il juge.
func noeudTexte(id, valeur string) Noeud {
	return Noeud{ID: id, Type: "texte", Reglages: map[string]any{"valeur": valeur}}
}

// EnregistrerLesTypesDeBase se joue une seule fois par processus : les filets du
// paquet partagent le registre, ils le posent par cette aide.
func typesDeBasePosés(t *testing.T) {
	t.Helper()
	EnregistrerLesTypesDeBase()
}

func TestLeRegistreNommeSesTypes(t *testing.T) {
	typesDeBasePosés(t)
	lu := TypesDuRegistre()
	if len(lu) < 6 {
		t.Fatalf("le registre rend %d types, au moins 6 attendus", len(lu))
	}
	tries := true
	for i := 1; i < len(lu); i++ {
		if lu[i-1].Type > lu[i].Type {
			tries = false
		}
	}
	if !tries {
		t.Errorf("les types ne sont pas triés par type : la carte changerait d'ordre à chaque lecture")
	}
	if !TypeEstExecutable("texte") {
		t.Errorf("le nœud de texte doit être jouable sans voie injectée")
	}
	if TypeEstExecutable("transformer") {
		t.Errorf("le nœud du moteur est annoncé, sa voie s'injecte : il ne doit pas se dire jouable ici")
	}
	tp, ok := typeDuRegistre("transformer")
	if !ok || tp.Assurance != AnnonceSansExecuteur {
		t.Errorf("le nœud du moteur doit porter l'assurance « %s », pas une assurance volée", AnnonceSansExecuteur)
	}
}

func TestValiderTrameRefuseEtNomme(t *testing.T) {
	typesDeBasePosés(t)

	cas := []struct {
		titre  string
		trame  *Trame
		attend string
		noeud  string
	}{
		{"sans nom", trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil), codeTrameSansNom, ""},
		{"sans noeud", trameSimple(nil, nil), codeNoeudSansIdentifiant, ""},
		{"noeud sans identifiant", trameSimple([]Noeud{{ID: " ", Type: "texte"}}, nil), codeNoeudSansIdentifiant, ""},
		{"noeuds doublonnés", trameSimple([]Noeud{noeudTexte("a", "x"), noeudTexte("a", "x")}, nil), codeNoeudDoublonne, "a"},
		{"type inconnu", trameSimple([]Noeud{{ID: "a", Type: "pas-un-type"}}, nil), codeTypeInconnu, "a"},
		{"lien sans extrémité", trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "b", Type: "sortie"}}, []Lien{{De: "a", Vers: " "}}), codeLienSansExtrmite, ""},
		{"lien vers un inconnu", trameSimple([]Noeud{noeudTexte("a", "x")}, []Lien{{De: "a", Vers: "z"}}), codeLienVersInconnu, "z"},
		{"sortie inconnue", trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "b", Type: "sortie"}}, []Lien{{De: "a", Sortie: "fantome", Vers: "b"}}), codeSortieInconnue, "a"},
		{"entrée inconnue", trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "b", Type: "sortie"}}, []Lien{{De: "a", Vers: "b", Entree: "fantome"}}), codeEntreeInconnue, "b"},
		{"réglage inconnu", trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x", "moteur": "z"}}}, nil), codeReglageInconnu, "a"},
		{"réglage obligatoire manquant", trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{}}}, nil), codeReglageManquant, "a"},
		{"budget hors plafond", trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil), codeBudgetInvalide, ""},
	}

	for _, c := range cas {
		t.Run(c.titre, func(t *testing.T) {
			if c.titre == "budget hors plafond" {
				c.trame.BudgetEtapes = plafondBudgetEtapes + 1
			}
			if c.titre == "sans nom" {
				c.trame.Nom = ""
			}
			e := c.trame.ValiderTrame()
			if e == nil {
				t.Fatalf("la trame est refusée par rien : le filet ne juge rien")
			}
			if e.Code != c.attend {
				t.Fatalf("code rendu %q, attendu %q", e.Code, c.attend)
			}
			if e.Message == "" {
				t.Errorf("le refus doit dire ce qui ne va pas, il rend un message vide")
			}
			if c.noeud != "" && e.NoeudID != c.noeud {
				t.Errorf("le refus doit nommer le nœud fautif %q, il rend %q", c.noeud, e.NoeudID)
			}
			if !e.Remediable {
				t.Errorf("tous ces refus se réparent, Remediable doit être vrai")
			}
		})
	}

	bonne := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "bonjour"}}, {ID: "b", Type: "sortie"}},
		[]Lien{{De: "a", Vers: "b"}})
	if e := bonne.ValiderTrame(); e != nil {
		t.Errorf("une trame juste doit passer, elle rend %s : %s", e.Code, e.Message)
	}
}

func TestLeMoteurTisseDansLordreDesArêtes(t *testing.T) {
	typesDeBasePosés(t)

	var passe []string
	tracer := func(ligne string) { passe = append(passe, ligne) }

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			noeudTexte("t", "ligne tissée"),
			{ID: "p", Type: "publier", Reglages: map[string]any{"etiquette": "trace"}},
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "p"}, {De: "p", Vers: "s"}})

	opts := optsTest()
	opts.Journalise = tracer
	x := Tisser(trame, "donnée de l'appelant", opts)

	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if len(x.Etapes) != 4 {
		t.Fatalf("le journal rend %d étapes, 4 attendues", len(x.Etapes))
	}
	if x.Resultat != "ligne tissée" {
		t.Errorf("la sortie rend %v, attendu « ligne tissée » : le nœud écrit ne doit pas écraser ce qui arrive", x.Resultat)
	}
	trouvee := false
	for _, ligne := range passe {
		if strings.HasPrefix(ligne, "trace : ") {
			trouvee = true
		}
	}
	if !trouvee {
		t.Errorf("le nœud publier doit écrire au journal, il rend %v", passe)
	}
	if x.Erreur != nil {
		t.Errorf("une passe achevée ne rend pas d'erreur, elle rend %+v", x.Erreur)
	}
	if x.DebutLe == "" || x.FinLe == "" {
		t.Errorf("la passe doit porter ses deux horodatages")
	}
}

func TestUnNoeudSeJoueSurChaqueMessageArrive(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "c", Type: "condition", Reglages: map[string]any{"motif": "urgent"}},
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "c"}, {De: "c", Vers: "s"}})

	x := Tisser(trame, []any{"un mail urgent", "un pub", "encore urgent"}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	lu, ok := x.Resultat.([]any)
	if !ok {
		t.Fatalf("la sortie rend %T, attendu une liste : la boucle sur les messages arrive mal", x.Resultat)
	}
	if len(lu) != 2 {
		t.Errorf("la condition doit retenir 2 messages sur 3, elle en rend %d", len(lu))
	}

	for _, et := range x.Etapes {
		if et.NoeudID == "c" && et.MessagesRecus != 3 {
			t.Errorf("le nœud condition a reçu %d messages, 3 attendus : la boucle ne compte pas", et.MessagesRecus)
		}
	}
}

func TestLeCycleEstRefuseAvantLaPremiereEtape(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "tour"}},
			{ID: "b", Type: "condition", Reglages: map[string]any{"motif": "tour"}},
		},
		[]Lien{{De: "a", Vers: "b"}, {De: "b", Vers: "a"}})

	x := Tisser(trame, nil, optsTest())
	if x.Etat != Echouee {
		t.Fatalf("le cycle doit échouer, la passe s'arrête en %s", x.Etat)
	}
	if x.Erreur == nil || x.Erreur.Code != codeCycleDansLaTrame {
		t.Fatalf("le refus doit nommer le cycle, il rend %+v", x.Erreur)
	}
	if !strings.Contains(x.Erreur.Recu, "a") || !strings.Contains(x.Erreur.Recu, "b") {
		t.Errorf("le refus doit nommer les nœuds du cycle, il rend %q", x.Erreur.Recu)
	}
	if len(x.Etapes) != 0 {
		t.Errorf("le cycle se refuse AVANT la première étape, le journal rend %d étapes", len(x.Etapes))
	}
}

func TestLeBudgetCoupeEtLeDit(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "un"}},
			{ID: "b", Type: "texte", Reglages: map[string]any{"valeur": "deux"}},
			{ID: "c", Type: "texte", Reglages: map[string]any{"valeur": "trois"}},
		},
		[]Lien{{De: "e", Vers: "a"}, {De: "e", Vers: "b"}, {De: "e", Vers: "c"}})

	opts := optsTest()
	opts.BudgetEtapes = 2
	x := Tisser(trame, []any{"x", "y"}, opts)

	if x.Etat != BudgetEpuise {
		t.Fatalf("le budget doit couper la passe, elle s'arrête en %s", x.Etat)
	}
	if x.BudgetEtapes != 2 {
		t.Errorf("le budget rendu doit être celui joué, il rend %d", x.BudgetEtapes)
	}
	achevees := 0
	coupees := 0
	for _, et := range x.Etapes {
		switch et.Etat {
		case Achevee:
			achevees++
		case BudgetEpuise:
			coupees++
			if et.Motif == "" {
				t.Errorf("l'étape coupée doit dire pourquoi, elle rend un motif vide")
			}
		}
	}
	if achevees > 2 {
		t.Errorf("le budget ne doit pas se payer de mots : %d étapes achevées pour un budget de 2", achevees)
	}
	if coupees != 1 {
		t.Errorf("exactement une étape doit porter la coupure, le journal en rend %d sur %d", coupees, len(x.Etapes))
	}
	if len(x.Etapes) >= 4 {
		t.Errorf("la passe doit s'arrêter à la coupure, le journal rend %d étapes", len(x.Etapes))
	}
}

func TestLEmpreinteUnitLaTrameEtLentree(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil)
	// Deux trames construites pareillement doivent rendre la même empreinte. Ecrit
	// « trame.Empreinte() != trame.Empreinte() », le filet se comparait a lui-meme
	// et passait sans rien juger (dit par staticcheck, SA4000).
	deux := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil)
	if empreinteDeTest(t, trame) != empreinteDeTest(t, deux) {
		t.Errorf("la même trame doit rendre la même empreinte")
	}

	a := empreinteDemandeDeTest(t, trame, "un")
	b := empreinteDemandeDeTest(t, trame, "un")
	c := empreinteDemandeDeTest(t, trame, "deux")
	if a != b {
		t.Errorf("deux demandes pareilles doivent porter la même empreinte, elles rendent %s puis %s", a, b)
	}
	if a == c {
		t.Errorf("deux demandes différentes doivent porter des empreintes différentes, elles rendent toutes deux %s", a)
	}

	autre := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "Y"}}}, nil)
	if empreinteDeTest(t, autre) == empreinteDeTest(t, trame) {
		t.Errorf("un réglage changé doit changer l'empreinte : l'idempotence avalerait une trame modifiée")
	}

	decalée := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil)
	decalée.CreeLe = "2020-01-01T00:00:00Z"
	if empreinteDeTest(t, decalée) != empreinteDeTest(t, trame) {
		t.Errorf("l'empreinte doit dire ce que la trame fait, pas quand elle a été enregistrée")
	}
}

func TestLEmpreinteRefuseUneValeurNonJSON(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": func() {}}}}, nil)
	if _, err := trame.Empreinte(); err == nil {
		t.Fatal("une valeur de fonction ne doit pas produire d'empreinte")
	}
	if _, err := EmpreinteDeLaDemande(trame, "un"); err == nil {
		t.Fatal("une trame non sérialisable ne doit pas produire d'empreinte de demande")
	}

	x := Tisser(trame, "un", optsTest())
	if x.Etat != Echouee || x.Erreur == nil || x.Erreur.Code != codeEmpreinteIlleisible {
		t.Fatalf("la passe doit échouer sans empreinte ambiguë, elle rend %s : %+v", x.Etat, x.Erreur)
	}
	if x.Empreinte != "" {
		t.Errorf("une passe refusée ne doit pas porter d'empreinte, elle rend %q", x.Empreinte)
	}

	bonne := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil)
	if _, err := EmpreinteDeLaDemande(bonne, func() {}); err == nil {
		t.Fatal("une entrée non sérialisable ne doit pas produire d'empreinte")
	}
	x = Tisser(bonne, func() {}, optsTest())
	if x.Etat != Echouee || x.Erreur == nil || x.Erreur.Code != codeEmpreinteIlleisible {
		t.Fatalf("une entrée non sérialisable doit échouer, elle rend %s : %+v", x.Etat, x.Erreur)
	}
}

type lecteurHasardRefuse struct{}

func (lecteurHasardRefuse) Read([]byte) (int, error) {
	return 0, errors.New("hasard refusé")
}

func TestLIdentifiantRefuseUnHasardIndisponible(t *testing.T) {
	typesDeBasePosés(t)
	ancien := rand.Reader
	rand.Reader = lecteurHasardRefuse{}
	defer func() { rand.Reader = ancien }()

	if _, err := octetsHasardeux(nOctetsHasard); err == nil {
		t.Fatal("un hasard indisponible ne doit pas produire des octets déterministes")
	}
	if _, err := identifiantDeLaTrame("x", time.Now()); err == nil {
		t.Fatal("un identifiant ne doit pas être fabriqué sans hasard")
	}

	x := Tisser(trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil), "un", optsTest())
	if x.Etat != Echouee || x.Erreur == nil || x.Erreur.Code != codeIdentifiantIlleisible {
		t.Fatalf("la passe doit échouer sans identifiant, elle rend %s : %+v", x.Etat, x.Erreur)
	}
	if x.ID != "" {
		t.Errorf("une passe refusée ne doit pas porter d'identifiant, elle rend %q", x.ID)
	}
}

func TestLIdempotenceNeRedémarrePasCeQuiADéjàRendu(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple([]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "x"}}}, nil)
	vue := map[string]bool{}
	opts := optsTest()
	opts.DejaVue = func(e string) bool { return vue[e] }

	x := Tisser(trame, "donnée", opts)
	if x.Etat != Achevee {
		t.Fatalf("la première passe s'arrête en %s", x.Etat)
	}
	vue[x.Empreinte] = true

	relance := Tisser(trame, "donnée", opts)
	if relance.Etat != DejaConnue {
		t.Errorf("la relance doit dire « déjà connu », elle rend %s", relance.Etat)
	}
	if len(relance.Etapes) != 0 {
		t.Errorf("la relance ne doit rejouer aucune étape, elle en rend %d", len(relance.Etapes))
	}

	autre := Tisser(trame, "autre donnée", opts)
	if autre.Etat != Achevee {
		t.Errorf("une entrée différente est une autre demande, elle rend %s", autre.Etat)
	}
}

func TestUnNoeudAnnoncéSansVoieRefuseDeFaireSemblant(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple([]Noeud{{ID: "m", Type: "transformer", Reglages: map[string]any{"consigne": "résume"}}}, nil)
	x := Tisser(trame, "un texte", optsTest())

	if x.Etat != Echouee {
		t.Fatalf("un type annoncé sans voie doit échouer, la passe s'arrête en %s", x.Etat)
	}
	if x.Erreur == nil || x.Erreur.Code != codeAucunExecuteur {
		t.Fatalf("le refus doit nommer l'absence de voie, il rend %+v", x.Erreur)
	}
	if x.Erreur.NoeudID != "m" {
		t.Errorf("le refus doit nommer le nœud, il rend %q", x.Erreur.NoeudID)
	}
}

func TestLaVoieInjectéeEstJouéeEtLeSecretResteCache(t *testing.T) {
	EnregistrerTypeNoeud(TypeNoeud{
		Type:      "sonde_secrete",
		Intitule:  "Sonde",
		Assurance: Assure,
		Reglages: []Reglage{
			{Nom: "jeton", Type: reglageSecret, Obligatoire: true, Description: "le jeton de la boîte"},
			{Nom: "libellé", Type: reglageTexte, Description: "une étiquette lisible"},
		},
	}, func(ctx *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur) {
		jeton, ok := SecretTrouve(ctx, toString(reglages["jeton"]))
		if !ok {
			return nil, &TrameErreur{Code: codeReglageManquant, Message: "le secret nommé n'est pas connu de ce poste", Recu: toString(reglages["jeton"]), Champ: "reglages.jeton", Remediable: true}
		}
		return []Message{{Donnees: jeton}}, nil
	})

	trame := trameSimple([]Noeud{{ID: "s", Type: "sonde_secrete", Reglages: map[string]any{"jeton": "CLE_MAIL", "libellé": "la boîte"}}}, nil)
	opts := optsTest()
	opts.Secrets = map[string]string{"CLE_MAIL": "mot-de-passe"}

	x := Tisser(trame, nil, opts)
	if x.Etat != Achevee {
		t.Fatalf("la sonde doit tourner, elle rend %s : %+v", x.Etat, x.Erreur)
	}
	if x.Resultat != "mot-de-passe" {
		t.Errorf("la voie doit recevoir le secret résolu, elle rend %v", x.Resultat)
	}

	for _, et := range x.Etapes {
		if vu, presente := et.ReglagesVus["jeton"]; !presente || vu != secretOcculte {
			t.Errorf("le journal doit masquer le secret, il rend %v", et.ReglagesVus)
		}
		if vu, presente := et.ReglagesVus["libellé"]; !presente || vu != "la boîte" {
			t.Errorf("un réglage lisible doit rester lisible au journal, il rend %v", vu)
		}
	}

	xSansSecret := Tisser(trame, nil, optsTest())
	if xSansSecret.Etat != Echouee || xSansSecret.Erreur == nil || xSansSecret.Erreur.Code != codeReglageManquant {
		t.Errorf("un secret inconnu doit se refuser, il ne doit pas se jouer avec une chaîne vide : %+v", xSansSecret.Erreur)
	}
}

func TestLAnnulationCoupeSansRendreUnSucces(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple(
		[]Noeud{{ID: "a", Type: "texte", Reglages: map[string]any{"valeur": "un"}}, {ID: "b", Type: "texte", Reglages: map[string]any{"valeur": "deux"}}},
		[]Lien{{De: "a", Vers: "b"}})

	opts := optsTest()
	opts.Annulee = func() bool { return true }
	x := Tisser(trame, nil, opts)
	if x.Etat != Annulee {
		t.Fatalf("l'annulation doit se lire dans l'état, la passe rend %s", x.Etat)
	}
	if x.Resultat != nil {
		t.Errorf("une passe annulée ne rend pas de résultat, elle rend %v", x.Resultat)
	}
}

func TestLeDeclencheurSeNomme(t *testing.T) {
	typesDeBasePosés(t)

	if len(DeclencheursDisponibles()) < 4 {
		t.Errorf("les déclencheurs doivent être annoncés à la carte, ils sont %d", len(DeclencheursDisponibles()))
	}
	for _, d := range DeclencheursDisponibles() {
		if !declencheurConnu(d) {
			t.Errorf("le déclencheur « %s » se liste mais ne se reconnaît pas", d)
		}
	}
	if declencheurConnu("sur_lune") {
		t.Errorf("un déclencheur inventé ne doit pas se reconnaître")
	}
}
