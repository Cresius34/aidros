package aidros

import (
	"net/http"
	"strings"
)

const (
	operationDemarrerMoteur    = "agent.demarrer_moteur"
	operationArreterMoteur     = "agent.arreter_moteur"
	operationBasculerPreset    = "agent.basculer_preset"
	operationChargerModele     = "agent.charger_modele"
	operationDechargerModele   = "agent.decharger_modele"
	operationLancerOperation   = "agent.lancer_operation"
	operationAnnulerOperation  = "agent.annuler_operation"
	operationRendreResultat    = "agent.rendre_resultat"
	operationPublierArtefact   = "agent.publier_artefact"
	operationReleverRessources = "agent.relever_ressources"
	operationRejoindre         = "agent.rejoindre"
	operationPartir            = "agent.partir"
)

var operationsAgentAutorisees = []string{
	operationDemarrerMoteur,
	operationArreterMoteur,
	operationBasculerPreset,
	operationChargerModele,
	operationDechargerModele,
	operationLancerOperation,
	operationAnnulerOperation,
	operationRendreResultat,
	operationPublierArtefact,
	operationReleverRessources,
	operationRejoindre,
	operationPartir,
}

const (
	codeOperationManquante              = "operation_manquante"
	codeCommandeShellRefusee            = "commande_shell_non_acceptee"
	codeOperationInconnue               = "operation_inconnue"
	caracteresInterditsDansUneOperation = " \t\n\r;|&$`()'\"<>\\/"
)

func operationAgentAcceptee(operation string) *ClusterErreur {
	op := strings.TrimSpace(operation)
	if op == "" {
		return &ClusterErreur{Code: codeOperationManquante, Message: "aucune opération n'est demandée", Recu: "(vide)", Attendu: listeDesOperationsAgent(), Champ: "operation", Remediable: true}
	}
	if a := strings.IndexAny(op, caracteresInterditsDansUneOperation); a >= 0 {
		return &ClusterErreur{Code: codeCommandeShellRefusee, Message: "l'Agent ne reçoit pas de commande shell : il n'exécute que des opérations nommées, et le shell arbitraire emporterait des chemins absolus et des secrets", Recu: op, Attendu: listeDesOperationsAgent(), Champ: "operation", Remediable: true}
	}
	for _, autorisee := range operationsAgentAutorisees {
		if op == autorisee {
			return nil
		}
	}
	return &ClusterErreur{Code: codeOperationInconnue, Message: "cette opération n'est pas dans la liste autorisée", Recu: op, Attendu: listeDesOperationsAgent(), Champ: "operation", Remediable: true}
}

func listeDesOperationsAgent() string {
	return strings.Join(operationsAgentAutorisees, " | ")
}

func handleClusterOperations(w http.ResponseWriter, r *http.Request) {
	repondues := make([]string, 0, len(operationsAgentAutorisees))
	repondues = append(repondues, operationsAgentAutorisees...)

	corps := map[string]any{
		"operations":       repondues,
		"shell_arbitraire": false,
		"note":             "l'Agent n'exécute aucune commande shell arbitraire du Hub : les opérations nommées sont la seule porte",
	}
	if demande := strings.TrimSpace(r.URL.Query().Get("operation")); demande != "" {
		corps["operation_demandee"] = demande
		if e := operationAgentAcceptee(demande); e != nil {
			corps["avis"] = e.Code + " : " + e.Message + " (recu=" + e.Recu + ", attendu=" + e.Attendu + ")"
		} else {
			corps["operation_acceptee"] = true
		}
	}
	sendJSON(w, http.StatusOK, clusterSansSecrets(corps))
}
