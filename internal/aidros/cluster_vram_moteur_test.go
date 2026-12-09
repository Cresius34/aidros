package aidros

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNombreDeVramAvantLaMarque(t *testing.T) {
	for _, c := range []struct {
		nom   string
		ligne string
		voulu int
		ok    bool
	}{
		{"la ligne du moteur, mot pour mot", "strata serve: 4957 MiB of VRAM free with everything loaded", 4957, true},
		{"le moteur a change de phrase", "strata serve: 1061 MiB of VRAM left with everything loaded", 0, false},
		{"zero est un nombre", "strata serve: 0 MiB of VRAM free with everything loaded", 0, true},
		{"la marque seule ne porte aucun nombre", marqueVramMoteurAvecCharge, 0, false},
		{"un mot colle a la marque", "strata serve: 4957 MiB of VRAM free with everything loadedextra", 4957, true},
		{"le nombre est une lettre pres", "strata serve: x MiB of VRAM free with everything loaded", 0, false},
		{"rien avant la marque", " " + marqueVramMoteurAvecCharge, 0, false},
		{"le chiffre est APRès la marque : il ne vaut rien ici", "VRAM free with everything loaded 4957 MiB", 0, false},
	} {
		t.Run(c.nom, func(t *testing.T) {
			n, ok := nombreDeVramAvantLaMarque(c.ligne)
			if ok != c.ok {
				t.Fatalf("ok = %v, voulu %v sur %q", ok, c.ok, c.ligne)
			}
			if ok && n != c.voulu {
				t.Fatalf("lu %d, voulu %d sur %q", n, c.voulu, c.ligne)
			}
		})
	}
}

func TestCheminDuJournalDuMoteurSuitCeluiDuMoteur(t *testing.T) {
	home := t.TempDir()
	t.Setenv(aidrosHomeEnv, home)

	if got := cheminDuJournalDuMoteur("hip"); got != filepath.Join(home, "moe", "logs", "strata-hip.log") {
		t.Fatalf("chemin rendu : %s", got)
	}
	if got, voulu := cheminDuJournalDuMoteur("hip"), cheminDuJournalDuMoteur(" hip "); got != voulu {
		t.Fatalf("un espace change le chemin : %s contre %s", got, voulu)
	}
}

func ecritUnJournalMoteur(t *testing.T, lignes ...string) string {
	t.Helper()
	chemin := filepath.Join(t.TempDir(), "strata-hip.log")
	if err := os.WriteFile(chemin, []byte(strings.Join(lignes, "\n")), 0o600); err != nil {
		t.Fatalf("écriture du journal simulé : %v", err)
	}
	return chemin
}

func TestLectureDuJournalDuMoteurRendSaDerniereAnnonce(t *testing.T) {
	chemin := ecritUnJournalMoteur(t,
		"load_hparams: une ligne sans rapport",
		"strata serve: 2387 MiB of VRAM free with everything loaded",
		"strata serve: capture du contexte",
		"strata serve: 5278 MiB of VRAM free with everything loaded",
		"strata serve: une ligne écrite après l'annonce",
	)

	annonce, err := lisVramLibreDuMoteurAuChemin(chemin)
	if err != nil {
		t.Fatalf("le lecteur a refusé un journal bien formé : %s — %s", err.Code, err.Message)
	}
	if annonce.Mib != 5278 {
		t.Fatalf("annonce lue = %d, voulu 5278 (la plus récente, pas la première)", annonce.Mib)
	}
	if annonce.Journal != chemin {
		t.Fatalf("le lecteur ne nomme pas le journal qu'il a lu : %s", annonce.Journal)
	}
	if annonce.Age < 0 || annonce.Age > time.Minute {
		t.Fatalf("âge de l'annonce = %v, un journal à l'instant doit être récent", annonce.Age)
	}
}

func TestLectureDuJournalDuMoteurRefuseSansRendreZero(t *testing.T) {
	t.Run("le journal n'existe pas", func(t *testing.T) {
		absent := filepath.Join(t.TempDir(), "strata-hip.log")
		if _, err := lisVramLibreDuMoteurAuChemin(absent); err == nil || err.Code != "journal_moteur_absent" {
			t.Fatalf("aucun refus nommé : %+v", err)
		}
	})

	t.Run("le moteur n'a rien annoncé", func(t *testing.T) {
		chemin := ecritUnJournalMoteur(t, "load_hparams: rien qui ressemble", "strata serve: 4957 MiB of VRAM used")
		if _, err := lisVramLibreDuMoteurAuChemin(chemin); err == nil || err.Code != "annonce_moteur_absente" {
			t.Fatalf("aucun refus nommé : %+v", err)
		}
	})

	t.Run("l'annonce ne porte pas de nombre", func(t *testing.T) {
		chemin := ecritUnJournalMoteur(t, "strata serve: MiB of VRAM free with everything loaded")
		if _, err := lisVramLibreDuMoteurAuChemin(chemin); err == nil || err.Code != "annonce_moteur_illisible" {
			t.Fatalf("aucun refus nommé : %+v", err)
		}
	})
}

func TestLectureNeDepassePasLaFenetre(t *testing.T) {
	gros := strings.Repeat("x", 8<<20) + "\nstrata serve: 111 MiB of VRAM free with everything loaded\n"
	chemin := filepath.Join(t.TempDir(), "strata-hip.log")
	if err := os.WriteFile(chemin, []byte(gros), 0o600); err != nil {
		t.Fatalf("écriture : %v", err)
	}
	annonce, err := lisVramLibreDuMoteurAuChemin(chemin)
	if err != nil {
		t.Fatalf("un journal de 8 Mio a été refusé : %+v", err)
	}
	if annonce.Mib != 111 {
		t.Fatalf("annonce = %d, voulu 111 : la fin du fichier n'a pas été atteinte", annonce.Mib)
	}

	dehors := filepath.Join(t.TempDir(), "strata-hip.log")
	long := "strata serve: 222 MiB of VRAM free with everything loaded\n" +
		strings.Repeat("y", octetsEnBoutDuJournalMoteur+4096)
	if err := os.WriteFile(dehors, []byte(long), 0o600); err != nil {
		t.Fatalf("écriture : %v", err)
	}
	if _, err := lisVramLibreDuMoteurAuChemin(dehors); err == nil || err.Code != "annonce_moteur_absente" {
		t.Fatalf("une annonce hors fenêtre a été lue comme si de rien : %+v", err)
	}
}

func TestAgeDeLAnnonceDuMoteurDitCeQuiChange(t *testing.T) {
	for _, c := range []struct {
		duree time.Duration
		dit   string
		vieux bool
	}{
		{45 * time.Second, "vieille de 45 s", false},
		{7 * time.Minute, "vieille de 7 min", false},
		{90 * time.Minute, "trop vieille (90 min)", true},
	} {
		t.Run(c.duree.String(), func(t *testing.T) {
			dit := ageDeLAnnonceDuMoteur(c.duree)
			if !strings.Contains(dit, c.dit) {
				t.Fatalf("l'âge rendu : %q, il devait dire %q", dit, c.dit)
			}
			if c.vieux != strings.Contains(dit, "rien écrit depuis") {
				t.Fatalf("le seuil de vétusté est mal placé : %q", dit)
			}
		})
	}
}

// provenanceMoteur : la seule partie de l'avis qui DIT d'où vient le nombre.
// « annonce du moteur » se lit aussi dans la phrase d'âge, donc cette
// sous-chaîne seule distingue les deux ; le 8/12, cinq filets ont passé la
// soustraction de cette phrase sans broncher, satisfaits par la seule phrase d'âge.
const provenanceMoteur = "pas une mesure de la carte"

func TestAvisDuMoteurNeSAppropriePasLaCarte(t *testing.T) {
	annonce := annonceVramDuMoteur{Mib: 4957, Age: 30 * time.Second}

	seul := avisVramDuMoteur("", annonce)
	if !strings.Contains(seul, "4957") || !strings.Contains(seul, provenanceMoteur) {
		t.Fatalf("l'avis rendu : %q", seul)
	}
	if strings.Contains(seul, "jamais par une mesure sûre") {
		t.Fatalf("l'avis du moteur seul répète la phrase de la carte : %q", seul)
	}

	carte := avisVramDuCarte(32624, 27300)
	lesDeux := avisVramDuMoteur(carte, annonce)
	if !strings.HasPrefix(lesDeux, carte) {
		t.Fatalf("la phrase de la carte a été écrasée par celle du moteur : %q", lesDeux)
	}
	if !strings.Contains(lesDeux, "4957") || !strings.Contains(lesDeux, "jamais par une mesure sûre") {
		t.Fatalf("les deux provenances ne sont pas dans l'avis : %q", lesDeux)
	}
	if strings.Count(lesDeux, "Mio libres") != 1 {
		t.Fatalf("l'annonce du moteur est répétée : %q", lesDeux)
	}
}

func TestFournisseurDeLaCarteNommeSaSource(t *testing.T) {
	if got := fournisseurDeLaCarte(map[string]any{"provider": "amd-smi"}); got != "amd-smi" {
		t.Fatalf("fournisseur = %q, voulu amd-smi", got)
	}
	if got := fournisseurDeLaCarte(map[string]any{"provider": "  "}); got != fournisseurCarteVram {
		t.Fatalf("un fournisseur blanc a été rendu tel quel : %q", got)
	}
	if got := fournisseurDeLaCarte(map[string]any{"provider": 12}); got != fournisseurCarteVram {
		t.Fatalf("une valeur non texte a été rendue telle quelle : %q", got)
	}
	if got := fournisseurDeLaCarte(map[string]any{}); got != fournisseurCarteVram {
		t.Fatalf("aucune clé fournisseur : %q", got)
	}
}

func TestRessourceGPUduBattementNommeSaSourceEtSonAge(t *testing.T) {
	carte := map[string]any{
		"name": "AMD Radeon AI PRO R9700", "total": 32624, "used": 27300,
		"util": 86, "temp": 61, "provider": "amd-smi",
	}
	annonce := annonceVramDuMoteur{Mib: 4957, Age: 42 * time.Second}

	ress := ressourceGPUduBattement(0, "n1", carte, &annonce)

	if ress.GpuID != "gpu-0" || ress.NodeID != "n1" {
		t.Fatalf("identifiants de la ressource : %q sur %q", ress.GpuID, ress.NodeID)
	}
	if ress.Fournisseur != "amd-smi" {
		t.Fatalf("le fournisseur de la carte n'a pas suivi sa source : %q", ress.Fournisseur)
	}
	if ress.VramTotaleMiB != 32624 || ress.VramUtiliseeMiB != 27300 {
		t.Fatalf("les chiffres de la carte ont bougé : %d / %d", ress.VramTotaleMiB, ress.VramUtiliseeMiB)
	}
	if ress.VramLibreMiB == nil || *ress.VramLibreMiB != 32624-27300 {
		t.Fatalf("la VRAM libre de la carte : %+v", ress.VramLibreMiB)
	}
	if ress.ChargePct == nil || *ress.ChargePct != 86 {
		t.Fatalf("la charge : %+v", ress.ChargePct)
	}
	if ress.TemperatureC == nil || *ress.TemperatureC != 61 {
		t.Fatalf("la température : %+v", ress.TemperatureC)
	}

	if !strings.Contains(ress.Avis, "32624") || !strings.Contains(ress.Avis, "jamais par une mesure sûre") {
		t.Fatalf("la provenance de la carte a disparu de l'avis : %q", ress.Avis)
	}
	if !strings.Contains(ress.Avis, "4957") || !strings.Contains(ress.Avis, provenanceMoteur) {
		t.Fatalf("l'annonce du moteur n'est pas dans l'avis : %q", ress.Avis)
	}
	if !strings.Contains(ress.Avis, "vieille de 42 s") {
		t.Fatalf("l'âge de l'annonce n'est pas dit : %q", ress.Avis)
	}
}

func TestRessourceGPUduBattementSansAnnonceDuMoteur(t *testing.T) {
	carte := map[string]any{"name": "R9700", "total": 32624, "used": 27300}

	ress := ressourceGPUduBattement(2, "n1", carte, nil)

	if ress.GpuID != "gpu-2" {
		t.Fatalf("l'index ne se suit plus : %q", ress.GpuID)
	}
	if ress.Fournisseur != fournisseurCarteVram {
		t.Fatalf("une carte sans fournisseur déclaré devrait porter le nom générique : %q", ress.Fournisseur)
	}
	if !strings.Contains(ress.Avis, "32624") {
		t.Fatalf("l'avis de la carte seule a disparu : %q", ress.Avis)
	}
	if strings.Contains(ress.Avis, "moteur") {
		t.Fatalf("le battement prête au moteur une annonce qu'il n'a pas : %q", ress.Avis)
	}
}

func TestRessourceGPUduBattementRefuseUnLibreNegatif(t *testing.T) {
	carte := map[string]any{"name": "R9700", "total": 8192, "used": 12288}

	ress := ressourceGPUduBattement(0, "n1", carte, nil)

	if ress.VramLibreMiB != nil {
		t.Fatalf("un libre calculé sur une carte qui rend plus qu'elle n'a : %d", *ress.VramLibreMiB)
	}
}

// forceLeRelevéGPU pose le cache du lecteur de carte, que vramGPUs() sert tel
// quel tant qu'il est frais. Sans ça, un banc isolé ne voit AUCUNE carte : la
// boucle du battement ne tourne pas, et un test qui la traverse passe en ne
// vérifiant rien (mesuré : « aucune carte vue sur ce poste »).
func forceLeReleveGPU(t *testing.T, cartes []map[string]any) {
	t.Helper()
	vramMu.Lock()
	ancien, ancienAt := vramCache, vramAt
	vramCache, vramAt = cartes, time.Now()
	vramMu.Unlock()
	t.Cleanup(func() {
		vramMu.Lock()
		vramCache, vramAt = ancien, ancienAt
		vramMu.Unlock()
	})
}

func TestBattementDuNoeudTraverseBienLaRessource(t *testing.T) {
	forceLeReleveGPU(t, []map[string]any{
		{"name": "AMD Radeon AI PRO R9700", "total": 32624, "used": 27300, "util": 86, "temp": 61, "provider": "amd-smi"},
	})

	hb, e := battementDuNoeud("n1")
	if e != nil {
		t.Fatalf("le battement a refusé : %s — %s", e.Code, e.Message)
	}
	if len(hb.Gpu) != 1 {
		t.Fatalf("le battement a rendu %d cartes, voulu 1", len(hb.Gpu))
	}
	g := hb.Gpu[0]
	if g.Fournisseur != "amd-smi" {
		t.Fatalf("le battement ne nomme pas le fournisseur de la carte : %q", g.Fournisseur)
	}
	if !strings.Contains(g.Avis, "32624") || !strings.Contains(g.Avis, "jamais par une mesure sûre") {
		t.Fatalf("l'avis de provenance n'a pas traversé le battement : %q", g.Avis)
	}
	if g.VramLibreMiB == nil {
		t.Fatalf("la VRAM libre a disparu du battement")
	}
}

func TestBattementPorteLAnnonceDuMoteurQuandLeJournalParle(t *testing.T) {
	forceLeReleveGPU(t, []map[string]any{
		{"name": "AMD Radeon AI PRO R9700", "total": 32624, "used": 27300, "provider": "amd-smi"},
	})

	annonces, err := annoncesDuJournalDuMoteurActif()
	if err != nil {
		t.Skipf("ce poste n'a pas d'annonce du moteur à relire : %s", err.Code)
	}

	hb, e := battementDuNoeud("n1")
	if e != nil {
		t.Fatalf("le battement a refusé : %s — %s", e.Code, e.Message)
	}
	if len(hb.Gpu) != 1 {
		t.Fatalf("le battement a rendu %d cartes, voulu 1", len(hb.Gpu))
	}

	g := hb.Gpu[0]
	cite, trouve := nombreAnnonceDeLAvis(g.Avis)
	if !trouve {
		t.Fatalf("le battement ne cite aucune annonce du moteur : %q", g.Avis)
	}
	if !strings.Contains(g.Avis, provenanceMoteur) {
		t.Fatalf("l'annonce du moteur est présentée sans sa provenance : %q", g.Avis)
	}
	if !annonces.contient(cite) {
		t.Fatalf("le battement cite %d Mio : le journal du moteur ne porte aucune ligne « %d MiB of %s »",
			cite, cite, marqueVramMoteurAvecCharge)
	}
}

// annoncesDuJournalDuMoteurActif relit le journal du moteur PAR LA FORMULE DE
// CHEMIN DU PRODUCTION, puis y cherche les annonces sur le fichier ENTIER : le
// moteur écrit en continu, et sa fenêtre de 4 Mio glisse sous le lecteur. Les
// comparer fenêtre à fenêtre ferait rougir un test qui ne dit rien de faux.
type annoncesDuJournal string

func (a annoncesDuJournal) contient(voulu int) bool {
	marque := " " + strconv.Itoa(voulu) + " MiB of " + marqueVramMoteurAvecCharge
	brut, err := os.ReadFile(string(a))
	if err != nil {
		return false
	}
	return strings.Contains(string(brut), marque)
}

// annoncesDuJournalDuMoteurActif donne le chemin du journal du moteur de CE
// poste, par la formule du production ; la chaîne vide dit « rien à lire ici ».
func annoncesDuJournalDuMoteurActif() (annoncesDuJournal, *ClusterErreur) {
	chemin, ok := cheminDuJournalDuMoteurActif()
	if !ok {
		return "", &ClusterErreur{Code: "moteur_sans_journal"}
	}
	if _, err := os.Stat(chemin); err != nil {
		return "", &ClusterErreur{Code: "journal_moteur_absent"}
	}
	return annoncesDuJournal(chemin), nil
}

// nombreAnnonceDeLAvis : le nombre que l'avis attribue au moteur, dans la
// phrase même que produit avisVramDuMoteur.
func nombreAnnonceDeLAvis(avis string) (int, bool) {
	const devant = "le moteur annonce "
	i := strings.Index(avis, devant)
	if i < 0 {
		return 0, false
	}
	reste := avis[i+len(devant):]
	fin := strings.Index(reste, " Mio")
	if fin <= 0 {
		return 0, false
	}
	return nombreEntier(reste[:fin])
}

func nombreEntier(texte string) (int, bool) {
	n := 0
	for _, r := range texte {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	if texte == "" {
		return 0, false
	}
	return n, true
}

// La fenêtre de 4 Mio est un budget, pas un réglage au goût du jour : le
// battement du nœud part toutes les 15 s et lit cette fin de journal à chaque
// tour. Mesuré sur le vrai journal de ce poste (21,6 Mio) : 156 à 250 ms pour 4
// Mio lus. Élargir la fenêtre coûte donc le temps du battement, et le test de
// lecture suit la constante — sans ce plafond, rien ne dirait qu'elle a bougé.
func TestLaFenetreDeLectureGardeSonBudget(t *testing.T) {
	const plafond = 8 << 20
	if octetsEnBoutDuJournalMoteur > plafond {
		t.Fatalf("fenêtre de %d Mio : le battement du nœud se paie la lecture de cette fin de journal, 4 Mio suffisaient",
			octetsEnBoutDuJournalMoteur>>20)
	}
	if octetsEnBoutDuJournalMoteur < 1<<20 {
		t.Fatalf("fenêtre de %d Mio : le moteur écrit en continu, l'annonce sortirait de la fenêtre entre deux battements",
			octetsEnBoutDuJournalMoteur>>20)
	}
}

func TestLireLeJournalDuMoteurNeRalentitPasLeBattement(t *testing.T) {
	const budget = time.Second

	depart := time.Now()
	annonce, err := lisVramLibreDuMoteur()
	duree := time.Since(depart)
	if err != nil {
		t.Skipf("ce poste n'a pas de journal du moteur à chronométrer : %s", err.Code)
	}
	t.Logf("journal de 21 Mio environ, %d Mio lus en %v : annonce %d Mio",
		octetsEnBoutDuJournalMoteur>>20, duree.Round(time.Millisecond), annonce.Mib)
	if duree > budget {
		t.Fatalf("lecture du journal en %v : le battement du nœud part toutes les 15 s, ce relevé ne doit pas valoir ce prix",
			duree.Round(time.Millisecond))
	}
}

func TestLeMoteurEtSonLecteurPartagentLeCheminDuJournal(t *testing.T) {
	source, e := os.ReadFile("backend_moe_strata.go")
	if e != nil {
		t.Fatalf("le fichier du moteur est introuvable : %v", e)
	}
	if !strings.Contains(string(source), `out["log"] = cheminDuJournalDuMoteur(`) {
		t.Fatalf("le moteur ne nomme plus son journal par la formule partagée : le lecteur et lui pourraient parler de deux fichiers")
	}
}
