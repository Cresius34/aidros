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
	At      time.Time
	Pose    string
	Dernier string
	Avis    string
	Joue    bool
	EnCours bool
}

func controlDuMoteurServi(poses []moteurStrataPose, servie, epinglee string) string {
	mill := servie
	if mill == "" {
		mill = epinglee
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

func releverControlStrata(servie string) {
	veilleControlStrata.Lock()
	if veilleControlStrata.EnCours {
		veilleControlStrata.Unlock()
		return
	}
	veilleControlStrata.EnCours = true
	veilleControlStrata.Unlock()

	pose := controlDuMoteurServi(moteursStrataPoses(), servie, strataVersion)
	dernier := ""
	if pose != "" {
		f, err := lireFeedStrataADistance()
		if err == nil && f != nil {
			if _, version, err := controlDuFeedStrata(f, plateformeStrata(runtime.GOOS, runtime.GOARCH)); err == nil {
				dernier = strings.TrimSpace(version)
			}
		}
	}

	veilleControlStrata.Lock()
	defer veilleControlStrata.Unlock()
	veilleControlStrata.EnCours = false
	veilleControlStrata.At = time.Now()
	veilleControlStrata.Pose = pose
	veilleControlStrata.Dernier = dernier
	veilleControlStrata.Avis = avisVeilleControlStrata(pose, dernier)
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
