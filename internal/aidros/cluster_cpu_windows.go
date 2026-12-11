//go:build windows

package aidros

import (
	"golang.org/x/sys/windows/registry"
)

const (
	cheminDuRegistreProcesseur  = `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
	cheminDuRegistreProcesseurs = `HARDWARE\DESCRIPTION\System\CentralProcessor`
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
	return lu
}
