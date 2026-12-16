package aidros

import (
	"slices"
	"sync"
	"time"
)

const (
	battementVeillePas = 5 * time.Second

	battementSilenceApresEchec = 60 * time.Second

	battementReveilPlancher = time.Second

	voieBattementAucune   = "aucune"
	voieBattementLocale   = "locale"
	voieBattementDistante = "distante"
)

type decisionBattement struct {
	Jouer  bool
	Voie   string
	Avis   string
	Dormir time.Duration
}

func decideBattement(now time.Time, registreAllume, hubEtabli bool, b battementAgent, dernierBattement, dernierEchec time.Time, enCours bool) decisionBattement {
	if enCours {
		return decisionBattement{Voie: voieBattementAucune, Dormir: battementVeillePas, Avis: "un battement est déjà en cours"}
	}
	if !registreAllume && !hubEtabli {
		return decisionBattement{Voie: voieBattementAucune, Dormir: battementVeillePas, Avis: "ni registre allumé ni Hub indiqué : cette machine fonctionne seule, comme avant le cluster"}
	}
	intervalle := time.Duration(b.Secondes) * time.Second
	if b.Secondes <= 0 {
		intervalle = time.Duration(dureeHeartbeatSecondes) * time.Second
	}
	if !dernierEchec.IsZero() && now.Sub(dernierEchec) < battementSilenceApresEchec {
		return decisionBattement{Voie: voieBattementAucune, Dormir: battementSilenceApresEchec - now.Sub(dernierEchec), Avis: "silence après un échec, pour ne pas marteler un Hub éteint"}
	}
	if !dernierBattement.IsZero() && now.Sub(dernierBattement) < intervalle {
		return decisionBattement{Voie: voieBattementAucune, Dormir: intervalle - now.Sub(dernierBattement)}
	}
	if registreAllume {
		return decisionBattement{Jouer: true, Voie: voieBattementLocale, Dormir: intervalle}
	}
	return decisionBattement{Jouer: true, Voie: voieBattementDistante, Dormir: intervalle}
}

func dormirDeLaVeille(d decisionBattement) time.Duration {
	if d.Dormir <= 0 {
		return battementVeillePas
	}
	if d.Dormir > battementVeillePas {
		return battementVeillePas
	}
	if d.Dormir < battementReveilPlancher {
		return battementReveilPlancher
	}
	return d.Dormir
}

func battementLocalDuNoeud() (map[string]any, *ClusterErreur) {
	n, err := noeudDuJour()
	if err != nil {
		return nil, &ClusterErreur{Code: "identite_illisible", Message: "l'identité de cette machine n'a pas pu être lue", Recu: err.Error(), Champ: "node_id", Remediable: true}
	}
	if _, trouve := relitNoeudDuRegistre(n.NodeID); !trouve {
		if _, e := enregistreNoeudDuRegistre(n); e != nil {
			return nil, e
		}
	}
	battu, e := battementNoeud(n.NodeID)
	if e != nil {
		return nil, e
	}
	if battu.Version != Version {
		battu.Version = Version
	}
	// Le registre ne ressaisit que sa PROPRE ligne, jamais celle d'un nœud
	// distant : le battement que le Hub reçoit (NodeHeartbeat, contracts.go) ne
	// porte aucun de ces champs, et les inventiver écraserait ce que le poste
	// distant a déclaré à son inscription. TestLeBattementRecuParLeHubNeChangePasLaVersion
	// tient cette porte.
	//
	// Ces trois-là se relisent CHEZ NOUS, à l'heure du battement, par les mêmes
	// voies que l'inscription : systemeDuNoeud() et portInterfaceDeclare()
	// (cluster_agent.go:49 et :53), rolesDeTravailDuNoeud() (:186). Un poste qui
	// change de binaire, d'interface ou de capacité voyait donc sa ligne rester
	// figée au jour de son appairage — mesuré le 15/12 sur le poste de Julien :
	// port_interface 18293 alors que le poste écoute 18090, et roles, système et
	// version gelés. Le Hub place aussi sur ces champs : un poste qui a perdu son
	// GPU se voyait encore prêter du travail de GPU.
	if battu.Systeme != systemeDuNoeud() {
		battu.Systeme = systemeDuNoeud()
	}
	if battu.PortInterface != portInterfaceDeclare() {
		battu.PortInterface = portInterfaceDeclare()
	}
	if !slices.Equal(battu.Roles, rolesDeTravailDuNoeud()) {
		battu.Roles = rolesDeTravailDuNoeud()
	}
	// La ligne s'écrit, sans garde « seulement si ça change » : battementNoeud
	// (cluster_registre.go:133-136) vient déjà de la réécrire pour dater
	// DerniereVue, à chaque battement. Une garde de plus ne sauvait aucune
	// écriture et n'était gardée par aucun filet — la casse B07 du banc du 15/12
	// la laissait muette.
	if err := putJSON(bkNoeuds, cleNoeud+":"+battu.NodeID, battu); err != nil {
		return nil, &ClusterErreur{Code: "registre_illisible", Message: "l'identité de ce poste n'a pas pu être rappelée au registre", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "version", Remediable: true}
	}
	if riche, e := battementDuNoeud(n.NodeID); e == nil {
		consigneBattementDuNoeud(riche)
	}
	return map[string]any{"node_id": battu.NodeID, "derniere_vue": battu.DerniereVue, "vie": vieDuNoeud(battu)}, nil
}

func battreLeNoeud(registreAllume, hubEtabli bool) (string, map[string]any, *ClusterErreur) {
	if registreAllume {
		rendu, e := battementLocalDuNoeud()
		return voieBattementLocale, rendu, e
	}
	if hubEtabli {
		rendu, e := envoieBattementDuNoeud()
		return voieBattementDistante, rendu, e
	}
	return voieBattementAucune, nil, &ClusterErreur{Code: "battement_sans_destinataire", Message: "personne à qui battre : ni registre allumé ni Hub indiqué", Recu: "(vide)", Attendu: "le registre allumé, ou l'adresse d'un Hub", Champ: "(voie)", Remediable: true}
}

type etatVeilleDuBattement struct {
	verrou            sync.Mutex
	enCours           bool
	dernier           time.Time
	dernierEchec      time.Time
	avis              string
	voie              string
	battementsEnvoyes int
	battementsManques int
}

func nouvelEtatVeilleDuBattement() *etatVeilleDuBattement {
	return &etatVeilleDuBattement{voie: voieBattementAucune}
}

var veilleBattement = nouvelEtatVeilleDuBattement()

func veilleDuBattementUneFois() (string, time.Duration) {
	v := veilleBattement
	v.verrou.Lock()
	enCours, dernier, dernierEchec := v.enCours, v.dernier, v.dernierEchec
	v.verrou.Unlock()

	registreAllume := !registreEteint()
	_, erreurHub := urlDuHubEtablie()
	b, e := battementDuJour()
	if e != nil {
		avis := e.Code + " : " + e.Message
		v.marque(voieBattementAucune, avis)
		return avis, dormirDeLaVeille(decisionBattement{})
	}
	d := decideBattement(time.Now(), registreAllume, erreurHub == nil, b, dernier, dernierEchec, enCours)
	if !d.Jouer {
		v.marque(d.Voie, d.Avis)
		return d.Avis, dormirDeLaVeille(d)
	}

	v.verrou.Lock()
	v.enCours = true
	v.verrou.Unlock()

	voie, _, erreur := battreLeNoeud(registreAllume, erreurHub == nil)

	v.verrou.Lock()
	v.enCours = false
	v.voie = voie
	if erreur != nil {
		v.dernierEchec = time.Now().UTC()
		v.battementsManques++
		v.avis = erreur.Code + " : " + erreur.Message
	} else {
		v.dernier = time.Now().UTC()
		v.battementsEnvoyes++
		v.avis = ""
	}
	avis := v.avis
	v.verrou.Unlock()
	return avis, dormirDeLaVeille(d)
}

func (v *etatVeilleDuBattement) marque(voie, avis string) {
	v.verrou.Lock()
	defer v.verrou.Unlock()
	if voie != "" {
		v.voie = voie
	}
	v.avis = avis
}

func veillerDuBattement(arret <-chan struct{}) {
	for {
		_, dormir := veilleDuBattementUneFois()
		select {
		case <-arret:
			return
		case <-time.After(dormir):
		}
	}
}

func carteVeilleDuBattement() map[string]any {
	v := veilleBattement
	v.verrou.Lock()
	defer v.verrou.Unlock()
	dernier := ""
	if !v.dernier.IsZero() {
		dernier = v.dernier.Format(time.RFC3339)
	}
	return map[string]any{
		"veille_en_marche":   veilleDemarree,
		"voie":               v.voie,
		"dernier_battement":  dernier,
		"dernier_avis":       v.avis,
		"battements_envoyes": v.battementsEnvoyes,
		"battements_manques": v.battementsManques,
		"pas_de_la_veille":   int(battementVeillePas.Seconds()),
		"plancher_de_reveil": int(battementReveilPlancher.Seconds()),
	}
}

var (
	veilleUneSeuleFois sync.Once
	veilleDemarree     bool
	veilleArret        = make(chan struct{})
)

func demarrerVeilleDuBattement() {
	veilleUneSeuleFois.Do(func() {
		veilleDemarree = true
		go veillerDuBattement(veilleArret)
	})
}

// armerLesVeillesDuCluster arme la boucle qui déclare le poste à l'heure et
// celle qui repasse la file de ses jobs. UNE SEULE fonction, appelée par les
// trois voies qui tiennent une interface (l'app du double-clic, « aidros web »,
// le profil portable) : tant que le battement ne s'armait que sur la voie
// portable, un poste bâti sur l'autre entrée ne disait rien de lui au Hub
// depuis son démarrage — sa dernière vue datait du jour où un autre build
// l'avait porté. Chacune des deux boucles est gardée : l'une et l'autre
// s'endorment sans rien écrire quand le registre est éteint et qu'aucun Hub
// n'est indiqué, et aucune ne dort jamais moins d'une seconde.
func armerLesVeillesDuCluster() {
	demarrerVeilleDuBattement()
	demarrerVeilleDuRepasseur()
}
