package aidros

import (
	"runtime"
	"strings"
	"sync"
)

const (
	fournisseurProcesseurRegistre      = "registre-hardware"
	fournisseurProcesseurRuntime       = "go-runtime"
	fournisseurProcesseurLinux         = "proc-cpuinfo"
	fournisseurProcesseurDarwin        = "sysctl-cpu"
	fournisseurProcesseurInfoLogiques  = "info-logiques-windows"
	fournisseurProcesseurTempsKernel32 = "temps-kernel32"
	fournisseurProcesseurProcStat      = "proc-stat"
)

type infoProcesseurLu struct {
	Nom                string
	Identifiant        string
	Vendeur            string
	FrequenceMHz       int
	Fournisseur        string
	CoeursLogiquesLus  int
	CoeursPhysiquesLus int
}

// releveTempsSysteme sont les compteurs d'horloge cumulés que la voie Windows
// lit. Le temps noyau COMPREND le temps d'inactivité : le temps occupé est
// (noyau - inactif) + utilisateur. Le type vit ici, pas dans le fichier à
// contrainte, pour que le calcul qui suit se juge sur les six cibles.
type releveTempsSysteme struct {
	Inactif uint64
	Noyau   uint64
	Utilis  uint64
}

// pourcentageDOccupation rend le % d'occupation sur un INTERVALLE de compteurs,
// ou nil quand l'intervalle ne raconte rien : pas de temps écoulé, compteur
// remis à zéro, ou l'intervalle lui-même absent (le tout premier relevé d'un
// process n'a pas de passé).
//
// Le nil n'est pas un 0. Un 0 affiché dirait « ce processeur ne travaille pas » ;
// un champ absent dit « personne ne l'a mesuré », et c'est la vérité du premier
// battement. La carte GPU fait déjà exactement cette différence, en service.
func pourcentageDOccupation(pas *releveTempsSysteme) *int {
	if pas == nil {
		return nil
	}
	total := pas.Noyau + pas.Utilis
	if total == 0 || pas.Noyau < pas.Inactif {
		return nil
	}
	occupe := pas.Noyau - pas.Inactif + pas.Utilis
	pct := int((occupe*100 + total/2) / total)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return &pct
}

var (
	processeurDuNoeudUneFois sync.Once
	processeurDuNoeudCache   *CPUResource
)

// cpuDuNoeud renvoie le processeur de CETTE machine, ou nil si rien n'en est
// lisible. L'IDENTITE d'un processeur ne bouge pas pendant la vie du process :
// elle est lue une fois. Le cache des cartes GPU, lui, a un TTL de 10 minutes,
// parce que son énumération coûte une à trois secondes et se rouvre à une
// réinstallation du moteur ; la cle du registre se lit en une fraction de
// milliseconde et ne change qu'au redémarrage, donc elle n'a pas de date de
// péremption. La CHARGE, elle, se relit à chaque appel et n'entre jamais au
// cache : un processeur occupé n'est pas le même processeur.
func cpuDuNoeud(nodeID string) *CPUResource {
	processeurDuNoeudUneFois.Do(func() {
		processeurDuNoeudCache = cpuFabricue(lisProcesseurDuSysteme(), runtime.NumCPU(), runtime.GOARCH)
	})
	if processeurDuNoeudCache == nil {
		return nil
	}
	copie := *processeurDuNoeudCache
	copie.NodeID = nodeID
	return avecSaCharge(copie, chargeProcesseurDuSysteme(), voieDuReleveDeCharge())
}

// avecSaCharge pose la charge lue à l'instant sur une copie du processeur, et ne
// soude le nom de sa voie QUE si la charge est rendue. Un nom prêté à une mesure
// absente ferait croire à une mesure (la règle des cartes, mesurée le 10/12) : le
// premier battement d'un process n'a pas de passé, donc il rend l'absence, et son
// fournisseur ne doit pas citer la voie qui mesure.
func avecSaCharge(c CPUResource, charge *int, voie string) *CPUResource {
	if charge == nil || voie == "" {
		return &c
	}
	c.ChargePct = charge
	c.Fournisseur = fournisseurSoude(c.Fournisseur, voie)
	return &c
}

func cpuFabricue(lu infoProcesseurLu, coeursRuntime int, jeuDuRuntime string) *CPUResource {
	nom := strings.TrimSpace(lu.Nom)
	fournisseur := strings.TrimSpace(lu.Fournisseur)
	if nom == "" && fournisseur == "" && coeursRuntime <= 0 {
		return nil
	}

	c := CPUResource{
		SchemaVersion:   schemaVersion,
		Fournisseur:     fournisseur,
		Nom:             nom,
		JeuInstructions: jeuDInstructions(lu.Identifiant),
		Assurance:       assuranceConstruitNonTeste,
	}
	if c.JeuInstructions == "" {
		c.JeuInstructions = jeuDuRuntime
	}
	if coeursRuntime > 0 {
		c.CoeursLogiques = coeursRuntime
		c.Fournisseur = fournisseurSoude(c.Fournisseur, fournisseurProcesseurRuntime)
	}
	if lu.FrequenceMHz > 0 {
		mhz := lu.FrequenceMHz
		c.FrequenceMHz = &mhz
	}
	// Un cœur physique ne peut pas dépasser un cœur logique : une voie qui rend
	// l'inverse raconte une autre histoire, et ne mérite pas d'être peinte.
	if lu.CoeursPhysiquesLus > 0 && (c.CoeursLogiques == 0 || lu.CoeursPhysiquesLus < c.CoeursLogiques) {
		physiques := lu.CoeursPhysiquesLus
		c.CoeursPhysiques = &physiques
	}
	c.Avis = avisDuProcesseur(c, fournisseur)
	return &c
}

// jeuDInstructions extrait le nom du jeu de l'« Identifier » du registre
// (« AMD64 Family 25 Model 97 Stepping 2 » → « AMD64 ») : le premier jeton nomme
// le jeu, les autres numérotent la puce.
func jeuDInstructions(identifiant string) string {
	champs := strings.Fields(identifiant)
	if len(champs) == 0 {
		return ""
	}
	return champs[0]
}

// avisDuProcesseur dit ce qui n'a PAS été mesuré, comme le font les cartes GPU.
// La voie citée est celle du NOM, passée avant la soudure : « registre-hardware
// + go-runtime » ne veut rien dire pour un compte de cœurs physiques.
func avisDuProcesseur(c CPUResource, voieDuNom string) string {
	if c.CoeursPhysiques != nil {
		return ""
	}
	if voieDuNom == "" {
		return "les cœurs physiques ne sont pas comptés : aucune voie de relevé n'a répondu"
	}
	return "les cœurs physiques ne sont pas comptés : la voie de relevé " + voieDuNom + " ne les rend pas"
}

func fournisseurSoude(deja, source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return deja
	}
	deja = strings.TrimSpace(deja)
	if deja == "" {
		return source
	}
	if strings.Contains(deja, source) {
		return deja
	}
	return deja + "+" + source
}
