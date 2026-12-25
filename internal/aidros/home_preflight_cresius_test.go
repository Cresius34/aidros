package aidros

// TestPreflightHomeCresius — la preuve exécutée du defaut rencontre par
// l'humain le 14/11/2026 a 22:4x : le binaire 0.20.1.1 Cresius archive dans
// archive-0.20.1.1-veilleur-20261114\ ne demarre PAS Strata quand on selectionne
// un preset MoE.
//
// moeStrataPreflight resout MOE_CONFIG / MOE_SOURCE / MOE_PYTHON RELATIFS depuis
// AjeanHome() (backend_moe_strata.go:145 + strataPath). AjeanHome() n'a que trois
// sources (run.go:228) : $AJEAN_HOME, /etc/default/ajean (absent sous Windows),
// puis defaultAjeanHome() = homeRoot()+"\Aidros" = C:\ProgramData\Aidros (le nom
// « ajean » d'avant reste admis s'il existe déjà, voir repli_dossier_aidros_test.go).
//
// Mesure de ce soir : AJEAN_HOME n'est dans le registre NI machine NI utilisateur.
// L'app lancee depuis l'explorateur (chaine des peres mesuree : explorer.exe ->
// retour-binaire-...-ajean.exe) ne recoit donc PAS la variable. Le home tombe au
// repli, ou il n'y a aucun data\moe : le preflight rend « installation MoE
// incomplete », ce qui est exactement « ne lance pas le moteur ».
//
// Le test ne demarre rien : moeStrataPreflight ne fait que stat() et lire
// BUILD.json. Lecture seule, aucun moteur de 74 Go, aucun reseau.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// les cles telles que les presets les portent : relatives, resolues depuis le home.
func cresiusMoeConfig() map[string]string {
	return map[string]string{
		"ENGINE":      "moe",
		"MOE_BACKEND": "hip",
		"MOE_CONFIG":  filepath.Join("moe", "run", "strata-hip.json"),
		"MOE_SOURCE":  filepath.Join("moe", "strata-"+strataVersion+"-hip"),
		"MOE_PYTHON":  filepath.Join("moe", "strata-"+strataVersion+"-hip", "python", "python.exe"),
		"MOE_VISION":  "0",
	}
}

// TestPreflightSurLeVraiHome : ce que l'app trouverait si AJEAN_HOME est bien
// heritee. Le moteur est installe, donc la seule chose qui puisse manquer est la
// declaration de son millésime par engine/BUILD.json.
//
// La racine est RESOLUE PAR LA FONCTION, plus ecrite en dur : le dossier
// « Ajean v20.1 maj Cresius\data » mesure le 14/11 n'existe plus depuis le
// renommage de la racine, et un test qui le nommait sautait a chaque coup sans
// le dire. La declaration du millésime par engine/BUILD.json n'etait plus jugee
// par rien, meme pas par son propre filet. Meme raison que TestPreflightSurLeRepli,
// qui deja resout la racine par la fonction : un chemin ecrit en dur cesse de
// tester le geste le jour ou le nom bouge, et il le fait sans le dire.
func TestPreflightSurLeVraiHome(t *testing.T) {
	reel := defaultAidrosHome()
	if _, err := os.Stat(filepath.Join(reel, "moe", "strata-"+strataVersion+"-hip")); err != nil {
		t.Skip("le moteur " + strataVersion + " n'est pas installe sous " + reel + ", rien a mesurer")
	}
	t.Setenv("AJEAN_HOME", reel)
	config, base, err := moeStrataPreflight(cresiusMoeConfig())
	if err != nil {
		// Le refus attendu, nomme pour qu'on ne le confonde plus jamais avec l'autre.
		t.Logf("home reel : refuse — %v", err)
		if !strings.Contains(err.Error(), "pas sa version") {
			t.Fatalf("home reel : une piece manque, ce n'est pas l'appairage : %v", err)
		}
		return
	}

	// La branche qui reussit doit juger, pas raconter. Avant ceci elle loggait et
	// revenait : le filet se disait « PREFLIGHT OK » sans rien confronter, alors
	// que son en-tete promet l'appairage engine/BUILD.json avec la constante
	// epinglee. Et le texte qu'il loggeait lisait « version » dans la config de
	// lancement, qui ne porte pas cette cle : le log rendait <nil> depuis le
	// premier jour, ce qui n'a jamais rien dit a personne.
	if base["backend"] != "hip" {
		t.Errorf("le preflight rend un moteur de backend %v, attendu hip : le preset HIP se refuserait sur ce poste", base["backend"])
	}
	if config == "" {
		t.Error("le preflight reussit sans rendre le chemin de sa config de lancement : rien a relire")
	} else if !isFile(config) {
		t.Errorf("la config de lancement que le preflight a laisse passer est absente (%s)", config)
	}
	exe, _ := base["exe"].(string)
	if exe == "" {
		t.Fatal("le preflight reussit sans nommer l'executable du moteur")
	}
	if !isFile(exe) {
		t.Fatalf("l'executable que le preflight a laisse passer est absent (%s) : le moteur se lance a vide", exe)
	}

	meta, err := strataReadConfig(filepath.Join(filepath.Dir(exe), "BUILD.json"))
	if err != nil {
		t.Fatalf("engine/BUILD.json du moteur lu par le preflight ne se relit pas : %v", err)
	}
	if meta["version"] == nil || meta["version"] == "" {
		t.Error("engine/BUILD.json ne nomme aucune version : le préflight ne peut pas dire lequel de ses moteurs il a lancé")
	}
	if meta["backend"] != "hip" {
		t.Errorf("engine/BUILD.json declare le backend %v, attendu hip", meta["backend"])
	}
	// Le millésime ne se confronte pas ici : depuis l'ordre de l'humain du 21/11,
	// une divergence avertit et le preset demarre quand meme ; depuis celui du
	// 25/12, seul ce que le fabricant publie se confronte. Le dire en rouge ici
	// contredirait ce geste ; on le log, et le nom du moteur pose le rend lisible.
	t.Logf("home reel %s : preflight OK, moteur %v backend %v", reel, meta["version"], meta["backend"])
}

// TestPreflightSurLeRepli : ce que l'app trouve quand AJEAN_HOME n'est pas
// heritee, c'est-a-dire quand on la lance en double-cliquant. C'est LA cause du
// « le binaire archive ne demarre pas Strata » : l'archive n'a aucun data a cote
// d'elle, et le dossier de repli n'a aucun moteur installe.
//
// Le repli est resolu PAR LA FONCTION, pas ecrit en dur : il s'appelle « Aidros »
// depuis le 21/11 et « ajean » avant, et un test qui forcerait l'un des deux noms
// cesserait de tester le repli le jour ou le nom bouge — sans le dire.
//
// DEUX REFUS MESURES, et pas un. Sonde jouee le 22/11/2026 sous Windows, et
// journal du run #5 de la CI (sha 4185387) sous ubuntu a l'appui :
//
//	home EXISTANT et sans data\moe (la machine de l'humain) →
//		« Python ou serveur MoE absent : reprendre l'installation depuis Moteur »,
//		par le garde isFile(py) || !isFile(src\serve\server.py) de
//		backend_moe_strata.go:159.
//	home INEXISTANT (le repli d'un runner, /etc/aidros) →
//		un « lstat …: no such file or directory » NU, rendu par
//		filepath.EvalSymlinks(root) de parallelPathUnder (parallel_config.go:240),
//		qui n'a aucune tolerance pour un home absent : la boucle « missing » en
//		dessous ne traite que les CIBLES manquantes, jamais la racine.
//		CETTE ERREUR EST CELLE DU SYSTEME, donc son TEXTE change : sous Windows,
//		mesure du 4/12/2026, « GetFileAttributesEx C:\ProgramData\Aidros: Le
//		fichier spécifié est introuvable ». Le test rougissait chez l'humain pour
//		« message inattendu » alors que la demonstration tenait — le repli refusait
//		bien, sans moteur. D'ou os.IsNotExist, qui lit le FAIT et non le texte :
//		les deux systemes, les deux langues. Le depot fait deja ainsi ailleurs.
//
// Les deux disent la MEME chose — ici, il n'y a pas de moteur — donc la
// demonstration tient sur les deux. Ce qui est ecarte NOMMEMENT, pour ne jamais
// confondre : « backend MoE invalide » et « installation MoE incomplete » (cles
// MOE_* vides ou fausses : le preset est mal ecrit, ce n'est pas un repli vide)
// et « version figee » (l'appairage engine/BUILD.json, l'autre defaut de la
// série Gyro). Un home inexistant n'est pas un preset mal ecrit.
func TestPreflightSurLeRepli(t *testing.T) {
	repli := defaultAidrosHome()
	t.Setenv("AJEAN_HOME", repli)
	if _, err := os.Stat(filepath.Join(repli, "moe")); err == nil {
		t.Skip("le repli a un data\\moe : la demonstration ne tient plus ici")
	}
	_, _, err := moeStrataPreflight(cresiusMoeConfig())
	if err == nil {
		t.Fatal("le repli a passe le preflight : la demonstration est fausse")
	}
	t.Logf("repli %s : refuse — %v", repli, err)
	msg := err.Error()
	trou := strings.Contains(msg, "MoE absent") || os.IsNotExist(err)
	if !trou {
		t.Fatalf("message inattendu : %v", err)
	}
	for _, autre := range []string{"incomplet", "pas sa version", "backend MoE invalide"} {
		if strings.Contains(msg, autre) {
			t.Fatalf("ce n'est plus la demonstration du repli vide, c'est « %s » : %v", autre, err)
		}
	}
	// Le message REEL sous Windows, mesure a l'instant : « Python ou serveur MoE
	// absent : reprendre l'installation depuis Moteur ». C'est le garde
	// isFile(py) || !isFile(src\serve\server.py) de backend_moe_strata.go:159 qui
	// parle, pas celui de l'installation vide : les cles MOE_* sont bien remplies
	// (elles sont relatives et resolues), ce sont les FICHIERS qui manquent au
	// repli. « installation MoE incomplete » serait rendu par des cles vides : ce
	// n'est pas le cas ici, et l'ecarter evite de le confondre avec l'autre.
}

// TestHomeDependDeLArchive : la regle que mon script de bascule doit respecter.
// Un binaire pose dans un sous-dossier n'a pas de data a cote de lui ; poser
// l'exe dans archive-* ne peut donc pas marcher, il faut l'echange RACINE.
//
// La racine est resolue PAR LA FONCTION, comme pour TestPreflightSurLeVraiHome :
// le dossier « Ajean v20.1 maj Cresius » du 14/11 n'existe plus depuis le
// renommage, et ses deux cas ne se jugeaient plus que par « exe absent, rien a
// dire ». Le cas archive garde son nom d'histoire et n'est juge que s'il est
// present ; ce qui est exige, c'est que le home resolu porte la base. C'est la
// forme actuelle du faux vide : un home sans base, l'application s'ouvre SANS
// MEMOIRE et sans se plaindre (defaultAidrosHome, contrat du nom d'avant admis).
func TestHomeDependDeLArchive(t *testing.T) {
	home := defaultAidrosHome()
	_, neuf := os.Stat(filepath.Join(home, nomBase))
	_, avant := os.Stat(filepath.Join(home, nomBaseAvant))
	if neuf != nil && avant != nil {
		t.Skip("le home resolu " + home + " ne porte la base sous aucun de ses deux noms : ici il n'y a pas d'installation a juger (le poste de developpement la porte, un coureur CI non)")
	}
	t.Logf("home resolu %s : base presente (%v sous le nom d'aujourd'hui)", home, neuf == nil)

	// La regle, jouee sur les exes QUI SONT LA : tout binaire pose a cote du
	// dossier de donnees tient sa base a cote de lui. C'est ce qui rend l'echange
	// RACINE possible, et ce que le deplacement dans une archive detruit.
	racine := filepath.Dir(home)
	exe, err := filepath.Glob(filepath.Join(racine, "*.exe"))
	if err != nil {
		t.Fatalf("lire les exes de %s : %v", racine, err)
	}
	if len(exe) == 0 {
		t.Skip("aucun exe a cote de " + home + " : rien a juger ici, le poste de developpement les porte et un coureur CI non")
	}
	for _, chemin := range exe {
		if cote := filepath.Join(filepath.Dir(chemin), sousDossierDonnees); cote != home {
			t.Fatalf("%s : sa base a cote de lui n'est pas le home resolu (%s)", filepath.Base(chemin), cote)
		}
	}
	t.Logf("%d exe(s) cote de la base, chacun la tient a cote de lui", len(exe))

	// Le cas qui fit le defaut du 14/11 : un exe glisse dans un sous-dossier
	// n'a plus de data a cote de lui. Juge seulement s'il est encore la.
	for _, dossier := range []string{"archive-0.20.1.1-veilleur-20261114", "menage-20261130"} {
		sous := filepath.Join(racine, dossier)
		if isDir(sous) {
			aCote := filepath.Join(sous, sousDossierDonnees)
			_, err := os.Stat(aCote)
			t.Logf("%-34s : data a cote de l'exe -> %v (l'echange racine reste le seul qui vaille)", dossier, err == nil)
		} else {
			t.Logf("%-34s : archive absente, rien a dire", dossier)
		}
	}
}
