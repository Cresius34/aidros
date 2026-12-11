package aidros

import "github.com/cresius34/aidros/internal/cluster"

const (
	protocoleMajeur = cluster.ProtocoleMajeur
	protocoleMineur = cluster.ProtocoleMineur

	schemaVersion = cluster.SchemaVersion
)

const (
	assuranceAssure            = cluster.AssuranceAssure
	assuranceConstruitNonTeste = cluster.AssuranceConstruitNonTeste
	assuranceNonTeste          = cluster.AssuranceNonTeste
	assuranceInconnu           = cluster.AssuranceInconnu
)

const (
	roleHub     = cluster.RoleHub
	roleAgent   = cluster.RoleAgent
	roleLesDeux = cluster.RoleLesDeux
)

const (
	enregistrementInconnu    = cluster.EnregistrementInconnu
	enregistrementEnAttente  = cluster.EnregistrementEnAttente
	enregistrementEnregistre = cluster.EnregistrementEnregistre
	enregistrementRevoque    = cluster.EnregistrementRevoque
)

const (
	jobAccepte  = cluster.JobAccepte
	jobEnFile   = cluster.JobEnFile
	jobReserve  = cluster.JobReserve
	jobEnCours  = cluster.JobEnCours
	jobFinalise = cluster.JobFinalise
	jobReussi   = cluster.JobReussi
	jobEchoue   = cluster.JobEchoue
	jobAnnule   = cluster.JobAnnule
	jobPerdu    = cluster.JobPerdu
)

const (
	porteeLocale           = cluster.PorteeLocale
	porteePartagee         = cluster.PorteePartagee
	plafondArtefactPartage = cluster.PlafondArtefactPartage
)

var etatsAutorisesDuJob = cluster.EtatsAutorisesDuJob

type (
	ClusterNode         = cluster.ClusterNode
	ClusterWorker       = cluster.ClusterWorker
	WorkerCapability    = cluster.WorkerCapability
	GPUResource         = cluster.GPUResource
	CPUResource         = cluster.CPUResource
	ResourceReservation = cluster.ResourceReservation
	ModelDescriptor     = cluster.ModelDescriptor
	ClusterJob          = cluster.ClusterJob
	JobExecution        = cluster.JobExecution
	JobEvent            = cluster.JobEvent
	ClusterArtifact     = cluster.ClusterArtifact
	ClusterProject      = cluster.ClusterProject
	NodeHeartbeat       = cluster.NodeHeartbeat
	ClusterErreur       = cluster.ClusterErreur
)

func clusterTransitionInterdite(de, vers string) bool {
	return cluster.TransitionInterdite(de, vers)
}

func clusterReservationValide(r ResourceReservation) *ClusterErreur {
	return cluster.ReservationValide(r)
}

func clusterCapabiliteAssuree(c WorkerCapability) *ClusterErreur {
	return cluster.CapabiliteAssuree(c)
}

func clusterArtefactTientDansLaPortee(a ClusterArtifact) *ClusterErreur {
	return cluster.ArtefactTientDansLaPortee(a)
}
