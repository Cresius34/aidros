package aidros

import (
	"encoding/json"
	"regexp"
	"sort"
	"testing"
)

// cluster_job_paniers_test.go juge le tri des jobs en paniers, la rubrique
// « en cours / en attente / terminés / échoués » que le cahier demande à la page
// de supervision (l.631-637), et l'appariement de cette rubrique avec la vue.
//
// Les deux tables qui décident sont celles du dépôt (cluster_bail.go:39 et :47),
// écrites avant cette tranche et déjà au service du magasin des baux.

func TestLesNeufEtatsDuContratOntChacunSonPanier(t *testing.T) {
	attendus := map[string]string{
		jobAccepte:  panierEnAttente,
		jobEnFile:   panierEnAttente,
		jobReserve:  panierEnAttente,
		jobEnCours:  panierEnCours,
		jobFinalise: panierEnCours,
		jobReussi:   panierTermines,
		jobEchoue:   panierEchoues,
		jobAnnule:   panierTermines,
		jobPerdu:    panierTermines,
	}
	if len(attendus) != 9 {
		t.Fatalf("la table des états du contrat porte %d lignes, attendu 9", len(attendus))
	}
	var relues []string
	for etat, panier := range attendus {
		if vu := panierDuJob(etat); vu != panier {
			t.Errorf("état %q : panier %q, attendu %q", etat, vu, panier)
		}
		relues = append(relues, etat)
	}
	sort.Strings(relues)

	etatsDuContrat := append([]string(nil), etatsAutorisesDuJob...)
	sort.Strings(etatsDuContrat)
	if len(etatsDuContrat) != len(attendus) {
		t.Fatalf("le contrat autorise %d états, ma table en nomme %d : un état a été oublié",
			len(etatsDuContrat), len(attendus))
	}
	for i, e := range etatsDuContrat {
		if _, nomme := attendus[e]; !nomme {
			t.Errorf("l'état %q du contrat n'a pas de ligne dans ma table", e)
		}
		if relues[i] != e {
			t.Errorf("mes états triés divergent du contrat à la position %d : %q contre %q",
				i, relues[i], e)
		}
	}

	if vu := panierDuJob("un-etat-demain"); vu != panierAutres {
		t.Errorf("un état inconnu tombe dans %q, attendu %q : il ne doit jamais être jeté",
			vu, panierAutres)
	}
	if vu := panierDuJob(""); vu != panierAutres {
		t.Errorf("un état vide tombe dans %q, attendu %q", vu, panierAutres)
	}
}

func jobAvecEtat(t *testing.T, etat string) string {
	t.Helper()
	j := jobNeuf("tester", "demande-panier", "idem-"+etat)
	j.JobID = identifiantDuJob("job")
	j.Etat = etat
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire un job %q : %s", etat, e.Code)
	}
	return j.JobID
}

// paniersDeLaCarte : les paniers relus de la carte du registre, passés par JSON
// comme la vue les reçoit. Les compteurs ressortent donc en float64, jamais en
// int : c'est le JSON qui fixe les types, pas le Go qui les écrit.
func paniersDeLaCarte(t *testing.T, mere map[string]any) (map[string]int, int, bool) {
	t.Helper()
	brut, e := json.Marshal(mere[cleTachesDuMagasin])
	if e != nil {
		t.Fatalf("relire %q de la carte : %v", cleTachesDuMagasin, e)
	}
	var taches map[string]any
	if e := json.Unmarshal(brut, &taches); e != nil {
		t.Fatalf("%q de la carte ne se lit pas comme un objet : %v", cleTachesDuMagasin, e)
	}
	brut, e = json.Marshal(taches[clePaniers])
	if e != nil {
		t.Fatalf("relire %q : %v", clePaniers, e)
	}
	var lus map[string]any
	if e := json.Unmarshal(brut, &lus); e != nil {
		t.Fatalf("%q ne se lit pas comme un objet : %v", clePaniers, e)
	}
	comptes := map[string]int{}
	for cle, valeur := range lus {
		nombre, ok := valeur.(float64)
		if !ok {
			t.Fatalf("le panier %q rend %T, attendu un nombre : la vue ne saurait l'afficher",
				cle, valeur)
		}
		comptes[cle] = int(nombre)
	}
	total, ok := taches["total"].(float64)
	return comptes, int(total), ok
}

func TestLaCarteDuHubRendLesCinqPaniersEtLesCompte(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	poses := map[string]int{
		jobEnFile:   2,
		jobReserve:  1,
		jobEnCours:  1,
		jobFinalise: 1,
		jobReussi:   1,
		jobEchoue:   2,
		jobAnnule:   1,
		jobPerdu:    1,
	}
	var totalPose int
	for etat, nombre := range poses {
		for i := 0; i < nombre; i++ {
			jobAvecEtat(t, etat)
		}
		totalPose += nombre
	}

	carte := carteDuRegistre(t)
	mere := carteMere(carte)
	if mere == nil {
		t.Fatalf("la carte ne rend pas son agrégat %q", cleMateriel)
	}
	taches, presente := mere[cleTachesDuMagasin]
	if !presente {
		t.Fatalf("l'agrégat ne rend pas %q", cleTachesDuMagasin)
	}
	if _, sans := taches.(map[string]any)[clePaniers]; !sans {
		t.Fatalf("l'agrégat ne rend pas %q sous %q : la page de supervision n'aurait rien à afficher",
			clePaniers, cleTachesDuMagasin)
	}

	comptes, total, totalLu := paniersDeLaCarte(t, mere)
	if !totalLu {
		t.Fatalf("%q ne rend pas son total comme un nombre", cleTachesDuMagasin)
	}
	if total != totalPose {
		t.Errorf("total des tâches du magasin = %d, attendu %d", total, totalPose)
	}

	attendus := map[string]int{
		panierEnAttente: poses[jobEnFile] + poses[jobReserve],
		panierEnCours:   poses[jobEnCours] + poses[jobFinalise],
		panierTermines:  poses[jobReussi] + poses[jobAnnule] + poses[jobPerdu],
		panierEchoues:   poses[jobEchoue],
		panierAutres:    0,
	}
	if len(comptes) != len(attendus) {
		t.Errorf("la carte rend %d paniers, attendu %d : %v", len(comptes), len(attendus), comptes)
	}
	var somme int
	for cle, attendu := range attendus {
		vu, nomme := comptes[cle]
		if !nomme {
			t.Errorf("le panier %q est absent de la carte : un panier affiché à zéro dit autre chose qu'un panier manquant", cle)
			continue
		}
		if vu != attendu {
			t.Errorf("panier %q = %d, attendu %d", cle, vu, attendu)
		}
		somme += vu
	}
	if somme != totalPose {
		t.Errorf("la somme des cinq paniers = %d pour %d jobs : un état est jeté par le tri", somme, totalPose)
	}
}

// TestLeBailDuNoeudEtLesPaniersDuHubDisentPareil : la carte d'un nœud range déjà
// ses baux par état du job. Les paniers du magasin et ce tri ne doivent pas se
// contredire sur le même job.
func TestLeBailDuNoeudEtLesPaniersDuHubDisentPareil(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, jobID := carteAvecNoeudBattu(t, "poste-des-paniers", []*int{intPtr(6000)})
	ligne := ligneDe(t, carte, "poste-des-paniers")
	mat, ok := ligne[cleMateriel].(map[string]any)
	if !ok {
		t.Fatalf("la ligne du nœud ne rend pas %q comme un objet", cleMateriel)
	}
	baux, ok := mat[cleBaux].([]any)
	if !ok || len(baux) == 0 {
		t.Fatalf("le nœud ne rend pas de bail : rien à apparier (%T)", mat[cleBaux])
	}
	bail, ok := baux[0].(map[string]any)
	if !ok {
		t.Fatalf("le bail du nœud se lit %T", baux[0])
	}
	if vu, _ := bail["job_id"].(string); vu != jobID {
		t.Fatalf("le bail du nœud porte le job %q, attendu %q", vu, jobID)
	}
	etatDuBail, _ := bail["etat_job"].(string)
	if etatDuBail != jobReserve {
		t.Fatalf("le job du bail est %q, attendu %q : le geste d'allocation a changé d'effet", etatDuBail, jobReserve)
	}

	comptes, total, _ := paniersDeLaCarte(t, carteMere(carte))
	if total < 1 {
		t.Fatalf("le magasin rend %d tâches, attendu au moins 1", total)
	}
	if comptes[panierEnAttente] < 1 {
		t.Errorf("le job réservé du bail ne compte pas en %q : %v — la carte d'un nœud et celle du hub se contredisent",
			panierEnAttente, comptes)
	}
}

// TestLaGardeDeLaVueNeJettePasLesSeulesTaches : la ligne des tâches se pose sous
// le matériel, mais un poste sans GPU, sans CPU nommé et sans modèle annoncé n'en
// est pas privé — le cahier veut les jobs en cours et en attente, pas les cartes.
// La ligne « aucun matériel » doit donc rester le dernier recours de CES
// absences-là, pas trois. Filet sur la source : le dépôt juge la couture JS ainsi.
//
// ⚠ LA FORME DE LA GARDE S'EST ALLONGEE le 14/12 (la rubrique ⑩ « workers actifs »
// a ajouté son terme) : ma regex du 12/12 épélait « !taches) », parenthèse
// fermée, et rendait ce filet ROUGE sur une garde qui rangeait mieux les jobs
// qu'avant. C'est le trou des listes fermées du 7/12 et du 12/12, payé par moi
// cette fois. La regex exige toujours les QUATRE termes qu'elle nomme, dans
// l'ordre, et admet qu'un terme de plus les suive : retirer « !taches » la fait
// toujours rougir, allonger la liste non.
func TestLaGardeDeLaVueNeJettePasLesSeulesTaches(t *testing.T) {
	vue := sourceJs(t, "13c-cluster.js")
	if !regexp.MustCompile(`if\s*\(\s*!m\.cartes_total\s*&&\s*!m\.cpu_nommes\s*&&\s*!m\.modeles_total\s*&&\s*!taches\b[^)]*\)`).MatchString(vue) {
		t.Errorf("la garde de %q ne range plus les seules tâches du magasin parmi ce qui s'affiche : un poste sans GPU verrait « aucun matériel » alors qu'il a des jobs", "13c-cluster.js")
	}
	if !regexp.MustCompile(`const taches = \(m\.taches_du_magasin && m\.taches_du_magasin\.total\)`).MatchString(vue) {
		t.Errorf("la vue ne compte plus ses tâches avant sa garde de sortie")
	}
}

// TestLaVueLitLesPaniersQueLaCarteRend : l'appariement JS ↔ Go, dans la forme du
// filet du dépôt (cluster_vue_materielle_test.go:406). La vue ne peut nommer
// m.<clé> que si l'agrégat rend cette clé.
func TestLaVueLitLesPaniersQueLaCarteRend(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "poste-apparie", []*int{intPtr(6000)})
	mere := carteMere(carte)
	if mere == nil {
		t.Fatalf("la carte ne rend pas son agrégat %q", cleMateriel)
	}

	vue := sourceJs(t, "13c-cluster.js")
	if !regexp.MustCompile(`\bm\.taches_du_magasin\b`).MatchString(vue) {
		t.Errorf("la vue ne lit plus m.%q", cleTachesDuMagasin)
	}
	if !regexp.MustCompile(`taches_du_magasin\.paniers`).MatchString(vue) {
		t.Errorf("la vue ne lit pas m.%q.%q : les cinq rubriques du cahier ne sortiraient pas à l'écran",
			cleTachesDuMagasin, clePaniers)
	}

	taches, presente := mere[cleTachesDuMagasin].(map[string]any)
	if !presente {
		t.Fatalf("l'agrégat ne rend pas %q", cleTachesDuMagasin)
	}
	paniers, presente := taches[clePaniers].(map[string]any)
	if !presente {
		t.Fatalf("l'agrégat ne rend pas %q sous %q, que la vue nomme", clePaniers, cleTachesDuMagasin)
	}
	for _, cle := range []string{panierEnAttente, panierEnCours, panierTermines, panierEchoues, panierAutres} {
		if _, nomme := paniers[cle]; !nomme {
			t.Errorf("le panier %q n'est pas rendu : la vue l'afficherait vide", cle)
		}
	}
}
