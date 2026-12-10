package aidros

import (
	"strconv"
	"strings"
)

const (
	cleRegime = "regime"

	regimeInteractif = "interactive"
	regimeNominal    = "normal"
	regimeFond       = "background"
	regimeLot        = "batch"

	dureeBailInteractifSec = 300
	dureeBailFondSec       = 7200
	dureeBailLotSec        = 21600
	plafondDureeBailSec    = 86400

	codeRegimeInconnu = "regime_inconnu"
)

func regimesAutorises() []string {
	return []string{regimeInteractif, regimeNominal, regimeFond, regimeLot}
}

func listeDesRegimes() string {
	return strings.Join(regimesAutorises(), " | ")
}

func regimeConnu(regime string) bool {
	for _, autorise := range regimesAutorises() {
		if regime == autorise {
			return true
		}
	}
	return false
}

func regimeDuJob(j ClusterJob) string {
	if j.Target == nil {
		return ""
	}
	return strings.TrimSpace(j.Target[cleRegime])
}

func dureeDuRegime(regime string) (int, bool) {
	switch regime {
	case regimeInteractif:
		return dureeBailInteractifSec, true
	case regimeNominal:
		return plancherDureeResaSec, true
	case regimeFond:
		return dureeBailFondSec, true
	case regimeLot:
		return dureeBailLotSec, true
	}
	return 0, false
}

func borneLaDuree(secondes int) int {
	if secondes > plafondDureeBailSec {
		return plafondDureeBailSec
	}
	if secondes < plancherDureeResaSec {
		return plancherDureeResaSec
	}
	return secondes
}

func annonceDeLaDuree(secondes int, raison string) string {
	return raison + " : bail de " + strconv.Itoa(secondes) + " s"
}
