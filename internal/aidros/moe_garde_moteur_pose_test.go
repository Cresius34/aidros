package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLeMoteurDejaPoseNeRefusePlus(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-9.9.9-hip", "9.9.9", "", "", "strata.exe")

	if err := os.MkdirAll(filepath.Join(moeHome(), "strata-8.8.8-hip"), 0700); err != nil {
		t.Fatal(err)
	}

	if gardeMoteurDemande("9.9.9", strataVersion) == nil {
		t.Error("le garde ne refuse plus un millésime étranger au manifeste : l'état d'avant n'est plus jugeable")
	}

	pose, deja := moteurDemandeDejaPose("9.9.9", "")
	if !deja {
		t.Fatal("l'arbre posé n'est pas reconnu : le refus resterait seul à parler")
	}
	if pose.Mill != "9.9.9" || pose.Dossier == "" {
		t.Errorf("l'arbre posé rendu : %+v, le nom du dossier doit se lire dans l'avis", pose)
	}

	moteurPoseFixture(t, "strata-7.7.7-hip", "9.9.9", "", "nemochonk", "strata.exe")
	if pose, parDossier := moteurDemandeDejaPose("9.9.9", "strata-9.9.9-hip"); !parDossier || pose.Dossier != "strata-9.9.9-hip" {
		t.Errorf("deux arbres du meme millésime : le dossier doit designer le sien, jamais le jumeau pose avant lui, got %+v ok=%v", pose, parDossier)
	}
	if _, absent := moteurDemandeDejaPose("9.9.9", "strata-6.6.6-hip"); absent {
		t.Error("un dossier absent est dit pose : l'avis promettrait un moteur que le disque ne possede pas")
	}

	if _, deja = moteurDemandeDejaPose("8.8.8", ""); deja {
		t.Error("un dossier sans BUILD.json est dit posé : l'avertissement promettrait un moteur prêt")
	}
	if _, deja = moteurDemandeDejaPose("0.0.1", ""); deja {
		t.Error("un millésime absent est dit posé : le secours de l'installateur deviendrait muet")
	}
	if _, deja = moteurDemandeDejaPose("", ""); deja {
		t.Error("un millésime vide est dit posé")
	}

	for _, piece := range []string{
		filepath.Join("python", "python.exe"),
		filepath.Join("serve", "server.py"),
		filepath.Join("engine", "BUILD.json"),
	} {
		chemin := filepath.Join(moeHome(), "strata-9.9.9-hip", piece)
		if err := os.Remove(chemin); err != nil {
			t.Fatalf("%s : %v", piece, err)
		}
		if pose, incomplet := moteurDemandeDejaPose("9.9.9", "strata-9.9.9-hip"); incomplet {
			t.Errorf("arbre sans %s : dit posé (%+v) — l'avis promettrait un moteur prêt", piece, pose)
		}
		moteurPoseFixture(t, "strata-9.9.9-hip", "9.9.9", "", "", "strata.exe")
		if _, deRetour := moteurDemandeDejaPose("9.9.9", "strata-9.9.9-hip"); !deRetour {
			t.Errorf("arbre restauré après %s : n'est plus dit posé, le point de retour du test ment", piece)
		}
	}
}

func TestLExplicationDuRepliParleAvantLeGarde(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	src := string(brut)
	debut := strings.Index(src, "func moeStrataInstall(")
	if debut < 0 {
		t.Fatal("moeStrataInstall introuvable")
	}
	corps := src[debut:]

	avis := strings.Index(corps, "lcAppend(avis)")
	garde := strings.Index(corps, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))")
	if avis < 0 || garde < 0 {
		t.Fatalf("lcAppend(avis) : %d, garde : %d — l'un des deux a disparu du flux", avis, garde)
	}
	if avis > garde {
		t.Errorf("l'explication du repli (%d) parle après le refus (%d) : le motif resterait invisible derrière le croix", avis, garde)
	}
	if n := strings.Count(corps, "lcAppend(avis)"); n != 1 {
		t.Errorf("lcAppend(avis) appelé %d fois, attendu 1 : le même avis tomberait deux fois à l'écran", n)
	}
	if !strings.Contains(corps, "moteurDemandeDejaPose(r.Moteur, r.Dossier)") {
		t.Error("le garde ne consulte pas les arbres posés : le poste devrait pouvoir garder le moteur qu'il a déjà")
	}
	if n := strings.Count(corps, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))"); n != 1 {
		t.Errorf("la garde est appelée %d fois, attendu 1", n)
	}
	script := strings.Index(corps, "runStrataInstallStep(moeHome(), script, args...)")
	if script < 0 || garde > script {
		t.Errorf("garde %d, script %d : le message de r6 masquerait l'issue du garde", garde, script)
	}
}

func TestLeCartDeMillessimeDevientUnAvis(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	src := string(brut)
	debut := strings.Index(src, "func moeStrataInstall(")
	if debut < 0 {
		t.Fatal("moeStrataInstall introuvable")
	}
	corps := src[debut:]

	if !strings.Contains(corps, "ecart := gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))") {
		t.Error("le ecart de millesime n'est plus capte dans sa propre variable : il ne peut plus etre dit sans bloquer")
	}
	if n := strings.Count(corps, "lcAppend(\"avis : \" + ecart.Error())"); n != 1 {
		t.Errorf("l'avis du ecart est emis %d fois, attendu 1 : le refus reprendrait la main ou l'avis serait double", n)
	}
	if n := strings.Count(corps, "if err = gardeMoteurDemande"); n != 0 {
		t.Errorf("le ecart est encore rendu a err %d fois : l'installation s'arreterait sur un refus au lieu d'avertir", n)
	}
	if !strings.Contains(corps, "le moteur en place sera arrete") {
		t.Error("l'avis ne dit pas ce que l'installateur embarque va faire du moteur en place : l'arret resterait silencieux")
	}
}
