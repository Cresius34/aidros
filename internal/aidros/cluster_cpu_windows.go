//go:build windows

package aidros

import (
	"encoding/binary"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	cheminDuRegistreProcesseur  = `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
	cheminDuRegistreProcesseurs = `HARDWARE\DESCRIPTION\System\CentralProcessor`

	relationProcesseurTout  = 0
	relationCoeurProcesseur = 0
	tailleEnTeteInfoLogique = 8
	plafondTamponInfo       = 1 << 20
)

var (
	dllKernel32Processeur       = syscall.NewLazyDLL("kernel32.dll")
	procTempsSysteme            = dllKernel32Processeur.NewProc("GetSystemTimes")
	procInfoProcesseursLogiques = dllKernel32Processeur.NewProc("GetLogicalProcessorInformationEx")
)

// lisProcesseurDuSysteme lit le processeur sur Windows, dans la cle du registre
// où le système publie le matériel au démarrage. Ni PowerShell, ni WMI, ni wmic :
// la voie est une lecture de clef, elle ne lance aucun outil, n'installe rien et
// ne demande pas l'élévation.
func lisProcesseurDuSysteme() infoProcesseurLu {
	cle, err := registry.OpenKey(registry.LOCAL_MACHINE, cheminDuRegistreProcesseur, registry.READ)
	if err != nil {
		return infoProcesseurLu{}
	}
	defer cle.Close()

	lu := infoProcesseurLu{Fournisseur: fournisseurProcesseurRegistre}
	lu.Nom, _, _ = cle.GetStringValue("ProcessorNameString")
	lu.Identifiant, _, _ = cle.GetStringValue("Identifier")
	lu.Vendeur, _, _ = cle.GetStringValue("VendorIdentifier")

	if mhz, _, err := cle.GetIntegerValue("~MHz"); err == nil && mhz > 0 && mhz <= 1_000_000 {
		lu.FrequenceMHz = int(mhz)
	}

	// Le registre numérote un sous-clone par processeur LOGIQUE : c'est le même
	// compte que celui du système, pas un compte de cœurs physiques. -1 demande
	// la liste entière d'un coup, sans cap.
	if pere, err := registry.OpenKey(registry.LOCAL_MACHINE, cheminDuRegistreProcesseurs, registry.READ); err == nil {
		if noms, err := pere.ReadSubKeyNames(-1); err == nil {
			lu.CoeursLogiquesLus = len(noms)
		}
		pere.Close()
	}
	if n := coeursPhysiquesParInfoLogiques(); n > 0 {
		lu.CoeursPhysiquesLus = n
		lu.Fournisseur = fournisseurSoude(lu.Fournisseur, fournisseurProcesseurInfoLogiques)
	}
	return lu
}

// coeursPhysiquesParInfoLogiques compte les cœurs PHYSIQUES par la voie que
// Windows documente pour ça : GetLogicalProcessorInformationEx(RelationAll), en
// comptant ses entrées de type RelationProcessorCore.
//
// La voie des « couples » du registre (…\CentralProcessor\0\CPUS(0)\…) a été
// mesurée sur ce poste le 11/12 : la clef du processeur n'y a AUCUNE sous-clef,
// donc elle n'existe pas ici. Cette voie-ci est native : ni PowerShell, ni WMI,
// elle ne lance aucun outil et ne demande pas l'élévation.
//
// Chaque entrée porte sa TAILLE dans son en-tête, et la boucle avance de cette
// taille : la taille d'une structure C change entre x86, x64 et arm64, et c'est
// le seul chiffre que la API garantit.
func coeursPhysiquesParInfoLogiques() int {
	var requis uint32
	r1, _, _ := procInfoProcesseursLogiques.Call(
		uintptr(relationProcesseurTout),
		0,
		uintptr(unsafe.Pointer(&requis)),
	)
	if r1 != 0 || requis == 0 || requis > plafondTamponInfo {
		return 0
	}
	tampon := make([]byte, requis)
	recu := requis
	r1, _, _ = procInfoProcesseursLogiques.Call(
		uintptr(relationProcesseurTout),
		uintptr(unsafe.Pointer(&tampon[0])),
		uintptr(unsafe.Pointer(&recu)),
	)
	if r1 == 0 || recu < tailleEnTeteInfoLogique || recu > uint32(len(tampon)) {
		return 0
	}
	physiques := 0
	for decale := 0; decale+tailleEnTeteInfoLogique <= int(recu); {
		relation := binary.LittleEndian.Uint32(tampon[decale:])
		taille := binary.LittleEndian.Uint32(tampon[decale+4:])
		if taille < tailleEnTeteInfoLogique || decale+int(taille) > int(recu) {
			break
		}
		if relation == relationCoeurProcesseur {
			physiques++
		}
		decale += int(taille)
	}
	return physiques
}

var (
	tempsSystemeVerrou    sync.Mutex
	dernierTempsSysteme   releveTempsSysteme
	dernierTempsSystemeVu bool
)

// voieDuReleveDeCharge nomme la voie qui mesure l'occupation du processeur, ou
// une chaîne vide si cette machine n'en a pas. Le nom se soude au fournisseur
// seulement quand la voie a répondu : un nom prêté à une mesure absente ferait
// croire à une mesure (la règle des cartes, mesurée le 10/12).
func voieDuReleveDeCharge() string { return fournisseurProcesseurTempsKernel32 }

// chargeProcesseurDuSysteme rend le pourcentage d'occupation, ou nil. La voie
// est celle du Gestionnaire des tâches : deux lectures de GetSystemTimes
// soustraites l'une de l'autre, le calcul étant le fichier partagé qui le fait.
//
// Le PREMIER appel rend toujours nil : sans lecture précédente il n'y a pas
// d'intervalle. Le veilleur du battement (15 s) en fournit une seconde.
//
// L'appel est sous verrou : l'état est partagé entre les routes, et deux lectures
// en parallèle se voleraient leur passé (le précédent du 22/11, où un accès
// concurrent dans une DLL Windows crashait sous charge réelle).
func chargeProcesseurDuSysteme() *int {
	var brut releveTempsSysteme
	tempsSystemeVerrou.Lock()
	defer tempsSystemeVerrou.Unlock()

	if r1, _, _ := procTempsSysteme.Call(
		uintptr(unsafe.Pointer(&brut.Inactif)),
		uintptr(unsafe.Pointer(&brut.Noyau)),
		uintptr(unsafe.Pointer(&brut.Utilis)),
	); r1 == 0 {
		return nil
	}
	if !dernierTempsSystemeVu {
		dernierTempsSysteme, dernierTempsSystemeVu = brut, true
		return nil
	}
	pas := releveTempsSysteme{
		Inactif: brut.Inactif - dernierTempsSysteme.Inactif,
		Noyau:   brut.Noyau - dernierTempsSysteme.Noyau,
		Utilis:  brut.Utilis - dernierTempsSysteme.Utilis,
	}
	dernierTempsSysteme = brut
	return pourcentageDOccupation(&pas)
}
