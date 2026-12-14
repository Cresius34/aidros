package aidros

import (
	"sort"
	"strings"
	"time"
)

const (
	cleMateriel          = "materiel"
	cleCartes            = "cartes"
	cleVram              = "vram"
	cleBaux              = "baux"
	cleTaches            = "taches"
	cleTachesDuBattement = "taches_du_battement"
	cleMoteurs           = "moteurs"
	cleTachesDuMagasin   = "taches_du_magasin"
	cleCartesTotal       = "cartes_total"
	cleBauxTotal         = "baux_total"
	cleCartesAvecLibre   = "cartes_avec_vram_libre"
	cleCpu               = "cpu"
	cleCpuTotal          = "cpu_total"
	cleCpuCoeurs         = "cpu_coeurs_logiques"
	cleCpuModeles        = "cpu_modeles"
	cleModeles           = "modeles"
	cleModelesTotal      = "modeles_total"
	cleModelesFournis    = "modeles_fournisseurs"
	cleSansJob           = "sans_job"
	cleParEtat           = "par_etat"
	cleNoeudsMesures     = "noeuds_mesures"
	clePaniers           = "paniers"
	cleWorkers           = "workers"
	cleWorkersTotal      = "workers_total"
	cleWorkersNoeuds     = "workers_noeuds"
	cleWorkersOperations = "workers_operations"
)

const (
	panierEnAttente = "en_attente"
	panierEnCours   = "en_cours"
	panierTermines  = "termines"
	panierEchoues   = "echoues"
	panierAutres    = "autres"
)

func entierDeLaCle(m map[string]any, cle string) (int, bool) {
	v, presente := m[cle]
	if !presente {
		return 0, false
	}
	n, entier := v.(int)
	return n, entier
}

func listeDesJobsDuMagasin() []ClusterJob {
	cles := allKeys(bkJobs)
	jobs := make([]ClusterJob, 0, len(cles))
	for _, cle := range cles {
		if !strings.HasPrefix(cle, cleJob+cleSeparateur) {
			continue
		}
		var j ClusterJob
		if !getJSON(bkJobs, cle, &j) || j.JobID == "" {
			continue
		}
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].JobID < jobs[j].JobID })
	return jobs
}

func carteDeLaGPU(g GPUResource) map[string]any {
	c := map[string]any{
		"gpu_id":            g.GpuID,
		"nom":               g.Nom,
		"fournisseur":       g.Fournisseur,
		"architecture":      g.Architecture,
		"assurance":         g.Assurance,
		"vram_totale_mib":   g.VramTotaleMiB,
		"vram_utilisee_mib": g.VramUtiliseeMiB,
	}
	if g.Pilote != "" {
		c["pilote"] = g.Pilote
	}
	if g.VramLibreMiB != nil {
		c["vram_libre_mib"] = *g.VramLibreMiB
	}
	if g.ChargePct != nil {
		c["charge_pct"] = *g.ChargePct
	}
	if g.TemperatureC != nil {
		c["temperature_c"] = *g.TemperatureC
	}
	if g.Avis != "" {
		c["avis"] = g.Avis
	}
	return c
}

func cartesDuBattement(hb NodeHeartbeat) []map[string]any {
	cartes := make([]map[string]any, 0, len(hb.Gpu))
	for _, g := range hb.Gpu {
		cartes = append(cartes, carteDeLaGPU(g))
	}
	return cartes
}

func vramDesCartes(cartes []map[string]any) map[string]any {
	if len(cartes) == 0 {
		return nil
	}
	totale, utilisee, libre, avecLibre := 0, 0, 0, 0
	for _, c := range cartes {
		if n, ok := entierDeLaCle(c, "vram_totale_mib"); ok {
			totale += n
		}
		if n, ok := entierDeLaCle(c, "vram_utilisee_mib"); ok {
			utilisee += n
		}
		if n, ok := entierDeLaCle(c, "vram_libre_mib"); ok {
			libre += n
			avecLibre++
		}
	}
	vram := map[string]any{
		"cartes":            len(cartes),
		"vram_totale_mib":   totale,
		"vram_utilisee_mib": utilisee,
	}
	if avecLibre > 0 {
		vram["vram_libre_mib"] = libre
		vram[cleCartesAvecLibre] = avecLibre
	}
	return vram
}

func ligneDuBail(r ResourceReservation) map[string]any {
	l := map[string]any{
		"reservation_id":    r.ReservationID,
		"job_id":            r.JobID,
		"gpu_id":            r.GpuID,
		"politique":         r.Politique,
		"vram_reservee_mib": r.VramReserveeMiB,
		"accordee_le":       r.AccordeeLe,
		"expire_le":         r.ExpireLe,
	}
	if r.RamReserveeMiB != 0 {
		l["ram_reservee_mib"] = r.RamReserveeMiB
	}
	if r.RenouveleeLe != "" {
		l["renouvelee_le"] = r.RenouveleeLe
	}
	if j, vu := jobDuMagasin(r.JobID); vu {
		l["etat_job"] = j.Etat
	} else {
		l["job_absent"] = true
	}
	echeance, err := time.Parse(time.RFC3339, r.ExpireLe)
	l["bail_expire"] = err == nil && !echeance.After(time.Now().UTC())
	return l
}

func bauxDuNoeud(nodeID string) []map[string]any {
	baux := make([]map[string]any, 0)
	for _, r := range listeDesBaux() {
		if r.NodeID != nodeID {
			continue
		}
		baux = append(baux, ligneDuBail(r))
	}
	return baux
}

func tachesDuNoeud(baux []map[string]any) map[string]any {
	parEtat := map[string]int{}
	sansJob := 0
	for _, b := range baux {
		if etat, connue := b["etat_job"].(string); connue {
			parEtat[etat]++
			continue
		}
		sansJob++
	}
	t := map[string]any{"total": len(baux), cleParEtat: parEtat}
	if sansJob > 0 {
		t[cleSansJob] = sansJob
	}
	return t
}

func panierDuJob(etatJob string) string {
	if moteurEnService(etatJob) {
		return panierEnCours
	}
	if etatJob == jobEchoue {
		return panierEchoues
	}
	if estUnJobTermine(etatJob) {
		return panierTermines
	}
	switch etatJob {
	case jobAccepte, jobEnFile, jobReserve:
		return panierEnAttente
	}
	return panierAutres
}

func paniersDesJobs(jobs []ClusterJob) map[string]int {
	paniers := map[string]int{
		panierEnAttente: 0,
		panierEnCours:   0,
		panierTermines:  0,
		panierEchoues:   0,
		panierAutres:    0,
	}
	for _, j := range jobs {
		paniers[panierDuJob(j.Etat)]++
	}
	return paniers
}

func tachesDuMagasin() map[string]any {
	jobs := listeDesJobsDuMagasin()
	parEtat := map[string]int{}
	for _, j := range jobs {
		parEtat[j.Etat]++
	}
	return map[string]any{"total": len(jobs), cleParEtat: parEtat, clePaniers: paniersDesJobs(jobs)}
}

func tachesPorteesParLeBattement(hb NodeHeartbeat) map[string]any {
	if strings.TrimSpace(hb.Date) == "" {
		return nil
	}
	return map[string]any{"total": hb.CompteJobs}
}

func executionsOuvertesDuMagasin() map[string]JobExecution {
	parJob := map[string][]JobExecution{}
	for _, cle := range allKeys(bkExecutions) {
		if !strings.HasPrefix(cle, cleDeLExecution("")) {
			continue
		}
		var ex JobExecution
		if !getJSON(bkExecutions, cle, &ex) || strings.TrimSpace(ex.JobID) == "" {
			continue
		}
		parJob[ex.JobID] = append(parJob[ex.JobID], ex)
	}
	ouverts := map[string]JobExecution{}
	for jobID, liste := range parJob {
		if ouverte, trouvee := executionOuverteDuJob(liste); trouvee {
			ouverts[jobID] = ouverte
		}
	}
	return ouverts
}

func carteDuWorker(j ClusterJob, ex JobExecution) map[string]any {
	ligne := map[string]any{
		"node_id":      strings.TrimSpace(ex.NodeID),
		"job_id":       j.JobID,
		"etat":         j.Etat,
		"execution_id": ex.ExecutionID,
		"tentative":    ex.Tentative,
	}
	if depuis := strings.TrimSpace(ex.Debut); depuis != "" {
		ligne["depuis"] = depuis
	}
	if operation := operationDuJob(j); operation != "" {
		ligne["operation"] = operation
	}
	if progression := ex.ProgressionPct; progression != nil {
		ligne["progression_pct"] = *progression
	}
	return ligne
}

func trierLesWorkers(lignes []map[string]any) {
	sort.Slice(lignes, func(i, j int) bool {
		depuisI, _ := lignes[i]["depuis"].(string)
		depuisJ, _ := lignes[j]["depuis"].(string)
		if depuisI != depuisJ {
			return depuisI < depuisJ
		}
		jobI, _ := lignes[i]["job_id"].(string)
		jobJ, _ := lignes[j]["job_id"].(string)
		return jobI < jobJ
	})
}

func workersDuMagasin() []map[string]any {
	ouvertes := executionsOuvertesDuMagasin()
	lignes := make([]map[string]any, 0, len(ouvertes))
	for _, j := range listeDesJobsDuMagasin() {
		if !moteurEnService(j.Etat) {
			continue
		}
		ex, court := ouvertes[j.JobID]
		if !court {
			continue
		}
		if strings.TrimSpace(ex.NodeID) == "" {
			continue
		}
		lignes = append(lignes, carteDuWorker(j, ex))
	}
	trierLesWorkers(lignes)
	return lignes
}

func moteursDuNoeud(hb NodeHeartbeat) []string {
	if len(hb.MoteursActifs) == 0 {
		return []string{}
	}
	return hb.MoteursActifs
}

func modelesDeLaVue(hb NodeHeartbeat) []string {
	if len(hb.Modeles) == 0 {
		return nil
	}
	modeles := make([]string, 0, len(hb.Modeles))
	for _, m := range hb.Modeles {
		if nom := strings.TrimSpace(m); nom != "" {
			modeles = append(modeles, nom)
		}
	}
	if len(modeles) == 0 {
		return nil
	}
	return modeles
}

func carteDuCPU(c *CPUResource) map[string]any {
	if c == nil {
		return nil
	}
	o := map[string]any{
		"nom":              c.Nom,
		"fournisseur":      c.Fournisseur,
		"jeu_instructions": c.JeuInstructions,
		"assurance":        c.Assurance,
		"coeurs_logiques":  c.CoeursLogiques,
	}
	if c.FrequenceMHz != nil {
		o["frequence_mhz"] = *c.FrequenceMHz
	}
	if c.CoeursPhysiques != nil {
		o["coeurs_physiques"] = *c.CoeursPhysiques
	}
	if c.ChargePct != nil {
		o["charge_pct"] = *c.ChargePct
	}
	if c.Avis != "" {
		o["avis"] = c.Avis
	}
	return o
}

func carteDuNoeud(nodeID string, hb NodeHeartbeat) map[string]any {
	cartes := cartesDuBattement(hb)
	baux := bauxDuNoeud(nodeID)
	mat := map[string]any{
		cleCartes:  cartes,
		cleBaux:    baux,
		cleTaches:  tachesDuNoeud(baux),
		cleMoteurs: moteursDuNoeud(hb),
	}
	if taches := tachesPorteesParLeBattement(hb); taches != nil {
		mat[cleTachesDuBattement] = taches
	}
	if modeles := modelesDeLaVue(hb); modeles != nil {
		mat[cleModeles] = modeles
		if hb.FournisseurModeles != "" {
			mat[cleModelesFournis] = []string{hb.FournisseurModeles}
		}
	}
	if cpu := carteDuCPU(hb.Cpu); cpu != nil {
		mat[cleCpu] = cpu
	}
	if v := vramDesCartes(cartes); v != nil {
		mat[cleVram] = v
	}
	return mat
}

func cpuDuCluster(lignes []map[string]any) map[string]any {
	modeles := make([]string, 0)
	vus := map[string]bool{}
	nommees, coeurs := 0, 0
	for _, l := range lignes {
		mat, _ := l[cleMateriel].(map[string]any)
		cpu, _ := mat[cleCpu].(map[string]any)
		if cpu == nil {
			continue
		}
		if n, ok := entierDeLaCle(cpu, "coeurs_logiques"); ok {
			coeurs += n
		}
		nom, _ := cpu["nom"].(string)
		nom = strings.TrimSpace(nom)
		if nom == "" {
			continue
		}
		nommees++
		if !vus[nom] {
			vus[nom] = true
			modeles = append(modeles, nom)
		}
	}
	sort.Strings(modeles)
	out := map[string]any{
		cleCpuTotal:   len(lignes),
		cleCpuCoeurs:  coeurs,
		cleCpuModeles: modeles,
	}
	if len(modeles) > 0 {
		out["cpu_modeles_total"] = len(modeles)
	}
	if nommees > 0 {
		out["cpu_nommes"] = nommees
	}
	return out
}

func modelesDuCluster(lignes []map[string]any) map[string]any {
	modeles := make([]string, 0)
	fournisseurs := make([]string, 0)
	vus := map[string]bool{}
	vusF := map[string]bool{}
	noeuds := 0
	for _, l := range lignes {
		mat, _ := l[cleMateriel].(map[string]any)
		if mat == nil {
			continue
		}
		liste, _ := mat[cleModeles].([]string)
		if len(liste) == 0 {
			continue
		}
		nomme := false
		for _, m := range liste {
			nom := strings.TrimSpace(m)
			if nom == "" {
				continue
			}
			nomme = true
			if !vus[nom] {
				vus[nom] = true
				modeles = append(modeles, nom)
			}
		}
		if !nomme {
			continue
		}
		noeuds++
		if f, ok := mat[cleModelesFournis].([]string); ok {
			for _, nom := range f {
				nom = strings.TrimSpace(nom)
				if nom != "" && !vusF[nom] {
					vusF[nom] = true
					fournisseurs = append(fournisseurs, nom)
				}
			}
		}
	}
	sort.Strings(modeles)
	sort.Strings(fournisseurs)
	out := map[string]any{
		cleModeles:      modeles,
		cleModelesTotal: len(modeles),
	}
	if len(modeles) > 0 {
		out["modeles_noeuds"] = noeuds
	}
	if len(fournisseurs) > 0 {
		out[cleModelesFournis] = fournisseurs
	}
	return out
}

func materielDuCluster(lignes []map[string]any) map[string]any {
	cartes, noeudsMesures, baux := 0, 0, 0
	totale, utilisee, libre, cartesAvecLibre := 0, 0, 0, 0
	moteurs := make([]string, 0)
	vus := map[string]bool{}
	for _, l := range lignes {
		mat, _ := l[cleMateriel].(map[string]any)
		if mat == nil {
			continue
		}
		if liste, ok := mat[cleCartes].([]map[string]any); ok && len(liste) > 0 {
			noeudsMesures++
			cartes += len(liste)
		}
		if liste, ok := mat[cleBaux].([]map[string]any); ok {
			baux += len(liste)
		}
		if v, ok := mat[cleVram].(map[string]any); ok {
			if n, ok := entierDeLaCle(v, "vram_totale_mib"); ok {
				totale += n
			}
			if n, ok := entierDeLaCle(v, "vram_utilisee_mib"); ok {
				utilisee += n
			}
			if n, ok := entierDeLaCle(v, "vram_libre_mib"); ok {
				libre += n
			}
			if n, ok := entierDeLaCle(v, cleCartesAvecLibre); ok {
				cartesAvecLibre += n
			}
		}
		if m, ok := mat[cleMoteurs].([]string); ok {
			for _, nom := range m {
				if !vus[nom] {
					vus[nom] = true
					moteurs = append(moteurs, nom)
				}
			}
		}
	}
	sort.Strings(moteurs)
	out := map[string]any{
		"noeuds":           len(lignes),
		cleNoeudsMesures:   noeudsMesures,
		cleCartesTotal:     cartes,
		cleBauxTotal:       baux,
		cleMoteurs:         moteurs,
		"moteurs_total":    len(moteurs),
		cleTachesDuMagasin: tachesDuMagasin(),
	}
	workers := workersDuMagasin()
	noeudsQuiTravaillent := map[string]bool{}
	operations := make([]string, 0)
	vusOperations := map[string]bool{}
	for _, w := range workers {
		if noeud, _ := w["node_id"].(string); strings.TrimSpace(noeud) != "" {
			noeudsQuiTravaillent[noeud] = true
		}
		if op, _ := w["operation"].(string); strings.TrimSpace(op) != "" && !vusOperations[op] {
			vusOperations[op] = true
			operations = append(operations, op)
		}
	}
	sort.Strings(operations)
	out[cleWorkers] = workers
	out[cleWorkersTotal] = len(workers)
	out[cleWorkersNoeuds] = len(noeudsQuiTravaillent)
	out[cleWorkersOperations] = operations
	for cle, valeur := range cpuDuCluster(lignes) {
		out[cle] = valeur
	}
	for cle, valeur := range modelesDuCluster(lignes) {
		out[cle] = valeur
	}
	if cartes > 0 {
		out["vram_totale_mib"] = totale
		out["vram_utilisee_mib"] = utilisee
	}
	if cartesAvecLibre > 0 {
		out["vram_libre_mib"] = libre
	}
	return out
}
