package aidros

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	classeDonneesLocales  = "donnees_locales"
	classeEtatCentral     = "etat_central"
	classeMemoiresProjets = "memoires_projets"
	classeArtefacts       = "artefacts_partages"

	supportBbolt   = "bbolt"
	supportDossier = "dossier"
)

type StockageClasse struct {
	Classe     string `json:"classe"`
	Support    string `json:"support"`
	Chemin     string `json:"chemin"`
	Partage    bool   `json:"partage"`
	PlafondOct int64  `json:"plafond_octets,omitempty"`
	Note       string `json:"note,omitempty"`
}

func inventaireStockageCluster() []StockageClasse {
	return []StockageClasse{
		{Classe: classeDonneesLocales, Support: supportBbolt, Chemin: AidrosHome(), Partage: false,
			Note: "la vie de cette machine : réglages, modèles posés, ateliers"},
		{Classe: classeEtatCentral, Support: supportBbolt, Chemin: dbPath(), Partage: false,
			Note: "le seau cluster du magasin local ; le Hub en tient la copie, le fichier ne voyage pas"},
		{Classe: classeMemoiresProjets, Support: supportDossier, Chemin: projectsRoot(), Partage: false,
			Note: "un dossier par projet ; le Hub publie et transporte, il ne fusionne pas"},
		{Classe: classeArtefacts, Support: supportDossier, Chemin: echangeDir(), Partage: true, PlafondOct: int64(plafondArtefactPartage),
			Note: "seule classe partagée ; au-delà du plafond, le fichier ne passe pas par le canal"},
	}
}

func bboltJamaisPartage(chemin string) *ClusterErreur {
	if chemin = strings.TrimSpace(chemin); chemin == "" {
		return &ClusterErreur{Code: "chemin_manquant", Message: "aucun chemin à juger", Recu: "(vide)", Attendu: "le chemin d'un magasin", Champ: "chemin", Remediable: true}
	}
	if cheminReseau(chemin) {
		return &ClusterErreur{Code: "bbolt_sur_chemin_reseau", Message: "un magasin bbolt ne se partage pas par un chemin réseau : deux machines sur le même fichier se marchent sur le verrou exclusif", Recu: chemin, Attendu: "un chemin local ; la copie centrale se tient par le Hub", Champ: "chemin", Remediable: true}
	}
	return nil
}

func cheminReseau(chemin string) bool {
	brut := strings.TrimSpace(chemin)
	if len(brut) >= 2 {
		if (brut[0] == '\\' || brut[0] == '/') && (brut[1] == '\\' || brut[1] == '/') {
			return true
		}
	}
	c := filepath.Clean(brut)
	if len(c) >= 2 && (c[0] == '\\' || c[0] == '/') && (c[1] == '\\' || c[1] == '/') {
		return true
	}
	if v := filepath.VolumeName(c); len(v) == 2 && v[1] == ':' {
		if lettre := v[0]; lettre == '\\' || lettre == '/' {
			return true
		}
	}
	return false
}

func stockageLibreDuNoeud(chemin string) *int64 {
	if chemin = strings.TrimSpace(chemin); chemin == "" {
		return nil
	}
	libres := diskFree(chemin)
	if libres < 0 {
		return nil
	}
	return &libres
}

func urlDuHub(brut string) (string, *ClusterErreur) {
	if brut = strings.TrimSpace(brut); brut == "" {
		return "", &ClusterErreur{Code: "url_du_hub_manquante", Message: "aucune adresse de Hub : l'Agent reste autonome", Recu: "(vide)", Attendu: "http://hote:port ou https://hote", Champ: "url_du_hub", Remediable: true}
	}
	u, err := url.Parse(brut)
	if err != nil {
		return "", &ClusterErreur{Code: "url_du_hub_illisible", Message: "l'adresse du Hub n'est pas lisible", Recu: err.Error(), Attendu: "http://hote:port ou https://hote", Champ: "url_du_hub", Remediable: true}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", &ClusterErreur{Code: "protocole_du_hub_inattendu", Message: "l'Agent joint le Hub en http ou https, en sortant de chez lui", Recu: u.Scheme, Attendu: "http ou https", Champ: "url_du_hub", Remediable: true}
	}
	if u.Host == "" {
		return "", &ClusterErreur{Code: "hote_du_hub_manquant", Message: "l'adresse du Hub ne nomme aucun hôte", Recu: brut, Attendu: "un hôte, éventuellement un port", Champ: "url_du_hub", Remediable: true}
	}
	if u.User != nil {
		return "", &ClusterErreur{Code: "secret_dans_l_url_du_hub", Message: "le secret ne voyage pas dans l'adresse, il est dans l'en-tête d'authentification", Recu: u.User.Username(), Attendu: "une adresse sans identifiant ni mot de passe", Champ: "url_du_hub", Remediable: true}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func handleClusterStorage(w http.ResponseWriter, r *http.Request) {
	lisibles := make([]map[string]any, 0, 4)
	for _, c := range inventaireStockageCluster() {
		_, err := os.Stat(c.Chemin)
		ligne := map[string]any{
			"classe":         c.Classe,
			"support":        c.Support,
			"chemin":         c.Chemin,
			"partage":        c.Partage,
			"plafond_octets": c.PlafondOct,
			"existe":         err == nil,
			"note":           c.Note,
		}
		if c.Support == supportBbolt {
			if e := bboltJamaisPartage(c.Chemin); e != nil {
				ligne["avis"] = e.Code + " : " + e.Message
			}
		}
		lisibles = append(lisibles, ligne)
	}
	sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
		"stockage":      lisibles,
		"bbolt_partage": false,
		"note":          "une seule classe se partage : " + classeArtefacts + ", plafond " + strconv.Itoa(plafondArtefactPartage) + " octets",
	}))
}
