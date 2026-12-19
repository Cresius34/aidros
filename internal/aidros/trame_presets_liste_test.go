package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Le réglage « modele » du nœud Moteur local se choisit dans les presets du poste
// (ordre de Julien, séance du 18/12 : « le menu lit la liste, pose une entrée
// preset actif, et pour créer il mène à l'endroit qui crée déjà — un seul
// écriveur »). Trois maillons, chacun ouvert avant lui :
//
//  1. Le contrat : un type de réglage qui dit « liste », une source qui nomme la
//     liste vivante, une entrée vide qui vaut « le preset actif ».
//  2. La route : la clé du contrat garnie à la demande. Une clé déclarée que nulle
//     voie ne remplit est le défaut que la mission 07 a nommé trois fois.
//  3. La page : elle dessine la liste qu'elle a reçue et ne redemande pas la
//     donnée par elle-même, sinon la même liste a deux voies (la leçon de la
//     colonne des tâches, retirée la veille pour exactement ce doublon).

func reglagesDeLaBriqueDuMoteur(t *testing.T) []map[string]any {
	t.Helper()
	rendu := httptest.NewRecorder()
	handleTrameTypes(rendu, httptest.NewRequest(http.MethodGet, "/api/trame/types", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET /api/trame/types : %d — %s", rendu.Code, rendu.Body.String())
	}
	var lu map[string]any
	if e := json.Unmarshal(rendu.Body.Bytes(), &lu); e != nil {
		t.Fatalf("relire l'inventaire : %v", e)
	}
	for _, e := range listeSousCle(t, lu, "types") {
		obj, ok := e.(map[string]any)
		if !ok || obj["type"] != "moteur" {
			continue
		}
		l, ok := obj["reglages"].([]any)
		if !ok {
			t.Fatalf("la brique moteur est rendue sans réglages : %v", obj["reglages"])
		}
		out := make([]map[string]any, 0, len(l))
		for _, r := range l {
			if o, ok := r.(map[string]any); ok {
				out = append(out, o)
			}
		}
		return out
	}
	t.Fatalf("la brique moteur n'est pas rendue par la route")
	return nil
}

func reglageDuModele(t *testing.T) map[string]any {
	t.Helper()
	for _, r := range reglagesDeLaBriqueDuMoteur(t) {
		if r["nom"] == cleNoeudModele {
			return r
		}
	}
	t.Fatalf("le réglage %q n'est pas rendu par la route", cleNoeudModele)
	return nil
}

// TestLaRouteRendLesPresetsDuPoste joue le contrat jusqu'au JSON. Les étiquettes
// sont cherchées NOMMÉES, pas comptées contre ListPresets : la route appelle le
// même producteur, donc un compte apparié serait vert même si la route rendait
// les identifiants de fichier au lieu des étiquettes.
func TestLaRouteRendLesPresetsDuPoste(t *testing.T) {
	testHome(t)
	for _, e := range []struct{ nom, contenu string }{
		{"un", "# NAME=Preset du matin\nENGINE=moe\n"},
		{"deux", "# NAME=Preset du soir\nENGINE=moe\n"},
	} {
		if _, err := SavePreset("", e.contenu, ""); err == nil {
			continue
		} else if _, err := SavePreset(e.nom, e.contenu, ""); err != nil {
			t.Fatalf("poser le preset %q : %v", e.nom, err)
		}
	}
	assemblerLesTrames()

	reg := reglageDuModele(t)
	if reg["type"] != "liste" {
		t.Errorf("la route rend le type %v : la page ne dessinera pas une liste", reg["type"])
	}
	if reg["source"] != sourceDesPresetsDuPoste {
		t.Errorf("la route rend la source %v : la page ne saurait pas d'où vient la liste", reg["source"])
	}
	if reg["entree_vide"] != true {
		t.Error("la route ne rend pas entree_vide : le preset actif du poste ne serait pas un choix")
	}

	options, ok := reg["options"].([]any)
	if !ok {
		t.Fatalf("la route rend %v pour options, attendu une liste", reg["options"])
	}
	lues := make([]string, 0, len(options))
	for _, o := range options {
		if s, ok := o.(string); ok {
			lues = append(lues, s)
		}
	}
	tout := strings.Join(lues, "\n")
	for _, voulu := range []string{"Preset du matin", "Preset du soir"} {
		if !strings.Contains(tout, voulu) {
			t.Errorf("l'étiquette %q n'est pas dans la liste rendue : %v", voulu, lues)
		}
	}
	if len(lues) != 2 {
		t.Errorf("la route rend %d options, attendu 2 : %v", len(lues), lues)
	}
}

// TestUnPresetAjouteEntreDeuxDemandesSeLit : la liste est lue à la demande, pas
// figée au premier appel. Un preset créé après la première demande doit être dans
// la seconde, sinon l'humain crée un preset et le voit refusé jusqu'au
// redémarrage du poste.
func TestUnPresetAjouteEntreDeuxDemandesSeLit(t *testing.T) {
	testHome(t)
	if _, e := SavePreset("un", "# NAME=Le premier\nENGINE=moe\n", ""); e != nil {
		t.Fatalf("poser le premier preset : %v", e)
	}
	assemblerLesTrames()

	nb := func() int {
		o, ok := reglageDuModele(t)["options"].([]any)
		if !ok {
			t.Fatalf("la route ne rend pas une liste d'options")
		}
		return len(o)
	}
	avant := nb()
	if _, e := SavePreset("deux", "# NAME=Le second\nENGINE=moe\n", ""); e != nil {
		t.Fatalf("poser le second preset : %v", e)
	}
	apres := nb()
	if apres != avant+1 {
		t.Errorf("après un preset ajouté, la route rend %d options, attendu %d : la liste serait figée au premier appel", apres, avant+1)
	}
}

// TestGarnirNeReplaitPasLeRegistre ferme le piège de la copie superficielle :
// TypesDuRegistre rend une copie du type, mais son tableau de réglages partage la
// mémoire du registre. Écrire dedans rendrait juste la PREMIÈRE demande et
// laisserait la liste en place quand le preset change — le pire des faux, parce
// qu'un premier contrôle passerait.
func TestGarnirNeReplaitPasLeRegistre(t *testing.T) {
	testHome(t)
	if _, e := SavePreset("un", "# NAME=Le seul\nENGINE=moe\n", ""); e != nil {
		t.Fatalf("poser le preset : %v", e)
	}
	assemblerLesTrames()

	tp, trouve := typeDuRegistreDuMoteur()
	if !trouve {
		t.Fatalf("le nœud du moteur n'est pas au registre")
	}
	dansLeRegistre := func() int {
		lu, _ := typeDuRegistreDuMoteur()
		for _, r := range lu.Reglages {
			if r.Nom == cleNoeudModele {
				return len(r.Options)
			}
		}
		return -1
	}
	if n := dansLeRegistre(); n != 0 {
		t.Fatalf("le registre porte déjà %d options : garnir écrirait dans sa mémoire", n)
	}

	garnis := garnirLesListesDuRegistre(tp.Reglages)
	trouveGarni := false
	for _, r := range garnis {
		if r.Nom != cleNoeudModele {
			continue
		}
		trouveGarni = true
		if len(r.Options) == 0 {
			t.Fatal("garnir ne rend aucune option")
		}
	}
	if !trouveGarni {
		t.Fatalf("le réglage %q a disparu de la garniture", cleNoeudModele)
	}
	if n := dansLeRegistre(); n != 0 {
		t.Errorf("le registre porte %d options après garniture : la copie superficielle a été écrite, la liste ne se relirait plus à la demande", n)
	}
}

// TestLaPageLitLaListeRecueEtNeRedemandePasLaDonnee juge le troisième maillon.
// Les deux moitiés se jugent : la page doit se nourrir de l'option rendue par le
// registre, et ne pas rouvrir /api/presets pour son propre compte. Deux voies vers
// la même liste, c'est le doublon pour lequel la colonne des tâches est partie la
// veille.
func TestLaPageLitLaListeRecueEtNeRedemandePasLaDonnee(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	// Les voies d'appel, AVEC leur forme, pas les mots nus : `.options` vit aussi
	// sous le sélecteur de langue (`se.options.length`), donc le mot nu serait vert
	// même si la page cessait de lire la liste du registre (leçon de la mission 07,
	// « une chaîne qui vit à deux endroits satisfait un test qui n'en vise qu'un »).
	for _, voie := range []string{"(r&&r.options)||[]", "r.source?optionsDuReglage(r)", "if(r.entree_vide)"} {
		if n := strings.Count(page, voie); n != 1 {
			t.Errorf("la page ne porte pas la voie %q exactement une fois (vue %d) : elle ne se nourrirait pas de la liste que le registre garnit", voie, n)
		}
	}
	for _, appelee := range []string{"api('/api/presets')", "/orchestrateur/presets"} {
		if strings.Contains(page, appelee) {
			t.Errorf("la page redemande la liste par %s : deux voies pour une seule donnée", appelee)
		}
	}

	for _, porte := range []string{`onclick="allerAuxPresets()"`, "postMessage({aide:'mobius',geste:'presets'}"} {
		if !strings.Contains(page, porte) {
			t.Errorf("la page ne pose pas %s : créer un preset n'aurait aucune porte, l'humain rerectuerait une étiquette", porte)
		}
	}
}

// TestLaPorteDesPresetsEstVivanteDansLeParent juge la moitié parent du pont. Un
// message sans écouteur part dans le vide sans un bruit : la page aurait l'air
// d'ouvrir quelque chose et n'ouvrirait rien. Le geste nommé doit donc se lire
// dans le JS du parent, branché sur la fonction du dépôt qui crée déjà.
func TestLaPorteDesPresetsEstVivanteDansLeParent(t *testing.T) {
	parent := sourceJs(t, "26-onglets.js")

	for _, piece := range []string{"function ouvrirLaPorteDesPresets", "function initialiserLePontDuCalque", "addEventListener('message'"} {
		if !strings.Contains(parent, piece) {
			t.Errorf("le parent ne porte pas %s : le geste de la page n'aurait personne pour le recevoir", piece)
		}
	}
	// Le pont doit être BRANCHÉ, pas seulement écrit : une fonction que nul
	// n'appelle est du code mort que le linker emporte (la règle du 22/11, jouée
	// sur les sept poseurs des trames).
	if !strings.Contains(parent, "initialiserLePontDuCalque();") {
		t.Error("le pont n'est pas appelé : la page enverrait son geste dans le vide, sans un bruit")
	}
	// Les deux côtés doivent nommer le geste IDENTIQUEMENT. Sans cette assertion,
	// renommer le geste du parent laissait le filet vert et la porte muette.
	if !strings.Contains(parent, "geste !== 'presets'") {
		t.Error("le parent ne nomme plus le geste « presets » : la page l'enverrait sous un nom que personne n'écoute")
	}
	if !strings.Contains(parent, "window.location.origin") {
		t.Error("le parent ne vérifie pas l'origine du message : une page posée ailleurs commanderait le menu de l'application")
	}
	if !strings.Contains(parent, "addPreset()") {
		t.Error("le parent n'appelle pas addPreset : la porte mènerait à une seconde fenêtre de création, deux écriveurs du même preset")
	}
	if !strings.Contains(parent, "presets-details") {
		t.Error("le parent n'ouvre pas la section des presets : le bouton créé serait hors écran, dans une section repliée")
	}
	if strings.Contains(parent, "closeTab()") && strings.Contains(parent, "function ouvrirLaPorteDesPresets") {
		ouvre := parent[strings.Index(parent, "function ouvrirLaPorteDesPresets"):]
		if i := strings.Index(ouvre, "\n}"); i >= 0 {
			if strings.Contains(ouvre[:i], "closeTab()") {
				t.Error("la porte ferme le calque : la procédure en cours, que Mobius tient en mémoire, serait jetée avant d'être rangée")
			}
		}
	}
}

// TestLesQuatreClefsDeLaListeDansLesSeptLangues : la page sert sept langues, une
// clé manquante sort sous son propre nom, lisible par l'humain comme un défaut.
func TestLesQuatreClefsDeLaListeDansLesSeptLangues(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)
	blocs := blocsDeTRDeLaPage(t, page)

	cles := []string{"porte_presets", "reglage_presets_actif", "reglage_hors_liste", "presets_refus"}
	var absentes []string
	for _, langue := range languesDuDictionnaire {
		bloc, ok := blocs[langue]
		if !ok {
			absentes = append(absentes, langue+" (bloc introuvable)")
			continue
		}
		for _, cle := range cles {
			valeur, trouvee := valeurDeClePlate(bloc, cle)
			if !trouvee {
				absentes = append(absentes, langue+"."+cle)
				continue
			}
			if strings.TrimSpace(valeur) == "" {
				absentes = append(absentes, langue+"."+cle+" (vide)")
			}
		}
	}
	if len(absentes) > 0 {
		t.Errorf("%d absences sur %d : %v", len(absentes), 4*len(languesDuDictionnaire), absentes)
	}

	if _, trouvee := valeurDeClePlate(blocs["fr"], "reglage_presets_charge"); trouvee {
		t.Error("reglage_presets_charge survit : la page ne redemande plus la liste, plus personne ne peut afficher ce motif")
	}
}

// TestLaPageNeRedemandePasCeQueLeRegistreRend ferme la voie que j'ai faite puis
// défaite dans la séance : charger les presets par un appel propre à la page, en
// plus de ceux que la route du registre rend déjà.
func TestLaRouteDesTypesNeRendPasLesPresetsDeuxFois(t *testing.T) {
	testHome(t)
	if _, e := SavePreset("un", "# NAME=Le seul\nENGINE=moe\n", ""); e != nil {
		t.Fatalf("poser le preset : %v", e)
	}
	assemblerLesTrames()

	rendu := httptest.NewRecorder()
	handleTrameTypes(rendu, httptest.NewRequest(http.MethodGet, "/api/trame/types", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET /api/trame/types : %d", rendu.Code)
	}
	lu := rendu.Body.String()
	n := strings.Count(lu, "Le seul")
	if n != 1 {
		t.Errorf("l'étiquette du preset apparaît %d fois dans l'inventaire, attendu 1 : la liste serait rendue par deux voies", n)
	}
}
