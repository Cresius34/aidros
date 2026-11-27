package aidros

import (
	"fmt"
	"os"
	"path/filepath"
)

// migrateNomsMarque renomme, AU LANCEMENT, les fichiers et dossiers qui portent
// encore le nom d'avant. Ordre de l'humain du 26/11 : « plus qu'une bascule,
// faire un renommage des ancienne version nominative vers la nouvelle au
// lancement de l'exe ».
//
// Ce geste remplace celui que décrivait store.go — « ne renomme pas le fichier,
// on le fera lors de la bascule » (ordre du 21/11). La bascule EST ce lancement.
// Les chemins côté lecture (dbPath, aidrosDir) admettent TOUJOURS l'ancien nom :
// si un renommage échoue, l'application démarre et fonctionne comme avant, elle
// n'a simplement pas encore basculé.
//
// Appelé par Main(), après le placement d'AJEAN_HOME (parallel_profile.go:202 le
// pose avant toute chose pour la cible portable) et avant la première ouverture.
// Vérifié, pas supposé : le paquet n'a que deux init() (aidros_files.go:132,
// sys_platform_windows.go:24) et aucun ne touche le disque — rien n'a donc pu
// ouvrir un ancien nom avant nous.
//
// RÈGLE DE FOND : on ne détruit jamais. Une cible déjà présente GAGNE — c'est le
// nom que le code lit désormais — et la source est mise de côté sous
// suffixeNomsAvant, jamais écrasée. Un os.Rename qui échoue (fichier ouvert,
// droits, montage) est annoncé et laisse les deux noms en place.
//
// DANS CE GESTE depuis le second ordre du 26/11 (« oui donc renomme ») : le
// dossier de travail du mode (jean-workspace/ → aidros-workspace/). Il avait
// été laissé hors liste parce que son nom est aussi un PRÉFIXE D'URL que le
// navigateur envoie (ui/src/js/14-attach.js, ui/src/js/23-aidros-files.js) et
// que le serveur compare (aidrosWSPrefix) : le renommer seul cassait les pièces
// jointes en vol. Il se joue donc avec le JS et avec la tolérance double à la
// lecture (sousPrefixeDossierMode, aidrosWorkspace), dans le MÊME commit.
//
// LE DOSSIER EST VOISIN DU WORKSPACE DES PROJETS, pas sous le home : son parent
// se résout par dossierTravailMode() (chat_space.go). Et « ajean-workspace »,
// le dernier recours des PROJETS (chat_workspace.go), reste où il est : le
// renommer ferait du dossier du mode et de celui des projets le MÊME dossier
// quand ce dernier recours s'applique.
const marqueurNomsMarque = ".renommage-marque"

// suffixeNomsAvant garde une source qui entrait en collision avec sa cible : le
// fichier reste lisible, il ne gêne plus, et rien n'a été écrasé.
const suffixeNomsAvant = ".avant-marque"

// migrationNoms est un renommage : un nom d'avant, un nom d'après, et le dossier
// où les chercher. dossier=true déplace un arbre (fusion si la cible existe).
type migrationNoms struct {
	depuis  string
	vers    string
	dossier bool
	parent  string
}

// migrationsNomsMarque dresse la liste, sous le home RÉSOULU maintenant (et non
// à l'initialisation du paquet : AjeanHome() dépend d'AJEAN_HOME, que le build
// portable ne pose qu'une fois dans Main()).
//
// Les paires de constantes (aidrosDirName/jeanDirNomAvant, aidrosUnitName/
// ajeanUnitNameAvant, aidrosScriptsNom/jeanScriptsNomAvant, nomBase/nomBaseAvant)
// sont écrites côte à côte dans leur fichier ; TestPairesDeNomsMarque rougit si
// l'une bouge sans l'autre.
//
// PAS DE SUFFIXE "-wal" NI "-shm" : c'était mon hypothèse SQLite, démontée à la
// source. bbolt verrouille son propre fichier (bbolt@v1.5.0 db_windows.go:35,
// LockFileEx) et ne crée aucun fichier de côté — mesuré aussi sur le disque :
// seul bddtchat.db existe à la racine du home.
func migrationsNomsMarque() []migrationNoms {
	home := AidrosHome()
	m := []migrationNoms{
		// La base d'abord : dbPath préfère déjà le nouveau nom, donc le renommage
		// ne fait que rapprocher ce que la lecture admettait.
		{depuis: nomBaseAvant, vers: nomBase, parent: home},
		// Le worker de l'interface, hors systemd (Windows, macOS) : pid et journal.
		{depuis: ajeanUnitNameAvant + ".pid", vers: aidrosUnitName + ".pid", parent: home},
		{depuis: ajeanUnitNameAvant + ".log", vers: aidrosUnitName + ".log", parent: home},
		// Les scripts du mode.
		{depuis: jeanScriptsNomAvant, vers: aidrosScriptsNom, dossier: true, parent: home},
		// Les JOURNAUX du moteur, sur l'ordre du 26/11 : « même ajean-engine.log
		// doit changer de nom à sa génération ». Ces deux noms sont écrits EN DUR
		// par NOTRE code (web_engine_job.go, parallel_engine.go), ils ne dérivent
		// pas de serviceName() : aucun contrat extérieur. Mesurés sur la machine du
		// développement : 4 085 o pour l'un (queue relue = des lignes du JOB
		// d'installation, pas du service), 18 334 019 o pour l'autre.
		//
		// ⚠ CE QUE ÇA DIVISE, mesuré et non supposé. Sur le build PORTABLE — celui
		// qui sert ici et chez Bekka — un SEUL producteur de « ajean-engine.log » :
		// serviceAction court-circuite sur parallelBuild() dès sa première ligne
		// (sys_service_windows.go:77) et svcStart n'est appelé QUE depuis son switch
		// (:86, :96) — donc il est couvert, même sans garde à lui. La génération
		// passe alors par parallelEngineLogEcrire. La bascule y est totale.
		//
		// Sur un poste INSTALLÉ, « ajean-engine.log » a DEUX producteurs : le job
		// d'installation et le service (sys_service_windows.go:44,
		// serviceName()+".log" avec serviceName() = « ajean-engine »). Après ce
		// geste, le job écrit sous le nom neuf et le service sous celui d'hier :
		// le journal s'Y SÉPARERAIT en deux, jusqu'à la tranche « home et service »
		// (AJEAN_SERVICE, où l'humain a dit « on reliera les postes à nouveau »).
		//
		// MESURE DE L'ÉTAT ICI, qui ne prouve PAS lequel écrivait : le fichier
		// pesait 4 085 o / 10 lignes, et 10 lignes sur 10 citent un dossier
		// %TEMP%\TestParallelProfile… — donc ce sont MES « go test » qui l'ont
		// écrit, pas l'instance en service (le moteur est Strata, pas llama.cpp,
		// et le service ne tourne pas sur ce poste). Le producteur d'un usage
		// courant reste à mesurer chez l'installé : ce qui est prouvé ici, c'est
		// que lcSaveLine écrivait bien ce nom, et que la génération ne l'écrit plus.
		// Le renommage reste SÛR dans tous les cas : un journal tenu ouvert par un
		// moteur qui tourne fait ÉCHOUER os.Rename, c'est annoncé, les deux noms
		// restent, l'application démarre.
		{depuis: ajeanEngineLogAvant, vers: aidrosEngineLogNom, parent: home},
		{depuis: ajeanEngineTestLogAvant, vers: aidrosEngineTestLogNom, parent: home},
		// La mémoire du mode : un dossier par projet (projectsRoot = home/memory).
		{depuis: jeanDirNomAvant, vers: aidrosDirName, dossier: true, parent: projectsRoot()},
	}
	// Le dossier de travail du mode : voisin du workspace des PROJETS, donc pas
	// sous le home par construction — son parent se résout ici. Effet de bord
	// assumé et nommé : dossierTravailMode() appelle agentWorkspace(), qui CRÉE
	// le workspace des projets au besoin (chat_workspace.go, MkdirAll + son
	// fichier de preuve). Il le crée de toute façon au lancement ; la migration
	// le fait juste une fraction plus tôt, et sans le résoudre on ne saurait pas
	// où chercher.
	//
	// ⚠ LE PARENT DOIT ÊTRE LE HOME, sinon rien n'est posé. Deux raisons, toutes
	// deux mesurées :
	//   - vide, filepath.Join le rendrait RELATIF : on irait renommer un
	//     « jean-workspace » du dossier courant de l'application, où qu'il soit ;
	//   - agentWorkspace() est sous sync.Once (chat_workspace.go:25) : résolu une
	//     fois, il NE BOUGE PLUS, même si un test pose AJEAN_HOME ensuite. Sans
	//     ce garde, « go test » (dont le home est un dossier temporaire) irait
	//     renommer le dossier de travail RÉEL de la machine — et ses pièces
	//     jointes avec lui.
	// Les replis de agentWorkspace() (home/aidros/workspace, %TEMP%, dossier
	// courant) tombent donc hors de la migration : ils gardent leur nom, et
	// aidrosWorkspace() les retrouve quand même puisqu'il admet l'ancien.
	if parent := filepath.Clean(dossierTravailMode()); parent != "" && parent == filepath.Clean(home) {
		m = append(m, migrationNoms{depuis: jeanWSNomAvant, vers: aidrosWSNom, dossier: true, parent: parent})
	}
	return m
}

// migrateNomsMarque joue les renommages. Il rend le nombre de choses déplacées
// et, s'il y en a, la première erreur : le compte-rendu se affiche, l'application
// démarre quand même.
func migrateNomsMarque() (int, error) {
	marker := filepath.Join(AidrosHome(), marqueurNomsMarque)
	// Le marqueur est écrit AVANT le premier geste et retiré à la fin : reste-t-il
	// en place qu'il raconte une migration coupée (coupure, arrêt brutal). Le geste
	// se rejoue alors, sans danger : une source absente ne se renomme pas.
	poseMarqueur := os.WriteFile(marker, []byte("en cours\n"), 0o600) == nil
	n, err := renommeNomsMarque()
	if poseMarqueur {
		if rmErr := os.Remove(marker); rmErr != nil && err == nil {
			err = fmt.Errorf("marqueur %s retiré difficilement : %w", marqueurNomsMarque, rmErr)
		}
	}
	return n, err
}

func renommeNomsMarque() (int, error) {
	n := 0
	var premiereErr error
	for _, m := range migrationsNomsMarque() {
		src := filepath.Join(m.parent, m.depuis)
		if _, err := os.Lstat(src); err != nil {
			continue // rien à faire ici, et ce n'est pas une erreur
		}
		dst := filepath.Join(m.parent, m.vers)
		var err error
		if m.dossier {
			err = deplaceDossier(src, dst)
		} else {
			err = deplaceFichier(src, dst)
		}
		n++
		if err != nil && premiereErr == nil {
			premiereErr = fmt.Errorf("%s → %s : %w", m.depuis, m.vers, err)
		}
	}
	return n, premiereErr
}

// deplaceFichier renomme un fichier. Collision : la cible garde ce qu'elle est,
// la source est poussée de côté sous suffixeNomsAvant.
func deplaceFichier(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return metDeCote(src)
	}
	if err := os.Rename(src, dst); err != nil {
		metDeCote(src)
		return err
	}
	return nil
}

// deplaceDossier déplace un dossier. Cas simple : la cible est absente, on
// renomme l'arbre entier. Collision : on fusionne entrée par entrée — la cible
// garde ses fichiers, la source est mise de côté, et le dossier vidé disparaît.
// On n'écrase JAMAIS un fichier de la cible avec celui de la source : sous
// memory/_jean comme sous memory/_aidros ce sont des pages de mémoire, écraser
// l'une des deux serait en perdre une sans le dire.
func deplaceDossier(src, dst string) error {
	if _, err := os.Lstat(dst); err != nil {
		return os.Rename(src, dst)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if _, err := os.Lstat(d); err == nil {
			if cErr := metDeCote(s); cErr != nil {
				return cErr
			}
			continue
		}
		if err := os.Rename(s, d); err != nil {
			return err
		}
	}
	// La source est soit vide, soit pleine de copies mises de côté : dans les deux
	// cas elle ne gêne plus. On ne la retire que si elle est vide.
	if reste, err := os.ReadDir(src); err == nil && len(reste) == 0 {
		return os.Remove(src)
	}
	return nil
}

// metDeCote pousse un chemin vers suffixeNomsAvant. Si ce nom est déjà pris (une
// migration déjà coupée avant), on laisse l'original en place : mieux vaut deux
// noms qu'un fichier perdu.
func metDeCote(src string) error {
	cote := src + suffixeNomsAvant
	if _, err := os.Lstat(cote); err == nil {
		return nil
	}
	return os.Rename(src, cote)
}
