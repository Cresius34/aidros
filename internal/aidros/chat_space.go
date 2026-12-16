package aidros

// chat_space.go — l'ESPACE de travail de l'agent : workspace + dossier de scripts.
//
// Le mode Jean a le sien, séparé de celui des projets. Sans ça, Jean modifiait les
// scripts d'un projet (ex. le script de la boîte mail) et la mémoire du projet ne
// correspondait plus au code quand on y revenait. Chaque espace est cloisonné dans
// les deux sens : Jean n'a pas accès au workspace ni aux scripts des projets, et
// les projets n'ont pas accès à ceux de Jean.
//
// L'espace voyage dans le contexte du tour (withAidrosSpace dans runChat) : les
// outils write/edit/bash/see_image le lisent sans changer leur logique.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

type aidrosSpaceKey struct{}

// withAidrosSpace marque le contexte comme appartenant au mode Jean.
func withAidrosSpace(ctx context.Context) context.Context {
	return context.WithValue(ctx, aidrosSpaceKey{}, true)
}

func isAidrosSpace(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(aidrosSpaceKey{}).(bool)
	return v
}

// aidrosWorkspace est voisin du workspace général (même parent, donc inscriptible
// là où celui-ci l'est). Il s'appelait « jean-workspace » ; la paire est
// surveillée par TestPairesDeNomsMarque et migrate_noms.go renomme le dossier au
// lancement. SON NOM EST AUSSI UN PRÉFIXE D'URL que le navigateur envoie
// (ui/src/js/14-attach.js, ui/src/js/23-aidros-files.js) et que le serveur
// compare (aidrosWSPrefix) : les deux bords se jouent dans le MÊME commit.
//
// NE PAS RENOMMER « ajean-workspace » (chat_workspace.go, dernier recours des
// PROJETS) : ce dossier-ci est dérivé du Parent du workspace des projets. Le
// renommer en « aidros-workspace » ferait de celui du mode ET de celui des
// projets le MÊME dossier %TEMP%\aidros-workspace quand le dernier recours
// s'applique — le cloisonnement que refuse l'avis ci-dessous disparaîtrait,
// silencieusement, sur la seule machine où il se voit.
const (
	aidrosWSNom    = "aidros-workspace"
	jeanWSNomAvant = "jean-workspace"
)

// dossierTravailMode : le dossier qui porte le dossier de travail du mode, ou
// "" si le workspace des projets est introuvable.
func dossierTravailMode() string {
	ws := agentWorkspace()
	if ws == "" {
		return ""
	}
	return filepath.Dir(ws)
}

// aidrosWorkspace résout le dossier de travail du mode. Comme aidrosScriptsDir,
// le nom d'aujourd'hui gagne s'il existe, sinon celui d'hier : un poste qui n'a
// pas encore basculé doit retrouver ses pièces jointes, pas repartir d'un
// dossier vide — le navigateur, lui, peut encore porter l'ancien préfixe.
func aidrosWorkspace() string {
	parent := dossierTravailMode()
	if parent == "" {
		return ""
	}
	nouveau := filepath.Join(parent, aidrosWSNom)
	if !isDir(nouveau) {
		if ancien := filepath.Join(parent, jeanWSNomAvant); isDir(ancien) {
			return ancien
		}
	}
	return nouveau
}

// aidrosScriptsDir : le dossier de scripts du mode, sous le home. Il s'appelait
// « jean-scripts » ; la paire est surveillée par TestPairesDeNomsMarque et
// migrate_noms.go renomme le dossier au lancement.
const (
	aidrosScriptsNom    = "aidros-scripts"
	jeanScriptsNomAvant = "jean-scripts"
)

// aidrosScriptsDir résout le dossier de scripts du mode. Comme aidrosDir, le
// nom d'aujourd'hui gagne s'il existe, sinon celui d'hier : un poste qui n'a
// pas encore basculé doit retrouver ses scripts, pas repartir d'un dossier vide.
func aidrosScriptsDir() string {
	nouveau := filepath.Join(AidrosHome(), aidrosScriptsNom)
	if !isDir(nouveau) {
		if ancien := filepath.Join(AidrosHome(), jeanScriptsNomAvant); isDir(ancien) {
			return ancien
		}
	}
	return nouveau
}

func spaceWorkspace(ctx context.Context) string {
	if isAidrosSpace(ctx) {
		return aidrosWorkspace()
	}
	return agentWorkspace()
}

// scriptsDirFor : dossier de scripts d'une tâche (Jean ou projets).
func scriptsDirFor(jean bool) string {
	if jean {
		return aidrosScriptsDir()
	}
	return scriptsDir()
}

// otherSpaceDirs : les dossiers de l'AUTRE espace, interdits à celui-ci. Les
// pièces jointes (workspace/uploads) restent lisibles depuis Jean : c'est là que
// l'UI dépose les fichiers envoyés dans le chat, quel que soit le mode.
func otherSpaceDirs(ctx context.Context) []string {
	if isAidrosSpace(ctx) {
		return []string{agentWorkspace(), scriptsDir()}
	}
	return []string{aidrosWorkspace(), aidrosScriptsDir()}
}

func spaceExempt(path string) bool {
	return underDir(path, filepath.Join(agentWorkspace(), "uploads"))
}

func spaceRefusal(ctx context.Context, d string) string {
	if isAidrosSpace(ctx) {
		return fmt.Sprintf("[refusé] %s appartient aux projets Aidros, pas à ce mode. Travaille dans ton propre espace (%s, scripts dans %s).", d, aidrosWorkspace(), aidrosScriptsDir())
	}
	return fmt.Sprintf("[refusé] %s appartient au mode %s, pas à ce projet.", d, nomDeLAssistant)
}

// guardSpacePath refuse un chemin (déjà résolu) situé dans l'autre espace.
func guardSpacePath(ctx context.Context, path string) string {
	if spaceExempt(path) {
		return ""
	}
	for _, d := range otherSpaceDirs(ctx) {
		if d != "" && underDir(path, d) {
			return spaceRefusal(ctx, d)
		}
	}
	return ""
}

// guardSpaceCommand refuse une commande shell qui cite un dossier de l'autre
// espace (même heuristique textuelle que guardToolOnlyCommand).
func guardSpaceCommand(ctx context.Context, command string) string {
	lc := strings.ToLower(command)
	// Jean : pas de remontée relative. Son workspace est voisin de celui des
	// projets, un « ../workspace » y menait tout droit sans citer le chemin
	// absolu. Il n'en a pas besoin : son espace s'adresse en chemins absolus.
	if isAidrosSpace(ctx) && hasParentRef(command) {
		return fmt.Sprintf("[refusé] pas de « .. » dans tes commandes : utilise des chemins absolus dans ton espace (%s, scripts dans %s).", aidrosWorkspace(), aidrosScriptsDir())
	}
	up := strings.ToLower(normPath(filepath.Join(agentWorkspace(), "uploads")))
	for _, d := range otherSpaceDirs(ctx) {
		if d == "" {
			continue
		}
		nd := strings.ToLower(normPath(d))
		// Retire les mentions autorisées (pièces jointes) avant de chercher.
		if strings.Contains(strings.ReplaceAll(lc, up, ""), nd) {
			return spaceRefusal(ctx, d)
		}
	}
	return ""
}

// hasParentRef : la commande contient-elle un segment de chemin « .. » ?
func hasParentRef(command string) bool {
	f := func(r rune) bool {
		return r == '/' || r == '\\' || r == ' ' || r == '\t' || r == '\n' || r == '"' || r == '\'' || r == ';' || r == '&' || r == '|' || r == '=' || r == '(' || r == ')' || r == '<' || r == '>'
	}
	for _, seg := range strings.FieldsFunc(command, f) {
		if seg == ".." {
			return true
		}
	}
	return false
}
