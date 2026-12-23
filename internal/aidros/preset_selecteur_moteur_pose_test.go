package aidros

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Le sélecteur de preset et la veille du control tiennent sur une même donnée : le
// dossier posé porte un millésime de moteur et un millésime de control, et ils ne
// concordent pas (mesuré 22/12 : strata-0.1.88-hip/VERSION dit 0.1.90). Un seul
// champ les confondrait, et le sélecteur écrirait des chemins que le moteur refuse.

func goDuPaquet(t *testing.T, nom string) string {
	t.Helper()
	b, err := os.ReadFile(nom)
	if err != nil {
		t.Fatalf("lire %s : %v — le fichier a-t-il changé de nom ?", nom, err)
	}
	return string(b)
}

func TestLeControlDuDossierNestPasLeMillessimeDuMoteur(t *testing.T) {
	poses := []moteurStrataPose{
		{Mill: "0.1.90", Dossier: "strata-nemochonk-0-1-90-hip", Control: "0.1.90"},
		{Mill: "0.1.84", Dossier: "strata-0.1.84-hip", Control: "0.1.84"},
		{Mill: "0.1.88", Dossier: "strata-0.1.88-hip", Control: ""},
	}

	if got := controlDuMoteurServi(poses, "0.1.88", "0.1.84"); got != "" {
		t.Errorf("control %q pour le moteur sans VERSION : l'absence doit rester l'absence, jamais un millésime invente", got)
	}
	if got := controlDuMoteurServi(poses, "0.1.84", "0.1.90"); got != "0.1.84" {
		t.Errorf("control %q, 0.1.84 attendu : le moteur servi commande, pas l'epingle", got)
	}
	if got := controlDuMoteurServi(poses, "", "0.1.84"); got != "0.1.84" {
		t.Errorf("control %q, 0.1.84 attendu : sans moteur servi, l'epingle sert de repli", got)
	}
	if got := controlDuMoteurServi(poses, "0.1.72", "0.1.84"); got != "" {
		t.Errorf("control %q pour un moteur absent du disque : rien ne doit etre affirmé", got)
	}
	if got := controlDuMoteurServi(poses, "", ""); got != "" {
		t.Errorf("control %q sans moteur servi ni epingle", got)
	}
}

func TestLaVeilleDuControlNeParleQueDunPublicatif(t *testing.T) {
	for _, cas := range []struct {
		nom     string
		pose    string
		dernier string
		veut    string
	}{
		{"poste a jour", "0.1.90", "0.1.90", ""},
		{"poste devant", "0.1.90", "0.1.88", ""},
		{"rien pose", "", "0.1.90", ""},
		{"feed muet", "0.1.90", "", ""},
		{"un cran devant", "0.1.88", "0.1.90", "control Strata 0.1.90 publié, le poste pose le 0.1.88"},
		{"dizaines", "0.1.9", "0.1.10", "control Strata 0.1.10 publié, le poste pose le 0.1.9"},
	} {
		got := avisVeilleControlStrata(cas.pose, cas.dernier)
		if got != cas.veut {
			t.Errorf("%s : avis %q, %q attendu", cas.nom, got, cas.veut)
		}
	}
}

// TestLeControlEstRenduCoteVue : le sélecteur du preset ne peut pas deviner le
// millésime depuis le nom du dossier — c'est justement ce que le disque dément.
// La donnée doit sortir de l'API.
func TestLeControlEstRenduCoteVue(t *testing.T) {
	brut, err := json.Marshal(moteurStrataPose{
		Mill: "0.1.88", Dossier: "strata-0.1.88-hip", Control: "0.1.90",
		Backend: "hip", Configs: []string{"strata-nemochonk-ultra.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]any
	if err = json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	for _, cle := range []string{"mill", "dossier", "control", "backend", "configs"} {
		if _, ok := rendu[cle]; !ok {
			t.Errorf("la cle JSON %q est absente : la vue ne la lira jamais", cle)
		}
	}
	if rendu["control"] != "0.1.90" {
		t.Errorf("control rendu %v, 0.1.90 attendu", rendu["control"])
	}

	vide, err := json.Marshal(moteurStrataPose{Mill: "0.1.72"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(vide), "dossier") || strings.Contains(string(vide), "control") {
		t.Errorf("un moteur sans lecture rend %s : l'absence doit etre une cle absente, pas une cle vide", vide)
	}
}

// TestLaVeilleDuControlNeBloquePasLeStatut : /api/status est frappe toutes les
// quelques secondes. Descendre le feed du fabricant sur la ligne de la requete y
// mettrait le reseau : le relevé part derriere, la reponse rend le dernier avis.
func TestLaVeilleDuControlNeBloquePasLeStatut(t *testing.T) {
	goSrc := goDuPaquet(t, "moteur_veille_control.go")

	releve := corpsFonction(t, goSrc, "func releverControlStrata(")
	if !strings.Contains(releve, "lireFeedStrataADistance()") {
		t.Error("releverControlStrata ne descend plus le feed : la veille n'aurait rien a comparer")
	}

	lue := corpsFonction(t, goSrc, "func avisControlStrata(")
	if !strings.Contains(lue, "go releverControlStrata(") {
		t.Error("avisControlStrata ne lance plus le relevé en arriere-plan : /api/status attendrait le reseau")
	}
	if strings.Contains(lue, "lireFeedStrataADistance()") {
		t.Error("avisControlStrata descend lui-meme le feed : la requete de statut serait bloquee par le reseau")
	}
	if !strings.Contains(lue, "veilleControlStrata.Avis") {
		t.Error("avisControlStrata ne rend plus l'avis du dernier relevé")
	}

	statut := goDuPaquet(t, "web_api.go")
	i := strings.Index(statut, "func handleStatus(")
	if i < 0 {
		t.Fatal("handleStatus introuvable dans web_api.go")
	}
	corps := statut[i:]
	if j := strings.Index(corps, "\nfunc "); j > 0 {
		corps = corps[:j]
	}
	if !strings.Contains(corps, "avisControlStrata(") {
		t.Error("handleStatus n'assemble plus l'avis du control : la veille ne serait jamais affichee")
	}
}

// TestLEditeurDePresetChoisitLeMoteurPose : basculer le moteur d'un preset doit
// réécrire les trois chemins ensemble. Un seul des trois suivi laisserait le
// preset sur un mélange de deux moteurs, et le préflight refuserait sans le dire.
func TestLEditeurDePresetChoisitLeMoteurPose(t *testing.T) {
	js := sourceJs(t, "07-models.js")

	choix := corpsFonction(t, js, "function onMoeMoteur(")
	for _, cle := range []string{"MOE_SOURCE", "MOE_PYTHON", "MOE_CONFIG", "MOE_BACKEND"} {
		if !strings.Contains(choix, "'"+cle+"'") {
			t.Errorf("onMoeMoteur ne reecrit plus %s : le preset garderait un chemin de l'autre moteur", cle)
		}
	}
	if !strings.Contains(choix, "moeGardeConfig(") {
		t.Error("onMoeMoteur ne garde plus la configuration : changer de moteur effacerait le choix de l'humain")
	}

	garde := corpsFonction(t, js, "function moeGardeConfig(")
	if !strings.Contains(garde, "toLowerCase") || !strings.Contains(garde, "configs.some") {
		t.Error("moeGardeConfig ne confronte plus le nom du preset aux configurations du moteur")
	}

	lue := corpsFonction(t, js, "async function populateBackend(")
	if !strings.Contains(lue, "lc.moteurs") {
		t.Error("populateBackend ne lit plus lc.moteurs : le selecteur n'aurait aucune matiere")
	}
	synchro := corpsFonction(t, js, "function syncMoeEngineView(")
	if !strings.Contains(synchro, "'eng-moe'") {
		t.Error("syncMoeEngineView ne pose plus la classe eng-moe : les lignes llama.cpp resteraient a l'ecran")
	}

	gabarit := sourceGabaritDeLInterface(t)
	for _, id := range []string{`id="m-moe-moteur"`, `id="m-moe-config"`, `id="m-moe-note"`, `id="m-moe-engine"`} {
		if n := strings.Count(gabarit, id); n != 1 {
			t.Errorf("%s : %d exemplaire(s), 1 attendu", id, n)
		}
	}
	// Un select, pas un champ de saisie : compter l'identifiant ne suffisait pas,
	// un champ en lecture seule l'aurait porte aussi et n'aurait rien laisse choisir.
	for _, choix := range []string{`<select id="m-moe-moteur" onchange="onMoeMoteur()">`, `<select id="m-moe-config" onchange="onMoeConfig()">`} {
		if !strings.Contains(gabarit, choix) {
			t.Errorf("le gabarit ne porte plus %s : le choix du moteur ne serait plus un choix", choix)
		}
	}
	for _, cle := range []string{"preset.engine_moe_heading", "preset.engine_moe_config_heading"} {
		if !strings.Contains(gabarit, `data-i18n="`+cle+`"`) {
			t.Errorf("le gabarit ne porte plus data-i18n=%s : la ligne serait figee en francais", cle)
		}
	}

	css := litLaSource(t, "styles.css")
	// La base qui cache le bloc, et la regle qui le montre : les deux, dans cet
	// ordre. Sans la base, le bloc sortirait devant un preset llama.cpp ; sans la
	// regle, il resterait cache partout. C'est le motif deja employe pour la rangee
	// EXL3, et le seul qui gagne contre un style en ligne.
	if i := strings.Index(css, "#m-moe-engine{display:none}"); i < 0 {
		t.Error("la regle de base qui cache #m-moe-engine est absente : le selecteur sortirait devant un preset llama.cpp")
	} else if j := strings.Index(css, "#modal.eng-moe #m-moe-engine{display:block}"); j < 0 {
		t.Error("la regle CSS du bloc MoE est absente : le selecteur resterait masque")
	} else if j < i {
		t.Error("la regle qui montre precede celle qui cache : la premiere serait ecrasee, le selecteur resterait masque")
	}
	// La rangee des reglages ne se cache plus : elle porte le contexte, que notre
	// Go descend a Strata (--max-context). La cacher retirait de l'ecran la seule
	// variable du preset que Strata lit.
	for _, id := range []string{"#m-model-row", "#m-gpu-group", "#m-backend-custom"} {
		if !strings.Contains(css, "#modal.eng-moe "+id) {
			t.Errorf("la regle CSS #modal.eng-moe %s est absente : les lignes de l'autre moteur resteraient a l'ecran", id)
		}
	}
	if strings.Contains(css, "#modal.eng-moe #m-settings-row") {
		t.Error("#m-settings-row est cache devant un preset MoE : la seule variable que Strata lit disparait de l'editeur")
	}
}

// TestLeCheminDuPresetGardeSonSeparateur : les presets du disque sont écrits avec
// des antislipotes. Ecrire des barres obliques ne casserait pas le Go, qui accepte
// les deux, mais rendrait un preset dissemblable de ses voisins.
func TestLeCheminDuPresetGardeSonSeparateur(t *testing.T) {
	js := sourceJs(t, "07-models.js")

	sep := corpsFonction(t, js, "function moeSep(")
	if !strings.Contains(sep, "MOE_SOURCE") {
		t.Error("moeSep ne lit plus le preset : le separateur ne viendrait pas de la ligne qu'il reecrit")
	}
	choix := corpsFonction(t, js, "function onMoeMoteur(")
	if !strings.Contains(choix, "moeSep()") {
		t.Error("onMoeMoteur construit ses chemins sans moeSep : le separateur serait impose au lieu de suivi")
	}
	config := corpsFonction(t, js, "function onMoeConfig(")
	if !strings.Contains(config, "moeSep()") {
		t.Error("onMoeConfig construit son chemin sans moeSep")
	}
}
