package aidros

import (
	"os"
	"strings"
	"testing"
)

// Filet du lot « AJEAN_WORKSPACE » de la campagne du 26/11.
//
// ⭐ POURQUOI IL PORTE SUR workspaceCandidates ET PAS SUR agentWorkspace. Le second est
// sous sync.Once (chat_workspace.go:33) : résolu par un test lancé avant lui, il NE BOUGE
// PLUS, même si t.Setenv pose la variable ensuite — la trappe est déjà écrite plus haut
// dans pieces_jointes_marque_test.go. workspaceCandidates est une fonction PURE : elle
// relit l'environnement à chaque appel, donc elle se joue dans n'importe quel ordre.
//
// ⭐ CE QUE LE FILET REFUSE. Retirer la lecture de l'ancien nom ne casse la compilation
// NI le reste de la suite : la variable absente fait simplement retomber l'agent sur un
// candidat PAR DÉFAUT. Donc la faute se vivrait chez l'humain comme « mes fichiers sont
// partis ailleurs », sans un mot d'erreur. C'est la classe exacte des marqueurs et des
// journaux : une lecture d'un seul nom rend un absent qui a l'air d'un absent.

// TestWorkspaceAdmetLesDeuxNoms : la variable, dans l'ordre. Le neuf gagne, l'ancien est lu.
func TestWorkspaceAdmetLesDeuxNoms(t *testing.T) {
	noveau := t.TempDir()
	ancien := t.TempDir()

	// Un seul nom posé : c'est lui, en tête de liste. Les deux cas, car un poste d'avant
	// ne pose QUE celui d'hier et ne doit surtout pas glisser sur un candidat par défaut.
	t.Setenv(workspaceEnv, noveau)
	t.Setenv(workspaceEnvAvant, "")
	if c := workspaceCandidates(); len(c) == 0 || c[0] != noveau {
		t.Errorf("seul %s posé : workspaceCandidates() ouvre sur %q, veut %q en tête",
			workspaceEnv, premiat(c), noveau)
	}

	t.Setenv(workspaceEnv, "")
	t.Setenv(workspaceEnvAvant, ancien)
	if c := workspaceCandidates(); len(c) == 0 || c[0] != ancien {
		t.Errorf("seul %s posé (le cas d'un poste d'avant) : workspaceCandidates() ouvre sur %q, veut %q en tête. "+
			"Sans cette admission l'agent écrirait ailleurs sans que rien ne le nomme",
			workspaceEnvAvant, premiat(c), ancien)
	}

	// Les deux posés : le NEUF gagne. C'est le sens d'une bascule, et les deux coexistent
	// (mesuré le 26/11 sur AIDROS_HOME/AJEAN_HOME : PowerShell rend les deux valeurs).
	t.Setenv(workspaceEnv, noveau)
	t.Setenv(workspaceEnvAvant, ancien)
	c := workspaceCandidates()
	if len(c) < 2 || c[0] != noveau || c[1] != ancien {
		t.Errorf("les deux posés : veut [%q, %q] en tête, workspaceCandidates() rend %q",
			noveau, ancien, deuxPremiers(c))
	}
}

// TestWorkspaceVideNestPasUnCandidat : une variable posée à vide ou à des espaces ne doit
// pas entrer en tête. Un chemin vide en tête ferait MkdirAll("") puis CreateTemp("") :
// l'agent écrirait à la racine du disque courant.
func TestWorkspaceVideNestPasUnCandidat(t *testing.T) {
	t.Setenv(workspaceEnv, "   ")
	t.Setenv(workspaceEnvAvant, "")
	c := workspaceCandidates()
	if len(c) == 0 {
		t.Fatal("workspaceCandidates() rend une liste vide : plus aucun candidat")
	}
	for i, v := range c {
		if strings.TrimSpace(v) == "" {
			t.Errorf("candidat %d est vide ou blanc : %q (un vide en tête enverrait l'agent à la racine du disque)", i, v)
		}
	}
}

// TestWorkspaceNomDuDernierRecoursResteDifferencie : le dernier recours des PROJETS garde
// son nom d'hier, VOLONTAIREMENT. Le dossier du mode s'appelle aidros-workspace
// (chat_space.go:50). Si les deux se alignent sur le même nom, le dernier recours du mode
// et celui des projets retombent sur le MÊME dossier %TEMP% — le cloisonnement disparaît
// silencieusement, sur la seule machine où il se voit. Le filet fige la DIFFÉRENCE.
func TestWorkspaceNomDuDernierRecoursResteDifferencie(t *testing.T) {
	t.Setenv(workspaceEnv, "")
	t.Setenv(workspaceEnvAvant, "")
	c := workspaceCandidates()
	var temp string
	for _, v := range c {
		if len(v) > len(os.TempDir()) && strings.HasPrefix(v, os.TempDir()) {
			temp = v
		}
	}
	if temp == "" {
		t.Skip("aucun candidat sous le répertoire temporaire sur cette plateforme")
	}
	if strings.Contains(temp, aidrosWSNom) {
		t.Errorf("le dernier recours des projets a pris le nom du mode (%q) : %q. Les deux espaces retomberaient sur le MÊME dossier temporaire quand le dernier recours s'applique", aidrosWSNom, temp)
	}
}

func premiat(c []string) string {
	if len(c) == 0 {
		return "(liste vide)"
	}
	return c[0]
}

func deuxPremiers(c []string) []string {
	if len(c) >= 2 {
		return c[:2]
	}
	return c
}
