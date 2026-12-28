package cluster

import "strconv"

const (
	ProtocoleMajeur = 1
	ProtocoleMineur = 0

	SchemaVersion = 1
)

const (
	PlafondReservationMiB = 8192
)

const (
	AssuranceAssure            = "assuré"
	AssuranceConstruitNonTeste = "construit-non-testé"
	AssuranceNonTeste          = "non-testé"
	AssuranceInconnu           = "inconnu"
)

const (
	RoleHub     = "hub"
	RoleAgent   = "agent"
	RoleLesDeux = "agent+hub"
)

const (
	EnregistrementInconnu    = "inconnu"
	EnregistrementEnAttente  = "en-attente"
	EnregistrementEnregistre = "enregistré"
	EnregistrementRevoque    = "révoqué"
)

const (
	JobAccepte  = "accepté"
	JobEnFile   = "en-file"
	JobReserve  = "réservé"
	JobEnCours  = "en-cours"
	JobFinalise = "finalisation"
	JobReussi   = "réussi"
	JobEchoue   = "échoué"
	JobAnnule   = "annulé"
	JobPerdu    = "perdu"
)

const (
	PorteeLocale   = "local"
	PorteePartagee = "partagé"

	PlafondArtefactPartage = 32 * 1024 * 1024
)

var EtatsAutorisesDuJob = []string{
	JobAccepte, JobEnFile, JobReserve, JobEnCours, JobFinalise,
	JobReussi, JobEchoue, JobAnnule, JobPerdu,
}

var TransitionsInterdites = [][2]string{
	{JobReussi, "*"},
	{JobPerdu, JobEnCours},
	{JobEchoue, JobEnCours},
	{JobReserve, JobReussi},
	{JobEnFile, JobEnCours},
	{JobAccepte, JobReserve},
	{JobAnnule, "*"},
}

func TransitionInterdite(de, vers string) bool {
	for _, t := range TransitionsInterdites {
		if t[0] == de && (t[1] == vers || t[1] == "*") {
			return true
		}
	}
	return false
}

type ClusterNode struct {
	SchemaVersion      int      `json:"schema_version"`
	ProtocoleMajeur    int      `json:"protocole_majeur"`
	ProtocoleMineur    int      `json:"protocole_mineur"`
	NodeID             string   `json:"node_id"`
	NomAffiche         string   `json:"nom_affiche"`
	Role               string   `json:"role"`
	EtatEnregistrement string   `json:"etat_enregistrement"`
	PremiereVue        string   `json:"premiere_vue"`
	DerniereVue        string   `json:"derniere_vue"`
	Hote               string   `json:"hote,omitempty"`
	PortInterface      int      `json:"port_interface,omitempty"`
	Systeme            string   `json:"systeme,omitempty"`
	Version            string   `json:"version,omitempty"`
	Roles              []string `json:"roles,omitempty"`
	Avis               string   `json:"avis,omitempty"`
}

type ClusterWorker struct {
	SchemaVersion int      `json:"schema_version"`
	WorkerID      string   `json:"worker_id"`
	NodeID        string   `json:"node_id"`
	Operation     string   `json:"operation"`
	Etat          string   `json:"etat"`
	Capacites     []string `json:"capacites"`
	Moteur        string   `json:"moteur,omitempty"`
	JobEnCours    string   `json:"job_en_cours,omitempty"`
	Depuis        string   `json:"depuis,omitempty"`
}

type WorkerCapability struct {
	SchemaVersion int    `json:"schema_version"`
	CapabiliteID  string `json:"capabilite_id"`
	NodeID        string `json:"node_id"`
	Type          string `json:"type"`
	Assurance     string `json:"assurance"`
	DeclareLe     string `json:"declare_le"`
	Moteur        string `json:"moteur,omitempty"`
	Modele        string `json:"modele,omitempty"`
	Avis          string `json:"avis,omitempty"`
}

type GPUResource struct {
	SchemaVersion   int    `json:"schema_version"`
	GpuID           string `json:"gpu_id"`
	NodeID          string `json:"node_id"`
	Fournisseur     string `json:"fournisseur"`
	Nom             string `json:"nom"`
	Architecture    string `json:"architecture"`
	Assurance       string `json:"assurance"`
	VramTotaleMiB   int    `json:"vram_totale_mib"`
	VramUtiliseeMiB int    `json:"vram_utilisee_mib"`
	VramLibreMiB    *int   `json:"vram_libre_mib,omitempty"`
	ChargePct       *int   `json:"charge_pct,omitempty"`
	TemperatureC    *int   `json:"temperature_c,omitempty"`
	Pilote          string `json:"pilote,omitempty"`
	Avis            string `json:"avis,omitempty"`
}

type CPUResource struct {
	SchemaVersion   int    `json:"schema_version"`
	NodeID          string `json:"node_id"`
	Fournisseur     string `json:"fournisseur"`
	Nom             string `json:"nom"`
	JeuInstructions string `json:"jeu_instructions"`
	Assurance       string `json:"assurance"`
	CoeursLogiques  int    `json:"coeurs_logiques"`
	FrequenceMHz    *int   `json:"frequence_mhz,omitempty"`
	CoeursPhysiques *int   `json:"coeurs_physiques,omitempty"`
	ChargePct       *int   `json:"charge_pct,omitempty"`
	Avis            string `json:"avis,omitempty"`
}

type ResourceReservation struct {
	SchemaVersion   int    `json:"schema_version"`
	ReservationID   string `json:"reservation_id"`
	NodeID          string `json:"node_id"`
	GpuID           string `json:"gpu_id"`
	JobID           string `json:"job_id,omitempty"`
	Politique       string `json:"politique"`
	VramReserveeMiB int    `json:"vram_reservee_mib"`
	RamReserveeMiB  int    `json:"ram_reservee_mib"`
	AccordeeLe      string `json:"accordee_le"`
	ExpireLe        string `json:"expire_le"`
	RenouveleeLe    string `json:"renouvelee_le,omitempty"`
}

type ModelDescriptor struct {
	SchemaVersion     int    `json:"schema_version"`
	ModeleID          string `json:"modele_id"`
	Nom               string `json:"nom"`
	Voie              string `json:"voie"`
	CheminOuEmpreinte string `json:"chemin_ou_empreinte"`
	TailleOctets      int64  `json:"taille_octets"`
	ContexteMax       int    `json:"contexte_max"`
	Assurance         string `json:"assurance"`
	EmpreinteSha256   string `json:"empreinte_sha256,omitempty"`
	MoteurRequis      string `json:"moteur_requis,omitempty"`
	MillesimeMoteur   string `json:"millesime_moteur,omitempty"`
}

type ClusterJob struct {
	SchemaVersion  int               `json:"schema_version"`
	JobID          string            `json:"job_id"`
	RequestID      string            `json:"request_id"`
	IdempotencyKey string            `json:"idempotency_key"`
	Priorite       int               `json:"priorite"`
	Etat           string            `json:"etat"`
	TimeoutS       int               `json:"timeout_s"`
	Requirements   map[string]int    `json:"requirements,omitempty"`
	Target         map[string]string `json:"target,omitempty"`
	Input          map[string]any    `json:"input,omitempty"`
	Retry          map[string]string `json:"retry,omitempty"`
	Resultat       map[string]any    `json:"resultat,omitempty"`
	Erreur         *ClusterErreur    `json:"erreur,omitempty"`
	CreeLe         string            `json:"cree_le,omitempty"`
	MisAJourLe     string            `json:"mis_a_jour_le,omitempty"`
	ArtifactIDs    []string          `json:"artifact_ids,omitempty"`
}

type JobExecution struct {
	SchemaVersion  int            `json:"schema_version"`
	ExecutionID    string         `json:"execution_id"`
	JobID          string         `json:"job_id"`
	Tentative      int            `json:"tentative"`
	NodeID         string         `json:"node_id"`
	ReservationID  string         `json:"reservation_id"`
	Etat           string         `json:"etat"`
	Debut          string         `json:"debut"`
	Fin            string         `json:"fin,omitempty"`
	ProgressionPct *int           `json:"progression_pct,omitempty"`
	Resultat       map[string]any `json:"resultat,omitempty"`
	Erreur         *ClusterErreur `json:"erreur,omitempty"`
}

type JobEvent struct {
	SchemaVersion  int            `json:"schema_version"`
	EventID        string         `json:"event_id"`
	JobID          string         `json:"job_id"`
	Date           string         `json:"date"`
	Type           string         `json:"type"`
	Emetteur       string         `json:"emetteur"`
	ExecutionID    string         `json:"execution_id,omitempty"`
	ProgressionPct *int           `json:"progression_pct,omitempty"`
	Message        string         `json:"message,omitempty"`
	Donnees        map[string]any `json:"donnees,omitempty"`
}

type ClusterArtifact struct {
	SchemaVersion    int    `json:"schema_version"`
	ArtifactID       string `json:"artifact_id"`
	Nom              string `json:"nom,omitempty"`
	TypeMime         string `json:"type_mime"`
	NodeID           string `json:"node_id"`
	Portee           string `json:"portee"`
	TailleOctets     int64  `json:"taille_octets"`
	JobID            string `json:"job_id,omitempty"`
	CreeLe           string `json:"cree_le"`
	EmpreinteVerifie string `json:"empreinte_verifiee_le,omitempty"`
}

type ClusterProject struct {
	SchemaVersion int    `json:"schema_version"`
	ProjectSlug   string `json:"project_slug"`
	Nom           string `json:"nom"`
	NoeudEcriture string `json:"noeud_ecriture"`
	RacineMemoire string `json:"racine_memoire_lue"`
	Description   string `json:"description,omitempty"`
	PagesIndexees int    `json:"pages_indexees,omitempty"`
	PagesTotal    int    `json:"pages_total,omitempty"`
	ModifieLe     string `json:"modifie_le,omitempty"`
}

type NodeHeartbeat struct {
	SchemaVersion       int           `json:"schema_version"`
	NodeID              string        `json:"node_id"`
	Date                string        `json:"date"`
	Sante               string        `json:"sante"`
	CompteJobs          int           `json:"compte_jobs"`
	Gpu                 []GPUResource `json:"gpu,omitempty"`
	Cpu                 *CPUResource  `json:"cpu,omitempty"`
	RamLibreMiB         *int          `json:"ram_libre_mib,omitempty"`
	StockageLibreOctets *int64        `json:"stockage_libre_octets,omitempty"`
	LatenceMs           *int          `json:"latence_ms,omitempty"`
	MoteursActifs       []string      `json:"moteurs_actifs,omitempty"`
	Modeles             []string      `json:"modeles,omitempty"`
	FournisseurModeles  string        `json:"fournisseur_modeles,omitempty"`
	Avertissement       string        `json:"avertissement,omitempty"`
}

type ClusterErreur struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Recu       string `json:"recu,omitempty"`
	Attendu    string `json:"attendu,omitempty"`
	Champ      string `json:"champ,omitempty"`
	Remediable bool   `json:"remediable"`
}

func ReservationValide(r ResourceReservation) *ClusterErreur {
	if r.ReservationID == "" {
		return &ClusterErreur{Code: "reservation_sans_identifiant", Message: "la réservation n'a pas d'identifiant", Champ: "reservation_id", Remediable: false}
	}
	if r.ExpireLe == "" {
		return &ClusterErreur{Code: "reservation_sans_echeance", Message: "une réservation sans échéance ne meurt jamais, donc elle fuit", Champ: "expire_le", Remediable: false}
	}
	if r.ExpireLe <= r.AccordeeLe {
		return &ClusterErreur{Code: "reservation_echeance_avant_accord", Message: "l'échéance précède l'accord", Recu: r.ExpireLe, Attendu: "> " + r.AccordeeLe, Champ: "expire_le", Remediable: false}
	}
	if r.VramReserveeMiB < 0 {
		return &ClusterErreur{Code: "reservation_negative", Message: "une réservation VRAM négative ne libère pas de mémoire", Recu: strconv.Itoa(r.VramReserveeMiB), Attendu: "zéro ou un nombre de Mio", Champ: "vram_reservee_mib", Remediable: true}
	}
	if r.RamReserveeMiB < 0 {
		return &ClusterErreur{Code: "reservation_negative", Message: "une réservation RAM négative ne libère pas de mémoire", Recu: strconv.Itoa(r.RamReserveeMiB), Attendu: "zéro ou un nombre de Mio", Champ: "ram_reservee_mib", Remediable: true}
	}
	if r.VramReserveeMiB > PlafondReservationMiB {
		return &ClusterErreur{Code: "reserve_au_dessus_du_plafond", Message: "la réservation dépasse le plafond de réservation du moteur", Recu: strconv.Itoa(r.VramReserveeMiB), Attendu: "<= " + strconv.Itoa(PlafondReservationMiB), Champ: "vram_reservee_mib", Remediable: true}
	}
	return nil
}

func CapabiliteAssuree(c WorkerCapability) *ClusterErreur {
	if c.Assurance == AssuranceAssure && c.Avis == "" {
		return &ClusterErreur{Code: "assure_sans_preuve", Message: "le mot « assuré » exige une preuve : un test joué ou un document lu, avec sa date", Champ: "avis", Remediable: true}
	}
	return nil
}

func ArtefactTientDansLaPortee(a ClusterArtifact) *ClusterErreur {
	if a.Portee == PorteePartagee && a.TailleOctets > PlafondArtefactPartage {
		return &ClusterErreur{Code: "artefact_trop_gros_pour_le_canal", Message: "au-delà de la limite du canal, ce n'est plus un artefact : c'est un objet à télécharger à part", Recu: strconv.FormatInt(a.TailleOctets, 10), Attendu: "<= " + strconv.FormatInt(int64(PlafondArtefactPartage), 10), Champ: "taille_octets", Remediable: true}
	}
	return nil
}
