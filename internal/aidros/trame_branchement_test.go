package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/cresius34/aidros/internal/trame"
)

// Le branchement des trames : la 17/12 a tisse le paquet et pose ses routes, et
// /api/trames rendait 404 sur le poste. Commis, branché et servi sont trois états
// distincts ; ce filet juge le deuxième, que les 41 filets du paquet laissaient
// ouverts. Il lit web_server.go par son nom, comme les six filets du cluster avant
// lui : un handler sans appelant est du code mort que le linker emporte.

func TestLesRoutesDesTramesSontDeclareesEtGardees(t *testing.T) {
	brut, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	source := string(brut)

	attendus := map[string]string{
		`api("/api/trames"`:         "handleTrames",
		`api("/api/trame/types"`:    "handleTrameTypes",
		`api("/api/trame/tisser"`:   "handleTrameTisse",
		`api("/api/trame/passes"`:   "handleTramePasses",
		`api("/api/trame/reglages"`: "handleTrameReglages",
	}

	lignes := strings.Split(source, "\n")
	for chemin, manege := range attendus {
		trouvable := false
		for _, l := range lignes {
			if strings.Contains(l, chemin) {
				trouvable = true
				if !strings.Contains(l, manege) {
					t.Errorf("%s ne pointe pas sur %s : %s", chemin, manege, strings.TrimSpace(l))
				}
			}
		}
		if !trouvable {
			t.Errorf("%s n'est pas déclarée par api() : la route serait du code mort, et le poste rendrait 404", chemin)
		}
	}

	// La protection par la clé de pilotage : api() est la fermeture qui l'ajoute.
	// mux.HandleFunc nu, ce serait une porte ouverte sur les secrets du poste.
	for _, l := range lignes {
		if strings.Contains(l, `mux.HandleFunc("/api/trame`) {
			t.Errorf("une route des trames est posée par mux.HandleFunc nu, hors de la clé de pilotage : %s", strings.TrimSpace(l))
		}
	}
}

func TestLAssemblageDesTramesEstDemarreParLeServeur(t *testing.T) {
	mux := corpsDeFonction(t, "web_server.go", "newWebMux")
	if !strings.Contains(mux, "assemblerLesTrames()") {
		t.Fatal("assemblerLesTrames n'est pas appelé par newWebMux : le registre des nœuds resterait vide sur le poste, et la carte n'aurait rien à afficher")
	}
}

// TestLesSeptPoseursSontAppels ferme le trou du 22/11 : un symbole inutilisé est
// soit du code mort, soit un routage perdu. Les sept enregistreurs vivaient dans
// trame_voies.go sans aucun appelant de production.
func TestLesSeptPoseursSontAppels(t *testing.T) {
	corps := corpsDeFonction(t, "trame_voies.go", "assemblerLesTrames")
	poseurs := []string{
		"trame.EnregistrerLesTypesDeBase()",
		"trame.EnregistrerLesTypesDeLaLogique()",
		"EnregistrerLesTypesDeComfy()",
		"EnregistrerLeTypeDesAidros()",
		"EnregistrerLesTypesDeLaBoiteMail()",
		"PoserLesVoiesDeLaBoiteMail(",
		"PoserLAppelDuMoteurDeLaTrame(",
	}
	for _, p := range poseurs {
		if !strings.Contains(corps, p) {
			t.Errorf("l'assemblage n'appelle pas %s : les nœuds correspondants ne seraient jamais déclarés", p)
		}
	}
}

// TestLAssemblageRemplitLeRegistre joue l'assemblage et relit ce qu'il produit.
// Le plancher est la MESURE du 17/12 : 21 types au registre (7 de base, 8 de
// logique, 2 Comfy, 1 voisin, 2 mail, 1 moteur). Il n'est pas « le bon nombre pour
// toujours » : il est là pour que le silence d'un poseur qui ne tourne pas soit
// bruyant, un ensemble presque vide se lisant comme un succès.
func TestLAssemblageRemplitLeRegistre(t *testing.T) {
	assemblerLesTrames()

	lu := trame.TypesDuRegistre()
	if len(lu) < 21 {
		t.Fatalf("le registre rend %d types après assemblage, attendu au moins 21 : un poseur ne tourne pas", len(lu))
	}

	nommés := map[string]bool{}
	for _, tp := range lu {
		nommés[tp.Type] = true
	}
	for _, want := range []string{
		"entree", "texte", "sortie",
		"trier", "filtrer", "compter",
		"comfy_image", "comfy_infos",
		"aidros_voisin",
		"moteur",
		"mail_lit", "mail_ecrit",
	} {
		if !nommés[want] {
			t.Errorf("le type %q n'est pas au registre après assemblage", want)
		}
	}

	// La voie des nœuds du monde se pose à l'assemblage : HTTP, donc jouable ici.
	// Le moteur du poste est jouable lui aussi : sa voie s'est posée, elle appelle
	// l'API OpenAI compatible que le poste sert déjà.
	for _, jouable := range []string{"comfy_image", "comfy_infos", "aidros_voisin", "moteur"} {
		if !trame.TypeEstExecutable(jouable) {
			t.Errorf("le nœud %q est annoncé sans exécutant après assemblage : sa voie ne s'est pas posée", jouable)
		}
	}

	// Et l'aveu : la voie de la boîte mail n'est pas posée sur ce poste. Un nœud
	// sans voie doit rester annoncé, jamais « jouable ».
	for _, annonce := range []string{"mail_lit", "mail_ecrit"} {
		if trame.TypeEstExecutable(annonce) {
			t.Errorf("le nœud %q passe pour jouable alors qu'aucune voie ne lui est posée : la carte promettrait un nœud qui ne tourne pas", annonce)
		}
	}
}

// TestLInventaireDesBriquesNommeSesConnecteurs joue la demande du 18/12 : « créer
// un inventaire de briques avec leurs connecteurs, liaisons de déclencheur/action ».
// L'inventaire n'est pas un document à part : c'est le registre, et il était déjà
// à moitié écrit (type, intitulé, description, entrées, sorties, réglages, effet,
// assurance). Deux pièces manquaient, mesurées sur le poste par
// GET /api/trame/types : la CATEGORIE — la page les inventait dans son propre
// tableau, donc une brique ajoutée au registre sortait sous « autre » sans que
// personne le sache — et « voit_la_liste », au contrat et servi au moteur par
// metier.go, mais rendu par aucune voie.
func TestLInventaireDesBriquesNommeSesConnecteurs(t *testing.T) {
	assemblerLesTrames()

	lu := trame.TypesDuRegistre()
	if len(lu) < 21 {
		t.Fatalf("le registre rend %d types, attendu au moins 21 : un poseur ne tourne pas", len(lu))
	}

	categories := map[string]int{}
	for _, tp := range lu {
		switch tp.Categorie {
		case trame.CategorieDeclencheur, trame.CategorieBase, trame.CategorieLogique, trame.CategorieMonde:
			categories[tp.Categorie]++
		case trame.CategorieAutre, "":
			t.Errorf("la brique %q tombe en « %s » : toute brique du registre doit être nommée par une catégorie, sinon la palette la range ailleurs sans le dire", tp.Type, tp.Categorie)
		default:
			t.Errorf("la brique %q porte la catégorie inconnue %q", tp.Type, tp.Categorie)
		}

		if strings.TrimSpace(tp.Intitule) == "" {
			t.Errorf("la brique %q n'a pas d'intitulé : un inventaire sans noms ne se lit pas", tp.Type)
		}
		if strings.TrimSpace(tp.Description) == "" {
			t.Errorf("la brique %q n'a pas de description", tp.Type)
		}

		// Les connecteurs. EnregistrerTypeNoeud remplace une liste de ports nue
		// par le port unique (« entree », « sortie ») : donc toute brique du
		// registre a au moins un port nommé des deux côtés, et « entree » elle-
		// même en déclare un. Une brique sans port d'entrée ne pourrait rien
		// recevoir ; sans sortie, son rendu n'atteindrait personne — c'est la
		// règle de la machine à états du dépôt, ce qui n'est pas écrit ne se
		// joue pas (distribuer).
		if len(tp.Entrees) == 0 {
			t.Errorf("la brique %q ne déclare aucune entrée : posée dans une trame, aucun lien ne pourrait y aboutir", tp.Type)
		}
		if len(tp.Sorties) == 0 {
			t.Errorf("la brique %q ne déclare aucune sortie : son rendu n'atteindrait personne", tp.Type)
		}
		for _, p := range tp.Entrees {
			if strings.TrimSpace(p) == "" {
				t.Errorf("la brique %q déclare une entrée vide", tp.Type)
			}
		}
		for _, p := range tp.Sorties {
			if strings.TrimSpace(p) == "" {
				t.Errorf("la brique %q déclare une sortie vide", tp.Type)
			}
		}
	}

	// Les quatre catégories sont peuplées : une catégorie vide ne se voit pas
	// dans un total, la palette afficherait trois boutons et une brique de moins.
	for _, c := range []string{trame.CategorieDeclencheur, trame.CategorieBase, trame.CategorieLogique, trame.CategorieMonde} {
		if categories[c] == 0 {
			t.Errorf("aucune brique ne se range en « %s »", c)
		}
	}
	if categories[trame.CategorieDeclencheur] != 1 {
		t.Errorf("le canevas ne se déclenche que par « entree » : %d briques catégorisées en déclencheur", categories[trame.CategorieDeclencheur])
	}

	// La route est la bouche de l'inventaire : une pièce au contrat que nulle voie
	// ne rend reste invisible à la page et à l'outil du chat.
	rendu := httptest.NewRecorder()
	handleTrameTypes(rendu, httptest.NewRequest(http.MethodGet, "/api/trame/types", nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET /api/trame/types : %d — %s", rendu.Code, rendu.Body.String())
	}
	var vues map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &vues); err != nil {
		t.Fatalf("relire le registre : %v", err)
	}
	envoyes := listeSousCle(t, vues, "types")
	if len(envoyes) < 21 {
		t.Fatalf("la route rend %d briques, attendu au moins 21", len(envoyes))
	}
	for _, e := range envoyes {
		obj, ok := e.(map[string]any)
		if !ok {
			t.Fatalf("une brique rendue n'est pas un objet : %T", e)
		}
		if c, ok := obj["categorie"].(string); !ok || strings.TrimSpace(c) == "" {
			t.Errorf("la brique %v est rendue sans catégorie : la page devrait l'inventer", obj["type"])
		}
		for _, cle := range []string{"entrees", "sorties", "reglages", "effet", "voit_la_liste", "assurance", "jouable_sur_ce_poste"} {
			if _, ok := obj[cle]; !ok {
				t.Errorf("la brique %v est rendue sans %q : l'inventaire a un trou", obj["type"], cle)
			}
		}
	}

	// La page ne doit plus inventer sa propre liste : c'est le registre qui range.
	page := lireLaPageDeLOrchestrateur(t)
	if strings.Contains(page, "var CATS=[") {
		t.Error("la page redéclare son tableau de catégories : une brique ajoutée au registre sortirait sous « autre » sans que personne le sache")
	}
	if !strings.Contains(page, "tp.categorie") {
		t.Error("la page ne lit plus tp.categorie : elle ne se nourrirait pas de l'inventaire du registre")
	}
}
