package aidros

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cresius34/aidros/internal/trame"
)

// TestLeNoeudDuMoteurEstJouableSurCePoste juge la réparation : le nœud « Moteur
// local » était annoncé sans exécutant parce que l'assemblage lui passait la
// variable de la voie elle-même, donc rien.
func TestLeNoeudDuMoteurEstJouableSurCePoste(t *testing.T) {
	assemblerLesTrames()

	if !trame.TypeEstExecutable("moteur") {
		t.Errorf("le nœud du moteur reste annoncé sans exécutant : sa voie ne s'est pas posée à l'assemblage")
	}

	tp, trouve := typeDuRegistreDuMoteur()
	if !trouve {
		t.Fatalf("le nœud du moteur n'est pas au registre après assemblage")
	}
	if tp.Assurance != trame.Assure {
		t.Errorf("le nœud du moteur porte l'assurance %q : sa voie est posée, il ne doit plus se dire annoncé", tp.Assurance)
	}

	// Le réglage « modele » se choisit, il ne se recopie plus. Le 17/12 il était
	// du texte libre et son filet défendait ce texte contre une liste ; la liste
	// est devenue vivante (elle vient du poste, pas du dépôt), donc ce qu'elle
	// casserait est l'inverse : une liste FIGÉE au registre, qui refuserait le
	// preset ajouté demain. D'où la source nommée et l'entrée vide exigées.
	for _, r := range tp.Reglages {
		if r.Nom != cleNoeudModele {
			continue
		}
		if r.Type != "liste" {
			t.Errorf("le réglage « modele » est de type %q : l'humain le choisit dans la liste des presets du poste, un texte libre lui laisse recopier une étiquette", r.Type)
		}
		if r.Source != sourceDesPresetsDuPoste {
			t.Errorf("le réglage « modele » nomme la source %q : sans source lue chez le poste, la liste serait figée au build", r.Source)
		}
		if !r.EntreeVide {
			t.Error("le réglage « modele » refuse la valeur vide : le preset actif du poste ne serait plus un choix, il faudrait le deviner et l'écrire")
		}
	}
}

// TestLeReglageModeleNeRefusePasUnNomDuPoste écrit la règle au lieu de la
// supposer : la validation du contrat ne juge pas le type d'une valeur de réglage,
// elle vérifie seulement qu'il est déclaré. Sans ce filet, le prochain lecteur
// croirait qu'un « liste » figée est requis et casserait les trames en service.
func TestLeReglageModeleNeRefusePasUnNomDuPoste(t *testing.T) {
	assemblerLesTrames()

	maTrame := &trame.Trame{
		SchemaVersion: 1,
		Nom:           "un nœud du moteur",
		Declencheur:   trame.Declencheur{Type: "manuel"},
		Noeuds: []trame.Noeud{{
			ID:       "m1",
			Type:     "moteur",
			Position: trame.Position{X: 0, Y: 0},
			Reglages: map[string]any{
				cleNoeudModele: "FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.72",
			},
		}},
	}
	if e := maTrame.ValiderTrame(); e != nil {
		t.Errorf("un nom de modèle porté par le poste est refusé : %s (reçu %v, champ %s)", e.Message, e.Recu, e.Champ)
	}
}

// TestLaConsigneDevientLeSysteme juge la première règle de la voie, sans réseau.
func TestLaConsigneDevientLeSysteme(t *testing.T) {
	ep := chatEndpoint{URL: "http://127.0.0.1:1/v1/chat/completions", Model: "celui-du-poste"}

	lu := messagesDuCorps(t, corpsDeLAppelDuMoteur(ep, "traduis en anglais", "", "bonjour"))
	if len(lu) != 2 {
		t.Fatalf("le nœud envoie %d messages, attendu 2 : la consigne et le message", len(lu))
	}
	if lu[0].Role != "system" || msgText(lu[0]) != "traduis en anglais" {
		t.Errorf("la consigne n'est pas le système : rôle %q, texte %q", lu[0].Role, msgText(lu[0]))
	}
	if lu[1].Role != "user" || msgText(lu[1]) != "bonjour" {
		t.Errorf("le message n'arrive pas seul : rôle %q, texte %q", lu[1].Role, msgText(lu[1]))
	}
	if strings.Contains(msgText(lu[1]), "traduis") {
		t.Errorf("la consigne est recopiée dans le message à traduire, elle y serait lue comme la matière")
	}

	sans := messagesDuCorps(t, corpsDeLAppelDuMoteur(ep, "", "", "bonjour"))
	if len(sans) != 1 {
		t.Fatalf("sans consigne le nœud envoie %d messages, attendu 1 : une consigne vide ne doit rien poser", len(sans))
	}
	if sans[0].Role != "user" {
		t.Errorf("sans consigne le message porte le rôle %q, attendu user", sans[0].Role)
	}
}

// TestLeNomDuMoteurDemandeGagneSinonCeluiDuPoste juge le réglage « modele » :
// vide, c'est le nom que le poste sert déjà, jamais un nom inventé par la trame.
func TestLeNomDuMoteurDemandeGagneSinonCeluiDuPoste(t *testing.T) {
	ep := chatEndpoint{URL: "http://127.0.0.1:1/v1/chat/completions", Model: "celui-du-poste"}

	if m := modeleDuCorps(t, corpsDeLAppelDuMoteur(ep, "", "", "bonjour")); m != "celui-du-poste" {
		t.Errorf("réglage « modele » vide : le nœud demande %q, attendu celui du poste", m)
	}
	if m := modeleDuCorps(t, corpsDeLAppelDuMoteur(ep, "", "FLASH NEXT CLASSIQUE", "bonjour")); m != "FLASH NEXT CLASSIQUE" {
		t.Errorf("réglage « modele » posé : le nœud demande %q, attendu le nom demandé", m)
	}
}

// TestLaCleDuPosteNePartePasDansLeCorps ferme une fuite : la clé s'envoie en
// en-tête. Ajoutée au corps, elle partirait dans le journal du moteur.
func TestLaCleDuPosteNePartePasDansLeCorps(t *testing.T) {
	ep := chatEndpoint{URL: "http://127.0.0.1:1/v1/chat/completions", Model: "m", Key: "cle-secrete-du-poste"}
	brut, e := json.Marshal(corpsDeLAppelDuMoteur(ep, "consigne", "modele", "message"))
	if e != nil {
		t.Fatalf("le corps du nœud ne se sérialise pas : %v", e)
	}
	if strings.Contains(string(brut), "cle-secrete-du-poste") {
		t.Errorf("la clé du poste est partie dans le corps de la requête, elle serait lisible dans le journal du moteur")
	}
	if strings.Contains(string(brut), `"api_key"`) {
		t.Errorf("le corps du nœud porte une clé d'API, la voie du poste la passe en en-tête")
	}
}

// TestUneReponseVideEstUnRefusQuiNomme : un choix manqué ne doit pas passer pour
// une réponse du modèle.
func TestUneReponseVideEstUnRefusQuiNomme(t *testing.T) {
	if _, e := texteDeLaReponseDuMoteur(lisReponseDuMoteur(t, `{"choices":[]}`)); e == nil {
		t.Errorf("une réponse sans aucun choix est rendue comme un succès")
	}
	if _, e := texteDeLaReponseDuMoteur(lisReponseDuMoteur(t, `{}`)); e == nil {
		t.Errorf("une réponse sans choices est rendue comme un succès")
	}

	r, e := texteDeLaReponseDuMoteur(lisReponseDuMoteur(t, `{"choices":[{"message":{"content":"  une réponse  "}}]}`))
	if e != nil || r != "une réponse" {
		t.Errorf("la réponse du modèle est rendue %q (erreur %v), attendu les espaces retirés", r, e)
	}
}

// TestLAveuDuNoeudNePrometPlusLAnnonce : l'avis du nœud se lit à l'écran. Il ne
// doit plus dire « annoncé tant que la voie n'est pas posée » maintenant qu'elle
// l'est, ni promettre un modèle que le poste ne connaît pas.
func TestLAveuDuNoeudNePrometPlusLAnnonce(t *testing.T) {
	assemblerLesTrames()

	tp, trouve := typeDuRegistreDuMoteur()
	if !trouve {
		t.Fatalf("le nœud du moteur n'est pas au registre")
	}
	for _, interdit := range []string{"annoncé", "annoncé sans", "non mesurée"} {
		if strings.Contains(tp.Avis, interdit) {
			t.Errorf("l'avis du nœud du moteur dit encore %q alors que sa voie est posée : %s", interdit, tp.Avis)
		}
	}
	if tp.Avis == "" {
		t.Errorf("le nœud du moteur ne dit plus rien de sa voie")
	}
}

func typeDuRegistreDuMoteur() (trame.TypeNoeud, bool) {
	for _, tp := range trame.TypesDuRegistre() {
		if tp.Type == "moteur" {
			return tp, true
		}
	}
	return trame.TypeNoeud{}, false
}

// lisReponseDuMoteur construit la réponse par son JSON, comme le moteur la rend :
// une fixture construite à la main ne jugerait pas la forme du contrat.
func lisReponseDuMoteur(t *testing.T, brut string) reponseDuMoteur {
	t.Helper()
	var r reponseDuMoteur
	if e := json.Unmarshal([]byte(brut), &r); e != nil {
		t.Fatalf("la réponse du moteur ne se relit pas : %v", e)
	}
	return r
}

// messagesDuCorps relit les messages par le JSON, comme le moteur les recevrait.
func messagesDuCorps(t *testing.T, corps map[string]any) []Message {
	t.Helper()
	brut, e := json.Marshal(corps)
	if e != nil {
		t.Fatalf("le corps ne se sérialise pas : %v", e)
	}
	var lu struct {
		Messages []Message `json:"messages"`
	}
	if e := json.Unmarshal(brut, &lu); e != nil {
		t.Fatalf("les messages du corps ne se relisent pas : %v", e)
	}
	return lu.Messages
}

func modeleDuCorps(t *testing.T, corps map[string]any) string {
	t.Helper()
	v, ok := corps["model"]
	if !ok {
		t.Fatalf("le corps du nœud ne porte pas de modèle")
	}
	m, ok := v.(string)
	if !ok {
		t.Fatalf("le modèle du corps est un %T, attendu une chaîne", v)
	}
	return m
}
