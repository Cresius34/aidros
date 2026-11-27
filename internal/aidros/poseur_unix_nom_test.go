package aidros

// poseur_unix_nom_test.go — la garde de la tranche « poseur : /etc/default, unités »
// (campagne du nom d'hier, 27/11).
//
// POURQUOI UN FILET QUI LIT LE SOURCE, ICI. Le fichier que cette tranche a le plus
// changé est sys_install_unix.go, et il porte `//go:build !windows`. Sur CE poste,
// son code n'est PAS COMPILÉ : les trois tests du package le traversent sans le
// voir. Renommer une constante que lui seul utilise, ou le laisser écrire le nom
// d'hier, ne fait rougir AUCUN test joué sous Windows. C'est la surface muette de
// la campagne — la famille des noms que l'humain voit sur un poste Linux, et que
// personne ne teste ici. D'où la lecture du source, avec les deux précautions de la
// leçon « filets qui lisent le source par son nom » : les chemins sont résolus
// depuis le dossier du test (pas depuis le courant), et les motifs ne citent JAMAIS
// le nom d'un fichier pour s'y repérer — un `git mv` les casserait pour un motif
// sans rapport.

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// sourcePoseur relit un fichier du paquet, sans dépendre du répertoire courant (les
// tests tournent avec le courant sur le dossier du paquet, mais un t.Chdir d'un test
// joué avant le mien le déplacerait — la leçon du 21/11 sur les fixtures à t.TempDir).
func sourcePoseur(t *testing.T, nom string) string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable — le test ne peut plus localiser le paquet")
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(moi), nom))
	if err != nil {
		t.Fatalf("%s : %v — le paquet a-t-il déménagé ce fichier ?", nom, err)
	}
	return string(b)
}

// TestUniteExterneAdmetLesDeuxNoms joue la GARDE, pas deux chaînes comparées entre
// elles : c'est le regex qui décide si systemd reçoit un « systemctl start ».
func TestUniteExterneAdmetLesDeuxNoms(t *testing.T) {
	// Le NEUF gagne, l'ANCIEN reste admis : la valeur est gravée dans un preset écrit
	// d'avant et pointe une unité qui s'appelle encore ainsi sur le disque.
	for _, bon := range []string{
		"aidros-moe", "aidros-moe-vision", "aidros-moe-engine-1",
		"ajean-moe", "ajean-moe-vision", "ajean-moe-engine-1",
	} {
		if !validExternalService(bon) {
			t.Errorf("%q refusé : un preset qui nomme cette unité ressort en erreur, et son "+
				"moteur ne démarre plus — l'ancien nom est gravé dans des presets écrits d'avant", bon)
		}
	}
	// La garde n'est PAS un simple préfixe : l'ancre et le jeu de caractères font le
	// travail de sécurité (le nom vient d'un preset, modifiable à distance).
	for _, mauvais := range []string{
		"sshd",                    // pas notre préfixe
		"Aidros-moe", "Ajean-moe", // la casse compte : systemd nomme en minuscules
		"aidros-", "ajean-", // préfixe nu, rien après
		"aidros-moe; rm -rf /",      // l'injection, celle que le test d'avant jouait
		"../ajean-x", "aidros/../x", // le chemin qui remonte
		"aidros-moeX41", "ajean-" + strings.Repeat("x", 42), // trop long
		"aidros_moe", "ajean_moe", // underscore : pas le jeu admis
	} {
		if validExternalService(mauvais) {
			t.Errorf("%q ACCEPTÉ : la garde a perdu son ancre ou son jeu de caractères — "+
				"sudoers n'ouvre systemctl qu'aux unités posées par nous, un nom accepté "+
				"au-delà part dans un systemctl avec le nom venu du preset", mauvais)
		}
	}
	// Le regex porte les DEUX noms. Mesuré sur sa chaîne : c'est elle que systemd
	// traverse, pas le message d'erreur (celui-ci est vérifié par le test d'après,
	// qui joue la vraie erreur).
	if got := extServiceRe.String(); !strings.Contains(got, aidrosUnitePrefixe) || !strings.Contains(got, ajeanUniteAvant) {
		t.Errorf("le regex ne porte plus les deux noms : %s", got)
	}
}

// TestRefusNommeLesDeuxNoms : le message d'erreur, joué pour de vrai. Un humain qui
// lit « attendu : ajean-<nom> » sur un poste d'aujourd'hui saisit un nom d'hier au
// hasard ; un humain qui lit les deux sait lequel écrire selon son poste.
func TestRefusNommeLesDeuxNoms(t *testing.T) {
	testHome(t)
	reel := extUnitAction
	extUnitAction = func(unit, action string) error { return nil }
	defer func() { extUnitAction = reel }()

	err := syncExternalService(map[string]string{"EXTERNAL": "1", extKeyService: "sshd"})
	if err == nil {
		t.Fatal("« sshd » accepté : le refus n'a pas couru, le message ne peut pas être vérifié")
	}
	msg := err.Error()
	for _, attendu := range []string{"aidros-", "ajean-", "sshd"} {
		if !strings.Contains(msg, attendu) {
			t.Errorf("le refus ne nomme pas %q : %s — la phrase doit dire lequel écrire, "+
				"sinon elle envoie l'humain vers un nom d'hier sur un poste d'aujourd'hui", attendu, msg)
		}
	}
}

// TestInstalleurEcritLeNomNeufDuFichierDefaut : sys_install_unix.go est `!windows`,
// donc ce poste ne compile PAS son code. Sans ce filet, le laisser écrire
// « /etc/default/ajean » ne ferait rougir AUCUN test joué ici.
func TestInstalleurEcritLeNomNeufDuFichierDefaut(t *testing.T) {
	src := sourcePoseur(t, "sys_install_unix.go")

	// L'ÉCRITURE, jouée sur le motif d'appel et non sur une chaîne nue : une chaîne
	// « /etc/default/ajean » dans un commentaire satisfaisait un test trop large
	// (leçon du 26/11 : mon motif i18n saluait 6 048 lignes, qui étaient le TOTAL).
	ecrit := regexp.MustCompile(`os\.WriteFile\(\s*(aidrosDefautChemin|"/etc/default/[a-z]+")`)
	mecs := ecrit.FindAllStringSubmatch(src, -1)
	if len(mecs) == 0 {
		t.Fatal("aucun os.WriteFile d'un fichier /etc/default trouvé dans l'installeur : le motif " +
			"ne mord pas, et un motif qui ne mord pas rend un vert qui ne mesure rien")
	}
	for _, m := range mecs {
		if m[1] != "aidrosDefautChemin" {
			t.Errorf("l'installeur écrit %s : c'est le nom d'hier en DUR, la constante de la paire "+
				"est court-circuitée et TestPairesDeNomsMarque ne voit plus rien", m[1])
		}
	}

	// La DÉSINSTALLATION rend les deux fichiers, sinon un poste d'avant garde un
	// orphelin dans /etc/default après « aidros uninstall ».
	if !strings.Contains(src, "ajeanDefautAvant") {
		t.Error("cmdUninstall ne nomme plus ajeanDefautAvant : un poste installé d'avant laisse son " +
			"fichier /etc/default orphelin après la désinstallation")
	}

	// Le nom d'hier ne survit que dans les constantes de lecture et les commentaires :
	// mesuré ici pour que ce soit un fait, pas une impression.
	hors := supprCommentaires(src)
	for _, l := range strings.Split(hors, "\n") {
		if strings.Contains(l, "/etc/default/ajean") && !strings.Contains(l, "ajeanDefautAvant") {
			t.Errorf("chemin d'hier écrit en dur dans le code (hors commentaire, hors constante) : %s",
				strings.TrimSpace(l))
		}
	}
}

// TestDecisionsEcritesNeMententPas : la campagne a laissé des décisions datées dans
// les commentaires. « /etc/default/ajean garde son nom … PAS question d'y toucher »
// (sys_platform_unix.go) était juste le 26/11 et fausse le 27/11, parce que
// readEtcDefault avait déjà été élargi aux deux fichiers. Un commentaire qui décrit
// le présent designe un fichier qui n'existe plus dès qu'il a changé, et AUCUN test
// ne rougit sur un commentaire faux. Celui-là se vérifie donc contre le code.
func TestDecisionsEcritesNeMententPas(t *testing.T) {
	plateforme := sourcePoseur(t, "sys_platform_unix.go")
	installeur := sourcePoseur(t, "sys_install_unix.go")

	if !strings.Contains(installeur, "os.WriteFile(aidrosDefautChemin") {
		// Le fait que la décision raconte a changé : l'installeur n'écrit plus le nom
		// neuf. Le commentaire n'est plus périmé, il est redevenu vrai — et c'est
		// exactement le rouge qui dit « la paire a été défaite par en dessous ».
		t.Fatal("l'installeur n'écrit plus aidrosDefautChemin : la branche d'écriture est " +
			"revenue au nom d'hier, la paire figée par TestPairesDeNomsMarque ne sert plus à rien")
	}

	// La phrase se juge LIGNE À LIGNE, avec une seule tolérance : le marqueur de
	// révision doit porter la LIGNE de la phrase, pas le bloc. Mesuré deux fois le
	// 27/11 : jugé par ligne, mon texte intact ressortait ROUGE (le marqueur était sur
	// la ligne d'à côté) ; jugé par bloc, il ressortait VERT alors que j'avais retiré
	// le marqueur — la première citation du bloc (« aidros », ligne d'au-dessus) faisait
	// foi pour tout le reste. Entre les deux faux, le remède est d'exiger le marqueur
	// là où la phrase est écrite, ce qui se lit aussi mieux.
	refuse := regexp.MustCompile(`(?i)PAS question d'y toucher|garde son nom`)
	for _, l := range strings.Split(plateforme, "\n") {
		if !refuse.MatchString(l) {
			continue
		}
		if marqueurRevision(l) {
			continue // la ligne dit elle-même qu'elle rapporte un état révolu
		}
		r := []rune(l)
		if len(r) > 100 {
			l = string(r[:100]) + "…"
		}
		t.Errorf("un commentaire ÉNONCE une décision périmée au présent, sans la marquer : %q — "+
			"l'installeur écrit le nom neuf, la raison de cette décision a été levée par le code. "+
			"Un commentaire faux ne fait rougir AUCUN test : il égare celui qui le lit", l)
	}
}

// marqueurRevision : la ligne dit elle-même qu'elle rapporte un état révolu.
func marqueurRevision(l string) bool {
	for _, m := range []string{"⚠", "27/11", "Relué", "relué", "Relue", "levée", "n'est plus", "écrivait", "rapporte"} {
		if strings.Contains(l, m) {
			return true
		}
	}
	return false
}

// supprCommentaires retire les lignes de commentaire Go, pour qu'un test qui cherche
// une chaîne ne salue pas une phrase en prose (le filet des deltas a salué un
// commentaire le 27/11, puis une simple déclaration : deux fois le même faux vert).
func supprCommentaires(src string) string {
	var b strings.Builder
	bloc := false
	for _, l := range strings.Split(src, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case bloc:
			if strings.HasPrefix(t, "*/") {
				bloc = false
			}
			continue
		case strings.HasPrefix(t, "/*"):
			bloc = true
			continue
		case strings.HasPrefix(t, "//"):
			continue
		}
		b.WriteString(l)
		b.WriteString("\n")
	}
	return b.String()
}
