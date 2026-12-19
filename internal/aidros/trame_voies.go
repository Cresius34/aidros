package aidros

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cresius34/aidros/internal/trame"
)

// Les voies des nœuds qui touchent le monde sont injectées ici : le paquet trame
// tisse, ce paquet appelle. Un type dont la voie n'est pas posée reste annoncé sans
// exécution, et le moteur le dit — il ne fait pas semblant de l'avoir joué.

const (
	cleNoeudMoteur       = "consigne"
	cleNoeudModele       = "modele"
	cleNoeudTemperature  = "temperature"
	cleNoeudBoite        = "boite"
	cleNoeudDePuiseur    = "depuis"
	cleNoeudHote         = "hote"
	cleNoeudPort         = "port"
	cleNoeudChemin       = "chemin"
	cleNoeudJeton        = "jeton"
	cleNoeudFlux         = "flux"
	cleNoeudNoeudID      = "noeud"
	cleNoeudOperation    = "operation"
	cleNoeudDelai        = "secondes"
	cleNoeudDestinataire = "a"
	cleNoeudSujet        = "sujet"
	cleNoeudServeur      = "serveur"
	cleNoeudDossier      = "dossier"

	plafondCorpsVoie = 4 << 20
	defautPortComfy  = 8188
	defautPortAidros = 18090

	sourceDesPresetsDuPoste = "presets_du_poste"
)

func optionsDesPresetsDuPoste() []string {
	lus, err := ListPresets()
	if err != nil {
		return nil
	}
	options := make([]string, 0, len(lus))
	for _, p := range lus {
		if et := strings.TrimSpace(p.Name); et != "" {
			options = append(options, et)
		}
	}
	return options
}

func garnirLesListesDuRegistre(reglages []trame.Reglage) []trame.Reglage {
	if len(reglages) == 0 {
		return reglages
	}
	garnis := make([]trame.Reglage, len(reglages))
	copy(garnis, reglages)
	for i := range garnis {
		if garnis[i].Source == "" {
			continue
		}
		if garnis[i].Source == sourceDesPresetsDuPoste {
			garnis[i].Options = optionsDesPresetsDuPoste()
		}
	}
	return garnis
}

// appelDuMoteur est la voie du nœud LLM : elle se pose à l'assemblage, sur l'API
// OpenAI compatible qu'Aidros sert déjà. Le nœud ne connaît ni le port, ni la clé,
// ni le modèle : il les reçoit du poste.
type appelDuMoteur func(consigne, modele string, message string) (string, error)

var moteurDeLaTrame appelDuMoteur

// PoserLAppelDuMoteurDeLaTrame branche le nœud du moteur sur la voie du poste.
// Tant que rien n'est posé, le type reste annoncé : un Aidros sans moteur actif
// n'affiche pas un nœud comme jouable.
func PoserLAppelDuMoteurDeLaTrame(voie appelDuMoteur) {
	moteurDeLaTrame = voie
	if voie == nil {
		trame.EnregistrerTypeNoeud(typeNoeudDuMoteur(), nil)
		return
	}
	trame.EnregistrerTypeNoeud(typeNoeudDuMoteur(), jouerLeMoteur)
}

// assemblerLesTrames pose le registre des nœuds et l'état réel des voies. Elle est
// idempotente : le registre est écrit par clé, donc une seconde passe ne duplique
// aucun type. Les voie posées sont celles du poste à cet instant — un nœud dont la
// voie n'est pas là reste annoncé, sans exécutant.
func assemblerLesTrames() {
	trame.EnregistrerLesTypesDeBase()
	trame.EnregistrerLesTypesDeLaLogique()
	EnregistrerLesTypesDeComfy()
	EnregistrerLeTypeDesAidros()
	EnregistrerLesTypesDeLaBoiteMail()
	PoserLesVoiesDeLaBoiteMail(laVoieIMAP, laVoieSMTP)
	PoserLAppelDuMoteurDeLaTrame(appelerLeMoteurDuPoste)
}

func typeNoeudDuMoteur() trame.TypeNoeud {
	return trame.TypeNoeud{
		Type:        "moteur",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Moteur local",
		Description: "Applique un modèle au message, par le moteur qu'Aidros pilote déjà, sur le port que le poste écoute.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Assurance:   trame.Assure,
		Avis:        "joue le moteur que le poste pilote déjà, sur son port et sa clé ; le preset actif répond quand le réglage « modele » est vide",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudMoteur, Type: "texte", Description: "ce que le modèle doit faire du message"},
			{Nom: cleNoeudModele, Type: "liste", Source: sourceDesPresetsDuPoste, EntreeVide: true, Description: "preset demandé, vide = celui que le poste sert déjà"},
			{Nom: cleNoeudTemperature, Type: "entier", Defaut: 0, Description: "dixièmes de degré, 0 = réglage du preset"},
		},
	}
}

func jouerLeMoteur(_ *trame.Contexte, reglages map[string]any, recus []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	if moteurDeLaTrame == nil {
		return nil, &trame.TrameErreur{Code: "moteur_non_branche", Message: "le nœud du moteur n'est pas branché sur ce poste", Champ: cleNoeudMoteur, Remediable: true}
	}
	consigne := reglageTextuel(reglages, cleNoeudMoteur)
	modele := reglageTextuel(reglages, cleNoeudModele)

	var rendus []trame.Message
	for _, m := range recus {
		texte := texteDuMessage(m)
		reponse, err := moteurDeLaTrame(consigne, modele, texte)
		if err != nil {
			return nil, &trame.TrameErreur{
				Code:       "moteur_a_refuse",
				Message:    "le moteur n'a pas répondu à ce nœud : " + err.Error(),
				Recu:       modele,
				Attendu:    "une réponse du moteur du poste",
				Champ:      cleNoeudModele,
				Remediable: true,
			}
		}
		rendus = append(rendus, trame.Message{Donnees: reponse})
	}
	return rendus, nil
}

// reponseDuMoteur est le sous-ensemble utile d'une réponse non streamée de
// /v1/chat/completions.
type reponseDuMoteur struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// delaiDuMoteurDeLaTrame borne l'appel d'un nœud du moteur. Un modèle qui préfixe
// tout le budget en réflexion peut mettre une minute à rendre deux phrases ; c'est
// le même plafond que celui des autres nœuds qui touchent le monde.
const delaiDuMoteurDeLaTrame = 120 * time.Second

// appelerLeMoteurDuPoste joue l'API OpenAI compatible qu'Aidros sert déjà, sur le
// port et avec la clé que le poste connaît. Le nœud ne reçoit ni l'un ni l'autre.
//
// consigne, quand elle est donnée, devient la consigne de SYSTEME : une trame qui
// pose « traduis en anglais » ne veut pas lire cette phrase dans le message à
// traduire. Vide, le message part seul, sans consigne.
//
// modele, quand il est donné, part au moteur comme « model ». Vide, c'est le nom
// que le poste sert déjà : le preset actif, pas un nom inventé par la trame.
//
// La clé n'est JAMAIS rendue : elle ne passe dans aucune erreur, aucun message,
// aucune passe.
func appelerLeMoteurDuPoste(consigne, modele, message string) (string, error) {
	ep := resolveChatEndpoint()
	corps := corpsDeLAppelDuMoteur(ep, consigne, modele, message)
	brut, e := json.Marshal(corps)
	if e != nil {
		return "", e
	}

	ctx, annuler := context.WithTimeout(context.Background(), delaiDuMoteurDeLaTrame)
	defer annuler()
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(brut))
	if e != nil {
		return "", e
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.External {
		if ep.Key != "" {
			req.Header.Set("Authorization", "Bearer "+ep.Key)
		}
	} else {
		authHeader(req)
	}
	resp, e := doLLM(req)
	if e != nil {
		return "", friendlyLLMError(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		lu, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return "", fmt.Errorf("le moteur a rendu %d : %s", resp.StatusCode, strings.TrimSpace(string(lu)))
	}
	var rendus reponseDuMoteur
	if e := json.NewDecoder(resp.Body).Decode(&rendus); e != nil {
		return "", e
	}
	return texteDeLaReponseDuMoteur(rendus)
}

// corpsDeLAppelDuMoteur construit la requête d'un nœud du moteur. Fonction pure :
// l'adresse et la clé entrent par le point d'entrée, rien ne sort vers le réseau,
// donc les deux règles du nœud se jugent sans moteur en marche.
func corpsDeLAppelDuMoteur(ep chatEndpoint, consigne, modele, message string) map[string]any {
	if modele != "" {
		ep.Model = modele
	}
	envoye := []Message{{Role: "user", Content: message}}
	if consigne != "" {
		envoye = append([]Message{{Role: "system", Content: consigne}}, envoye...)
	}
	return map[string]any{
		"model":    ep.Model,
		"messages": envoye,
		"stream":   false,
	}
}

// texteDeLaReponseDuMoteur rend ce que le modèle a répondu. Un refus porte un
// motif qui nomme le nœud, jamais une réponse vide qui passerait pour un succès.
func texteDeLaReponseDuMoteur(rendus reponseDuMoteur) (string, error) {
	if len(rendus.Choices) == 0 {
		return "", fmt.Errorf("le moteur n'a rendu aucun choix")
	}
	return strings.TrimSpace(rendus.Choices[0].Message.Content), nil
}

// --- ComfyUI ------------------------------------------------------------------

// EnregistrerLesTypesDeComfy déclare les nœuds qui parlent à ComfyUI. ComfyUI est
// un moteur posé À CÔTÉ, piloté par HTTP comme Aidros pilote Strata : le dépôt ne
// recopie aucune de ses lignes, et sa licence n'entre pas dans la nôtre.
func EnregistrerLesTypesDeComfy() {
	trame.EnregistrerTypeNoeud(trame.TypeNoeud{
		Type:        "comfy_image",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Image ComfyUI",
		Description: "Lance un flux ComfyUI et rend le chemin de l'image produite. ComfyUI tourne à côté, sur son propre port.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Effet:       true,
		Assurance:   trame.ConstruitNonTeste,
		Avis:        "voie écrite, non mesurée sur ce poste : aucun ComfyUI n'y est installé",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudServeur, Type: "texte", Defaut: "127.0.0.1:" + strconv.Itoa(defautPortComfy), Description: "adresse et port de ComfyUI"},
			{Nom: cleNoeudFlux, Type: "objet", Obligatoire: true, Description: "le graphe ComfyUI, en JSON"},
			{Nom: cleNoeudJeton, Type: "secret", Description: "nom du secret d'accès, vide = accès sans jeton"},
			{Nom: cleNoeudDelai, Type: "entier", Defaut: 240, Description: "secondes d'attente avant de déclarer la production perdue"},
		},
	}, jouerComfyImage)

	trame.EnregistrerTypeNoeud(trame.TypeNoeud{
		Type:        "comfy_infos",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Capacités ComfyUI",
		Description: "Lit ce que le ComfyUI du poste sait faire : modèles, nœuds, périphérique. Nœud sans effet.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Assurance:   trame.ConstruitNonTeste,
		Avis:        "voie écrite, non mesurée sur ce poste",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudServeur, Type: "texte", Defaut: "127.0.0.1:" + strconv.Itoa(defautPortComfy), Description: "adresse et port de ComfyUI"},
		},
	}, jouerComfyInfos)
}

func jouerComfyInfos(ctx *trame.Contexte, reglages map[string]any, recus []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	base := adresseDeLaVoie(reglages)
	brut, e := appelerHTTP(http.MethodGet, base+"/object_info", "", "", cleNoeudServeur, delaiDuNoeud(reglages))
	if e != nil {
		return nil, e
	}
	var lu any
	if err := json.Unmarshal(brut, &lu); err != nil {
		return nil, &trame.TrameErreur{Code: "reponse_illegible", Message: "la réponse de ComfyUI n'est pas du JSON", Recu: troncature(string(brut)), Champ: cleNoeudServeur, Remediable: true}
	}
	return []trame.Message{{Donnees: lu}}, nil
}

func jouerComfyImage(ctx *trame.Contexte, reglages map[string]any, recus []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	base := adresseDeLaVoie(reglages)
	flux := reglages[cleNoeudFlux]
	if flux == nil {
		return nil, &trame.TrameErreur{Code: trame.CodeReglageManquant, Message: "le nœud ComfyUI n'a pas de flux à lancer", Attendu: "un réglage « flux » en JSON", Champ: cleNoeudFlux, Remediable: true}
	}
	corps, err := json.Marshal(map[string]any{"prompt": flux})
	if err != nil {
		return nil, &trame.TrameErreur{Code: "flux_illegible", Message: "le flux ComfyUI ne se convertit pas en JSON", Recu: troncature(err.Error()), Champ: cleNoeudFlux, Remediable: true}
	}
	jeton := secretDuReglage(ctx, reglages)

	var rendus []trame.Message
	for _, m := range recus {
		envoye := corps
		if texte := texteDuMessage(m); texte != "" {
			envoye = appliquerLEntreeDuFlux(corps, texte)
		}
		brut, e := appelerHTTP(http.MethodPost, base+"/prompt", string(envoye), jeton, cleNoeudFlux, delaiDuNoeud(reglages))
		if e != nil {
			return nil, e
		}
		var rendu map[string]any
		if err := json.Unmarshal(brut, &rendu); err != nil {
			return nil, &trame.TrameErreur{Code: "reponse_illegible", Message: "le refus de ComfyUI n'est pas du JSON", Recu: troncature(string(brut)), Champ: cleNoeudFlux, Remediable: true}
		}
		rendus = append(rendus, trame.Message{Donnees: rendu})
	}
	return rendus, nil
}

// appliquerLEntreeDuFlux glisse le message dans le nœud d'amorce du flux. Aucun
// texte n'est inventé : le flux garde la main sur ses réglages.
//
// Les nœuds du graphe sont numérotés par ComfyUI : ils se parcourent par numéro
// trié, jamais en itérant la carte. Une carte se parcourt dans un ordre aléatoire,
// et deux tissages de la même trame écriraient alors dans deux nœuds différents.
func appliquerLEntreeDuFlux(corps []byte, texte string) []byte {
	var demande map[string]any
	if err := json.Unmarshal(corps, &demande); err != nil {
		return corps
	}
	prompt, ok := demande["prompt"].(map[string]any)
	if !ok {
		return corps
	}
	numeros := make([]string, 0, len(prompt))
	for numero := range prompt {
		numeros = append(numeros, numero)
	}
	sort.Strings(numeros)

	for _, numero := range numeros {
		n, ok := prompt[numero].(map[string]any)
		if !ok {
			continue
		}
		valeurs, ok := n["inputs"].(map[string]any)
		if !ok {
			continue
		}
		for _, cle := range []string{"text", "value", "prompt"} {
			if _, existe := valeurs[cle]; existe {
				valeurs[cle] = texte
				nouveau, err := json.Marshal(demande)
				if err != nil {
					return corps
				}
				return nouveau
			}
		}
	}
	nouveau, err := json.Marshal(demande)
	if err != nil {
		return corps
	}
	return nouveau
}

// --- Les autres Aidros du réseau ---------------------------------------------

// EnregistrerLeTypeDesAidros déclare le nœud qui parle à un autre Aidros du réseau,
// par la route que le poste connaît. C'est le prêt de travail, vu du côté du flux.
func EnregistrerLeTypeDesAidros() {
	trame.EnregistrerTypeNoeud(trame.TypeNoeud{
		Type:        "aidros_voisin",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Un autre Aidros",
		Description: "Envoie une demande à un Aidros du réseau, par son interface. Le voisin répond avec son propre moteur et sa propre mémoire.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Effet:       true,
		Assurance:   trame.ConstruitNonTeste,
		Avis:        "voie écrite, mesurée seulement si le voisin répond sur ce réseau",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudHote, Type: "texte", Obligatoire: true, Description: "adresse du voisin, par exemple 192.168.1.98"},
			{Nom: cleNoeudPort, Type: "entier", Defaut: defautPortAidros, Description: "port de son interface"},
			{Nom: cleNoeudOperation, Type: "liste", Defaut: "ask", Description: "ce qu'on lui demande : ask, statut, modeles"},
			{Nom: cleNoeudJeton, Type: "secret", Description: "nom du secret de pilotage du voisin"},
		},
	}, jouerLeVoisin)
}

func jouerLeVoisin(ctx *trame.Contexte, reglages map[string]any, recus []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	hote := reglageTextuel(reglages, cleNoeudHote)
	if hote == "" {
		return nil, &trame.TrameErreur{Code: trame.CodeReglageManquant, Message: "le nœud du voisin ne sait pas chez qui il va", Attendu: "un réglage « hote »", Champ: cleNoeudHote, Remediable: true}
	}
	port := defautPortAidros
	if n, ok := versEntierDeLaTrame(reglages[cleNoeudPort]); ok && n > 0 {
		port = n
	}
	base := "http://" + hote + ":" + strconv.Itoa(port)
	operation := reglageTextuel(reglages, cleNoeudOperation)
	jeton := secretDuReglage(ctx, reglages)

	var rendus []trame.Message
	for _, m := range recus {
		var chemin, corps string
		switch operation {
		case "statut", "modeles":
			chemin = "/api/" + operation
		case "", "ask":
			chemin = "/api/ask"
			corps = `{"question": ` + jsonQuote(texteDuMessage(m)) + `}`
		default:
			return nil, &trame.TrameErreur{Code: "operation_inconnue", Message: "cette demande n'est pas une route du voisin", Recu: operation, Attendu: "ask, statut, modeles", Champ: cleNoeudOperation, Remediable: true}
		}
		method := http.MethodGet
		if corps != "" {
			method = http.MethodPost
		}
		brut, e := appelerHTTP(method, base+chemin, corps, jeton, cleNoeudHote, delaiDuNoeud(reglages))
		if e != nil {
			return nil, e
		}
		var lu any
		if err := json.Unmarshal(brut, &lu); err != nil {
			lu = string(brut)
		}
		rendus = append(rendus, trame.Message{Donnees: lu, Meta: map[string]any{"noeud_voisin": hote}})
	}
	return rendus, nil
}

// --- La boîte mail -----------------------------------------------------------

// EnregistrerLesTypesDeLaBoiteMail déclare la lecture et l'envoi de mail. Le
// protocole se joue avec la bibliothèque standard ; la licence d'un client IMAP
// n'entre donc pas dans la nôtre.
func EnregistrerLesTypesDeLaBoiteMail() {
	trame.EnregistrerTypeNoeud(trame.TypeNoeud{
		Type:        "mail_lit",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Lire la boîte mail",
		Description: "Relit les messages d'une boîte IMAP. Un message rendu par message lu : parcourir la liste ne demande aucun nœud de boucle.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Effet:       true,
		Assurance:   trame.ConstruitNonTeste,
		Avis:        "voie écrite, non mesurée sur ce poste : aucune boîte n'y est réglée",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudServeur, Type: "texte", Obligatoire: true, Description: "serveur IMAP, par exemple imap.example.org:993"},
			{Nom: cleNoeudDossier, Type: "texte", Defaut: "INBOX", Description: "dossier à relire"},
			{Nom: cleNoeudJeton, Type: "secret", Obligatoire: true, Description: "nom du secret « utilisateur:mot de passe »"},
			{Nom: cleNoeudOperation, Type: "entier", Defaut: 20, Description: "nombre maximum de messages rendus"},
		},
	}, jouerLaBoiteMail)

	trame.EnregistrerTypeNoeud(trame.TypeNoeud{
		Type:        "mail_ecrit",
		Categorie:   trame.CategorieMonde,
		Intitule:    "Écrire un mail",
		Description: "Envoie un message par SMTP. Nœud à effet : il laisse une trace hors d'Aidros.",
		Entrees:     []string{"entree"},
		Sorties:     []string{"sortie"},
		Effet:       true,
		Assurance:   trame.ConstruitNonTeste,
		Avis:        "voie écrite, non mesurée sur ce poste",
		Reglages: []trame.Reglage{
			{Nom: cleNoeudServeur, Type: "texte", Obligatoire: true, Description: "serveur SMTP, par exemple smtp.example.org:587"},
			{Nom: cleNoeudDestinataire, Type: "texte", Obligatoire: true, Description: "le destinataire"},
			{Nom: cleNoeudSujet, Type: "texte", Description: "l'objet du message"},
			{Nom: cleNoeudJeton, Type: "secret", Description: "nom du secret « utilisateur:mot de passe »"},
		},
	}, jouerLEcritureDuMail)
}

// lireIMAP et ecrireSMTP sont les deux voies de la boîte mail. Elles sont posées à
// l'assemblage, comme celle du moteur : le paquet aidros garde le choix du client,
// et les filets les remplacent sans ouvrir de socket.
type lireIMAP func(ctx *trame.Contexte, reglages map[string]any) ([]string, error)
type ecrireSMTP func(ctx *trame.Contexte, reglages map[string]any, corps string) error

var (
	laVoieIMAP lireIMAP
	laVoieSMTP ecrireSMTP
)

// PoserLesVoiesDeLaBoiteMail branche les nœuds de mail sur le client retenu.
func PoserLesVoiesDeLaBoiteMail(lire lireIMAP, ecrire ecrireSMTP) {
	laVoieIMAP = lire
	laVoieSMTP = ecrire
	if lire != nil {
		trame.EnregistrerTypeNoeud(typeNoeudDuMailLit(), jouerLaBoiteMail)
	} else {
		trame.EnregistrerTypeNoeud(typeNoeudDuMailLit(), nil)
	}
	if ecrire != nil {
		trame.EnregistrerTypeNoeud(typeNoeudDuMailEcrit(), jouerLEcritureDuMail)
	} else {
		trame.EnregistrerTypeNoeud(typeNoeudDuMailEcrit(), nil)
	}
}

func typeNoeudDuMailLit() trame.TypeNoeud {
	for _, tp := range trame.TypesDuRegistre() {
		if tp.Type == "mail_lit" {
			return tp
		}
	}
	return trame.TypeNoeud{Type: "mail_lit", Intitule: "Lire la boîte mail", Assurance: trame.AnnonceSansExecuteur}
}

func typeNoeudDuMailEcrit() trame.TypeNoeud {
	for _, tp := range trame.TypesDuRegistre() {
		if tp.Type == "mail_ecrit" {
			return tp
		}
	}
	return trame.TypeNoeud{Type: "mail_ecrit", Intitule: "Écrire un mail", Assurance: trame.AnnonceSansExecuteur}
}

func jouerLaBoiteMail(ctx *trame.Contexte, reglages map[string]any, _ []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	if laVoieIMAP == nil {
		return nil, &trame.TrameErreur{Code: "imap_non_branche", Message: "la lecture de la boîte mail n'est pas branchée sur ce poste", Champ: cleNoeudServeur, Remediable: true}
	}
	lus, err := laVoieIMAP(ctx, reglages)
	if err != nil {
		return nil, &trame.TrameErreur{
			Code:       "imap_a_refuse",
			Message:    "la boîte mail n'a pas répondu : " + err.Error(),
			Recu:       reglageTextuel(reglages, cleNoeudServeur),
			Attendu:    "une réponse du serveur IMAP",
			Champ:      cleNoeudServeur,
			Remediable: true,
		}
	}
	rendus := make([]trame.Message, 0, len(lus))
	for i, m := range lus {
		rendus = append(rendus, trame.Message{Donnees: m, Meta: map[string]any{"rang": i}})
	}
	return rendus, nil
}

func jouerLEcritureDuMail(ctx *trame.Contexte, reglages map[string]any, recus []trame.Message) ([]trame.Message, *trame.TrameErreur) {
	if laVoieSMTP == nil {
		return nil, &trame.TrameErreur{Code: "smtp_non_branche", Message: "l'envoi du mail n'est pas branché sur ce poste", Champ: cleNoeudServeur, Remediable: true}
	}
	var rendus []trame.Message
	for _, m := range recus {
		if err := laVoieSMTP(ctx, reglages, texteDuMessage(m)); err != nil {
			return nil, &trame.TrameErreur{
				Code:       "smtp_a_refuse",
				Message:    "le serveur SMTP n'a pas accepté le message : " + err.Error(),
				Recu:       reglageTextuel(reglages, cleNoeudDestinataire),
				Attendu:    "le serveur a accepté le message",
				Champ:      cleNoeudDestinataire,
				Remediable: true,
			}
		}
		rendus = append(rendus, trame.Message{Donnees: map[string]any{
			cleNoeudDestinataire: reglageTextuel(reglages, cleNoeudDestinataire),
			cleNoeudSujet:        reglageTextuel(reglages, cleNoeudSujet),
			"accepte":            true,
		}})
	}
	return rendus, nil
}

// --- Aides communes des voies -------------------------------------------------

// delaiDuNoeud borne la requête. Le plafond se lit dans le réglage du nœud : le
// paquet trame ignore net/http, c'est la voie qui connaît le monde qu'elle appelle.
func delaiDuNoeud(reglages map[string]any) time.Duration {
	if n, ok := versEntierDeLaTrame(reglages[cleNoeudDelai]); ok && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 120 * time.Second
}

func appelerHTTP(method, url, corps, jeton, champ string, delai time.Duration) ([]byte, *trame.TrameErreur) {
	var lect io.Reader = bytes.NewReader(nil)
	if corps != "" {
		lect = strings.NewReader(corps)
	}
	de, annuler := context.WithTimeout(context.Background(), delai)
	defer annuler()

	req, err := http.NewRequestWithContext(de, method, url, lect)
	if err != nil {
		return nil, &trame.TrameErreur{Code: "adresse_invalide", Message: "cette adresse ne se lit pas", Recu: url, Champ: champ, Remediable: true}
	}
	if jeton != "" {
		req.Header.Set("Authorization", "Bearer "+jeton)
		req.Header.Set("X-Aidros-Cle", jeton)
	}
	if corps != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "aidros-trame")

	client := http.Client{Timeout: delai}
	reponse, err := client.Do(req)
	if err != nil {
		return nil, &trame.TrameErreur{Code: "joindre_noeud_impossible", Message: "le destinataire n'a pas répondu : " + err.Error(), Recu: url, Attendu: "une réponse HTTP", Champ: champ, Remediable: true}
	}
	defer reponse.Body.Close()

	brut, err := io.ReadAll(io.LimitReader(reponse.Body, plafondCorpsVoie))
	if err != nil {
		return nil, &trame.TrameErreur{Code: "reponse_tronquee", Message: "la réponse s'est coupée en route", Recu: url, Champ: champ, Remediable: true}
	}
	if reponse.StatusCode >= 400 {
		return nil, &trame.TrameErreur{
			Code:       "destinataire_a_refuse",
			Message:    "le destinataire a rendu " + reponse.Status + " : " + troncature(string(brut)),
			Recu:       strconv.Itoa(reponse.StatusCode),
			Attendu:    "un code de succès",
			Champ:      champ,
			Remediable: reponse.StatusCode < 500,
		}
	}
	return brut, nil
}

func adresseDeLaVoie(reglages map[string]any) string {
	brut := reglageTextuel(reglages, cleNoeudServeur)
	if brut == "" {
		brut = "127.0.0.1:" + strconv.Itoa(defautPortComfy)
	}
	if strings.Contains(brut, "://") {
		return strings.TrimRight(brut, "/")
	}
	return "http://" + strings.TrimRight(brut, "/")
}

func secretDuReglage(ctx *trame.Contexte, reglages map[string]any) string {
	nom := reglageTextuel(reglages, cleNoeudJeton)
	if nom == "" {
		return ""
	}
	valeur, _ := trame.SecretTrouve(ctx, nom)
	return valeur
}

func reglageTextuel(reglages map[string]any, nom string) string {
	v, ok := reglages[nom]
	if !ok {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

// texteDuMessage rend le texte d'un message. Un objet se rend en JSON : une voie
// n'invente jamais un résumé de ce qu'elle ne sait pas lire.
func texteDuMessage(m trame.Message) string {
	switch t := m.Donnees.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	default:
		brut, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(brut)
	}
}

func versEntierDeLaTrame(v any) (int, bool) {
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

func jsonQuote(s string) string {
	brut, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(brut)
}

// troncature raccourcit un texte sans jamais couper un caractère en deux : une
// réponse de serveur peut porter des accents, et couper à l'octet laisse un
// octet orphelin que le navigateur rend en « ? ».
func troncature(s string) string {
	if len(s) <= 240 {
		return s
	}
	coupe := 240
	for coupe > 0 && !utf8.RuneStart(s[coupe]) {
		coupe--
	}
	if coupe <= 0 {
		return s[:240] + "…"
	}
	return s[:coupe] + "…"
}
