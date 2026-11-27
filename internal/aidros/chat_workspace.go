package aidros

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Dossier de travail du mode agent.
//
// Sans ça, les outils write/edit/bash héritent du répertoire courant du PROCESSUS :
// le modèle écrit "meteo.json", et le fichier atterrit là d'où l'utilisateur a
// lancé ajean — le Bureau quand on double-clique l'installateur, C:\ProgramData\ajean\bin
// quand on lance le binaire installé. Personne ne s'attend à voir un chat déposer
// des fichiers sur son Bureau. On donne donc à l'agent un dossier à lui : les
// chemins relatifs y sont résolus, et le shell y démarre. Les chemins ABSOLUS
// restent honorés tels quels — quand l'utilisateur demande d'écrire dans un
// dossier précis, ça doit marcher.

// Les deux noms de la variable qui dit où l'agent écrit. AIDROS_WORKSPACE est celui
// d'aujourd'hui ; AJEAN_WORKSPACE reste LU, au patron d'AJEAN_HOME (run.go:278) : la
// variable est posée par l'humain et par les postes installés avant la campagne du
// 26/11. La retirer enverrait l'agent écrire ailleurs sans rien lui annoncer.
// Le NEUF est cherché AVANT : c'est le sens d'une bascule, et les deux coexistent.
const (
	workspaceEnv      = "AIDROS_WORKSPACE"
	workspaceEnvAvant = "AJEAN_WORKSPACE"
)

// ⚠ « ajean-workspace », le DERNIER RECOURS des projets (workspaceCandidates, tout en
// bas de la liste), n'est PAS renommé : le dossier du mode s'appelle
// aidros-workspace (chat_space.go:50). Aligner celui des projets les ferait retomber
// sur le MÊME dossier %TEMP% quand le dernier recours s'applique — le cloisonnement
// entre les deux espaces disparaîtrait, silencieusement.

var (
	workspaceOnce sync.Once
	workspacePath string
)

// agentWorkspace renvoie le dossier de travail de l'agent, créé au besoin. Il
// essaie plusieurs emplacements car AjeanHome() vaut %ProgramData%\ajean sous
// Windows, qui n'est pas inscriptible par un utilisateur non administrateur.
func agentWorkspace() string {
	workspaceOnce.Do(func() {
		for _, dir := range workspaceCandidates() {
			if dir == "" {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				continue
			}
			// MkdirAll réussit sur un dossier existant même non inscriptible :
			// on vérifie l'écriture réelle.
			f, err := os.CreateTemp(dir, ".probe-*")
			if err != nil {
				continue
			}
			name := f.Name()
			f.Close()
			os.Remove(name)
			workspacePath = dir
			return
		}
		// Dernier recours : le répertoire courant, comportement historique.
		workspacePath, _ = os.Getwd()
	})
	return workspacePath
}

func workspaceCandidates() []string {
	var c []string
	// Les deux noms, dans cet ordre. Un poste d'avant ne pose que celui d'hier : une
	// lecture d'un seul nom le ferait retomber sur un candidat par défaut, donc ÉCRIRE
	// AILLEURS — l'agent travaillerait sans que personne nomme ce « ailleurs ».
	for _, nom := range []string{workspaceEnv, workspaceEnvAvant} {
		if v := strings.TrimSpace(os.Getenv(nom)); v != "" {
			c = append(c, v)
		}
	}
	c = append(c, workspaceDir())
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		c = append(c, filepath.Join(home, "aidros", "workspace"))
	}
	c = append(c, filepath.Join(os.TempDir(), "ajean-workspace"))
	return c
}

// resolveSpacePath résout un chemin fourni par le modèle. Absolu → inchangé ;
// "~/x" → dans le home de l'utilisateur ; relatif → dans le workspace de
// l'espace du tour (Jean ou projets).
func resolveSpacePath(ctx context.Context, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(p[1:], "/")))
		}
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(spaceWorkspace(ctx), filepath.FromSlash(p))
}
