package aidros

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const extKeyService = "EXTERNAL_SERVICE"

const stateExtService = "ext_service"

var extServiceRe = regexp.MustCompile(`^(?:` + aidrosUnitePrefixe + `|` + ajeanUniteAvant + `)[a-z0-9][a-z0-9-]{0,40}$`)

func externalServiceOf(cfg map[string]string) string {
	if !isExternalConfig(cfg) {
		return ""
	}
	return strings.TrimSpace(cfg[extKeyService])
}

func validExternalService(name string) bool { return extServiceRe.MatchString(name) }

var (
	extUnitAction = unitAction
	extWaitGPUs   = waitGPUsReleased
	extUnitPIDs   = unitPIDs
	extUnitState  = unitActiveState
)

func syncExternalService(cfg map[string]string) error {
	if parallelBuild() {
		return nil
	}
	want := externalServiceOf(cfg)
	if want != "" && !validExternalService(want) {
		return fmt.Errorf("%s invalide : %q (attendu : %s<nom>, ou %s<nom> sur un poste d'avant)",
			extKeyService, want, aidrosUnitePrefixe, ajeanUniteAvant)
	}
	prev := getStr(bkState, stateExtService)
	if prev != "" && prev != want && validExternalService(prev) {
		pids := extUnitPIDs(prev)
		if err := extUnitAction(prev, "stop"); err != nil {
			return fmt.Errorf("arrêt de %s : %w", prev, err)
		}
		_ = putStr(bkState, stateExtService, "")
		extWaitGPUs(pids, 30*time.Second)
	}
	if want == "" {
		return nil
	}
	if err := extUnitAction(want, "start"); err != nil {
		return fmt.Errorf("démarrage de %s : %w", want, err)
	}
	return putStr(bkState, stateExtService, want)
}

var extHealthClient = &http.Client{Timeout: 1500 * time.Millisecond}

func externalServiceReady(cfg map[string]string) (bool, string) {
	svc := externalServiceOf(cfg)
	if svc == "" {
		return true, ""
	}
	switch extUnitState(svc) {
	case "active":
	case "activating", "reloading":
		return false, ""
	case "failed":
		return false, svc + " s'est arrêté en erreur (journalctl -u " + svc + ")"
	default:
		return false, ""
	}
	api := strings.TrimSuffix(completionsURL(cfg[extKeyURL]), "/chat/completions")
	root := strings.TrimSuffix(api, "/v1")
	for _, u := range []string{root + "/health", api + "/models"} {
		resp, err := extHealthClient.Get(u)
		if err != nil {
			return false, ""
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return true, ""
		}
	}
	return false, ""
}
