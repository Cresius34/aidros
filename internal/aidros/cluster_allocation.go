package aidros

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	allocationMargeSecuriteMiB = 1024
	cleExigenceVramMib         = "vram_reservee_mib"
	cleExigenceRamMib          = "ram_reservee_mib"
	cleExigenceVramCourte      = "vram_mib"
	cleExigenceRamCourte       = "ram_mib"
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

func margeVRAMDeSecurite() int {
	return allocationMargeSecuriteMiB
}

type memoireRetenue struct {
	vramParCarte map[string]int
	vramParNoeud map[string]int
	ramParNoeud  map[string]int
	nombre       int
}

func cleDeLaCarteDuNoeud(noeud, carte string) string {
	return noeud + "\x00" + carte
}

func bailRetientSesRessources(r ResourceReservation) bool {
	echeance, err := time.Parse(time.RFC3339, r.ExpireLe)
	if err != nil {
		return true
	}
	return echeance.After(time.Now().UTC())
}

func memoireRetenueParmiLesBaux(baux []ResourceReservation, excepterJobID string) memoireRetenue {
	retenues := aucuneMemoireRetenue()
	for _, r := range baux {
		if excepterJobID != "" && r.JobID == excepterJobID {
			continue
		}
		if !bailRetientSesRessources(r) {
			continue
		}
		retenues.nombre++
		retenues.ramParNoeud[r.NodeID] += r.RamReserveeMiB
		retenues.vramParNoeud[r.NodeID] += r.VramReserveeMiB
		if strings.TrimSpace(r.GpuID) != "" {
			retenues.vramParCarte[cleDeLaCarteDuNoeud(r.NodeID, r.GpuID)] += r.VramReserveeMiB
		}
	}
	return retenues
}

func memoireRetenueHorsDe(excepterJobID string) memoireRetenue {
	return memoireRetenueParmiLesBaux(listeDesBaux(), excepterJobID)
}

func aucuneMemoireRetenue() memoireRetenue {
	return memoireRetenue{
		vramParCarte: map[string]int{},
		vramParNoeud: map[string]int{},
		ramParNoeud:  map[string]int{},
	}
}

func (m memoireRetenue) vramRetenueSurLaCarte(noeud, carte string) int {
	return m.vramParCarte[cleDeLaCarteDuNoeud(noeud, carte)]
}

func (m memoireRetenue) vramRetenueSurLeNoeud(noeud string) int {
	return m.vramParNoeud[noeud]
}

func (m memoireRetenue) ramRetenueSurLeNoeud(noeud string) int {
	return m.ramParNoeud[noeud]
}

func exigenceDuJob(j ClusterJob, cleDuDepot, cleToleree string) int {
	if valeur, presente := j.Requirements[cleDuDepot]; presente {
		return valeur
	}
	return j.Requirements[cleToleree]
}

func vramExigeeDuJob(j ClusterJob) int {
	return exigenceDuJob(j, cleExigenceVramMib, cleExigenceVramCourte)
}

func ramExigeeDuJob(j ClusterJob) int {
	return exigenceDuJob(j, cleExigenceRamMib, cleExigenceRamCourte)
}

func clesExigenceConnues() []string {
	return []string{cleExigenceRamCourte, cleExigenceRamMib, cleExigenceVramCourte, cleExigenceVramMib}
}

func cleExigenceEstConnue(cle string) bool {
	for _, connue := range clesExigenceConnues() {
		if cle == connue {
			return true
		}
	}
	return false
}

func listeDesClesExigence() string {
	return strings.Join(clesExigenceConnues(), " | ")
}

func cleExigenceInconnueDuJob(j ClusterJob) (string, int, bool) {
	cles := make([]string, 0, len(j.Requirements))
	for cle := range j.Requirements {
		if !cleExigenceEstConnue(cle) {
			cles = append(cles, cle)
		}
	}
	if len(cles) == 0 {
		return "", 0, false
	}
	sort.Strings(cles)
	return cles[0], j.Requirements[cles[0]], true
}

func decideAllocationDepuisLeMagasin(job ClusterJob, candidats []NodeHeartbeat) decisionAllocation {
	return decideAllocation(job, candidats, memoireRetenueHorsDe(job.JobID))
}

func decideAllocation(job ClusterJob, candidats []NodeHeartbeat, retenues memoireRetenue) decisionAllocation {
	vramBesoin := vramExigeeDuJob(job)
	ramBesoin := ramExigeeDuJob(job)
	if vramBesoin < 0 || ramBesoin < 0 {
		return decisionAllocation{Refus: "exigence_negative", AvisRefus: "une exigence négative ne retient aucune ressource : le job doit être corrigé"}
	}
	if len(candidats) == 0 {
		return decisionAllocation{Refus: "aucun_candidat", AvisRefus: "aucun nœud ne s'est présenté avec une mesure : on ne place rien sur une machine qu'on n'a pas vue"}
	}

	if vramBesoin > moeMaxReserveMiB {
		return decisionAllocation{Refus: "reserve_au_dessus_du_plafond", AvisRefus: "la réservation demandée dépasse le plafond de réservation du moteur : un job ne peut pas retenir toute la carte"}
	}

	type retenu struct {
		hb          NodeHeartbeat
		carte       string
		place       int
		marge       int
		dejaRetenue int
		latence     int
		latenceVu   bool
	}
	eligibles := make([]retenu, 0, len(candidats))

	uneLectureVram := false
	uneAbsenceRam := false
	uneRamInsuffisante := false
	uneVramInsuffisante := false

	for _, hb := range candidats {
		carte := ""
		place := 0
		marge := 0
		dejaRetenue := retenues.vramRetenueSurLeNoeud(hb.NodeID)
		if vramBesoin > 0 {
			marge = margeVRAMDeSecurite()
			carteTrouvee, placeTrouvee, mesure := meilleureCarteDuBattement(hb, vramBesoin, marge, retenues)
			if !mesure {
				continue
			}
			uneLectureVram = true
			if carteTrouvee == "" {
				uneVramInsuffisante = true
				continue
			}
			carte = carteTrouvee
			place = placeTrouvee
			dejaRetenue = retenues.vramRetenueSurLaCarte(hb.NodeID, carte)
		}
		if ramBesoin > 0 {
			if hb.RamLibreMiB == nil {
				uneAbsenceRam = true
				continue
			}
			if *hb.RamLibreMiB-ramBesoin-retenues.ramRetenueSurLeNoeud(hb.NodeID) < margeVRAMDeSecurite() {
				uneRamInsuffisante = true
				continue
			}
		}
		if vramBesoin == 0 {
			if libre, _, mesure := vramLibreMinDuBattement(hb); mesure {
				place = libre - retenues.vramRetenueSurLeNoeud(hb.NodeID)
			}
			dejaRetenue = retenues.vramRetenueSurLeNoeud(hb.NodeID)
		}
		lat, vu := latenceDuBattement(hb)
		eligibles = append(eligibles, retenu{hb: hb, carte: carte, place: place, marge: marge, dejaRetenue: dejaRetenue, latence: lat, latenceVu: vu})
	}

	if len(eligibles) == 0 {
		switch {
		case vramBesoin > 0 && !uneLectureVram:
			return decisionAllocation{Refus: "lecture_vram_absente", AvisRefus: "le job demande de la VRAM, mais aucun nœud candidat ne rend de VRAM libre mesurée : l'absence n'est pas un zéro, on ne place pas à l'aveugle"}
		case ramBesoin > 0 && uneAbsenceRam && !uneRamInsuffisante && !uneVramInsuffisante:
			return decisionAllocation{Refus: "lecture_ram_absente", AvisRefus: "le job demande de la RAM, mais au moins un nœud candidat ne rend pas sa RAM libre mesurée : l'absence n'est pas un zéro"}
		case ramBesoin > 0 && uneRamInsuffisante:
			return decisionAllocation{Refus: "ram_insuffisante", AvisRefus: "la RAM libre, moins la réservation et la marge, ne suffit sur aucun nœud candidat"}
		case vramBesoin > 0 && uneVramInsuffisante:
			return decisionAllocation{Refus: "vram_insuffisante", AvisRefus: "la VRAM libre d'aucune carte, moins la réservation et la marge de sécurité, ne suffit sur aucun nœud candidat"}
		case ramBesoin > 0 && uneAbsenceRam:
			return decisionAllocation{Refus: "lecture_ram_absente", AvisRefus: "le job demande de la RAM, mais au moins un nœud candidat ne rend pas sa RAM libre mesurée : l'absence n'est pas un zéro"}
		case vramBesoin > 0:
			return decisionAllocation{Refus: "vram_insuffisante", AvisRefus: "la VRAM libre d'aucune carte, moins la réservation et la marge de sécurité, ne suffit sur aucun nœud candidat"}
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
	motif := nommeMotifAllocation(gagne.place, gagne.marge, gagne.dejaRetenue, gagne.latence, gagne.latenceVu, vramBesoin, ramBesoin, len(eligibles))
	return decisionAllocation{
		Noeud:        gagne.hb.NodeID,
		Carte:        gagne.carte,
		VramReservee: vramBesoin,
		RamReservee:  ramBesoin,
		Motif:        motif,
	}
}

func meilleureCarteDuBattement(hb NodeHeartbeat, besoin, marge int, retenues memoireRetenue) (carte string, place int, mesure bool) {
	meilleurePlace := -1
	for _, g := range hb.Gpu {
		if g.VramLibreMiB == nil {
			continue
		}
		mesure = true
		place := *g.VramLibreMiB - besoin - retenues.vramRetenueSurLaCarte(hb.NodeID, g.GpuID)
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

func nommeMotifAllocation(place, marge, dejaRetenue, latence int, latenceVue bool, vramBesoin, ramBesoin, candidats int) string {
	if vramBesoin > 0 {
		s := "nœud retenu : il laisse " + strconv.Itoa(place) + " Mio de VRAM après réservation (" + strconv.Itoa(vramBesoin) + ")"
		if dejaRetenue > 0 {
			s += ", déduction faite de " + strconv.Itoa(dejaRetenue) + " Mio déjà retenus"
		}
		s += " et marge de sécurité (" + strconv.Itoa(marge) + ")"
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
