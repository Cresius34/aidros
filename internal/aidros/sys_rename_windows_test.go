//go:build windows

package aidros

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Le rouge du 8/12, joué pour de vrai : une poignée reste ouverte sur le .exe,
// le dossier cesse d'être déplaçable. engineProbe fait exactement ça (il lance
// llama-server.exe, et CreateProcess garde l'image du .exe tant qu'un handle du
// fichier vit), et engine_install.go renomme le dossier deux lignes plus loin.
//
// Les trois temps du test, dans l'ordre, disent chacun une chose différente :
//  1. os.Rename, le geste d'avant : il doit ROUGIR. C'est le rouge constaté,
//     écrit dans le filet, pas raconté dans un commentaire.
//  2. os.Rename encore, après la libération : il doit passer. Le rouge n'était
//     pas un droit, pas un disque plein, pas un chemin trop long — c'étoit un
//     instant.
//  3. renommageLibere, la pièce posée : il doit passer ALORS QUE la poignée est
//     encore tenue, en attendant qu'elle se libère. C'est la seule façon de
//     prouver que la retentée traverse le moment, au lieu de le deviner.
func TestRenommageLibereAttendLaPieceTenue(t *testing.T) {
	racine := t.TempDir()
	before := filepath.Join(racine, "before")
	apres := filepath.Join(racine, "apres")
	moteur := filepath.Join(before, "data", "runtime", "llama-server.exe")
	if err := os.MkdirAll(filepath.Dir(moteur), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(moteur, []byte("fixture"), 0o700); err != nil {
		t.Fatal(err)
	}

	nom, err := syscall.UTF16PtrFromString(moteur)
	if err != nil {
		t.Fatal(err)
	}
	poignee, err := syscall.CreateFile(nom, syscall.GENERIC_READ, syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("la poignée ne s'est pas ouverte : %v", err)
	}

	if err := os.Rename(before, apres); err == nil {
		syscall.CloseHandle(poignee)
		t.Fatal("le geste d'avant a réussi alors que la pièce était tenue : le filet ne joue plus le rouge")
	}

	libere := make(chan struct{})
	go func() {
		time.Sleep(300 * time.Millisecond)
		syscall.CloseHandle(poignee)
		close(libere)
	}()

	départ := time.Now()
	if err := renommageLibere(before, apres); err != nil {
		<-libere
		t.Fatalf("la retentée n'a pas traversé l'instant : %v", err)
	}
	<-libere
	if attendu := 300 * time.Millisecond; time.Since(départ) < attendu {
		t.Errorf("le déplacement a rendu avant la libération de la poignée : %v < %v", time.Since(départ), attendu)
	}
	if infos, err := os.Stat(filepath.Join(apres, "data", "runtime", "llama-server.exe")); err != nil || infos.Size() != 7 {
		t.Errorf("la pièce n'a pas voyagé avec son dossier : %v", err)
	}
}

// Une erreur qui n'est pas « la pièce est tenue » se rend tout de suite, sans
// les neuf temps. Un droit refusé, un disque plein ou un chemin trop long ne se
// réparent pas en attendant, et insisterait pour rien.
func TestRenommageLibereNePatientePasSurUneAutreErreur(t *testing.T) {
	racine := t.TempDir()
	if err := os.WriteFile(filepath.Join(racine, "piece"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	départ := time.Now()
	err := renommageLibere(filepath.Join(racine, "piece"), filepath.Join(racine, "absent", "piece"))
	durée := time.Since(départ)
	if err == nil {
		t.Fatal("le déplacement vers un dossier absent a réussi")
	}
	if attendu := 200 * time.Millisecond; durée > attendu {
		t.Errorf("la retentée a patiné sur une erreur qui ne la regarde pas : %v > %v (%v)", durée, attendu, err)
	}
}

func TestAccesRefugeReconnaitLesFamilles(t *testing.T) {
	for _, texte := range []string{
		`rename C:\a\before C:\a\apres: Accès refusé.`,
		"rename: Access is denied.",
		`le fichier est utilisé par un autre processus`,
	} {
		if !estAccesRefuse(&erreurTexte{texte}) {
			t.Errorf("« %s » n'est pas reconnu comme la pièce tenue", texte)
		}
	}
	for _, texte := range []string{"le disque est plein", "chemin trop long", "non trouvé"} {
		if estAccesRefuse(&erreurTexte{texte}) {
			t.Errorf("« %s » est pris pour la pièce tenue : la retentée patinerait", texte)
		}
	}
	if estAccesRefuse(nil) {
		t.Error("une erreur absente est prise pour un refus d'accès")
	}
}

type erreurTexte struct{ texte string }

func (e *erreurTexte) Error() string { return e.texte }
