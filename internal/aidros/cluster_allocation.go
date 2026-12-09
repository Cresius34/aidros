package aidros

import (
	"sort"
	"strconv"
)

const (
	allocationMargePlancherMiB = 1024
	allocationMargePct         = 5
	cleExigenceVramMib         = "vram_reservee_mib"
	cleExigenceRamMib          = "ram_reservee_mib"
)

type decisionAllocation struct {
	Noeud        string
	Carte        string
	VramReservee int
	RamReservee  int
	Motif        string
	Refus        string
	AvisRefus    string
}

func allocationAcceptee(d decisionAllocation) bool { return d.Refus == "" }

func margeVRAMDeSecurite(besoinMiB int) int {
	if besoinMiB <= 0 {
		return allocationMargePlancherMiB
	}
	marge := besoinMiB * allocationMargePct / 100
	if marge < allocationMargePlancherMiB {
		return allocationMargePlancherMiB
	}
	return marge
}

func vramExigeeDuJob(j ClusterJob) int { return j.Requirements[cleExigenceVramMib] }

func ramExigeeDuJob(j ClusterJob) int { return j.Requirements[cleExigenceRamMib] }

func decideAllocation(job ClusterJob, candidats []NodeHeartbeat) decisionAllocation {
	if len(candidats) == 0 {
		return decisionAllocation{Refus: "aucun_candidat", AvisRefus: "aucun nœud ne s'est présenté avec une mesure : on ne place rien sur une machine qu'on n'a pas vue"}
	}

	vramBesoin := vramExigeeDuJob(job)
	ramBesoin := ramExigeeDuJob(job)
	if vramBesoin > moeMaxReserveMiB {
		return decisionAllocation{Refus: "reserve_au_dessus_du_plafond", AvisRefus: "la réservation demandée dépasse le plafond de réservation du moteur : un job ne peut pas retenir toute la carte"}
	}

	type retenu struct {
		hb        NodeHeartbeat
		carte     string
		place     int
		marge     int
		latence   int
		latenceVu bool
	}
	eligibles := make([]retenu, 0, len(candidats))

	uneLectureVram := false
	uneAbsenceRam := false

	for _, hb := range candidats {
		if vramBesoin > 0 {
			marge := margeVRAMDeSecurite(vramBesoin)
			carte, place, mesure := meilleureCarteDuBattement(hb, vramBesoin, marge)
			if !mesure {
				continue
			}
			uneLectureVram = true
			if carte == "" {
				continue
			}
			lat, vu := latenceDuBattement(hb)
			eligibles = append(eligibles, retenu{hb: hb, carte: carte, place: place, marge: marge, latence: lat, latenceVu: vu})
			continue
		}
		if ramBesoin > 0 {
			if hb.RamLibreMiB == nil {
				uneAbsenceRam = true
				continue
			}
			if *hb.RamLibreMiB-ramBesoin < margeVRAMDeSecurite(ramBesoin) {
				continue
			}
		}
		lat, vu := latenceDuBattement(hb)
		place := 0
		if libre, _, mesure := vramLibreMinDuBattement(hb); mesure {
			place = libre
		}
		eligibles = append(eligibles, retenu{hb: hb, carte: "", place: place, marge: 0, latence: lat, latenceVu: vu})
	}

	if len(eligibles) == 0 {
		switch {
		case vramBesoin > 0 && !uneLectureVram:
			return decisionAllocation{Refus: "lecture_vram_absente", AvisRefus: "le job demande de la VRAM, mais aucun nœud candidat ne rend de VRAM libre mesurée : l'absence n'est pas un zéro, on ne place pas à l'aveugle"}
		case vramBesoin > 0:
			return decisionAllocation{Refus: "vram_insuffisante", AvisRefus: "la VRAM libre d'aucune carte, moins la réservation et la marge de sécurité, ne suffit sur aucun nœud candidat"}
		case ramBesoin > 0 && uneAbsenceRam:
			return decisionAllocation{Refus: "lecture_ram_absente", AvisRefus: "le job demande de la RAM, mais au moins un nœud candidat ne rend pas sa RAM libre mesurée : l'absence n'est pas un zéro"}
		case ramBesoin > 0:
			return decisionAllocation{Refus: "ram_insuffisante", AvisRefus: "la RAM libre, moins la réservation et la marge, ne suffit sur aucun nœud candidat"}
		default:
			return decisionAllocation{Refus: "aucun_noeud_eligible", AvisRefus: "aucun nœud candidat n'a passé les gardes"}
		}
	}

	sort.SliceStable(eligibles, func(i, j int) bool {
		if eligibles[i].place != eligibles[j].place {
			return eligibles[i].place > eligibles[j].place
		}
		li, lvi := eligibles[i].latence, eligibles[i].latenceVu
		lj, lvj := eligibles[j].latence, eligibles[j].latenceVu
		if !lvi {
			li = 1 << 30
		}
		if !lvj {
			lj = 1 << 30
		}
		if li != lj {
			return li < lj
		}
		return eligibles[i].hb.NodeID < eligibles[j].hb.NodeID
	})

	gagne := eligibles[0]
	motif := nommeMotifAllocation(gagne.place, gagne.marge, gagne.latence, gagne.latenceVu, vramBesoin, ramBesoin, len(eligibles))
	return decisionAllocation{
		Noeud:        gagne.hb.NodeID,
		Carte:        gagne.carte,
		VramReservee: vramBesoin,
		RamReservee:  ramBesoin,
		Motif:        motif,
	}
}

func meilleureCarteDuBattement(hb NodeHeartbeat, besoin, marge int) (carte string, place int, mesure bool) {
	meilleurePlace := -1
	for _, g := range hb.Gpu {
		if g.VramLibreMiB == nil {
			continue
		}
		mesure = true
		place := *g.VramLibreMiB - besoin
		if place < marge {
			continue
		}
		if place > meilleurePlace {
			meilleurePlace = place
			carte = g.GpuID
		}
	}
	if !mesure {
		return "", 0, false
	}
	if carte == "" {
		return "", 0, true
	}
	return carte, meilleurePlace, true
}

func latenceDuBattement(hb NodeHeartbeat) (int, bool) {
	if hb.LatenceMs == nil {
		return 0, false
	}
	return *hb.LatenceMs, true
}

func nommeMotifAllocation(place, marge, latence int, latenceVue bool, vramBesoin, ramBesoin, candidats int) string {
	if vramBesoin > 0 {
		s := "nœud retenu : il laisse " + strconv.Itoa(place) + " Mio de VRAM après réservation (" + strconv.Itoa(vramBesoin) + ") et marge de sécurité (" + strconv.Itoa(marge) + ")"
		if latenceVue {
			s += ", latence réseau " + strconv.Itoa(latence) + " ms"
		}
		if candidats > 1 {
			s += " ; le meilleur parmi " + strconv.Itoa(candidats)
		}
		return s
	}
	if ramBesoin > 0 {
		s := "nœud retenu : la RAM libre suffit après réservation (" + strconv.Itoa(ramBesoin) + " Mio) et marge"
		if latenceVue {
			s += ", latence réseau " + strconv.Itoa(latence) + " ms"
		}
		return s
	}
	return "nœud retenu : aucune ressource exigée, le plus libre et le plus proche"
}
