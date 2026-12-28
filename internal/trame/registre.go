package trame

import (
	"sort"
	"strings"
	"sync"
	"time"
)

type Message struct {
	Donnees any            `json:"donnees"`
	Sortie  string         `json:"sortie,omitempty"`
	Meta    map[string]any `json:"meta,omitempty"`
}

type Contexte struct {
	Entree     any
	Secrets    map[string]string
	Horloge    func() time.Time
	Endort     func(duree time.Duration)
	Attendre   func(duree time.Duration, annulee func() bool) bool
	Annulee    func() bool
	Journalise func(ligne string)
}

type executant func(ctx *Contexte, reglages map[string]any, recus []Message) ([]Message, *TrameErreur)

var (
	verrouRegistre sync.RWMutex
	registre       = map[string]*TypeNoeud{}
)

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

func SecretTrouve(ctx *Contexte, nom string) (string, bool) {
	if ctx == nil || ctx.Secrets == nil {
		return "", false
	}
	v, ok := ctx.Secrets[trim(nom)]
	return v, ok
}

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

var declencheursConnus = []string{"manuel", "planifie", "sur_mail", "sur_webhook", "sur_evenement_aidros"}

func DeclencheursDisponibles() []string {
	lu := make([]string, len(declencheursConnus))
	copy(lu, declencheursConnus)
	return lu
}

func declencheurConnu(typeDeclencheur string) bool {
	return contient(declencheursConnus, trim(typeDeclencheur))
}
