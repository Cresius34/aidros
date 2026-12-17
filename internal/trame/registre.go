package trame

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// Message est ce qui circule d'un nœud à l'autre. Un nœud reçoit des messages,
// rend des messages ; un seul message par défaut, plusieurs quand il itère.
//
// La Sortie nomme le port d'où le message sort, quand un nœud en a plusieurs.
// Vide = le port unique. C'est ce nom que la distribution lit pour choisir les
// liens à nourrir : sans lui, un nœud à embranchement rendrait sur toutes ses
// sorties, et un tri en apparence juste enverrait tout dans la branche d'à côté.
type Message struct {
	Donnees any            `json:"donnees"`
	Sortie  string         `json:"sortie,omitempty"`
	Meta    map[string]any `json:"meta,omitempty"`
}

// Contexte de passe : l'entrée de la trame, l'horloge, la nuit, les secrets, et le
// droit de poursuite (annulation).
type Contexte struct {
	Entree     any
	Secrets    map[string]string
	Horloge    func() time.Time
	Endort     func(duree time.Duration)
	Annulee    func() bool
	Journalise func(ligne string)
}

// executant est la voie d'un type de nœud. Il reçoit les réglages déjà fondus avec
// leurs valeurs par défaut, et les messages qui arrivent sur ses entrées.
type executant func(ctx *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur)

var (
	verrouRegistre sync.RWMutex
	registre       = map[string]*TypeNoeud{}
)

// EnregistrerTypeNoeud déclare un type de nœud et, s'il y en a une, sa voie. Une
// trame ne peut employer qu'un type du registre : la validation le refuse avant.
//
// La voie d'un nœud qui touche le monde (le moteur d'inférence, la boîte mail,
// ComfyUI, un Aidros voisin) s'injecte depuis le paquet qui les pilote. Le paquet
// trame reste ainsi indépendant : il tisse, il n'appelle rien par lui-même.
func EnregistrerTypeNoeud(t TypeNoeud, voie executant) {
	verrouRegistre.Lock()
	defer verrouRegistre.Unlock()
	copie := t
	if copie.Entrees == nil {
		copie.Entrees = []string{entreeUnique}
	}
	if copie.Sorties == nil {
		copie.Sorties = []string{sortieUnique}
	}
	if copie.Assurance == "" {
		copie.Assurance = AnnonceSansExecuteur
	}
	copie.executeur = voie
	registre[trim(copie.Type)] = &copie
}

// DesactiverTypeNoeud retire un type du registre. Un type qui disparaît rend les
// trames qui l'emploient invalides, et c'est voulu : la trame doit dire la vérité.
func DesactiverTypeNoeud(typeNoeud string) {
	verrouRegistre.Lock()
	defer verrouRegistre.Unlock()
	delete(registre, trim(typeNoeud))
}

func typeDuRegistre(typeNoeud string) (*TypeNoeud, bool) {
	verrouRegistre.RLock()
	defer verrouRegistre.RUnlock()
	tp, ok := registre[trim(typeNoeud)]
	return tp, ok
}

// TypesDuRegistre rend les types déclarés, triés par type : la carte, l'éditeur à
// nœuds et l'outil du chat lisent tous cette seule liste.
func TypesDuRegistre() []TypeNoeud {
	verrouRegistre.RLock()
	defer verrouRegistre.RUnlock()
	lu := make([]TypeNoeud, 0, len(registre))
	for _, tp := range registre {
		copie := *tp
		copie.executeur = nil
		lu = append(lu, copie)
	}
	sort.Slice(lu, func(i, j int) bool { return lu[i].Type < lu[j].Type })
	return lu
}

// TypeEstExecutable dit si un type possède une voie. C'est la distinction que la
// carte doit afficher : un nœud annoncé et un nœud qui tourne ne sont pas un seul
// et même fait.
func TypeEstExecutable(typeNoeud string) bool {
	tp, ok := typeDuRegistre(typeNoeud)
	return ok && tp.executeur != nil
}

func voieDuType(typeNoeud string) (executant, bool) {
	tp, ok := typeDuRegistre(typeNoeud)
	if !ok || tp.executeur == nil {
		return nil, false
	}
	return tp.executeur, true
}

func listeDesTypes() string {
	lu := make([]string, 0, 8)
	for _, tp := range TypesDuRegistre() {
		lu = append(lu, tp.Type)
	}
	if len(lu) == 0 {
		return "aucun type au registre"
	}
	return strings.Join(lu, ", ")
}

func listeDesReglages(tp *TypeNoeud) string {
	if tp == nil {
		return ""
	}
	lu := make([]string, 0, len(tp.Reglages))
	for _, r := range tp.Reglages {
		lu = append(lu, r.Nom)
	}
	return strings.Join(lu, ", ")
}

func listeDesSorties(tp *TypeNoeud) string { return cotes(tp, true) }
func listeDesEntrees(tp *TypeNoeud) string { return cotes(tp, false) }

func cotes(tp *TypeNoeud, sorties bool) string {
	if tp == nil {
		return ""
	}
	lu := tp.Entrees
	if sorties {
		lu = tp.Sorties
	}
	return strings.Join(lu, ", ")
}

// reglagesFondus applique les valeurs par défaut déclarées par le type. La trame
// reste courte à écrire : elle ne nomme que ce qu'elle change.
func reglagesFondus(tp *TypeNoeud, n *Noeud) map[string]any {
	fondus := map[string]any{}
	if tp != nil {
		for _, r := range tp.Reglages {
			if r.Defaut != nil {
				fondus[r.Nom] = r.Defaut
			}
		}
	}
	for k, v := range n.Reglages {
		fondus[k] = v
	}
	return fondus
}

// SecretTrouve rend la valeur d'un secret nommé dans un réglage, et dit si le nom
// est inconnu : une chaîne vide silencieuse vaudrait un envoi à vide.
func SecretTrouve(ctx *Contexte, nom string) (string, bool) {
	if ctx == nil || ctx.Secrets == nil {
		return "", false
	}
	v, ok := ctx.Secrets[trim(nom)]
	return v, ok
}

// masquerLesReglages écarte la valeur des réglages de type secret du journal.
func masquerLesReglages(tp *TypeNoeud, reglages map[string]any) map[string]any {
	if len(reglages) == 0 {
		return nil
	}
	secrets := map[string]bool{}
	if tp != nil {
		for _, r := range tp.Reglages {
			if r.Type == reglageSecret {
				secrets[r.Nom] = true
			}
		}
	}
	vus := map[string]any{}
	for k, v := range reglages {
		if secrets[k] {
			vus[k] = secretOcculte
			continue
		}
		vus[k] = v
	}
	return vus
}

// declencheursConnus sont les façons dont une trame se met en marche.
var declencheursConnus = []string{"manuel", "planifie", "sur_mail", "sur_webhook", "sur_evenement_aidros"}

// DeclencheursDisponibles rend la liste pour la carte et pour l'outil du chat.
func DeclencheursDisponibles() []string {
	lu := make([]string, len(declencheursConnus))
	copy(lu, declencheursConnus)
	return lu
}

func declencheurConnu(typeDeclencheur string) bool {
	return contient(declencheursConnus, trim(typeDeclencheur))
}
