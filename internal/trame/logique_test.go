package trame

import (
	"strings"
	"testing"
)

// Les filets de ce fichier jugent deux choses que les filets d'avant ne jugeaient
// pas : le routage par port nommé, et le nœud qui voit la liste entière.
//
// Le routage a été trouvé par la relecture, pas par un filet : un nœud à deux
// sorties rendait sur ses DEUX ports, et la trame d'essai d'avant ne reliait
// qu'une seule branche. Un filet qui ne relie pas la branche d'à côté ne peut pas
// voir que le message y est aussi allé.

func typesDeLogiquePosés(t *testing.T) {
	t.Helper()
	EnregistrerLesTypesDeBase()
	EnregistrerLesTypesDeLaLogique()
	t.Cleanup(func() {
		for _, tp := range []string{"entree", "transformer", "texte", "attendre", "condition",
			"sortie", "publier", "trier", "filtrer", "compter", "recueillir", "separer",
			"ecrire_champ", "limiter", "attendre_jusqu_a"} {
			DesactiverTypeNoeud(tp)
		}
	})
}

// trameDUnNoeud pose entree → nœud. Un nœud ne reçoit l'entrée de la passe QUE par
// le nœud « entree » : écrit seul, il recevrait un message vide et le filet
// jugerait la fixture, pas la voie.
func trameDUnNoeud(typeNoeud, id string, reglages map[string]any) *Trame {
	return trameSimple(
		[]Noeud{{ID: "e", Type: "entree"}, {ID: id, Type: typeNoeud, Reglages: reglages}},
		[]Lien{{De: "e", Vers: id}})
}

// etapeDu nomme l'étape d'un nœud, et échoue si elle manque.
func etapeDu(t *testing.T, x *Execution, noeud string) Etape {
	t.Helper()
	for _, et := range x.Etapes {
		if et.NoeudID == noeud {
			return et
		}
	}
	t.Fatalf("aucune étape pour le nœud %s dans %d étapes", noeud, len(x.Etapes))
	return Etape{}
}

// rendusPortes rend les messages rendus par un nœud sous la forme « texte@port »,
// dans l'ordre de la passe. C'est la seule façon de voir par quel port un message
// est parti : le compte des messages, lui, ne le dit pas.
func rendusPortes(t *testing.T, x *Execution, noeud string) []string {
	t.Helper()
	et := etapeDu(t, x, noeud)
	lu, ok := et.Rendu.([]any)
	if !ok {
		t.Fatalf("le nœud %s rend %T, attendu une liste : un nœud à deux ports rend ses ports", noeud, et.Rendu)
	}
	textes := make([]string, 0, len(lu))
	for _, v := range lu {
		if carte, ok := v.(map[string]any); ok {
			textes = append(textes, toString(carte["donnees"])+"@"+toString(carte["sortie"]))
			continue
		}
		textes = append(textes, toString(v)+"@")
	}
	return textes
}

// TestLaSortieNommeeNeDebordePasSurLautreBranche est le filet qui manquait : les
// DEUX branches sont reliées, sinon un débordement passe inaperçu.
func TestLaSortieNommeeNeDebordePasSurLautreBranche(t *testing.T) {
	typesDeLogiquePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "c", Type: "condition", Reglages: map[string]any{"motif": "urgent"}},
			{ID: "pris", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": "|"}},
			{ID: "laisses", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": "|"}},
		},
		[]Lien{
			{De: "e", Vers: "c"},
			{De: "c", Vers: "pris"},
			{De: "c", Sortie: "rejetes", Vers: "laisses"},
		})

	x := Tisser(trame, []any{"un mail urgent", "une pub", "encore urgent"}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}

	// La condition a bien rendu deux ports.
	if pr := rendusPortes(t, x, "c"); len(pr) != 3 {
		t.Errorf("la condition rend %d messages, 3 attendus sur les deux ports : %v", len(pr), pr)
	}

	if pris, ok := etapeDu(t, x, "pris").Rendu.(string); !ok || pris != "un mail urgent|encore urgent" {
		t.Errorf("la branche retenue a reçu %v, attendu les deux mails urgents", etapeDu(t, x, "pris").Rendu)
	}
	if laisses, ok := etapeDu(t, x, "laisses").Rendu.(string); !ok || laisses != "une pub" {
		t.Errorf("la branche des écartés a reçu %v, attendu « une pub » seul", etapeDu(t, x, "laisses").Rendu)
	}
}

// TestUnNoeudDeTriVoitLaListeEntiere juge le nœud VoirLaListe : un tri joué message par
// message ne peut rien ranger.
func TestUnNoeudDeTriVoitLaListeEntiere(t *testing.T) {
	typesDeLogiquePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "t", Type: "trier"},
			{ID: "s", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": ","}},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "s"}})

	x := Tisser(trame, []any{"c", "a", "b"}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if x.Resultat != "a,b,c" {
		t.Errorf("le tri rend %v, attendu a,b,c", x.Resultat)
	}

	if et := etapeDu(t, x, "t"); et.MessagesRecus != 3 {
		t.Errorf("le tri a reçu %d messages, 3 attendus : un nœud VoirLaListe doit voir la liste entière", et.MessagesRecus)
	}
}

func TestLeTriDecroissantEtLaLimite(t *testing.T) {
	typesDeLogiquePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "t", Type: "trier", Reglages: map[string]any{"croissant": false, "limite": 2}},
			{ID: "s", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": ","}},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "s"}})

	x := Tisser(trame, []any{"c", "a", "b"}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if x.Resultat != "c,b" {
		t.Errorf("le tri décroissant borné rend %v, attendu c,b", x.Resultat)
	}
}

func TestLeFiltreEcarteLesDoublonsParLePortNomme(t *testing.T) {
	typesDeLogiquePosés(t)

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "f", Type: "filtrer", Reglages: map[string]any{"conserver": "premiers"}},
			{ID: "g", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": "|"}},
			{ID: "d", Type: "recueillir", Reglages: map[string]any{"forme": "un_texte", "separateur": "|"}},
		},
		[]Lien{
			{De: "e", Vers: "f"},
			{De: "f", Vers: "g"},
			{De: "f", Sortie: "rejetes", Vers: "d"},
		})

	x := Tisser(trame, []any{"alpha", "beta", "alpha"}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}

	if gardes, ok := etapeDu(t, x, "g").Rendu.(string); !ok || gardes != "alpha|beta" {
		t.Errorf("les gardés rendent %v, attendu alpha|beta", etapeDu(t, x, "g").Rendu)
	}
	if doubles, ok := etapeDu(t, x, "d").Rendu.(string); !ok || doubles != "alpha" {
		t.Errorf("les écartés rendent %v, attendu alpha : le doublon doit sortir par son port", etapeDu(t, x, "d").Rendu)
	}

	// Le réglage illisible se nomme, il ne rend pas un tri silencieusement faux.
	x2 := Tisser(trameDUnNoeud("filtrer", "f", map[string]any{"conserver": "le-reste"}),
		[]any{"a"}, optsTest())
	if x2.Erreur == nil || x2.Erreur.Code != codeReglageIlleisible {
		t.Errorf("un choix de conservation inconnu doit se nommer, il rend %+v", x2.Erreur)
	}
}

func TestLeCompteGroupeParChamp(t *testing.T) {
	typesDeLogiquePosés(t)

	lu := Tisser(trameDUnNoeud("compter", "c", map[string]any{"par_champ": "boite"}),
		[]any{
			map[string]any{"boite": "factures", "sujet": "total"},
			map[string]any{"boite": "factures", "sujet": "relance"},
			map[string]any{"boite": "amis", "sujet": "bonjour"},
		}, optsTest())
	if lu.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", lu.Etat, lu.Erreur)
	}

	groupes, ok := lu.Resultat.([]any)
	if !ok {
		t.Fatalf("le compte rend %T, attendu une liste d'un message par groupe", lu.Resultat)
	}
	if len(groupes) != 2 {
		t.Fatalf("le compte rend %d groupes, 2 attendus", len(groupes))
	}
	premier, ok := groupes[0].(map[string]any)
	if !ok {
		t.Fatalf("le premier groupe est %T", groupes[0])
	}
	if premier["groupe"] != "factures" {
		t.Errorf("le premier groupe nomme %v, attendu factures (l'ordre d'arrivée fait foi)", premier["groupe"])
	}
	if entier(premier["nombre"]) != 2 {
		t.Errorf("le groupe factures compte %v, attendu 2", premier["nombre"])
	}
	if !strings.Contains(toString(premier["premier"]), "total") {
		t.Errorf("le résumé doit nommer le premier message vu, il rend %v", premier["premier"])
	}

	// Sans champ de regroupement, un seul groupe rend le compte de toute la file.
	lu2 := Tisser(trameDUnNoeud("compter", "c", nil), []any{"a", "b", "c"}, optsTest())
	if unique, ok := lu2.Resultat.(map[string]any); !ok {
		t.Fatalf("sans regroupement la passe rend %T, attendu UN seul résumé", lu2.Resultat)
	} else if entier(unique["nombre"]) != 3 {
		t.Errorf("le compte sans regroupement rend %v, attendu 3", unique["nombre"])
	}
}

func TestRassemblerEtSeparerSeRepondent(t *testing.T) {
	typesDeLogiquePosés(t)

	// Rassembler en une liste.
	lu := Tisser(trameDUnNoeud("recueillir", "r", map[string]any{"forme": "une_liste"}),
		[]any{"un", "deux"}, optsTest())
	if lu.Etat != Achevee {
		t.Fatalf("rassembler s'arrête en %s : %+v", lu.Etat, lu.Erreur)
	}
	if liste, ok := lu.Resultat.([]any); !ok || len(liste) != 2 {
		t.Errorf("rassembler rend %T de %v, attendu une liste de 2", lu.Resultat, lu.Resultat)
	}

	// Le compte, l'autre forme demandée par la trame d'à côté.
	lu2 := Tisser(trameDUnNoeud("recueillir", "r", map[string]any{"forme": "un_compte"}),
		[]any{"un", "deux", "trois"}, optsTest())
	if entier(lu2.Resultat) != 3 {
		t.Errorf("le compte rend %v, attendu 3", lu2.Resultat)
	}

	// Séparer une liste : un message par élément, avec son rang.
	lu3 := Tisser(trameDUnNoeud("separer", "s", nil), []any{[]any{"x", "y", "z"}}, optsTest())
	if lu3.Etat != Achevee {
		t.Fatalf("séparer s'arrête en %s : %+v", lu3.Etat, lu3.Erreur)
	}
	if n := len(retourDeListe(lu3.Resultat)); n != 3 {
		t.Errorf("séparer rend %d messages, 3 attendus : la liste d'un modèle ne devient pas une boucle", n)
	}

	// Couper un texte, les vides s'écartent.
	lu4 := Tisser(trameDUnNoeud("separer", "s", map[string]any{"separes_par": ";"}),
		"a;b;;c", optsTest())
	if n := len(retourDeListe(lu4.Resultat)); n != 3 {
		t.Errorf("couper par « ; » rend %d messages, 3 attendus : %v", n, lu4.Resultat)
	}

	// La forme inconnue se nomme.
	lu5 := Tisser(trameDUnNoeud("recueillir", "r", map[string]any{"forme": "en_vrac"}),
		[]any{"un"}, optsTest())
	if lu5.Erreur == nil || lu5.Erreur.Code != codeReglageIlleisible {
		t.Errorf("une forme inconnue doit se nommer, elle rend %+v", lu5.Erreur)
	}
}

func TestEcrireUnChampGardeLesAutres(t *testing.T) {
	typesDeLogiquePosés(t)

	lu := Tisser(trameDUnNoeud("ecrire_champ", "w",
		map[string]any{"champ": "traite", "valeur": "oui"}),
		[]any{map[string]any{"sujet": "total"}}, optsTest())
	if lu.Etat != Achevee {
		t.Fatalf("écrire un champ s'arrête en %s : %+v", lu.Etat, lu.Erreur)
	}
	objet, ok := lu.Resultat.(map[string]any)
	if !ok {
		t.Fatalf("le message rendu est %T, attendu une carte", lu.Resultat)
	}
	if objet["traite"] != "oui" {
		t.Errorf("le champ posé rend %v, attendu oui", objet["traite"])
	}
	if objet["sujet"] != "total" {
		t.Errorf("le champ d'avant a disparu : %v", objet)
	}

	lu2 := Tisser(trameDUnNoeud("ecrire_champ", "w", map[string]any{"valeur": "x"}),
		[]any{"un"}, optsTest())
	if lu2.Erreur == nil || lu2.Erreur.Code != codeReglageManquant {
		t.Errorf("un champ sans nom doit se nommer, il rend %+v", lu2.Erreur)
	}
}

func TestLaLimiteEtLaPorteComptentLesDeuxBranches(t *testing.T) {
	typesDeLogiquePosés(t)

	lu := Tisser(trameDUnNoeud("limiter", "l", map[string]any{"au_plus": 2}),
		[]any{"un", "deux", "trois", "quatre"}, optsTest())
	if lu.Etat != Achevee {
		t.Fatalf("limiter s'arrête en %s : %+v", lu.Etat, lu.Erreur)
	}

	textes := rendusPortes(t, lu, "l")
	if len(textes) != 4 {
		t.Fatalf("limiter rend %d messages, 4 attendus sur les deux ports : %v", len(textes), textes)
	}
	rejetes := 0
	for _, s := range textes {
		if strings.HasSuffix(s, "@rejetes") {
			rejetes++
		}
	}
	if rejetes != 2 {
		t.Errorf("%d messages portent le port « rejetes », 2 attendus : %v", rejetes, textes)
	}

	// La porte : trop court, tout sort par le port des écartés. Un succès muet
	// ferait croire que le lot est arrivé.
	lu2 := Tisser(trameDUnNoeud("attendre_jusqu_a", "p", map[string]any{"au_moins": 3}),
		[]any{"un", "deux"}, optsTest())
	if lu2.Etat != Achevee {
		t.Fatalf("la porte s'arrête en %s", lu2.Etat)
	}
	attendus := rendusPortes(t, lu2, "p")
	if len(attendus) != 2 {
		t.Fatalf("la porte rend %d messages, 2 attendus : %v", len(attendus), attendus)
	}
	for _, s := range attendus {
		if !strings.HasSuffix(s, "@rejetes") {
			t.Errorf("la porte trop courte rend %q, attendu le port « rejetes »", s)
		}
	}

	// Assez longue, elle rend par le port unique.
	lu3 := Tisser(trameDUnNoeud("attendre_jusqu_a", "p", map[string]any{"au_moins": 2}),
		[]any{"un", "deux"}, optsTest())
	for _, s := range rendusPortes(t, lu3, "p") {
		if strings.HasSuffix(s, "@rejetes") {
			t.Errorf("la porte ouverte rend %q, attendu le port unique", s)
		}
	}
}

// TestLeNoeudAgregueCompteUneEtape juge le budget sous l'agrégation : une voie
// VoirLaListe compte UNE étape, sinon le budget jugerait des messages et non des voies.
func TestLeNoeudAgregueCompteUneEtape(t *testing.T) {
	typesDeLogiquePosés(t)

	messages := make([]any, 0, 40)
	for i := 0; i < 40; i++ {
		messages = append(messages, "m"+itoa(i))
	}

	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "t", Type: "trier"},
			{ID: "c", Type: "compter"},
			{ID: "r", Type: "recueillir"},
		},
		[]Lien{{De: "e", Vers: "t"}, {De: "t", Vers: "c"}, {De: "c", Vers: "r"}})

	opts := optsTest()
	opts.BudgetEtapes = 4
	x := Tisser(trame, messages, opts)
	if x.Etat != Achevee {
		t.Fatalf("quatre voies pour un budget de 4 doivent passer, la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
}

// TestLeBudgetEtLAnnulationValentSousLAgregation : la garde ne se négocie pas
// selon la forme du nœud.
//
// Le filet d'annulation pose le nœud d'agrégation en SOURCE, sans lien entrant.
// Relié derrière « entree », c'est le nœud ordinaire qui coupe le premier, et la
// garde de la voie agrège ne se joue jamais : le test passait pour la mauvaise
// raison, et retirer cette garde le laissait vert.
func TestLeBudgetEtLAnnulationValentSousLAgregation(t *testing.T) {
	typesDeLogiquePosés(t)

	trame := trameDUnNoeud("trier", "t", nil)

	opts := optsTest()
	opts.BudgetEtapes = 1
	x := Tisser(trame, []any{"a", "b"}, opts)
	if x.Etat != BudgetEpuise {
		t.Errorf("le budget doit couper aussi un nœud VoirLaListe, la passe s'arrête en %s", x.Etat)
	}

	// Le nœud agrège est seul et donc premier : seule sa propre garde peut couper.
	trameSeule := trameSimple([]Noeud{{ID: "t", Type: "trier"}}, nil)
	opts2 := optsTest()
	opts2.Annulee = func() bool { return true }
	x2 := Tisser(trameSeule, []any{"a", "b"}, opts2)
	if x2.Etat != Annulee {
		t.Errorf("l'annulation doit couper un nœud VoirLaListe dès son entrée, la passe s'arrête en %s", x2.Etat)
	}
	if len(x2.Etapes) != 1 {
		t.Errorf("la passe annulée rend %d étapes, 1 attendue : l'annulation ne rend pas un succès", len(x2.Etapes))
	}
}

// TestLeRegistreDistingueLAggregation : un nœud VoirLaListe se lit au registre, sinon
// l'interface à nœuds ne peut pas dire qu'il voit la file entière.
func TestLeRegistreDistingueLAggregation(t *testing.T) {
	typesDeLogiquePosés(t)

	agreges, normaux := 0, 0
	for _, tp := range TypesDuRegistre() {
		if tp.VoirLaListe {
			agreges++
			continue
		}
		normaux++
	}
	if agreges != 6 {
		t.Errorf("%d types déclarent voir la file entière, 6 attendus", agreges)
	}
	if normaux == 0 {
		t.Error("aucun type ordinaire au registre : l'aller-retour par message ne se joue plus")
	}
}

// TestLeChampSeLitDansLesDeuxFormes de carte : un objet relu du magasin est passé
// par le JSON, ses clés ne sont plus des chaînes Go.
func TestLeChampSeLitDansLesDeuxFormes(t *testing.T) {
	v, ok := champDe(map[string]any{"a": 1}, "a")
	if !ok || entier(v) != 1 {
		t.Errorf("la carte à clés lues rend %v, %v", v, ok)
	}
	v2, ok2 := champDe(map[any]any{"a": 2}, "a")
	if !ok2 || entier(v2) != 2 {
		t.Errorf("la carte à clés quelconques rend %v, %v", v2, ok2)
	}
	v3, ok3 := champDe([]any{"x", "y"}, "1")
	if !ok3 || v3 != "y" {
		t.Errorf("la liste indexée rend %v, %v", v3, ok3)
	}
	if _, ok4 := champDe("du texte", "a"); ok4 {
		t.Error("un texte n'a pas de champ : il doit rendre faux, pas un zéro")
	}
}

// TestLeRenduDUnSeulMessageSeRendNu : un nœud à port unique rend sa matière nue,
// comme la sortie de la passe. Sinon la page de supervision afficherait une carte
// là où la trame a posé un texte.
func TestLeRenduDUnSeulMessageSeRendNu(t *testing.T) {
	typesDeLogiquePosés(t)

	x := Tisser(trameDUnNoeud("texte", "t", map[string]any{"valeur": "bonjour"}), nil, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if got := etapeDu(t, x, "t").Rendu; got != "bonjour" {
		t.Errorf("le rendu d'un message unique rend %T de %v, attendu le texte nu", got, got)
	}

	// Un nœud à deux ports rend ses ports, même avec un seul message.
	x2 := Tisser(trameDUnNoeud("limiter", "l", map[string]any{"au_plus": 0}),
		[]any{"un"}, optsTest())
	if got := etapeDu(t, x2, "l").Rendu; got == nil {
		t.Error("un nœud à deux ports ne doit pas rendre rien")
	} else if _, ok := got.([]any); !ok {
		t.Errorf("le rendu d'un nœud à ports rend %T, attendu une liste portés", got)
	}
}

// TestGarderLeDernierRemplaceLePremier : « derniers » est l'autre moitié du réglage
// de conservation. Un filet qui ne joue que « premiers » laisse la branche inerte
// sans le dire. Il faut un VRAI doublon : trois textes distincts ne sont pas des
// doublons, et le filet passerait sans rien juger.
func TestGarderLeDernierRemplaceLePremier(t *testing.T) {
	typesDeLogiquePosés(t)

	x := Tisser(trameDUnNoeud("filtrer", "f",
		map[string]any{"par_champ": "cle", "conserver": "derniers"}),
		[]any{
			map[string]any{"cle": "a", "sujet": "le premier"},
			map[string]any{"cle": "b", "sujet": "le seul"},
			map[string]any{"cle": "a", "sujet": "le dernier"},
		}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("la passe s'arrête en %s : %+v", x.Etat, x.Erreur)
	}

	gardés, écartés := 0, 0
	var sujets []string
	for _, v := range rendusPortes(t, x, "f") {
		texte, port, _ := strings.Cut(v, "@")
		if port == "rejetes" {
			écartés++
			if !strings.Contains(texte, "le premier") {
				t.Errorf("l'écarté est %q, attendu le premier arrivé", texte)
			}
			continue
		}
		gardés++
		sujets = append(sujets, texte)
	}
	if gardés != 2 || écartés != 1 {
		t.Errorf("%d gardés et %d écartés, attendu 2 et 1 : le doublon n'a pas été remplacé", gardés, écartés)
	}
	if len(sujets) == 2 && !strings.Contains(sujets[1], "le dernier") {
		t.Errorf("le doublon gardé est %q, attendu le dernier arrivé", sujets[1])
	}
}

// TestLesPortsExistentOuNexistentPas : un type qui ne déclare qu'un port ne rend
// pas sur « rejetes ». Le registre est la seule source de vérité de l'interface à
// nœuds : un port inventé y ouvrirait une branche que rien ne remplit.
func TestLesPortsExistentOuNexistentPas(t *testing.T) {
	typesDeLogiquePosés(t)

	àPorts := map[string]bool{"condition": true, "filtrer": true,
		"limiter": true, "attendre_jusqu_a": true}
	nommés, simples := 0, 0
	for _, tp := range TypesDuRegistre() {
		aLePortEcarte := contient(tp.Sorties, "rejetes")
		if aLePortEcarte != àPorts[tp.Type] {
			t.Errorf("le type %s déclare le port « rejetes » = %v, attendu %v",
				tp.Type, aLePortEcarte, àPorts[tp.Type])
		}
		if aLePortEcarte {
			nommés++
			continue
		}
		if len(tp.Sorties) != 1 || tp.Sorties[0] != sortieUnique {
			t.Errorf("le type %s rend %v, attendu le seul port unique", tp.Type, tp.Sorties)
		}
		simples++
	}
	if nommés != 4 {
		t.Errorf("%d types ouvrent le port des écartés, 4 attendus", nommés)
	}
	if simples < 10 {
		t.Errorf("%d types à port unique, attendu assez pour que le port nommé reste l'exception", simples)
	}
}

// TestLeRegistreRemplitLePortUnique : un type qui ne nomme ni entrée ni sortie
// (le cas du nœud « sortie ») ressort du registre avec le port unique, et rien
// d'autre. Sans ce filet, le défaut du registre n'est jugé par personne : le
// premier jeu du banc a laisse « le registre invente un second port » VERT.
func TestLeRegistreRemplitLePortUnique(t *testing.T) {
	typesDeBasePosés(t)

	EnregistrerTypeNoeud(TypeNoeud{
		Type:      "nu-de-reglages",
		Intitule:  "Nœud nu",
		Sorties:   nil,
		Entrees:   nil,
		Assurance: Assure,
	}, func(*Contexte, map[string]any, []Message) ([]Message, *TrameErreur) { return nil, nil })
	t.Cleanup(func() { DesactiverTypeNoeud("nu-de-reglages") })

	for _, tp := range TypesDuRegistre() {
		if tp.Type != "nu-de-reglages" {
			continue
		}
		if len(tp.Sorties) != 1 || tp.Sorties[0] != sortieUnique {
			t.Errorf("un type nu ressort avec %v, attendu le seul port unique", tp.Sorties)
		}
		if len(tp.Entrees) != 1 || tp.Entrees[0] != entreeUnique {
			t.Errorf("un type nu ressort avec les entrées %v, attendu la seule entrée unique", tp.Entrees)
		}
		return
	}
	t.Fatal("le type neuf ne figure pas au registre")
}

// TestLeSeparerNommeLeRang : la trame qui rend un lot doit pouvoir dire où elle en
// est. Le rang se lit à l'étape, pas à la sortie de la passe : la sortie rend la
// matière, l'étape rend la mécanique. Un rang absent se lirait comme un premier
// message, jamais comme « inconnu ».
func TestLeSeparerNommeLeRang(t *testing.T) {
	typesDeLogiquePosés(t)

	x := Tisser(trameDUnNoeud("separer", "s", nil), []any{[]any{"x", "y", "z"}}, optsTest())
	if x.Etat != Achevee {
		t.Fatalf("séparer s'arrête en %s : %+v", x.Etat, x.Erreur)
	}
	if n := len(retourDeListe(x.Resultat)); n != 3 {
		t.Fatalf("la passe rend %d messages, 3 attendus", n)
	}

	lu, ok := etapeDu(t, x, "s").Rendu.([]any)
	if !ok {
		t.Fatalf("le rendu de l'étape est %T, attendu une liste portée", etapeDu(t, x, "s").Rendu)
	}
	if len(lu) != 3 {
		t.Fatalf("l'étape rend %d messages, 3 attendus", len(lu))
	}
	for i, v := range lu {
		carte, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("le message %d est %T, attendu une carte portant son rang", i, v)
		}
		if entier(carte["rang"]) != i {
			t.Errorf("le message %d porte le rang %v, attendu %d", i, carte["rang"], i)
		}
		if entier(carte["sur"]) != 3 {
			t.Errorf("le message %d porte « sur » %v, attendu 3", i, carte["sur"])
		}
	}
}

func entier(v any) int {
	n, _ := versEntier(v)
	return n
}

func retourDeListe(v any) []any {
	if liste, ok := v.([]any); ok {
		return liste
	}
	if v == nil {
		return nil
	}
	return []any{v}
}
