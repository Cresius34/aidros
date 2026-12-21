package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// teteDeLaModaleMoe rend le début de la modale MoE, depuis son identifiant. Le
// gabarit porte un modal-head PAR modale : chercher dans tout le fichier satisferait
// le filet avec la tete d'une autre fenetre.
func teteDeLaModaleMoe(t *testing.T, gabarit string) string {
	t.Helper()
	const ancre = `id="moe-modal"`
	i := strings.Index(gabarit, ancre)
	if i < 0 {
		t.Fatalf("la modale MoE est introuvable dans le gabarit (ancre %s)", ancre)
	}
	fin := i + 1400
	if fin > len(gabarit) {
		fin = len(gabarit)
	}
	morce := gabarit[i:fin]
	if j := strings.Index(morce, `class="modal-head"`); j < 0 {
		t.Fatal("aucune tete de modale dans les 1400 octets qui suivent l'identifiant de la modale MoE")
	}
	return morce
}

// morceauDeBalise rend la balise qui commence à `ancre`, jusqu'à son chevron
// fermant. Un attribut se juge sur la balise qui le porte : la meme chaine vit
// souvent sur la balise voisine de la meme fenetre.
func morceauDeBalise(t *testing.T, gabarit, ancre string) string {
	t.Helper()
	i := strings.Index(gabarit, ancre)
	if i < 0 {
		t.Fatalf("ancre %q introuvable dans le gabarit", ancre)
	}
	fin := strings.Index(gabarit[i:], ">")
	if fin < 0 {
		t.Fatalf("la balise ouverte par %q n'est jamais fermée", ancre)
	}
	return gabarit[i : i+fin+1]
}

// TestLeSelecteurEstLEnTete : le sélecteur occupe la place du titre, dans la tête
// de la modale, et nulle part ailleurs. Deux exemplaires signifierait deux maîtres.
func TestLeSelecteurEstLEnTete(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)

	if n := strings.Count(gabarit, `id="moe-moteur"`); n != 1 {
		t.Errorf("le selecteur de moteur pose %d exemplaire(s) dans le gabarit, 1 attendue", n)
	}
	if n := strings.Count(gabarit, `onchange="moeChoisirMoteur()"`); n != 1 {
		t.Errorf("l'appel au choix du moteur apparait %d fois, 1 attendue", n)
	}

	tete := teteDeLaModaleMoe(t, gabarit)
	if !strings.Contains(tete, `id="moe-moteur"`) {
		t.Error("le selecteur de moteur n'est plus dans la tete de la modale MoE : il ne remplace plus le titre")
	}
	if strings.Contains(gabarit, `id="moe-modal-title"`) {
		t.Error("l'ancien titre est encore là : deux ecritures de la meme ligne")
	}

	// L'en-tête est un select : data-i18n seul écrirait son textContent et viderait
	// les options. Seule la variante avec data-i18n-attr pose une étiquette.
	//
	// Ancré sur la balise du selecteur, pas sur la tete : le bouton fermer voisin
	// porte la meme chaine data-i18n-attr="aria-label" et satisferait le filet.
	balise := morceauDeBalise(t, gabarit, `<select id="moe-moteur"`)
	if !strings.Contains(balise, `data-i18n-attr="aria-label"`) {
		t.Error("le selecteur de moteur n'a plus de data-i18n-attr : l'interface écraserait ses propres options")
	}
	if strings.Contains(balise, "data-i18n-html") {
		t.Error("le selecteur de moteur porte data-i18n-html : l'interface écrirait sa valeur en HTML et viderait les options")
	}

	// La leçon du 6/12 : un style absent ne casse rien, il rend la ligne laide.
	brut, err := os.ReadFile(filepath.Join("ui", "src", "styles.css"))
	if err != nil {
		t.Fatalf("ui/src/styles.css : %v", err)
	}
	if !strings.Contains(tete, `class="moe-titre"`) {
		t.Error("le selecteur de moteur ne porte plus la classe moe-titre")
	}
	if !strings.Contains(string(brut), ".moe-titre{") {
		t.Error("la regle CSS .moe-titre est absente : le selecteur de l'en-tete n'aurait aucun style")
	}
}

// TestLeSelecteurOffreLesMoteursPoses : chaque moteur que l'API rend doit être
// proposé, avec son millésime et sa forme, depuis le TABLEAU reçu.
func TestLeSelecteurOffreLesMoteursPoses(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	options := corpsFonction(t, js, "function moeOptionsMoteurs(")
	for _, attendu := range []string{
		"s.moteurs",
		"m.mill",
		"m.forme",
		"m.complet",
		"moeEngineLabel(m.mill)",
		"m.defaut",
	} {
		if !strings.Contains(options, attendu) {
			t.Errorf("moeOptionsMoteurs ne contient plus %q : le selecteur cesserait de nommer les moteurs que le disque possede", attendu)
		}
	}

	rempli := corpsFonction(t, js, "function moeRenderMoteurs(")
	if !strings.Contains(rempli, "moeOptionsMoteurs()") {
		t.Error("moeRenderMoteurs ne fabrique plus ses options depuis le tableau recu")
	}
	if !strings.Contains(rempli, "sel.disabled") {
		t.Error("moeRenderMoteurs ne verrouille plus le selecteur quand un seul moteur est pose")
	}

	choix := corpsFonction(t, js, "function moeMoteurChoisi(")
	if !strings.Contains(choix, "moeMoteur") || !strings.Contains(choix, "m.mill") {
		t.Error("moeMoteurChoisi ne retrouve plus le moteur par son millésime : la note parlerait d'un moteur que personne n'a choisi")
	}
}

// TestLeChoixDuMoteurEstEnvoyeALApi : basculer le selecteur doit redemander le
// panneau AVEC ce millésime. Sans le paramètre dans l'URL, le catalogue revient
// toujours du moteur épinglé et le contenu ne change pas.
func TestLeChoixDuMoteurEstEnvoyeALApi(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	demander := corpsFonction(t, js, "async function moeDemander(")
	if !strings.Contains(demander, "'moteur='+encodeURIComponent(moeMoteur)") {
		t.Error("moeDemander n'envoie plus le millésime choisi : l'API relirait toujours le moteur epingle")
	}
	if !strings.Contains(demander, "'backend='+encodeURIComponent(moeBackend)") {
		t.Error("moeDemander n'envoie plus l'acceleration choisie")
	}

	choisir := corpsFonction(t, js, "async function moeChoisirMoteur(")
	if !strings.Contains(choisir, "moeDemander()") {
		t.Error("moeChoisirMoteur ne redemande plus le panneau : son contenu resterait celui de l'autre moteur")
	}
	if !strings.Contains(choisir, "moeRemplir(") {
		t.Error("moeChoisirMoteur ne remplit plus le panneau apres la reponse")
	}

	charger := corpsFonction(t, js, "async function loadMoe(")
	if !strings.Contains(charger, "moeDemander()") {
		t.Error("loadMoe ne passe plus par moeDemander : il ignorerait le moteur choisi")
	}
}

// TestLaVeilleRelitLesDossiers : la fenêtre ouverte doit relire les dossiers moteur
// sans intervention, et doit cesser quand elle se ferme. Une veille qui survit à
// closeMoe continue de taper l'API pendant que la page est fermée.
func TestLaVeilleRelitLesDossiers(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	relire := corpsFonction(t, js, "async function moeRelireMoteurs(")
	if !strings.Contains(relire, "moeDemander()") {
		t.Error("moeRelireMoteurs ne relit plus l'API : la liste des dossiers ne bougerait plus")
	}
	if !strings.Contains(relire, ".moteurs") {
		t.Error("moeRelireMoteurs ne compare plus la liste des moteurs : il rechargerait a chaque tour")
	}

	veille := corpsFonction(t, js, "function moeVeilleDemarrer(")
	if !strings.Contains(veille, "setInterval(moeRelireMoteurs") {
		t.Error("moeVeilleDemarrer ne programme plus la relecture")
	}

	ouvre := corpsFonction(t, js, "async function openMoe(")
	if !strings.Contains(ouvre, "moeVeilleDemarrer()") {
		t.Error("openMoe ne demarre plus la veille : la liste des dossiers attendrait une réouverture")
	}
	if strings.Contains(ouvre, "moeTitre()") {
		t.Error("openMoe appelle encore moeTitre : la fonction n'existe plus, l'en-tête est le selecteur")
	}

	ferme := corpsFonction(t, js, "function closeMoe(")
	if !strings.Contains(ferme, "moeVeilleAnnuler()") {
		t.Error("closeMoe n'arrete plus la veille : l'API serait interrogée fenetre fermée")
	}
}

// TestLeChoixDuMoteurTientDansLaNote : la note doit distinguer le moteur complet du
// moteur incomplet. Un selecteur qui dirait « prêt » pour un moteur amputé enverrait
// installer 47 Go pour rien.
func TestLeChoixDuMoteurTientDansLaNote(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")
	i18n := sourceJs(t, "00a-i18n-data.js")

	note := corpsFonction(t, js, "function moeNoteMoteur(")
	for _, attendu := range []string{"m.complet", "'moe.moteur_pret'", "'moe.moteur_incomplet_note'", "m.mill"} {
		if !strings.Contains(note, attendu) {
			t.Errorf("moeNoteMoteur ne contient plus %q", attendu)
		}
	}

	for _, cle := range []string{"moe.moteur_label", "moe.moteur_incomplet", "moe.moteur_pret", "moe.moteur_incomplet_note"} {
		if n := strings.Count(i18n, `"`+cle+`"`); n != 7 {
			t.Errorf("cle %s : %d exemplaire(s), 7 langues attendues", cle, n)
		}
	}
}

// TestLaRouteLitLeMillessimeDemande : le selecteur envoie le millesime, encore faut-il
// que la route le lise et le transmette au catalogue. Un filet qui ne regarderait que
// le JS laisserait handleStrataMoe relire toujours le moteur epingle : la bascule
// aurait l'air de marcher et le panneau ne bougerait pas.
func TestLaRouteLitLeMillessimeDemande(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	goSrc := string(brut)

	route := corpsFonction(t, goSrc, "func handleStrataMoe(")
	if !strings.Contains(route, `q.Get("moteur")`) {
		t.Error("handleStrataMoe ne lit plus le parametre moteur : le panneau ignorerait le selecteur")
	}
	if !strings.Contains(route, "strataCatalogueDuMoteur(moteur, e.Backend)") {
		t.Error("handleStrataMoe ne transmet plus le millesime lu au catalogue du moteur : le selecteur n'aurait aucun effet")
	}
	if strings.Contains(route, "strataCatalogueGet()") {
		t.Error("handleStrataMoe appelle encore strataCatalogueGet : le moteur choisi serait ignore")
	}

	vivant, err := os.ReadFile(filepath.Join("backend_moe_catalogue_vivant.go"))
	if err != nil {
		t.Fatalf("backend_moe_catalogue_vivant.go : %v", err)
	}
	lit := corpsFonction(t, string(vivant), "func strataCatalogueDuMoteur(")
	if !strings.Contains(lit, "moteursStrataPoses()") {
		t.Error("strataCatalogueDuMoteur ne confronte plus le millesime aux moteurs poses sur le disque")
	}
	if !strings.Contains(lit, "strataCatalogueGet()") {
		t.Error("strataCatalogueDuMoteur n'a plus de repli sur le moteur epingle")
	}
}

// TestLaVueNeChoisitPasUneFamilleAbsenteDuMoteur : chaque moteur a ses familles.
// Rester sur une famille que le nouveau moteur ne declare pas laisse la modale sur
// une ligne morte, sans aucune taille a proposer.
func TestLaVueNeChoisitPasUneFamilleAbsenteDuMoteur(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	rempli := corpsFonction(t, js, "function moeRemplir(")
	if !strings.Contains(rempli, "!fams.some(f=>f.id===moeFam)") {
		t.Error("moeRemplir ne verifie plus que la famille choisie existe sur le moteur affiche : la modale resterait sur une famille de l'autre moteur")
	}
	if !strings.Contains(rempli, "moeRenderQuants(!!pickReco)") {
		t.Error("moeRenderQuants recoit un booleen non force : la quantite en cours dependrait du hasard")
	}

	choisir := corpsFonction(t, js, "async function moeChoisirMoteur(")
	if !strings.Contains(choisir, "moeRemplir(true)") {
		t.Error("moeChoisirMoteur ne demande plus instamment une recommandation : la quantite de l'autre moteur resterait affichee")
	}
}
