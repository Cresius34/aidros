package aidros

import (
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
	for _, jouable := range []string{"comfy_image", "comfy_infos", "aidros_voisin"} {
		if !trame.TypeEstExecutable(jouable) {
			t.Errorf("le nœud %q est annoncé sans exécutant après assemblage : sa voie HTTP ne s'est pas posée", jouable)
		}
	}

	// Et l'aveu : la voie du moteur et celle de la boîte mail ne sont pas posées
	// sur ce poste. Un nœud sans voie doit rester annoncé, jamais « jouable ».
	for _, annonce := range []string{"moteur", "mail_lit", "mail_ecrit"} {
		if trame.TypeEstExecutable(annonce) {
			t.Errorf("le nœud %q passe pour jouable alors qu'aucune voie ne lui est posée : la carte promettrait un nœud qui ne tourne pas", annonce)
		}
	}
}
