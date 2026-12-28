package aidros

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/cresius34/aidros/internal/trame"
)

const (
	cleRenduTrameID      = "trame_id"
	cleRenduTrames       = "trames"
	cleRenduTypes        = "types"
	cleRenduPasses       = "passes"
	cleRenduPasseID      = "passe_id"
	cleRenduDeclencheurs = "declencheurs"
	cleRenduReglages     = "reglages"
	cleRenduJouee        = "jouee"
	cleRenduEmpreinte    = "empreinte"
	cleRenduReglageNom   = "nom"
	plafondCorpsTrame    = 256 << 10
)

func codeHTTPDuRefusDeLaTrame(e *ClusterErreur) int {
	switch e.Code {
	case codeTrameRefusee, codeTrameReglageRefus:
		return http.StatusUnprocessableEntity
	case codeTrameSansCle, codePasseSansCle:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func handleTrames(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if id := strings.TrimSpace(r.URL.Query().Get(cleRenduTrameID)); id != "" {
			trameDuCanevas(w, id)
			return
		}
		lu := listeDesTrames()
		rendu := make([]map[string]any, 0, len(lu))
		for _, t := range lu {
			empreinte, err := t.Empreinte()
			if err != nil {
				sendJSON(w, http.StatusInternalServerError, ClusterErreur{Code: codeTrameIllisible, Message: "l'empreinte de la trame est illisible", Recu: err.Error(), Champ: "empreinte", Remediable: true})
				return
			}
			rendu = append(rendu, map[string]any{
				cleRenduTrameID: t.ID,
				"nom":           t.Nom,
				"version":       t.Version,
				"budget_etapes": t.BudgetEtapes,
				"noeuds":        len(t.Noeuds),
				"liens":         len(t.Liens),
				"declencheur":   t.Declencheur.Type,
				"empreinte":     empreinte,
				"passes":        len(passesDeLaTrame(t.ID)),
				"mis_a_jour_le": t.MisAJourLe,
			})
		}
		sendJSON(w, http.StatusOK, map[string]any{cleRenduTrames: rendu, "trames_total": len(rendu)})
	case http.MethodPost:
		var t trame.Trame
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsTrame)).Decode(&t); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: cleRefusCorpsIllisible, Message: "la trame n'est pas du JSON", Recu: err.Error(), Attendu: `{"id": "…", "nom": "…", "noeuds": […]}`, Champ: "(corps)", Remediable: true})
			return
		}
		if e := ecrireLaTrame(&t); e != nil {
			sendJSON(w, codeHTTPDuRefusDeLaTrame(e), *e)
			return
		}
		empreinte, err := t.Empreinte()
		if err != nil {
			sendJSON(w, http.StatusInternalServerError, ClusterErreur{Code: codeTrameIllisible, Message: "l'empreinte de la trame est illisible", Recu: err.Error(), Champ: "empreinte", Remediable: true})
			return
		}
		sendJSON(w, http.StatusCreated, map[string]any{
			cleRenduTrameID: t.ID,
			"version":       t.Version,
			"empreinte":     empreinte,
			"deja_connu":    false,
		})
	default:
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "les trames se lisent par un GET et se tissent par un POST", Recu: r.Method, Attendu: "GET ou POST", Champ: "(méthode)", Remediable: true})
	}
}

func trameDuCanevas(w http.ResponseWriter, trameID string) {
	t, ok := trameDuMagasin(trameID)
	if !ok {
		sendJSON(w, http.StatusNotFound, ClusterErreur{Code: "trame_inconnue", Message: "aucune trame rangée sous cet identifiant", Recu: trameID, Attendu: "un identifiant de la liste des trames", Champ: cleRenduTrameID, Remediable: true})
		return
	}
	refus := ""
	if e := t.ValiderTrame(); e != nil {
		refus = e.Error()
	}
	empreinte, err := t.Empreinte()
	if err != nil {
		sendJSON(w, http.StatusInternalServerError, ClusterErreur{Code: codeTrameIllisible, Message: "l'empreinte de la trame est illisible", Recu: err.Error(), Champ: "empreinte", Remediable: true})
		return
	}
	sendJSON(w, http.StatusOK, map[string]any{
		cleRenduTrameID:    t.ID,
		"nom":              t.Nom,
		"description":      t.Description,
		"version":          t.Version,
		"schema_version":   t.SchemaVersion,
		"declencheur":      t.Declencheur,
		"budget_etapes":    t.BudgetEtapes,
		"noeuds":           t.Noeuds,
		"liens":            t.Liens,
		"empreinte":        empreinte,
		"mis_a_jour_le":    t.MisAJourLe,
		"passe_valider":    refus == "",
		"refus_de_valider": refus,
	})
}

func handleOrchestrateurPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	b, err := uiFS.ReadFile("ui/orchestrateur.html")
	if err != nil {
		http.Error(w, "Page indisponible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func handleTrameTypes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "le registre des nœuds se lit par un GET", Recu: r.Method, Attendu: http.MethodGet, Champ: "(méthode)", Remediable: true})
		return
	}
	envoyes := trame.TypesDuRegistre()
	rendu := make([]map[string]any, 0, len(envoyes))
	for _, tp := range envoyes {
		garnis := garnirLesListesDuRegistre(tp.Reglages)
		rendu = append(rendu, map[string]any{
			"type":                 tp.Type,
			"categorie":            tp.Categorie,
			"intitule":             tp.Intitule,
			"description":          tp.Description,
			"entrees":              tp.Entrees,
			"sorties":              tp.Sorties,
			"reglages":             garnis,
			"effet":                tp.Effet,
			"voit_la_liste":        tp.VoirLaListe,
			"assurance":            tp.Assurance,
			"avis":                 tp.Avis,
			"jouable_sur_ce_poste": trame.TypeEstExecutable(tp.Type),
		})
	}
	sendJSON(w, http.StatusOK, map[string]any{
		cleRenduTypes:        rendu,
		"types_total":        len(rendu),
		cleRenduDeclencheurs: trame.DeclencheursDisponibles(),
	})
}

func handleTrameTisse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "tisser une trame se demande par un POST", Recu: r.Method, Attendu: http.MethodPost, Champ: "(méthode)", Remediable: true})
		return
	}

	var demande struct {
		TrameID     string `json:"trame_id"`
		Entree      any    `json:"entree"`
		Idempotence string `json:"idempotence"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsTrame)).Decode(&demande); err != nil {
		sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: cleRefusCorpsIllisible, Message: "la demande de tissage n'est pas du JSON", Recu: err.Error(), Attendu: `{"trame_id": "…"}`, Champ: "(corps)", Remediable: true})
		return
	}
	if strings.TrimSpace(demande.TrameID) == "" {
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: codeTrameSansCle, Message: "on ne peut tisser qu'une trame nommée", Recu: "(vide)", Attendu: cleRenduTrameID, Champ: cleRenduTrameID, Remediable: true})
		return
	}
	t, ok := trameDuMagasin(demande.TrameID)
	if !ok {
		sendJSON(w, http.StatusNotFound, ClusterErreur{Code: "trame_inconnue", Message: "aucune trame rangée sous cet identifiant", Recu: demande.TrameID, Attendu: "un identifiant de la liste des trames", Champ: cleRenduTrameID, Remediable: true})
		return
	}

	x := tisserLaTrameDuMagasin(t, demande.Entree)
	if e := ecrireLaPasse(x); e != nil {
		sendJSON(w, codeHTTPDuRefusDeLaTrame(e), *e)
		return
	}

	envoye := http.StatusOK
	if x.Etat == trame.Echouee || x.Etat == trame.BudgetEpuise {
		envoye = http.StatusUnprocessableEntity
	}
	sendJSON(w, envoye, map[string]any{
		cleRenduPasseID:   x.ID,
		cleRenduTrameID:   x.TrameID,
		cleRenduEtat:      x.Etat,
		cleRenduEmpreinte: x.Empreinte,
		cleRenduResultat:  x.Resultat,
		"etapes":          x.Etapes,
		"journal":         x.Journal,
		"erreur":          x.Erreur,
	})
}

func handleTramePasses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "les passes se lisent par un GET", Recu: r.Method, Attendu: http.MethodGet, Champ: "(méthode)", Remediable: true})
		return
	}
	trameID := strings.TrimSpace(r.URL.Query().Get(cleRenduTrameID))
	lu := passesDeLaTrame(trameID)
	rendu := make([]map[string]any, 0, len(lu))
	for _, x := range lu {
		rendu = append(rendu, map[string]any{
			cleRenduPasseID: x.ID,
			cleRenduTrameID: x.TrameID,
			cleRenduEtat:    x.Etat,
			"debut_le":      x.DebutLe,
			"fin_le":        x.FinLe,
			"etapes":        len(x.Etapes),
			"motif":         motifDeLaPasse(x),
		})
	}
	if trameID != "" {
		if _, ok := trameDuMagasin(trameID); !ok {
			sendJSON(w, http.StatusNotFound, ClusterErreur{Code: "trame_inconnue", Message: "aucune trame rangée sous cet identifiant", Recu: trameID, Attendu: "un identifiant de la liste des trames", Champ: cleRenduTrameID, Remediable: true})
			return
		}
	}
	sendJSON(w, http.StatusOK, map[string]any{cleRenduPasses: rendu, "passes_total": len(rendu)})
}

func motifDeLaPasse(x *trame.Execution) string {
	if x.Erreur != nil {
		return x.Erreur.Code + " : " + x.Erreur.Message
	}
	if len(x.Etapes) > 0 {
		return x.Etapes[len(x.Etapes)-1].Motif
	}
	return ""
}

func handleTrameReglages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sendJSON(w, http.StatusOK, map[string]any{cleRenduReglages: nomDesReglages(), "reglages_total": len(nomDesReglages())})
	case http.MethodPost:
		var demande struct {
			Nom    string `json:"nom"`
			Valeur string `json:"valeur"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsTrame)).Decode(&demande); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: cleRefusCorpsIllisible, Message: "le réglage n'est pas du JSON", Recu: err.Error(), Attendu: `{"nom": "…", "valeur": "…"}`, Champ: "(corps)", Remediable: true})
			return
		}
		if e := poserLeReglage(demande.Nom, demande.Valeur); e != nil {
			sendJSON(w, codeHTTPDuRefusDeLaTrame(e), *e)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{cleRenduReglageNom: strings.TrimSpace(demande.Nom), cleRenduJouee: true})
	default:
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "les secrets se lisent par un GET et se posent par un POST", Recu: r.Method, Attendu: "GET ou POST", Champ: "(méthode)", Remediable: true})
	}
}
