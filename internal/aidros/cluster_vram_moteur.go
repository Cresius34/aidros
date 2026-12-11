package aidros

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	marqueVramMoteurAvecCharge = "VRAM free with everything loaded"

	octetsEnBoutDuJournalMoteur = 4 << 20

	anonceMoteurTropVieille = 15 * time.Minute

	fournisseurCarteVram = "carte"

	fournisseurCarteNvidia = "nvidia-smi"

	fournisseurCarteAmdSmi = "amd-smi"

	fournisseurCarteRocmSmi = "rocm-smi"

	fournisseurCarteIoreg = "ioreg"

	fournisseurCarteStrata = "strata-device"

	fournisseurCarteLlama = "llama-list-devices"

	fournisseurCompteursWindows = "compteurs-windows"

	fournisseurAdlTemperature = "temperature-adl"

	fournisseurPiloteWmi = "pilote-wmi"
)

func texteDuReleve(s string) string {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(s), "[]")) {
	case "", "n/a", "na", "not available", "not supported", "unknown":
		return ""
	}
	return strings.TrimSpace(s)
}

func uneChaineDeLaCarte(g map[string]any, cle string) string {
	s, _ := g[cle].(string)
	return s
}

type annonceVramDuMoteur struct {
	Mib     int
	Age     time.Duration
	Journal string
	Ligne   string
}

func cheminDuJournalDuMoteur(backend string) string {
	return filepath.Join(moeHome(), "logs", "strata-"+strings.TrimSpace(backend)+".log")
}

func cheminDuJournalDuMoteurActif() (string, bool) {
	backend := strings.TrimSpace(ReadConfig()["MOE_BACKEND"])
	if backend == "" {
		return "", false
	}
	return cheminDuJournalDuMoteur(backend), true
}

func lisVramLibreDuMoteur() (annonceVramDuMoteur, *ClusterErreur) {
	chemin, ok := cheminDuJournalDuMoteurActif()
	if !ok {
		return annonceVramDuMoteur{}, &ClusterErreur{
			Code:       "moteur_sans_journal",
			Message:    "la configuration active ne nomme pas son moteur : aucun journal à relire",
			Champ:      "MOE_BACKEND",
			Remediable: true,
		}
	}
	return lisVramLibreDuMoteurAuChemin(chemin)
}

func lisVramLibreDuMoteurAuChemin(chemin string) (annonceVramDuMoteur, *ClusterErreur) {
	vide := annonceVramDuMoteur{}
	f, err := os.Open(chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return vide, &ClusterErreur{
				Code:       "journal_moteur_absent",
				Message:    "le moteur n'a pas encore écrit son journal : aucune annonce de lui",
				Recu:       chemin,
				Attendu:    "un moteur démarré au moins une fois",
				Champ:      "journal",
				Remediable: true,
			}
		}
		return vide, &ClusterErreur{
			Code:       "journal_moteur_illisible",
			Message:    "le journal du moteur n'a pas pu être ouvert",
			Recu:       err.Error(),
			Champ:      "journal",
			Remediable: true,
		}
	}
	defer f.Close()

	fin, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return vide, erreurJournalMoteur(err)
	}
	debut := fin - octetsEnBoutDuJournalMoteur
	if debut < 0 {
		debut = 0
	}
	if _, err := f.Seek(debut, io.SeekStart); err != nil {
		return vide, erreurJournalMoteur(err)
	}
	tampon := make([]byte, fin-debut)
	lus, _ := io.ReadFull(f, tampon)

	ligne := ""
	for _, l := range strings.Split(string(tampon[:lus]), "\n") {
		if strings.Contains(l, marqueVramMoteurAvecCharge) {
			ligne = strings.TrimSpace(l)
		}
	}
	if ligne == "" {
		return vide, &ClusterErreur{
			Code:       "annonce_moteur_absente",
			Message:    "le moteur n'a rien annoncé dans la fin de son journal : soit il n'a pas fini de se charger, soit il a écrit depuis",
			Recu:       chemin,
			Attendu:    "une ligne « " + marqueVramMoteurAvecCharge + " »",
			Champ:      "journal",
			Remediable: true,
		}
	}
	mib, ok := nombreDeVramAvantLaMarque(ligne)
	if !ok {
		return vide, &ClusterErreur{
			Code:       "annonce_moteur_illisible",
			Message:    "la ligne du moteur ne porte pas de nombre de Mio avant sa marque",
			Recu:       ligne,
			Champ:      "journal",
			Remediable: true,
		}
	}

	age := time.Duration(0)
	if info, err := f.Stat(); err == nil {
		if d := time.Since(info.ModTime()).Round(time.Second); d > 0 {
			age = d
		}
	}
	return annonceVramDuMoteur{Mib: mib, Age: age, Journal: chemin, Ligne: ligne}, nil
}

func erreurJournalMoteur(err error) *ClusterErreur {
	return &ClusterErreur{
		Code:       "journal_moteur_illisible",
		Message:    "le journal du moteur n'a pas pu être parcouru",
		Recu:       err.Error(),
		Champ:      "journal",
		Remediable: true,
	}
}

func nombreDeVramAvantLaMarque(ligne string) (int, bool) {
	i := strings.Index(ligne, marqueVramMoteurAvecCharge)
	if i <= 0 {
		return 0, false
	}
	avant := strings.TrimSpace(ligne[:i])
	const finDeLaMarque = "MiB of"
	if !strings.HasSuffix(avant, finDeLaMarque) {
		return 0, false
	}
	avant = strings.TrimSpace(avant[:len(avant)-len(finDeLaMarque)])
	mot := avant
	if j := strings.LastIndexAny(avant, " \t"); j >= 0 {
		mot = avant[j+1:]
	}
	n, err := strconv.Atoi(mot)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func ageDeLAnnonceDuMoteur(d time.Duration) string {
	switch {
	case d >= anonceMoteurTropVieille:
		return "annonce du moteur trop vieille (" + strconv.Itoa(int(d.Minutes())) + " min) : le moteur n'a rien écrit depuis"
	case d >= time.Minute:
		return "annonce du moteur vieille de " + strconv.Itoa(int(d.Minutes())) + " min"
	default:
		return "annonce du moteur vieille de " + strconv.Itoa(int(d.Seconds())) + " s"
	}
}

func avisVramDuCarte(totalMiB, utiliseeMiB int) string {
	return "VRAM " + strconv.Itoa(totalMiB) + " Mio, utilisée " + strconv.Itoa(utiliseeMiB) +
		" Mio — relevé par le même lecteur que l'interface, jamais par une mesure sûre"
}

func avisVramDuMoteur(deja string, annonce annonceVramDuMoteur) string {
	annonceDite := "le moteur annonce " + strconv.Itoa(annonce.Mib) +
		" Mio libres une fois son modèle chargé (" + ageDeLAnnonceDuMoteur(annonce.Age) +
		") ; ce nombre est une annonce du moteur, pas une mesure de la carte"
	if deja == "" {
		return annonceDite
	}
	return deja + " — " + annonceDite
}

func fournisseurDeLaCarte(g map[string]any) string {
	if nom, ok := g["provider"].(string); ok && strings.TrimSpace(nom) != "" {
		return strings.TrimSpace(nom)
	}
	return fournisseurCarteVram
}

func ressourceGPUduBattement(index int, nodeID string, g map[string]any, annonce *annonceVramDuMoteur) GPUResource {
	nom, _ := g["name"].(string)
	totalG, totalVu := valeurEntiere(g, "total")
	utilG, _ := valeurEntiere(g, "used")

	avis := avisVramDuCarte(totalG, utilG)
	if annonce != nil {
		avis = avisVramDuMoteur(avis, *annonce)
	}

	ress := GPUResource{
		SchemaVersion:   schemaVersion,
		GpuID:           "gpu-" + strconv.Itoa(index),
		NodeID:          nodeID,
		Fournisseur:     fournisseurDeLaCarte(g),
		Nom:             strings.TrimSpace(nom),
		Assurance:       assuranceConstruitNonTeste,
		VramTotaleMiB:   totalG,
		VramUtiliseeMiB: utilG,
		Avis:            avis,
	}
	if util, ok := valeurEntiere(g, "util"); ok {
		ress.ChargePct = &util
	}
	if temp, ok := valeurEntiere(g, "temp"); ok {
		ress.TemperatureC = &temp
	}
	if pilote := texteDuReleve(uneChaineDeLaCarte(g, "driver")); pilote != "" {
		ress.Pilote = pilote
	}
	if arch := texteDuReleve(uneChaineDeLaCarte(g, "arch")); arch != "" {
		ress.Architecture = arch
	}
	if totalVu && totalG >= utilG {
		libre := totalG - utilG
		ress.VramLibreMiB = &libre
	}
	return ress
}
