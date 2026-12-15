package aidros

import (
	"strings"
	"sync"
	"time"
)

const (
	repasseurVeillePas = 5 * time.Second

	repasseurReveilPlancher = time.Second

	repasseurPlafondParPasse = 1

	voieRepasseurAucune = "aucune"
	voieRepasseurPlace  = "place"
	voieRepasseurRien   = "rien"
	voieRepasseurRefuse = "refuse"

	cleVeilleRepasseur   = "repasseur"
	cleEssaisDuRepasseur = "essais"
	cleCouruesRepasseur  = "tentatives_courues"
)

type decisionRepasseur struct {
	Jouer  bool
	Voie   string
	Avis   string
	Dormir time.Duration
}

func decideRepasseur(registreAllume, enCours bool, plaçables int) decisionRepasseur {
	if enCours {
		return decisionRepasseur{Voie: voieRepasseurAucune, Dormir: repasseurVeillePas, Avis: "un placement est déjà en cours"}
	}
	if !registreAllume {
		return decisionRepasseur{Voie: voieRepasseurAucune, Dormir: repasseurVeillePas, Avis: "le registre du Hub est éteint : sans mesure à comparer, le répasseur ne place rien"}
	}
	if plaçables == 0 {
		return decisionRepasseur{Voie: voieRepasseurRien, Dormir: repasseurVeillePas, Avis: "aucun job en file à placer"}
	}
	return decisionRepasseur{Jouer: true, Voie: voieRepasseurPlace, Dormir: repasseurVeillePas}
}

func dormirDuRepasseur(d decisionRepasseur) time.Duration {
	if d.Dormir <= 0 {
		return repasseurVeillePas
	}
	if d.Dormir > repasseurVeillePas {
		return repasseurVeillePas
	}
	if d.Dormir < repasseurReveilPlancher {
		return repasseurReveilPlancher
	}
	return d.Dormir
}

func essaisDuJob(jobID string) int {
	essais := 0
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type == evenementReserve {
			essais++
		}
	}
	return essais
}

func tentativesDejaCourues(jobID string) int {
	courues := 0
	for _, ex := range executionsDuJob(jobID) {
		if strings.TrimSpace(ex.Debut) != "" {
			courues++
		}
	}
	return courues
}

func resultatDuJobEncoreIncertain(jobID string) bool {
	for _, ex := range executionsDuJob(jobID) {
		if ex.Fin == "" {
			continue
		}
		if ex.Erreur == nil && ex.Resultat == nil {
			return true
		}
	}
	return false
}

func jobsPlaçablesDuRepasseur() []ClusterJob {
	return borneAuPlafondDeLaPasse(jobsEnFileSansReservation())
}

type gesteRepasseur struct {
	JobID  string
	Place  bool
	Essais int
	Motif  string
}

func jobsEnFileSansReservation() []ClusterJob {
	réservés := map[string]bool{}
	for _, r := range listeDesBaux() {
		état := etatDuBail(r)
		if état.Expire || estUnJobTermine(état.EtatJob) {
			continue
		}
		réservés[r.JobID] = true
	}

	plaçables := make([]ClusterJob, 0, len(listeDesJobsDuMagasin()))
	for _, j := range listeDesJobsDuMagasin() {
		if j.Etat != jobEnFile {
			continue
		}
		if réservés[j.JobID] {
			continue
		}
		plaçables = append(plaçables, j)
	}
	trierLesJobsPourLaVue(plaçables)
	return plaçables
}

func borneAuPlafondDeLaPasse(plaçables []ClusterJob) []ClusterJob {
	if len(plaçables) > repasseurPlafondParPasse {
		return plaçables[:repasseurPlafondParPasse]
	}
	return plaçables
}

func placeLeProchainDuRepasseur() gesteRepasseur {
	plaçables := jobsPlaçablesDuRepasseur()
	if len(plaçables) == 0 {
		return gesteRepasseur{Motif: "aucun job en file sans déjà une réservation"}
	}

	j := plaçables[0]
	courues := tentativesDejaCourues(j.JobID)
	if ok, motif := relanceAutorisee(j, courues+1, resultatDuJobEncoreIncertain(j.JobID)); !ok {
		return gesteRepasseur{JobID: j.JobID, Essais: courues, Motif: motif}
	}

	res, e := placeLeJob(j.JobID)
	if e != nil {
		return gesteRepasseur{JobID: j.JobID, Essais: courues, Motif: e.Code + " : " + e.Message}
	}
	return gesteRepasseur{JobID: j.JobID, Place: true, Essais: courues + 1, Motif: res.Decision.Motif}
}

func passeDuRepasseur() gesteRepasseur {
	reconcilieLesBaux()
	return placeLeProchainDuRepasseur()
}

type etatVeilleDuRepasseur struct {
	verrou          sync.Mutex
	enCours         bool
	voie            string
	avis            string
	dernier         time.Time
	placements      int
	refus           int
	tours           int
	dernierJob      string
	derniersEssais  int
	derniersCourues int
}

func nouvelEtatVeilleDuRepasseur() *etatVeilleDuRepasseur {
	return &etatVeilleDuRepasseur{voie: voieRepasseurAucune}
}

var veilleRepasseur = nouvelEtatVeilleDuRepasseur()

func veilleDuRepasseurUneFois() (string, time.Duration) {
	v := veilleRepasseur
	v.verrou.Lock()
	enCours := v.enCours
	v.verrou.Unlock()

	registreAllumé := !registreEteint()
	decide := decideRepasseur(registreAllumé, enCours, len(jobsEnFileSansReservation()))
	if !decide.Jouer {
		v.marque(decide.Voie, decide.Avis)
		return decide.Avis, dormirDuRepasseur(decide)
	}

	v.verrou.Lock()
	v.enCours = true
	v.verrou.Unlock()

	geste := passeDuRepasseur()

	v.verrou.Lock()
	v.enCours = false
	v.tours++
	v.dernierJob = geste.JobID
	// La carte rend l'état du MAGASIN après le geste, pas ce que la passe croit :
	// geste.Essais ne compte qu'une unité, là où le magasin porte les réservations
	// bien posées. Un relecteur qui remettrait « v.derniersEssais = geste.Essais »
	// ferait rougir TestLaCarteDistingueReservationEtEssaiCouru (casse C06 du 15/12).
	if geste.JobID != "" {
		v.derniersCourues = tentativesDejaCourues(geste.JobID)
		v.derniersEssais = essaisDuJob(geste.JobID)
	} else {
		v.derniersCourues = 0
		v.derniersEssais = 0
	}
	if geste.JobID == "" {
		v.voie = voieRepasseurRien
		v.avis = geste.Motif
	} else if geste.Place {
		v.voie = voieRepasseurPlace
		v.placements++
		v.dernier = time.Now().UTC()
		v.avis = ""
	} else {
		v.voie = voieRepasseurRefuse
		v.refus++
		v.avis = geste.Motif
	}
	avis := v.avis
	v.verrou.Unlock()
	return avis, dormirDuRepasseur(decide)
}

func (v *etatVeilleDuRepasseur) marque(voie, avis string) {
	v.verrou.Lock()
	defer v.verrou.Unlock()
	if voie != "" {
		v.voie = voie
	}
	v.avis = avis
}

func veillerDuRepasseur(arret <-chan struct{}) {
	for {
		_, dormir := veilleDuRepasseurUneFois()
		select {
		case <-arret:
			return
		case <-time.After(dormir):
		}
	}
}

func carteVeilleDuRepasseur() map[string]any {
	v := veilleRepasseur
	v.verrou.Lock()
	defer v.verrou.Unlock()
	dernier := ""
	if !v.dernier.IsZero() {
		dernier = v.dernier.Format(time.RFC3339)
	}
	return map[string]any{
		"veille_en_marche":   veilleRepasseurDemarree,
		"voie":               v.voie,
		"dernier_placement":  dernier,
		"dernier_job":        v.dernierJob,
		cleEssaisDuRepasseur: v.derniersEssais,
		cleCouruesRepasseur:  v.derniersCourues,
		"dernier_avis":       v.avis,
		"placements":         v.placements,
		"refus":              v.refus,
		"tours":              v.tours,
		"pas_de_la_veille":   int(repasseurVeillePas.Seconds()),
		"plafond_par_passe":  repasseurPlafondParPasse,
	}
}

var (
	veilleRepasseurUneSeuleFois sync.Once
	veilleRepasseurDemarree     bool
	veilleRepasseurArret        = make(chan struct{})
)

func demarrerVeilleDuRepasseur() {
	veilleRepasseurUneSeuleFois.Do(func() {
		veilleRepasseurDemarree = true
		go veillerDuRepasseur(veilleRepasseurArret)
	})
}
