package trame

import (
	"encoding/json"
	"strings"
	"testing"
)

// Les filets de cette page jugent le nœud désactivé et sa note. Le défaut d'où
// ils viennent : la page du canevas éteignait un nœud à l'écran sans jamais
// l'écrire, donc l'extinction mourait au premier enregistrement.

func etapeDeLaPasse(x *Execution, id string) *Etape {
	for i := range x.Etapes {
		if x.Etapes[i].NoeudID == id {
			return &x.Etapes[i]
		}
	}
	return nil
}

func TestLeNoeudDesactiveEstSauteEtNeCoupePasLaTrame(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			noeudTexte("t", "texte qui saute"),
			noeudTexte("u", "ligne tissée"),
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "u"}, {De: "u", Vers: "s"}})
	trame.Noeuds[1].Desactive = true

	x := Tisser(trame, "entrée", optsTest())

	if x.Etat != Achevee {
		t.Fatalf("la passe doit s'achever avec un nœud éteint, elle s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if x.Resultat != "ligne tissée" {
		t.Errorf("la sortie rend %v, attendu « ligne tissée » : le nœud éteint doit laisser passer ce qui lui arrive, pas couper la chaîne", x.Resultat)
	}
	etape := etapeDeLaPasse(x, "t")
	if etape == nil {
		t.Fatal("le nœud éteint ne laisse aucune étape : l'humain ne peut pas savoir qu'il a été sauté")
	}
	if etape.Etat != Desactivee {
		t.Errorf("l'étape du nœud éteint rend %q, attendu %q : achevée ment sur ce qui a été joué, échouée crie au dégât", etape.Etat, Desactivee)
	}
	if etape.Motif == "" {
		t.Error("l'étape du nœud éteint ne dit aucun motif : la supervision verrait un état inconnu sans l'expliquer")
	}
	if etape.MessagesRecus != 1 || etape.MessagesRendus != 1 {
		t.Errorf("le nœud éteint rend %d reçu / %d rendu, attendu 1 / 1 : ce qui arrive doit repartir", etape.MessagesRecus, etape.MessagesRendus)
	}
	if etape.ReglagesVus != nil {
		t.Errorf("le nœud éteint rend des réglages lus (%v) : sa voie n'est pas jouée, ses réglages n'ont rien été", etape.ReglagesVus)
	}
}

func TestUnNoeudDesactiveNeComptePasDEtape(t *testing.T) {
	typesDeBasePosés(t)

	// Le budget juge des voies jouées. Six nœuds dont quatre éteints tiennent
	// sous un budget de deux : si l'extinction consommait une étape, la trame
	// s'arrêterait en « budget épuisé » sans avoir joué grand-chose.
	ids := []string{"a", "b", "c", "d", "e2", "f"}
	noeuds := make([]Noeud, 0, len(ids))
	for i, id := range ids {
		noeuds = append(noeuds, Noeud{ID: id, Type: "texte", Desactive: true, Reglages: map[string]any{"valeur": ids[i]}})
	}
	noeuds[0].Desactive = false
	noeuds[len(noeuds)-1].Desactive = false

	liens := make([]Lien, 0, len(ids)-1)
	for i := 1; i < len(ids); i++ {
		liens = append(liens, Lien{De: ids[i-1], Vers: ids[i]})
	}

	opts := optsTest()
	opts.BudgetEtapes = 2
	x := Tisser(trameSimple(noeuds, liens), "entrée", opts)

	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v — les quatre nœuds éteints ont-ils mangé le budget ?", x.Etat, x.Erreur)
	}
	eteintes := 0
	for _, e := range x.Etapes {
		if e.Etat == Desactivee {
			eteintes++
		}
	}
	if eteintes != 4 {
		t.Errorf("la passe rend %d étapes désactivées, 4 attendues", eteintes)
	}
}

func TestLeReglageObligatoireNeBloquePasUnNoeudEteint(t *testing.T) {
	typesDeBasePosés(t)

	// Éteindre un nœud pendant sa saisie doit laisser tourner la procédure : un
	// réglage obligatoire vide est justement ce qui reste quand on renonce à une
	// brique en cours de montage.
	eteint := Noeud{ID: "a", Type: "texte", Desactive: true}
	if e := trameSimple([]Noeud{eteint, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}}).ValiderTrame(); e != nil {
		t.Errorf("un nœud éteint au réglage obligatoire vide est refusé (%s : %s) : il ne se joue pas, il n'a rien à régler", e.Code, e.Message)
	}

	allume := Noeud{ID: "a", Type: "texte"}
	e := trameSimple([]Noeud{allume, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}}).ValiderTrame()
	if e == nil {
		t.Error("le même nœud ALLUMÉ au réglage vide doit rester refusé : la dispense ne vaut que pour l'extinction")
	} else if e.Code != codeReglageManquant {
		t.Errorf("le nœud allumé refuse avec %q, attendu %q", e.Code, codeReglageManquant)
	}

	inconnu := Noeud{ID: "a", Type: "pas-un-type", Desactive: true}
	e = trameSimple([]Noeud{inconnu}, nil).ValiderTrame()
	if e == nil || e.Code != codeTypeInconnu {
		t.Errorf("un nœud éteint de type inconnu rend %v, attendu un refus %q : l'extinction ne rend pas un type inventé connaisable", e, codeTypeInconnu)
	}

	reglageEnTrop := Noeud{ID: "a", Type: "texte", Desactive: true, Reglages: map[string]any{"valeur": "x", "champ-fantome": "y"}}
	e = trameSimple([]Noeud{reglageEnTrop}, nil).ValiderTrame()
	if e == nil || e.Code != codeReglageInconnu {
		t.Errorf("un réglage inconnu sur un nœud éteint rend %v, attendu un refus %q : la trame promettrait une option que personne ne lit", e, codeReglageInconnu)
	}
}

func TestDesactiverChangeLEmpreinteEteindreRienNon(t *testing.T) {
	typesDeBasePosés(t)

	sansChamp := trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	eteintFalse := trameSimple([]Noeud{{ID: "a", Type: "texte", Desactive: false, Reglages: map[string]any{"valeur": "x"}}, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	if empreinteDeTest(t, sansChamp) != empreinteDeTest(t, eteintFalse) {
		t.Errorf("une trame sans le champ et une trame au champ faux ont des empreintes différentes (%s contre %s) : tout passé re-naîtrait sous une signature neuve au premier relèvement du magasin", empreinteDeTest(t, sansChamp), empreinteDeTest(t, eteintFalse))
	}

	eteintTrue := trameSimple([]Noeud{{ID: "a", Type: "texte", Desactive: true, Reglages: map[string]any{"valeur": "x"}}, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	if empreinteDeTest(t, eteintTrue) == empreinteDeTest(t, sansChamp) {
		t.Error("éteindre un nœud ne change pas l'empreinte : la passe d'une procédure qu'on vient de modifier se dirait « déjà connue » et ne se rejouerait pas")
	}

	avecNote := trameSimple([]Noeud{{ID: "a", Type: "texte", Note: "en attente", Reglages: map[string]any{"valeur": "x"}}, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	if empreinteDeTest(t, avecNote) == empreinteDeTest(t, sansChamp) {
		t.Error("la note ne change pas l'empreinte : deux procédures ne se distingueraient plus à la note près")
	}

	noteVide := trameSimple([]Noeud{{ID: "a", Type: "texte", Note: "", Reglages: map[string]any{"valeur": "x"}}, {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	if empreinteDeTest(t, noteVide) != empreinteDeTest(t, sansChamp) {
		t.Error("une note vide change l'empreinte : écrire puis effacer une note laisserait la procédure sous une signature qu'elle n'a jamais eue")
	}
}

// TestLesChampsDuNoeudEteintNeSontPasEcritsQuandIlsSontVides est le seul juge de
// l'omission : sans elle, les deux clés entrent dans le JSON de TOUTES les trames,
// donc l'empreinte de chaque procédure rangée avant ce changement se met à bouger,
// et ses passes re-naissent. Deux structures de Go qui marshalent les mêmes clés
// rendent la même empreinte entre elles : aucune comparaison de deux nœuds ne peut
// attraper cette casse, il faut regarder les octets et une signature figée.
func TestLesChampsDuNoeudEteintNeSontPasEcritsQuandIlsSontVides(t *testing.T) {
	typesDeBasePosés(t)

	octets, err := json.Marshal(trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}}).Noeuds)
	if err != nil {
		t.Fatalf("les nœuds ne se marshallent pas : %v", err)
	}
	for _, cle := range []string{`"desactive"`, `"note"`} {
		if strings.Contains(string(octets), cle) {
			t.Errorf("un nœud ordinaire marshalle la clé %s : l'empreinte de toute procédure rangée avant ce changement se met à bouger, et ses passes re-naîtraient", cle)
		}
	}

	const signatureDeReference = "0431528d3ebe8a8077fc83bb1f87e49977510b8fc146f2f444c8ed5d04b5ae0b"
	trame := trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	if e := empreinteDeTest(t, trame); !strings.HasPrefix(e, signatureDeReference) {
		t.Errorf("l'empreinte de la trame de référence commence par %s, attendu %s : cette signature est celle d'une procédure rangée AVANT les deux champs. Si le changement est voulu (la forme de l'empreinte change), la référence se relit sur la passe du magasin, elle ne se re-fige pas a l'aveugle", e[:12], signatureDeReference[:12])
	}
}

func TestUnNoeudEteintSurUnEmbranchementNePerdPasLesRejetes(t *testing.T) {
	typesDeBasePosés(t)
	typesDeLogiquePosés(t)

	// « limiter » rend ses quatre messages : deux par sa sortie, deux par le port
	// « rejetes ». Les DEUX nœuds éteints qui suivent les reçoivent donc tous —
	// compter un seul message aurait raconté l'embranchement au lieu de le mesurer.
	trame := trameSimple(
		[]Noeud{
			noeudTexte("t", "un,deux,trois,quatre"),
			{ID: "d", Type: "separer", Reglages: map[string]any{"separes_par": ","}},
			{ID: "l", Type: "limiter", Reglages: map[string]any{"au_plus": 2}},
			{ID: "o", Type: "limiter", Desactive: true, Reglages: map[string]any{"au_plus": 99}},
			{ID: "p", Type: "limiter", Desactive: true, Reglages: map[string]any{"au_plus": 99}},
			{ID: "s", Type: "sortie"},
		},
		[]Lien{
			{De: "t", Vers: "d"},
			{De: "d", Vers: "l"},
			{De: "l", Vers: "o"},
			{De: "l", Sortie: "rejetes", Vers: "o"},
			{De: "o", Vers: "p"},
			{De: "o", Sortie: "rejetes", Vers: "p"},
			{De: "p", Vers: "s"},
		})

	x := Tisser(trame, "départ", optsTest())

	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	for _, id := range []string{"o", "p"} {
		etape := etapeDeLaPasse(x, id)
		if etape == nil {
			t.Fatalf("le nœud éteint %q ne laisse aucune étape", id)
		}
		if etape.MessagesRecus != 4 || etape.MessagesRendus != 4 {
			t.Errorf("le nœud éteint %q rend %d reçu / %d rendu, attendu 4 / 4 : les messages arrivés par le port « rejetes » doivent repartir", id, etape.MessagesRecus, etape.MessagesRendus)
		}
		if etape.Rendu == nil {
			t.Fatalf("le nœud éteint %q ne rend rien à la supervision : ses quatre messages traversants doivent être lisibles", id)
		}
		if rendu, ok := etape.Rendu.([]any); ok {
			for _, un := range rendu {
				if vu, ok := un.(map[string]any); ok {
					if p, trouve := vu["sortie"]; trouve && p != "sortie" {
						t.Errorf("au nœud %q, un message traversant ressort par le port %v : les liens d'un nœud éteint se branchent sur sa sortie unique, il repartirait nulle part", id, p)
					}
				}
			}
		}
	}
	if x.Resultat == nil {
		t.Error("la sortie de la passe est vide : la chaîne s'est arrêtée au nœud éteint")
	}
}

func TestLeDernierNoeudEteintLaissePasserCeQuilRecoit(t *testing.T) {
	typesDeBasePosés(t)

	// Éteindre le dernier maillon d'une procédure ne doit pas la faire rendre
	// rien : ce qui arrivait à la brique traversée est ce que rend la passe.
	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			noeudTexte("t", "valeur rendue"),
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "s"}})
	trame.Noeuds[2].Desactive = true

	x := Tisser(trame, "entrée", optsTest())

	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if x.Resultat != "valeur rendue" {
		t.Errorf("la passe rend %v, attendu « valeur rendue » : la sortie éteinte doit laisser passer ce qu'elle reçoit", x.Resultat)
	}
	if etape := etapeDeLaPasse(x, "s"); etape != nil && (etape.MessagesRecus != 1 || etape.MessagesRendus != 1) {
		t.Errorf("la sortie éteinte rend %d reçu / %d rendu, attendu 1 / 1", etape.MessagesRecus, etape.MessagesRendus)
	}
}

func TestUnNoeudEteintQuiNeRecoitRienNeCompteRien(t *testing.T) {
	typesDeBasePosés(t)
	typesDeLogiquePosés(t)

	// « limiter » à zéro ne rend rien par son port de sortie : le nœud éteint
	// branché dessus ne reçoit aucun message. La voie principale invente un
	// message vide, parce qu'une voie s'appelle avec des messages ; l'extinction
	// n'appelle aucune voie et n'invente donc rien : ses comptes disent zéro.
	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "l", Type: "limiter", Reglages: map[string]any{"au_plus": 0}},
			{ID: "s", Type: "sortie"},
			noeudTexte("z", "brique jouee en dernier"),
		},
		[]Lien{
			{De: "e", Vers: "l"},
			{De: "l", Sortie: "rejetes", Vers: "s"},
			{De: "l", Vers: "z"},
		})
	trame.Noeuds[3].Desactive = true

	x := Tisser(trame, "entrée", optsTest())

	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	etape := etapeDeLaPasse(x, "z")
	if etape == nil {
		t.Fatal("le nœud éteint joué en dernier ne laisse aucune étape")
	}
	if etape.MessagesRecus != 0 || etape.MessagesRendus != 0 {
		t.Errorf("le nœud éteint rendu %d reçu / %d rendu, attendu 0 / 0 : rien n'est arrivé, la supervision ne doit pas voir un message inventé", etape.MessagesRecus, etape.MessagesRendus)
	}
}

func TestLaNoteDuNoeudSeRangeEtSeRelit(t *testing.T) {
	typesDeBasePosés(t)

	trame := trameSimple([]Noeud{noeudTexte("a", "x"), {ID: "s", Type: "sortie"}}, []Lien{{De: "a", Vers: "s"}})
	trame.Noeuds[0].Note = "revoir ce texte"
	trame.Noeuds[0].Desactive = true

	octets, err := json.Marshal(trame.Noeuds)
	if err != nil {
		t.Fatalf("les nœuds ne se marshallent pas : %v", err)
	}
	var relus []Noeud
	if err := json.Unmarshal(octets, &relus); err != nil {
		t.Fatalf("les nœuds ne se relisent pas : %v", err)
	}
	if len(relus) != 2 {
		t.Fatalf("la relecture rend %d nœuds, 2 attendus", len(relus))
	}
	if relus[0].Note != "revoir ce texte" {
		t.Errorf("la note relue rend %q, attendu « revoir ce texte » : la note s'efface au rechargement", relus[0].Note)
	}
	if !relus[0].Desactive {
		t.Error("le nœud relu n'est plus éteint : l'extinction s'efface au rechargement, le défaut d'origine de cette tranche")
	}
	if strings.Contains(string(octets), `"note":null`) {
		t.Error("une note se marshalle en null : la page relirait une valeur absente comme un texte")
	}
}
