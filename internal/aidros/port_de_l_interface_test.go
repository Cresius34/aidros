package aidros

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestLePortDeclareSuitLEcouteurReel : le poste annonce au Hub le port où son
// interface écoute, pas le port qu'un réglage lui prêtait d'avance.
//
// Deux mesures, deux jours de suite. Le 15/12 : la ligne du registre restait
// figée au port du jour de l'appairage (18293 pour un poste à 18090). Le 16/12 :
// un poste bâti sur l'autre entrée écoutait 8090 — le défaut gravé dans son
// code — pendant que sa ligne annonçait 18090, le défaut du build portable.
// Deux défauts, deux voies, et le Hub plaçait des jobs sur une adresse que
// personne n'écoutait.
//
// Le filet du 15/12 compare la ligne du registre à portInterfaceDeclare() : il
// attrape une ligne figée, mais il reste VERT sur une déclaration fausse,puisqu'il la compare à elle-même. Ce qui manquait était l'écouteur.
//
// Le réglage et le port écouté sont ici FORCÉS À ÊTRE DISTINCTS. Les laisser
// coïncider satisferait la version d'avant (qui relisait le réglage) et rendrait
// le test vert sans rien juger.
func TestLePortDeclareSuitLEcouteurReel(t *testing.T) {
	parallelTestHome(t)
	avecBuildPortable(t)

	avant := portEcoule.Load()
	t.Cleanup(func() { portEcoule.Store(avant) })

	// 1. Avant toute écoute, c'est le réglage qui parle : le poste sait où il
	//    va s'établir avant d'y être.
	t.Setenv("AIDROS_UI_PORT", "18099")
	portEcoule.Store(0)
	if got := portInterfaceDeclare(); got != 18099 {
		t.Errorf("port déclaré avant l'écoute = %d, attendu 18099 : le réglage ne parle plus avant que l'écouteur ait répondu", got)
	}

	// 2. Une écoute réelle, sur un port que le réglage ne nomme pas.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("aucune écoute d'essai : %v", err)
	}
	defer ln.Close()
	noteLePortEcoule(ln.Addr())

	tcp, ok := ln.Addr().(*net.TCPAddr)
	if !ok || tcp.Port <= 0 {
		t.Fatalf("adresse d'écoute inexploitable : %v", ln.Addr())
	}
	if tcp.Port == 18099 {
		t.Fatalf("l'essai ne juge rien : le port écouté (%d) est le port réglé, les deux versions de la déclaration passeraient", tcp.Port)
	}

	if got := portInterfaceDeclare(); got != tcp.Port {
		t.Errorf("port déclaré au Hub = %d, attendu %d : la déclaration relit le réglage au lieu de l'écouteur, le Hub placera des jobs sur une adresse que personne n'écoutait", got, tcp.Port)
	}

	// 3. La page titre pareil : un humain lit cet onglet pour savoir laquelle de
	//    ses copies il a ouverte. Y inscrire le réglage, c'est lui montrer une
	//    adresse que son navigateur ne rechargerait pas.
	w := httptest.NewRecorder()
	handleIndex(w, httptest.NewRequest("GET", "http://127.0.0.1/", nil))
	if w.Code != 200 {
		t.Fatalf("page non servie : %d", w.Code)
	}
	titre := w.Body.String()
	if !strings.Contains(titre, "<title>Aidros "+displayVersion()+" · "+strconv.Itoa(tcp.Port)+"</title>") {
		if i, j := strings.Index(titre, "<title>"), strings.Index(titre, "</title>"); i >= 0 && j > i {
			titre = titre[i:j]
		}
		t.Errorf("le <title> ne nomme pas le port écouté %d : %s", tcp.Port, titre)
	}
}

// TestLesDeuxBuildsLisentLePortParLaMemeVoie : le port de l'interface se lit
// par UNE voie, la même des deux côtés. Avant le 16/12, l'entrée officielle
// écrivait 8090 dans son code et ne consultait ni l'environnement ni la base :
// un poste classique ne pouvait pas se décaler, et son registre annonçait le
// réglage du portable.
//
// Les DEUX défauts restent, et le filet les exige DISTINCTS : 8090 est
// l'empreinte d'une installation de production (validateurEncodeurConfig la
// réserve pour cette raison), 18090 celle du portable. C'est ce qui laisse une
// copie de réparation démarrer à côté de l'instance vivante sans lui voler son
// interface. Les fondre en un chiffre unique serait une régression, pas une
// harmonisation.
func TestLesDeuxBuildsLisentLePortParLaMemeVoie(t *testing.T) {
	parallelTestHome(t)

	avant := portEcoule.Load()
	t.Cleanup(func() { portEcoule.Store(avant) })
	portEcoule.Store(0)

	t.Setenv("AIDROS_UI_PORT", "")
	t.Setenv("AJEAN_UI_PORT", "")

	// 1. Le RÉGLAGE vaut pour les deux builds : c'est le geste d'harmonisation.
	//    Sur l'entrée officielle, il était ignoré avant ce correctif.
	for _, saveur := range []string{"", "embedding-test"} {
		BuildFlavor = saveur
		t.Setenv("AIDROS_UI_PORT", "18097")
		if got := portDeLInterfaceEnEntier(); got != 18097 {
			t.Errorf("réglage ignoré par la saveur %q : lu %d, attendu 18097", saveur, got)
		}
		t.Setenv("AIDROS_UI_PORT", "")
	}

	// 2. Les deux défauts, distincts, chacun attaché à son build.
	attendus := map[string]string{"": portDefautDuClassique, "embedding-test": portDefautDuPortable}
	if portDefautDuClassique == portDefautDuPortable {
		t.Fatalf("les deux défauts sont identiques (%s) : une copie portable ne démarrerait plus à côté de l'instance de production", portDefautDuClassique)
	}
	for saveur, attendu := range attendus {
		BuildFlavor = saveur
		if got := portDefautDeLInterface(); got != attendu {
			t.Errorf("défaut de la saveur %q = %q, attendu %q", saveur, got, attendu)
		}
	}

	// 3. Les deux orthographes de la variable sont lues, et le neuf gagne :
	//    c'est le sens d'une bascule. Les deux coexistent depuis le 26/11.
	BuildFlavor = "embedding-test"
	t.Setenv("AJEAN_UI_PORT", "18091")
	t.Setenv("AIDROS_UI_PORT", "18092")
	if got := portDeLInterfaceEnEntier(); got != 18092 {
		t.Errorf("port avec les deux orthographes = %d, attendu 18092 : l'ancienne écrase la nouvelle", got)
	}
	t.Setenv("AIDROS_UI_PORT", "")
	if got := portDeLInterfaceEnEntier(); got != 18091 {
		t.Errorf("port avec AJEAN_UI_PORT seul = %d, attendu 18091 : les postes posés avant la campagne du 26/11 ne se règlent plus", got)
	}

	// 4. Un port hors bornes ne se transforme ni en zéro ni en valeur inventée :
	//    il retombe sur le défaut DU BUILD, qui est une adresse où l'on peut
	//    frapper. Les DEUX orthographes se vident ici : laisser l'autre réglée
	//    jugerait la précédence, et non le repli.
	for _, saugrenu := range []string{"0", "80", "70000", "pasunport"} {
		for saveur, attendu := range attendus {
			BuildFlavor = saveur
			t.Setenv("AIDROS_UI_PORT", saugrenu)
			t.Setenv("AJEAN_UI_PORT", "")
			if got := portDeLInterfaceEnEntier(); got != atoiDuPort(t, attendu) {
				t.Errorf("port %q lu comme %d sur la saveur %q, attendu le défaut %s", saugrenu, got, saveur, attendu)
			}
		}
	}
	t.Setenv("AIDROS_UI_PORT", "")
}

func atoiDuPort(t *testing.T, port string) int {
	t.Helper()
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("défaut du dépôt illisible : %q", port)
	}
	return n
}

// TestLesVeillesDuClusterAremeesAuxTroisVoies : la boucle qui déclare le poste
// à l'heure et celle qui repasse la file s'arment sur les TROIS voies qui
// tiennent une interface, et sur aucune autre.
//
// Mesuré le 16/12 : les deux appels ne vivaient que dans cmdParallelApp, la
// seule voie du build portable. Un poste bâti sur cmdApp — la voie du
// double-clic, celle du raccourci du bureau — servait une interface depuis des
// jours sans jamais dire au Hub où il se trouvait.
//
// La garde est dans le source, comme TestVeilleurEncodeurPython_Cablage : un
// appel retiré d'une voie ne rougit aucun test de comportement, parce
// qu'aucun test ne démarre cmdApp. C'est la famille « routage perdu » du 22/11.
func TestLesVeillesDuClusterAremeesAuxTroisVoies(t *testing.T) {
	fset := token.NewFileSet()

	// Les trois voies qui servent une interface, et rien d'autre. cmdServe et
	// les voies d'arrêt n'en tiennent pas : armer là serait un geste de plus,
	// pas un geste juste. Chacune doit les DEUX gestes : noter le port qu'elle
	// vient d'écouter (sinon la déclaration relit le réglage, le défaut d'avant)
	// et armer les veilles (sinon le poste ne dit rien de lui au Hub).
	quiDoitArmer := []struct{ fichier, fonction string }{
		{"cli_app.go", "cmdApp"},
		{"web_server.go", "cmdWeb"},
		{"parallel_profile.go", "cmdParallelApp"},
	}
	exigees := []string{"armerLesVeillesDuCluster", "noteLePortEcoule"}
	for _, cible := range quiDoitArmer {
		f, err := parser.ParseFile(fset, filepath.Join(".", cible.fichier), nil, 0)
		if err != nil {
			t.Fatalf("%s : %v", cible.fichier, err)
		}
		appels := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Name.Name != cible.fonction {
				return true
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if id, ok := call.Fun.(*ast.Ident); ok {
					appels[id.Name] = true
				}
				return true
			})
			return false
		})
		for _, nom := range exigees {
			if !appels[nom] {
				t.Errorf("%s ne fait plus %s dans %s : sur cette voie, le poste annonce un port qu'il n'écoute pas, ou se tait devant le Hub", cible.fichier, nom, cible.fonction)
			}
		}
	}

	// L'arme ne se déclenche qu'une fois par processus : l'app du double-clic
	// et « aidros web » peuvent se suivre dans une même exécution, et deux
	// boucles de battement battraient deux fois à l'heure.
	f, err := parser.ParseFile(fset, filepath.Join(".", "cluster_battement.go"), nil, 0)
	if err != nil {
		t.Fatalf("cluster_battement.go : %v", err)
	}
	gardee := false
	ast.Inspect(f, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "demarrerVeilleDuBattement" {
			return true
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.SelectorExpr); ok && id.Sel.Name == "Do" {
				gardee = true
			}
			return true
		})
		return false
	})
	if !gardee {
		t.Errorf("demarrerVeilleDuBattement n'est plus gardée par un sync.Once : armer la veille par deux voies dans un même processus ferait battre le poste deux fois par tour")
	}
}
