package aidros

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func testHomeBattement(t *testing.T) {
	t.Helper()
	t.Setenv("AJEAN_HOME", t.TempDir())
}

func TestLaVeilleBatSansRegistreNiHub(t *testing.T) {
	now := time.Now().UTC()
	d := decideBattement(now, false, false, battementAgent{}, time.Time{}, time.Time{}, false)
	if d.Jouer {
		t.Errorf("la veille a battu alors qu'elle n'a personne à qui écrire : %+v", d)
	}
	if d.Voie != voieBattementAucune {
		t.Errorf("voie = %q, attendu %q", d.Voie, voieBattementAucune)
	}
	if !strings.Contains(d.Avis, "seule") {
		t.Errorf("l'avis ne dit pas que la machine fonctionne seule : %q", d.Avis)
	}
}

func TestLaVeilleBatChezElleQuandElleTientLeRegistre(t *testing.T) {
	now := time.Now().UTC()
	d := decideBattement(now, true, false, battementAgent{Secondes: dureeHeartbeatSecondes}, time.Time{}, time.Time{}, false)
	if !d.Jouer {
		t.Fatalf("le Hub n'a pas battu chez lui : %+v", d)
	}
	if d.Voie != voieBattementLocale {
		t.Errorf("voie = %q, attendu %q : un Hub qui tient le registre s'inscrit chez lui, sans HTTP", d.Voie, voieBattementLocale)
	}
}

func TestLaVeilleBatChezLeHubQuandElleNaPasDeRegistre(t *testing.T) {
	now := time.Now().UTC()
	d := decideBattement(now, false, true, battementAgent{Secondes: dureeHeartbeatSecondes}, time.Time{}, time.Time{}, false)
	if !d.Jouer {
		t.Fatalf("l'Agent n'a pas battu : %+v", d)
	}
	if d.Voie != voieBattementDistante {
		t.Errorf("voie = %q, attendu %q", d.Voie, voieBattementDistante)
	}
}

func TestLaVeilleRespecteLintervalleLu(t *testing.T) {
	now := time.Now().UTC()
	ilYaDeuxSecondes := now.Add(-2 * time.Second)
	d := decideBattement(now, true, false, battementAgent{Secondes: dureeHeartbeatSecondes}, ilYaDeuxSecondes, time.Time{}, false)
	if d.Jouer {
		t.Errorf("la veille a battu deux secondes après le dernier battement, l'intervalle lu est de %d s", dureeHeartbeatSecondes)
	}
	if d.Dormir <= 0 || d.Dormir > time.Duration(dureeHeartbeatSecondes)*time.Second {
		t.Errorf("dormir = %v, attendu un reste d'intervalle entre 0 et %d s", d.Dormir, dureeHeartbeatSecondes)
	}
}

func TestLaVeilleBatQuandLintervalleEstDepasse(t *testing.T) {
	now := time.Now().UTC()
	ilYADeuxMinutes := now.Add(-2 * time.Minute)
	d := decideBattement(now, true, false, battementAgent{Secondes: dureeHeartbeatSecondes}, ilYADeuxMinutes, time.Time{}, false)
	if !d.Jouer {
		t.Errorf("la veille n'a pas battu deux minutes après le dernier battement : %+v", d)
	}
}

func TestLaVeilleGardeLeSilenceApresUnEchec(t *testing.T) {
	now := time.Now().UTC()
	ilYADeuxSecondes := now.Add(-2 * time.Second)
	d := decideBattement(now, false, true, battementAgent{Secondes: dureeHeartbeatSecondes}, time.Time{}, ilYADeuxSecondes, false)
	if d.Jouer {
		t.Errorf("la veille a martelé un Hub éteint deux secondes après l'échec : %+v", d)
	}
	if !strings.Contains(d.Avis, "marteler") {
		t.Errorf("l'avis ne dit pas pourquoi le silence : %q", d.Avis)
	}
}

func TestLaVeilleNeBatJamaisDeuxFoisEnParallele(t *testing.T) {
	now := time.Now().UTC()
	d := decideBattement(now, true, false, battementAgent{Secondes: dureeHeartbeatSecondes}, time.Time{}, time.Time{}, true)
	if d.Jouer {
		t.Errorf("deux battements en parallèle battraient deux fois plus vite que l'intervalle : %+v", d)
	}
	if d.Voie != voieBattementAucune {
		t.Errorf("voie = %q, attendu %q", d.Voie, voieBattementAucune)
	}
}

func TestUnBattementSansSecondesTombeSurLaValeurDuDepot(t *testing.T) {
	now := time.Now().UTC()
	d := decideBattement(now, true, false, battementAgent{Secondes: 0}, time.Time{}, time.Time{}, false)
	if !d.Jouer {
		t.Fatalf("un battement sans durée a bloqué la veille : %+v", d)
	}
	if d.Dormir != time.Duration(dureeHeartbeatSecondes)*time.Second {
		t.Errorf("dormir = %v, attendu l'intervalle du dépôt %d s", d.Dormir, dureeHeartbeatSecondes)
	}
}

func TestLeReveilDeLaVeilleADesBornes(t *testing.T) {
	if got := dormirDeLaVeille(decisionBattement{}); got != battementVeillePas {
		t.Errorf("décision sans durée : dormir = %v, attendu le pas %v", got, battementVeillePas)
	}
	if got := dormirDeLaVeille(decisionBattement{Dormir: 10 * time.Minute}); got != battementVeillePas {
		t.Errorf("dormir = %v : la veille ne doit jamais dormir plus que son pas, sinon l'intervalle lu est menti", got)
	}
	if got := dormirDeLaVeille(decisionBattement{Dormir: time.Millisecond}); got != battementReveilPlancher {
		t.Errorf("dormir = %v, attendu le plancher %v : une veille sans destinataire ne doit pas tourner à vide", got, battementReveilPlancher)
	}
	if got := dormirDeLaVeille(decisionBattement{Dormir: 3 * time.Second}); got != 3*time.Second {
		t.Errorf("dormir = %v, attendu le reste d'intervalle 3s", got)
	}
}

func TestBattreLeNoeudRefuseSansDestinataire(t *testing.T) {
	testHomeBattement(t)
	voie, rendu, e := battreLeNoeud(false, false)
	if e == nil {
		t.Fatalf("aucune erreur rendue alors que ni registre ni Hub : %v", rendu)
	}
	if e.Code != "battement_sans_destinataire" {
		t.Errorf("code = %q, attendu battement_sans_destinataire", e.Code)
	}
	if !e.Remediable {
		t.Error("l'erreur doit être remédiable : allumer le registre ou indiquer un Hub se fait depuis la carte")
	}
	if voie != voieBattementAucune {
		t.Errorf("voie = %q, attendu %q", voie, voieBattementAucune)
	}
}

func TestLeBattementLocalInscritLaMachineChezElle(t *testing.T) {
	testHomeBattement(t)
	if e := activeRegistre(true); e != nil {
		t.Fatalf("allumer le registre : %v", e)
	}
	n, err := noeudDuJour()
	if err != nil {
		t.Fatalf("lire l'identité de cette machine : %v", err)
	}
	if _, e := enregistreNoeudDuRegistre(n); e != nil {
		t.Fatalf("inscrire ce nœud chez lui : %v", e)
	}
	voie, rendu, e := battreLeNoeud(true, false)
	if e != nil {
		t.Fatalf("le Hub n'a pas pu battre chez lui : %v", e)
	}
	if voie != voieBattementLocale {
		t.Errorf("voie = %q, attendu %q", voie, voieBattementLocale)
	}
	if rendu["node_id"] != n.NodeID {
		t.Errorf("le battement a écrit node_id = %v, attendu %v", rendu["node_id"], n.NodeID)
	}
	if rendu["vie"] != vieRegistreVivant {
		t.Errorf("vie = %v, attendu %q : c'est exactement l'état que Julien voyait faux", rendu["vie"], vieRegistreVivant)
	}
	relu, trouve := relitNoeudDuRegistre(n.NodeID)
	if !trouve {
		t.Fatalf("le nœud battu est introuvable dans le registre après le battement")
	}
	if relu.DerniereVue == "" {
		t.Error("derniere_vue vide : sans elle, le juge de fraîcheur rendra « sans vie » à 60 secondes")
	}
}

func TestLePremierBattementLocalInscritSansQuonLuiDemande(t *testing.T) {
	testHomeBattement(t)
	if e := activeRegistre(true); e != nil {
		t.Fatalf("allumer le registre : %v", e)
	}
	n, err := noeudDuJour()
	if err != nil {
		t.Fatalf("lire l'identité : %v", err)
	}
	if _, trouve := relitNoeudDuRegistre(n.NodeID); trouve {
		t.Fatalf("ce nœud est déjà au registre avant le battement : le filet ne teste plus l'inscription de lui-même")
	}
	voie, rendu, e := battreLeNoeud(true, false)
	if e != nil {
		t.Fatalf("le premier battement a échoué : %v — c'est le trou trouvé en direct : voie locale, 0 envoyé, 2 manqué, « %s »", e, e.Code)
	}
	if voie != voieBattementLocale {
		t.Errorf("voie = %q, attendu %q", voie, voieBattementLocale)
	}
	if rendu["vie"] != vieRegistreVivant {
		t.Errorf("vie = %v, attendu %q après le premier battement", rendu["vie"], vieRegistreVivant)
	}
	if _, trouve := relitNoeudDuRegistre(n.NodeID); !trouve {
		t.Error("le registre ne connaît toujours pas ce nœud : le battement a battu dans le vide")
	}
}

func TestLeSecondBattementLocalNeReinscritPas(t *testing.T) {
	testHomeBattement(t)
	if e := activeRegistre(true); e != nil {
		t.Fatalf("allumer le registre : %v", e)
	}
	n, err := noeudDuJour()
	if err != nil {
		t.Fatalf("lire l'identité : %v", err)
	}
	if _, _, e := battreLeNoeud(true, false); e != nil {
		t.Fatalf("le premier battement : %v", e)
	}
	inscrit, trouve := relitNoeudDuRegistre(n.NodeID)
	if !trouve {
		t.Fatalf("le premier battement n'a pas inscrit le nœud")
	}
	if inscrit.PremiereVue == "" {
		t.Fatalf("premiere_vue vide après l'inscription : le second battement doit la préserver")
	}
	if _, _, e := battreLeNoeud(true, false); e != nil {
		t.Fatalf("le second battement : %v", e)
	}
	relu, _ := relitNoeudDuRegistre(n.NodeID)
	if relu.PremiereVue != inscrit.PremiereVue {
		t.Errorf("premiere_vue = %q, attendu %q : un battement ne doit pas rajeunir la première inscription", relu.PremiereVue, inscrit.PremiereVue)
	}
	if relu.DerniereVue == "" {
		t.Error("derniere_vue effacée par le second battement")
	}
}

func TestLaVeilleDunTourInscritPuisNeRebatPas(t *testing.T) {
	testHomeBattement(t)
	if e := activeRegistre(true); e != nil {
		t.Fatalf("allumer le registre : %v", e)
	}
	n, err := noeudDuJour()
	if err != nil {
		t.Fatalf("lire l'identité : %v", err)
	}
	if _, e := enregistreNoeudDuRegistre(n); e != nil {
		t.Fatalf("inscrire ce nœud : %v", e)
	}

	reposeLaVeille()
	t.Cleanup(reposeLaVeille)

	avis, dormir := veilleDuBattementUneFois()
	if avis != "" {
		t.Errorf("le premier tour a rendu un avis d'échec : %q", avis)
	}
	if dormir <= 0 || dormir > battementVeillePas {
		t.Errorf("dormir = %v, attendu entre 0 et le pas %v", dormir, battementVeillePas)
	}
	envoyes := compteDeLaVeille(func() int { return veilleBattement.battementsEnvoyes })
	if envoyes != 1 {
		t.Errorf("battements_envoyes = %d, attendu 1", envoyes)
	}

	avis, dormir = veilleDuBattementUneFois()
	if strings.Contains(avis, "hub_non_indique") || strings.Contains(avis, "battement_sans_destinataire") {
		t.Errorf("le second tour a échoué alors que le registre est allumé : %q", avis)
	}
	if dormir <= 0 || dormir > battementVeillePas {
		t.Errorf("le second tour rend dormir = %v, attendu entre 0 et le pas %v", dormir, battementVeillePas)
	}
	envoyes = compteDeLaVeille(func() int { return veilleBattement.battementsEnvoyes })
	manques := compteDeLaVeille(func() int { return veilleBattement.battementsManques })
	if envoyes != 1 {
		t.Errorf("battements_envoyes = %d après le second tour, attendu 1 : la veille a battu deux fois dans l'intervalle", envoyes)
	}
	if manques != 0 {
		t.Errorf("battements_manques = %d, attendu 0", manques)
	}
}

func compteDeLaVeille(lire func() int) int {
	veilleBattement.verrou.Lock()
	defer veilleBattement.verrou.Unlock()
	return lire()
}

func reposeLaVeille() {
	v := veilleBattement
	neuve := nouvelEtatVeilleDuBattement()
	v.verrou.Lock()
	defer v.verrou.Unlock()
	v.enCours, v.dernier, v.dernierEchec, v.avis = false, time.Time{}, time.Time{}, ""
	v.voie = neuve.voie
	v.battementsEnvoyes, v.battementsManques = 0, 0
}

func TestLaVeilleAuReposANomPourSaVoie(t *testing.T) {
	neuve := nouvelEtatVeilleDuBattement()
	if neuve.voie != voieBattementAucune {
		t.Errorf("voie au repos = %q, attendu %q : la carte rendrait une voie vide, que le JS ne peut pas nommer", neuve.voie, voieBattementAucune)
	}
	if !neuve.dernier.IsZero() {
		t.Error("l'horloge neuve prétend avoir déjà battu")
	}
}

func TestLaCarteDeLaVeilleSeMarshallEtNommeSesChamps(t *testing.T) {
	reposeLaVeille()
	carte := carteVeilleDuBattement()
	brut, err := json.Marshal(carte)
	if err != nil {
		t.Fatalf("la carte de la veille ne se marshall pas : %v", err)
	}
	for _, cle := range []string{"veille_en_marche", "voie", "dernier_battement", "dernier_avis", "battements_envoyes", "battements_manques", "pas_de_la_veille"} {
		if _, present := carte[cle]; !present {
			t.Errorf("la carte ne rend pas %q : la carte du Réseau l'affiche sans pouvoir la relire", cle)
		}
	}
	if carte["voie"] == nil {
		t.Error("voie = nil : encoding/json en ferait null, et le JS lirait une voie fantôme")
	}
	if carte["voie"] != voieBattementAucune {
		t.Errorf("voie = %v, attendu %q au repos", carte["voie"], voieBattementAucune)
	}
	if carte["dernier_battement"] != "" {
		t.Errorf("dernier_battement = %v au repos, attendu une chaîne vide : formatée telle quelle, une horloge jamais partie afficherait « 01/01/0001 »", carte["dernier_battement"])
	}
	if _, estBooleen := carte["veille_en_marche"].(bool); !estBooleen {
		t.Errorf("veille_en_marche = %v, attendu un booléen : son vrai ou faux dépend de l'état du processus, son TYPE ne dépend de rien", carte["veille_en_marche"])
	}
	if !strings.Contains(string(brut), `"voie":"aucune"`) {
		t.Errorf("la voie n'est pas rendue en minuscules dans le JSON : %s", string(brut))
	}
}

func TestLaVeilleEstBrancheeAuLancement(t *testing.T) {
	// Le 16/12, l'appel a déménagé : les trois voies qui tiennent une interface
	// (l'app du double-clic, « aidros web », le profil portable) passent toutes
	// par armerLesVeillesDuCluster, définie ici. Ce filet juge toujours la même
	// chose — la boucle est appelée UNE fois, sync.Once n'est pas contourné.
	// Que les trois voies appellent bien cette enveloppe, c'est
	// TestLesVeillesDuClusterAremeesAuxTroisVoies qui l'épelle.
	brut, err := os.ReadFile("cluster_battement.go")
	if err != nil {
		t.Fatalf("relire cluster_battement.go : %v", err)
	}
	appels := 0
	for _, ligne := range strings.Split(string(brut), "\n") {
		if appeleeHorsCommentaire(ligne, "demarrerVeilleDuBattement()") {
			appels++
		}
	}
	if appels != 1 {
		t.Errorf("l'horloge est appelée %d fois hors commentaires, attendu 1 : à zéro, tout cluster_battement.go est du code mort (staticcheck U1000 le dirait); à deux, sync.Once est contourné et le branchement est un doute", appels)
	}
}

func appeleeHorsCommentaire(ligne, appel string) bool {
	nu := strings.TrimSpace(strings.ReplaceAll(ligne, "\r", ""))
	if strings.HasPrefix(nu, "//") || strings.HasPrefix(nu, "/*") || strings.HasPrefix(nu, "*") {
		return false
	}
	if i := strings.Index(nu, "//"); i >= 0 {
		nu = strings.TrimSpace(nu[:i])
	}
	return nu == appel || strings.HasSuffix(nu, " "+appel)
}

func TestLaCarteDeLaVeilleArriveALAgent(t *testing.T) {
	testHomeBattement(t)
	etat := etatDeLAgent()
	carte, present := etat["veille"]
	if !present {
		t.Fatalf("l'état de l'Agent ne rend pas « veille » : la carte du Réseau ne pourra pas dire si l'horloge tourne")
	}
	if _, estCarte := carte.(map[string]any); !estCarte {
		t.Errorf("veille = %T, attendu une carte : le JS lit d.veille.voie", carte)
	}
}

func TestLeBattementAPourBornesLesValeursDuDepot(t *testing.T) {
	if dureeHeartbeatSecondes != 15 {
		t.Errorf("dureeHeartbeatSecondes = %d, attendu 15 : c'est l'intervalle que la carte affiche comme battement", dureeHeartbeatSecondes)
	}
	if mortsApresBattementsManques != 4 {
		t.Errorf("mortsApresBattementsManques = %d, attendu 4", mortsApresBattementsManques)
	}
	if battementVeillePas > time.Duration(dureeHeartbeatSecondes)*time.Second {
		t.Errorf("le pas de la veille (%v) dépasse l'intervalle lu (%d s) : la veille raterait son propre battement", battementVeillePas, dureeHeartbeatSecondes)
	}
	if battementSilenceApresEchec < time.Duration(dureeHeartbeatSecondes)*time.Second {
		t.Errorf("le silence après échec (%v) est plus court qu'un battement : la veille martellerait", battementSilenceApresEchec)
	}
	for _, voie := range []string{voieBattementAucune, voieBattementLocale, voieBattementDistante} {
		if voie == "" {
			t.Error("une voie de battement est vide")
		}
	}
}
