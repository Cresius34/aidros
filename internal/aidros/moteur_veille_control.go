package aidros

import (
	"runtime"
	"strings"
	"sync"
	"time"
)

const dureeVeilleControlStrata = 30 * time.Minute

var veilleControlStrata struct {
	sync.Mutex
	At            time.Time
	Pose          string
	Dernier       string
	MoteurPose    string
	MoteurDernier string
	Avis          string
	Joue          bool
	EnCours       bool
}

func controlDuMoteurServi(poses []moteurStrataPose, servie, secours string) string {
	mill := servie
	if mill == "" {
		mill = secours
	}
	if mill == "" {
		return ""
	}
	for _, m := range poses {
		if m.Mill == mill {
			return m.Control
		}
	}
	return ""
}

func avisVeilleControlStrata(pose, dernier string) string {
	if pose == "" || dernier == "" {
		return ""
	}
	if cmpVersion(dernier, pose) <= 0 {
		return ""
	}
	return "control Strata " + dernier + " publié, le poste pose le " + pose
}

func avisVeilleMoteurStrata(pose, dernier string) string {
	if pose == "" || dernier == "" {
		return ""
	}
	if cmpVersion(dernier, pose) <= 0 {
		return ""
	}
	return "moteur Strata " + dernier + " publié, le poste pose le " + pose
}

func moteurDernierDuFeed(f *feedStrata, plateforme, backend, arch string) string {
	if f == nil || plateforme == "" || backend == "" || arch == "" {
		return ""
	}
	if p := dernierPaquetDuFeed(f, plateforme, backend, arch, ""); p != nil {
		return strings.TrimSpace(p.Version)
	}
	return ""
}

func assemblerAvisVeilleStrata(control, moteur string) string {
	if control == "" {
		return moteur
	}
	if moteur == "" {
		return control
	}
	return control + " · " + moteur
}

func releverControlStrata(servie string) {
	veilleControlStrata.Lock()
	if veilleControlStrata.EnCours {
		veilleControlStrata.Unlock()
		return
	}
	veilleControlStrata.EnCours = true
	veilleControlStrata.Unlock()

	poses := moteursStrataPoses()
	pose := controlDuMoteurServi(poses, servie, moteurPoséLePlusRécentDe(poses))
	plateforme := plateformeStrata(runtime.GOOS, runtime.GOARCH)
	f, err := lireFeedStrataADistance()
	if err != nil {
		f = nil
	}

	dernier := ""
	if pose != "" {
		if _, version, err := controlDuFeedStrata(f, plateforme); err == nil {
			dernier = strings.TrimSpace(version)
		}
	}

	moteurPose := servie
	if moteurPose == "" {
		moteurPose = moteurPoséLePlusRécentDe(poses)
	}
	moteurDernier := ""
	if moteurPose != "" {
		moteurDernier = moteurDernierDuFeed(f, plateforme, "hip", archDuMoteurHIP())
	}

	veilleControlStrata.Lock()
	defer veilleControlStrata.Unlock()
	veilleControlStrata.EnCours = false
	veilleControlStrata.At = time.Now()
	veilleControlStrata.Pose = pose
	veilleControlStrata.Dernier = dernier
	veilleControlStrata.MoteurPose = moteurPose
	veilleControlStrata.MoteurDernier = moteurDernier
	veilleControlStrata.Avis = assemblerAvisVeilleStrata(
		avisVeilleControlStrata(pose, dernier),
		avisVeilleMoteurStrata(moteurPose, moteurDernier),
	)
	veilleControlStrata.Joue = true
}

func avisControlStrata(servie string) string {
	veilleControlStrata.Lock()
	avis, joue, at, enCours := veilleControlStrata.Avis, veilleControlStrata.Joue, veilleControlStrata.At, veilleControlStrata.EnCours
	veilleControlStrata.Unlock()
	if !joue || time.Since(at) >= dureeVeilleControlStrata {
		if !enCours {
			go releverControlStrata(servie)
		}
	}
	return avis
}
