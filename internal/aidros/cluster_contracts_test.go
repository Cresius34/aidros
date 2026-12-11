package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContratsClusterSerialisesEnJsonAttendu(t *testing.T) {
	cas := []struct {
		nom      string
		objet    any
		cles     []string
		absentes []string
	}{
		{"ClusterNode", ClusterNode{SchemaVersion: schemaVersion, ProtocoleMajeur: protocoleMajeur, ProtocoleMineur: protocoleMineur, NodeID: "n1", NomAffiche: "Cresius", Role: roleAgent, EtatEnregistrement: enregistrementEnregistre, PremiereVue: "2026-12-05T08:00:00Z", DerniereVue: "2026-12-05T08:00:00Z"},
			[]string{"schema_version", "protocole_majeur", "protocole_mineur", "node_id", "nom_affiche", "role", "etat_enregistrement", "premiere_vue", "derniere_vue"},
			[]string{"hote", "port_interface", "systeme", "avis"}},
		{"ClusterWorker", ClusterWorker{SchemaVersion: schemaVersion, WorkerID: "w1", NodeID: "n1", Operation: "agent.lancer_operation", Etat: "arrete", Capacites: []string{"texte"}},
			[]string{"schema_version", "worker_id", "node_id", "operation", "etat", "capacites"},
			[]string{"moteur", "job_en_cours", "depuis"}},
		{"WorkerCapability", WorkerCapability{SchemaVersion: schemaVersion, CapabiliteID: "c1", NodeID: "n1", Type: "texte", Assurance: assuranceNonTeste, DeclareLe: "2026-12-05T08:00:00Z"},
			[]string{"schema_version", "capabilite_id", "node_id", "type", "assurance", "declare_le"},
			[]string{"moteur", "modele", "avis"}},
		{"GPUResource", GPUResource{SchemaVersion: schemaVersion, GpuID: "g1", NodeID: "n1", Fournisseur: "rocm-smi", Nom: "R9700", Architecture: "gfx1201", Assurance: assuranceAssure, VramTotaleMiB: 16384, VramUtiliseeMiB: 12000},
			[]string{"schema_version", "gpu_id", "node_id", "fournisseur", "nom", "architecture", "assurance", "vram_totale_mib", "vram_utilisee_mib"},
			[]string{"vram_libre_mib", "charge_pct", "temperature_c", "pilote", "avis"}},
		{"ResourceReservation", ResourceReservation{SchemaVersion: schemaVersion, ReservationID: "r1", NodeID: "n1", GpuID: "g1", Politique: "normal", VramReserveeMiB: 4096, RamReserveeMiB: 8192, AccordeeLe: "2026-12-05T08:00:00Z", ExpireLe: "2026-12-05T09:00:00Z"},
			[]string{"schema_version", "reservation_id", "node_id", "gpu_id", "politique", "vram_reservee_mib", "ram_reservee_mib", "accordee_le", "expire_le"},
			[]string{"job_id", "renouvelee_le"}},
		{"ModelDescriptor", ModelDescriptor{SchemaVersion: schemaVersion, ModeleID: "m1", Nom: "strata-swift", Voie: "gguf", CheminOuEmpreinte: "/x/y.gguf", TailleOctets: 123, ContexteMax: 262144, Assurance: assuranceAssure},
			[]string{"schema_version", "modele_id", "nom", "voie", "chemin_ou_empreinte", "taille_octets", "contexte_max", "assurance"},
			[]string{"empreinte_sha256", "moteur_requis", "millesime_moteur"}},
		{"ClusterJob", ClusterJob{SchemaVersion: schemaVersion, JobID: "j1", RequestID: "q1", IdempotencyKey: "k1", Priorite: 1, Etat: jobAccepte, TimeoutS: 600},
			[]string{"schema_version", "job_id", "request_id", "idempotency_key", "priorite", "etat", "timeout_s"},
			[]string{"requirements", "target", "input", "retry", "resultat", "erreur", "cree_le", "mis_a_jour_le", "artifact_ids"}},
		{"JobExecution", JobExecution{SchemaVersion: schemaVersion, ExecutionID: "e1", JobID: "j1", Tentative: 1, NodeID: "n1", ReservationID: "r1", Etat: jobEnCours, Debut: "2026-12-05T08:00:00Z"},
			[]string{"schema_version", "execution_id", "job_id", "tentative", "node_id", "reservation_id", "etat", "debut"},
			[]string{"fin", "progression_pct", "resultat", "erreur"}},
		{"JobEvent", JobEvent{SchemaVersion: schemaVersion, EventID: "ev1", JobID: "j1", Date: "2026-12-05T08:00:00Z", Type: "job.accepted", Emetteur: "hub"},
			[]string{"schema_version", "event_id", "job_id", "date", "type", "emetteur"},
			[]string{"execution_id", "progression_pct", "message", "donnees"}},
		{"ClusterArtifact", ClusterArtifact{SchemaVersion: schemaVersion, ArtifactID: "abc", TypeMime: "image/png", NodeID: "n1", Portee: porteeLocale, TailleOctets: 42, CreeLe: "2026-12-05T08:00:00Z"},
			[]string{"schema_version", "artifact_id", "type_mime", "node_id", "portee", "taille_octets", "cree_le"},
			[]string{"nom", "job_id", "empreinte_verifiee_le"}},
		{"ClusterProject", ClusterProject{SchemaVersion: schemaVersion, ProjectSlug: "moe-aidros", Nom: "MOE Aidros", NoeudEcriture: "n1", RacineMemoire: "data/memory/moe-aidros"},
			[]string{"schema_version", "project_slug", "nom", "noeud_ecriture", "racine_memoire_lue"},
			[]string{"description", "pages_indexees", "pages_total", "modifie_le"}},
		{"NodeHeartbeat", NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "n1", Date: "2026-12-05T08:00:00Z", Sante: "ok", CompteJobs: 0},
			[]string{"schema_version", "node_id", "date", "sante", "compte_jobs"},
			[]string{"cpu", "gpu", "ram_libre_mib", "stockage_libre_octets", "latence_ms", "moteurs_actifs", "avertissement"}},
	}

	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			brut, err := json.Marshal(c.objet)
			if err != nil {
				t.Fatalf("%s : le contrat ne se serialise pas — %v", c.nom, err)
			}
			var recu map[string]any
			if err := json.Unmarshal(brut, &recu); err != nil {
				t.Fatalf("%s : le JSON rendu n'est pas relisible — %v", c.nom, err)
			}
			for _, cle := range c.cles {
				if _, ok := recu[cle]; !ok {
					t.Errorf("%s : la cle %q est absente du JSON recu", c.nom, cle)
				}
			}
			for _, cle := range c.absentes {
				if _, ok := recu[cle]; ok {
					t.Errorf("%s : la cle optionnelle %q est apparue dans le JSON recu, elle etait absente a l'ecriture", c.nom, cle)
				}
			}
			if recu["schema_version"] == nil {
				t.Errorf("%s : schema_version doit etre present, il ne doit jamais etre omis", c.nom)
			}
		})
	}
}

func TestContratsClusterDistigueAbsentVideEtZero(t *testing.T) {
	absent := GPUResource{GpuID: "g1"}
	brutAbsent, _ := json.Marshal(absent)
	if strings.Contains(string(brutAbsent), "vram_libre_mib") {
		t.Errorf("un champ non mesure doit disparaitre du JSON, il est reste : %s", brutAbsent)
	}

	zero := 0
	libre := &zero
	brutZero, _ := json.Marshal(GPUResource{GpuID: "g1", VramLibreMiB: libre})
	if !strings.Contains(string(brutZero), `"vram_libre_mib":0`) {
		t.Errorf("une mesure a zero doit rester lisible comme zero, elle a disparu : %s", brutZero)
	}

	var relu GPUResource
	if err := json.Unmarshal(brutZero, &relu); err != nil {
		t.Fatalf("relire le zero : %v", err)
	}
	if relu.VramLibreMiB == nil {
		t.Fatal("le zero est revenu nil : absent et zero sont devenus la meme chose")
	}
	if *relu.VramLibreMiB != 0 {
		t.Fatalf("le zero est revenu %d", *relu.VramLibreMiB)
	}

	var reluAbsent GPUResource
	if err := json.Unmarshal(brutAbsent, &reluAbsent); err != nil {
		t.Fatalf("relire l'absence : %v", err)
	}
	if reluAbsent.VramLibreMiB != nil {
		t.Fatal("l'absence est revenue une valeur : le contrat ne distingue plus les deux etats")
	}

	vide := ClusterWorker{WorkerID: "w1", Capacites: []string{}}
	brutVide, _ := json.Marshal(vide)
	if !strings.Contains(string(brutVide), `"capacites":[]`) {
		t.Errorf("un ensemble vide mesure doit rester un ensemble vide, il a disparu : %s", brutVide)
	}
}

func TestContratsClusterEtatsDuJobEtTransitions(t *testing.T) {
	if len(etatsAutorisesDuJob) != 9 {
		t.Fatalf("le cahier nomme neuf etats, la table en rend %d", len(etatsAutorisesDuJob))
	}
	vus := map[string]bool{}
	for _, e := range etatsAutorisesDuJob {
		if vus[e] {
			t.Errorf("etat %q compte deux fois", e)
		}
		vus[e] = true
	}

	interdites := [][2]string{
		{jobReussi, jobEnCours},
		{jobReussi, jobEnFile},
		{jobPerdu, jobEnCours},
		{jobEchoue, jobEnCours},
		{jobReserve, jobReussi},
		{jobEnFile, jobEnCours},
		{jobAccepte, jobReserve},
		{jobAnnule, jobEnFile},
	}
	for _, tr := range interdites {
		if !clusterTransitionInterdite(tr[0], tr[1]) {
			t.Errorf("transition %q -> %q aurait du etre interdite", tr[0], tr[1])
		}
	}

	autorisees := [][2]string{
		{jobAccepte, jobEnFile},
		{jobEnFile, jobReserve},
		{jobReserve, jobEnCours},
		{jobReserve, jobEnFile},
		{jobEnCours, jobFinalise},
		{jobFinalise, jobReussi},
		{jobEnCours, jobEchoue},
		{jobEnCours, jobPerdu},
		{jobPerdu, jobEnFile},
		{jobEchoue, jobEnFile},
		{jobEnCours, jobAnnule},
	}
	for _, tr := range autorisees {
		if clusterTransitionInterdite(tr[0], tr[1]) {
			t.Errorf("transition %q -> %q est refusee alors que le cycle de vie l'accorde", tr[0], tr[1])
		}
	}
}

func TestContratsClusterGardesDeValeur(t *testing.T) {
	r := ResourceReservation{ReservationID: "r1", AccordeeLe: "2026-12-05T08:00:00Z", ExpireLe: "2026-12-05T09:00:00Z", VramReserveeMiB: 4096}
	if e := clusterReservationValide(r); e != nil {
		t.Errorf("une reservation bien formee est refusee : %s", e.Code)
	}

	sansEcheance := r
	sansEcheance.ExpireLe = ""
	if e := clusterReservationValide(sansEcheance); e == nil || e.Code != "reservation_sans_echeance" {
		t.Error("une reservation sans echeance doit etre refusee : un lease qui ne meurt jamais est une fuite")
	}

	echeancePasse := r
	echeancePasse.ExpireLe = "2026-12-05T07:00:00Z"
	e := clusterReservationValide(echeancePasse)
	if e == nil {
		t.Fatal("une echeance anterieure a l'accord doit etre refusee")
	}
	if e.Recu == "" || e.Attendu == "" {
		t.Errorf("un refus doit nommer ce qu'il a recu et ce qu'il attendait : recu=%q attendu=%q", e.Recu, e.Attendu)
	}

	plafond := r
	plafond.VramReserveeMiB = moeMaxReserveMiB + 1
	if e := clusterReservationValide(plafond); e == nil || e.Code != "reserve_au_dessus_du_plafond" {
		t.Errorf("la reservation doit buter sur le plafond du moteur (%d Mio), mesure=%d", moeMaxReserveMiB, plafond.VramReserveeMiB)
	}

	sansID := r
	sansID.ReservationID = ""
	if e := clusterReservationValide(sansID); e == nil || e.Code != "reservation_sans_identifiant" {
		t.Error("une reservation sans identifiant doit etre refusee")
	}

	if e := clusterCapabiliteAssuree(WorkerCapability{Assurance: assuranceAssure}); e == nil || e.Code != "assure_sans_preuve" {
		t.Error("le mot « assure » sans preuve doit etre refuse, c'est l'interdiction de supposer la compatibilite")
	}
	if e := clusterCapabiliteAssuree(WorkerCapability{Assurance: assuranceAssure, Avis: "test joue le 5/12, gfx1201"}); e != nil {
		t.Errorf("une capacite assuree et preuve doit passer : %s", e.Code)
	}
	if e := clusterCapabiliteAssuree(WorkerCapability{Assurance: assuranceConstruitNonTeste}); e != nil {
		t.Errorf("construit-non-teste n'exige pas de preuve : %s", e.Code)
	}

	gros := ClusterArtifact{Portee: porteePartagee, TailleOctets: plafondArtefactPartage + 1}
	e = clusterArtefactTientDansLaPortee(gros)
	if e == nil {
		t.Fatal("un artefact partage au-dessus de la limite du canal doit etre refuse")
	}
	if e.Recu == "" || e.Attendu == "" {
		t.Errorf("le refus de taille doit nommer la taille recue et la limite : recu=%q attendu=%q", e.Recu, e.Attendu)
	}
	if clusterArtefactTientDansLaPortee(ClusterArtifact{Portee: porteeLocale, TailleOctets: plafondArtefactPartage * 100}) != nil {
		t.Error("un artefact LOCAL n'a rien a voir avec la limite du canal : la portee ne doit pas le brider")
	}
	if clusterArtefactTientDansLaPortee(ClusterArtifact{Portee: porteePartagee, TailleOctets: plafondArtefactPartage}) != nil {
		t.Error("la limite est comprise, elle ne doit pas exclure sa propre valeur")
	}
}

func TestContratsClusterProtocoleEtSchema(t *testing.T) {
	if protocoleMajeur != 1 {
		t.Errorf("le majeur est %d, un changement de majeur est une rupture et ne se decrete pas en passant", protocoleMajeur)
	}
	if protocoleMineur != 0 {
		t.Errorf("le mineur est %d, un consommateur doit accepter tout mineur superieur sans connaitre le suivant", protocoleMineur)
	}
	if schemaVersion != 1 {
		t.Errorf("schema_version = %d : un entier, jamais une chaine, pour ne jamais comparer « 10.0 » avant « 6.4 »", schemaVersion)
	}
	if plafondArtefactPartage != 32*1024*1024 {
		t.Errorf("la limite du canal est %d, la route d'echange en ecrit une autre", plafondArtefactPartage)
	}
	if moeMaxReserveMiB != 8192 {
		t.Errorf("le plafond lu dans le moteur est %d, le contrat doit suivre le code, pas l'inverser", moeMaxReserveMiB)
	}
}
