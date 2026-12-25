package aidros

import (
	"path/filepath"
	"strings"
	"testing"
)

// Le 21/12, l'installation de NemoChonk sur le moteur pose 0.1.88 echouait a la porte
// du catalogue, alors que le panneau le proposait : la modale lit le catalogue DU MOTEUR
// CHOISI (handleStrataMoe -> strataCatalogueDuMoteur), l'installateur lisait celui du
// moteur epingle (strataCatalogueGet -> strataSourceDir -> strataVersion). Deux portes,
// deux reponses, meme famille et meme taille.

// TestLeCatalogueConsulteEstCeluiDuMoteurChoisi joue la reclamation sur le disque :
// une famille que le moteur pose declare et que l'epingle ne declare pas doit passer
// la porte quand le millésime pose est demande, et la refuser quand il ne l'est pas.
func TestLeCatalogueConsulteEstCeluiDuMoteurChoisi(t *testing.T) {
	poses := moteursStrataPoses()
	var choisi *moteurStrataPose
	for i := range poses {
		if poses[i].Mill != moteurDuPoste() && poses[i].Complet && autreFormeDe(&poses[i]) != "" {
			choisi = &poses[i]
			break
		}
	}
	if choisi == nil {
		t.Skipf("aucun moteur pose complet autre que celui du poste %s n'apporte une famille : rien a jouer sur ce poste", moteurDuPoste())
	}

	famille := autreFormeDe(choisi)
	cat, err := strataCatalogueDepuis(filepath.Join(moeHome(), choisi.Dossier))
	if err != nil {
		t.Skipf("catalogue du moteur %s indisponible : %v", choisi.Mill, err)
	}
	qs, pourquoi := strataQuantsFor(cat, famille, "hip")
	if len(qs) == 0 {
		t.Skipf("la famille %s du moteur %s ne rend aucune taille : %s", famille, choisi.Mill, pourquoi)
	}
	taille := qs[0].ID

	avec := moeInstallReq{Family: famille, Quant: taille, Moteur: choisi.Mill, Dossier: choisi.Dossier, Backend: "hip"}
	if _, err := normalizeStrataInstall(avec); err != nil {
		t.Errorf("famille %s en %s demandee au moteur %s : %v — l'installateur n'a pas consulte ce moteur, la modale propose donc un modele qu'il refuse",
			famille, taille, choisi.Dossier, err)
	}

	var homonymes []string
	for _, p := range moteursStrataPoses() {
		if p.Mill == choisi.Mill {
			homonymes = append(homonymes, p.Dossier)
		}
	}
	if len(homonymes) > 1 {
		_, err := normalizeStrataInstall(moeInstallReq{Family: famille, Quant: taille, Moteur: choisi.Mill, Backend: "hip"})
		if err == nil {
			t.Errorf("millésime %s porte par %v : la demande sans dossier passe, l'installateur a donc lu le catalogue d'un moteur au hasard",
				choisi.Mill, homonymes)
		} else if !strings.Contains(err.Error(), homonymes[0]) || !strings.Contains(err.Error(), homonymes[1]) {
			t.Errorf("le refus du millésime ambigu ne nomme pas les deux dossiers (%v) : %q", homonymes, err.Error())
		}
	}

	sans := moeInstallReq{Family: famille, Quant: taille, Backend: "hip"}
	poste, errPoste := strataCatalogueGet()
	if errPoste != nil {
		t.Skipf("catalogue du moteur du poste %s indisponible : %v", moteurDuPoste(), errPoste)
	}
	if strataSize(poste, famille, taille) != nil {
		t.Skipf("le moteur du poste %s connait deja %s en %s : l'etat du poste ne permet pas de juger la retombee", moteurDuPoste(), famille, taille)
	}
	_, err = normalizeStrataInstall(sans)
	if err == nil {
		t.Errorf("famille %s en %s sans millésime : passe alors que le moteur du poste %s ne la connait pas — la garde ne juge plus rien",
			famille, taille, moteurDuPoste())
	} else if !strings.Contains(err.Error(), moteurDuPoste()) {
		t.Errorf("refus sans millésime : %q — le message ne nomme pas le moteur %s qu'il a consulte, la cause reste a deviner",
			err.Error(), moteurDuPoste())
	}
	t.Logf("moteur %s : famille %s en %s acceptee chez lui, refusee et nommee sans lui", choisi.Mill, famille, taille)
}

// TestLEpelDuCatalogueNestPasLAutre : la garde qui a manque. Le defaut etait invisible a
// la lecture — « le catalogue se lit » est vrai des deux cotes ; ce qui comptait est DE
// QUEL moteur il se lit. Les deux portes de l'installation doivent lire le millésime
// demande, jamais le dossier de la constante.
func TestLEpelDuCatalogueNestPasLAutre(t *testing.T) {
	goSrc, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	for _, nom := range []string{"normalizeStrataInstall", "moeStrataInstall"} {
		corps := corpsFonction(t, goSrc, "func "+nom+"(")
		if n := strings.Count(corps, "strataCatalogueGet()"); n != 0 {
			t.Errorf("%s appelle strataCatalogueGet() %d fois : le catalogue du moteur epingle est consulte, un modele d'un autre moteur pose sera refuse sous une etiquette de l'epinglee",
				nom, n)
		}
		if n := strings.Count(corps, "strataCatalogueDuMoteurDans(r.Moteur, r.Backend, r.Dossier)"); n != 1 {
			t.Errorf("%s appelle strataCatalogueDuMoteurDans(r.Moteur, r.Backend, r.Dossier) %d fois, 1 attendue : l'une des deux portes de l'installation ne consulte pas le moteur demande",
				nom, n)
		}
	}
}

// TestMoteurConsulteNommeLaRetombee : le message du refus nomme le moteur qui a rendu le
// verdict. Un millésime absent du disque retombe sur le moteur du poste — c'est la regle de
// strataCatalogueDuMoteur, et le message doit dire la meme chose que l'aide, sinon il
// accuse un moteur que personne n'a interroge.
func TestMoteurConsulteNommeLaRetombee(t *testing.T) {
	for _, mill := range []string{"", "9.9.9", "../../Windows", "strata-0.1.84-hip"} {
		if got := moteurConsulte(mill); got != moteurDuPoste() {
			t.Errorf("millésime %q : le message accuserait %s, %s attendu", mill, got, moteurDuPoste())
		}
	}
	for _, m := range moteursStrataPoses() {
		if got := moteurConsulte(m.Mill); got != m.Mill {
			t.Errorf("moteur pose %s : le message accuserait %s — il nommerait un moteur qui n'a pas ete consulte", m.Mill, got)
		}
	}
}
