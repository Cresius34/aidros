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

func voieDuReleveDeCharge() string { return fournisseurProcesseurTempsKernel32 }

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
