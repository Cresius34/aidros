package aidros

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestBullesAidePontEtNoeud : la demande du 6/12 — « j'aime bien le principe du
// "?" à coté des fonctions dans API, il serait bien de le reprendre pour les
// explications des fonctions dans le pont/noeud pour les textes en gris ».
//
// Le controle porte sur les DEUX moities de la demande, mesurees l'une sans
// l'autre :
//   - l'explication doit être portée par une pastille ? (une .help dont la .tip
//     porte la cle) ;
//   - elle ne doit PLUS etre rendue en ligne grise. Sans cette seconde garde, le
//     texte reviendrait en double a l'ecran, sous la pastille et dans la carte,
//     ce que la demande rejetait.
//
// Les cles sont celles des textes gris d'origine, relees mot pour mot avant le
// geste : aucune cle n'est inventee, donc aucune langue n'a ete touchee.
func TestBullesAidePontEtNoeud(t *testing.T) {
	b, err := os.ReadFile(fichierGabarit)
	if err != nil {
		t.Fatalf("relire %s : %v", fichierGabarit, err)
	}
	gabarit := string(b)

	cibles := []struct {
		cle   string
		carte string
		titre string
	}{
		{"bridge.modes_help", `id="bridge-details"`, "Modes réseaux Aidros"},
		{"bridge.peers_help", `id="bridge-details"`, "Parler à un autre Aidros"},
		{"cluster.help", `id="bridge-details"`, "Nœuds du cluster"},
		// Le 7/12 au matin, la même demande reprise sur les cinq explications qui
		// restaient en ligne grise dans ces deux cartes. Leurs clés ont été relues
		// présentes dans les SEPT langues avant le geste, aucune n'est inventée.
		{"bridge.lend_help", `id="bridge-details"`, "Prêter ce modèle"},
		{"bridge.agent_help", `id="bridge-details"`, "L'agent du voisin ici"},
		{"bridge.control_help", `id="bridge-details"`, "Le voisin change le moteur"},
		{"bridge.port_help", `id="bridge-details"`, "Port d'écoute"},
		{"cluster.pair_help", `id="bridge-details"`, "Fenêtre d'appairage"},
		{"cluster.enable_help", `id="bridge-details"`, "Activer le registre"},
	}

	for _, c := range cibles {
		depart := strings.Index(gabarit, c.carte)
		if depart < 0 {
			t.Fatalf("%s introuvable dans le gabarit : le filet ne garde plus cette carte", c.carte)
		}
		fin := strings.Index(gabarit[depart:], "</details>")
		if fin < 0 {
			t.Fatalf("%s : la carte %s n'a pas de fin", fichierGabarit, c.carte)
		}
		carte := gabarit[depart : depart+fin]

		pastille := regexp.MustCompile(`(?s)<span class="help"[^>]*>\?<span class="tip"[^>]*data-i18n(?:-html)?="` + regexp.QuoteMeta(c.cle) + `"`)
		if !pastille.MatchString(carte) {
			t.Errorf("carte %s : l'explication « %s » n'est plus dans une pastille ? — la demande du 6/12 est perdue", c.titre, c.cle)
		}
		// La ligne grise doit être RETIRÉE, pas seulement doublée d'une pastille.
		// Le 7/12, la garde ne cherchait que <p class="muted"> : les cinq textes
		// repris ce matin étaient rendus par .sw-sub et .pe-sub, et auraient
		// passé cette garde en revenant à l'écran sous leur propre pastille.
		if grise := regexp.MustCompile(`class="(muted|sw-sub|pe-sub)"[^>]*data-i18n(?:-html)?="` + regexp.QuoteMeta(c.cle) + `"|data-i18n(?:-html)?="` + regexp.QuoteMeta(c.cle) + `"[^>]*class="(muted|sw-sub|pe-sub)"`); grise.MatchString(carte) {
			t.Errorf("carte %s : « %s » est rendu EN LIGNE GRISE sous la pastille : le texte revient en double", c.titre, c.cle)
		}
		if n := strings.Count(carte, `data-i18n="`+c.cle+`"`) + strings.Count(carte, `data-i18n-html="`+c.cle+`"`); n != 1 {
			t.Errorf("carte %s : la clé « %s » marque %d élément(s), attendu 1 — la même phrase serait lue deux fois par applyI18n", c.titre, c.cle, n)
		}
	}
}

// TestBulleSeuilCacheeQuandElleNaRienADire : la bulle du seuil est remplie par
// 13c-cluster.js. Registre éteint, renderClusterEteint met son texte à vide — et
// il restait un « ? » qui n'ouvre rien. Mesuré sur une instance neuve : le
// service 18090 comme mon essai rendent /api/cluster/registry en 503, donc
// renderClusterEteint est LA voie normale d'un poste sans cluster.
//
// Le filet tient les trois maillons : la classe est nommée dans le JS, elle est
// définie dans la feuille de style, et le masque est appelé dans les DEUX voies
// de rendu. Un seul des trois manque, et la pastille muette revient.
func TestBulleSeuilCacheeQuandElleNaRienADire(t *testing.T) {
	js, err := os.ReadFile("ui/src/js/13c-cluster.js")
	if err != nil {
		t.Fatalf("relire 13c-cluster.js : %v", err)
	}
	css, err := os.ReadFile("ui/src/styles.css")
	if err != nil {
		t.Fatalf("relire styles.css : %v", err)
	}
	source, feuille := string(js), string(css)

	if !strings.Contains(feuille, ".help.aide-cachee{display:none}") {
		t.Error("styles.css ne définit plus .help.aide-cachee : la classe posée par le JS ne cacherait rien")
	}
	if n := strings.Count(source, "masqueBulleSeuil("); n != 3 {
		t.Errorf("masqueBulleSeuil appelé %d fois, attendu 3 (sa définition, renderClusterEteint, renderCluster) — une voie de rendu sans masque laisse la pastille muette", n)
	}
	if !strings.Contains(source, "aide.classList.add('aide-cachee')") || !strings.Contains(source, "aide.classList.remove('aide-cachee')") {
		t.Error("le masque ne fait pas les deux gestes : il faut cacher une bulle vide et rendre sa pastille à une bulle pleine")
	}
	if !strings.Contains(source, "seuil.textContent.trim()") {
		t.Error("le masque ne juge plus sur le texte rendu : c'est le texte vide qui doit cacher la pastille")
	}
}

// TestBullesAideAucuneCleInventee : une bulle dont la cle n'existe dans aucune
// langue affiche la CLE en toutes lettres a l'ecran, sans aucune erreur — le
// piege que le filet du Pont nomme depuis le 23/11. Mes bulles neuves y ont droit
// aussi, et j'avais ecrit une cle inventee (« cluster.pair_head ») pendant la
// seance : c'est exactement ce filet qui l'aurait prise.
//
// Une seule bulle n'a pas de cle dans le gabarit : « cluster-seuil », que
// 13c-cluster.js remplit par tp('cluster.seuil_help', ...) avec le seuil Lu par
// le service. Le filet la reconnait par son id et ne lui demande rien.
func TestBullesAideAucuneCleInventee(t *testing.T) {
	b, err := os.ReadFile(fichierGabarit)
	if err != nil {
		t.Fatalf("relire %s : %v", fichierGabarit, err)
	}
	cles := clesI18N(t)
	bulles := regexp.MustCompile(`<span class="help"[^>]*>\?<span class="tip"([^>]*)>`)
	vues, sansCle := 0, 0
	for _, m := range bulles.FindAllStringSubmatch(string(b), -1) {
		vues++
		attributs := m[1]
		if !strings.Contains(attributs, "data-i18n") {
			if !strings.Contains(attributs, `id="cluster-seuil"`) {
				t.Errorf("bulle d'aide sans clé et sans id connu : %s — sa phrase ne se traduira jamais", strings.TrimSpace(attributs))
			}
			sansCle++
			continue
		}
		cle := regexp.MustCompile(`data-i18n(?:-html)?="([^"]*)"`).FindStringSubmatch(attributs)
		if cle == nil {
			t.Errorf("bulle d'aide portant data-i18n sans valeur entre guillemets : %s", strings.TrimSpace(attributs))
			continue
		}
		k := cle[1]
		if !regexp.MustCompile(`^[a-z0-9_.]+$`).MatchString(k) {
			t.Errorf("bulle d'aide : la clé %q n'a pas la forme des clés du dictionnaire (minuscules, chiffres, points, tirets) — elle ne s'y trouvera jamais", k)
			continue
		}
		if !cles["fr"][k] {
			t.Errorf("bulle d'aide %q : clé absente du français — l'écran affichera « %s » en toutes lettres", k, k)
		}
		if !cles["en"][k] {
			t.Errorf("bulle d'aide %q : clé absente de l'anglais", k)
		}
	}
	if vues < 24 {
		t.Fatalf("seulement %d bulle(s) d'aide trouvée(s) dans le gabarit : le parseur ne suit plus le patron", vues)
	}
	if sansCle > 1 {
		t.Errorf("%d bulles sans clé dans le gabarit, attendu 1 (cluster-seuil, remplie par le JS)", sansCle)
	}
	t.Logf("%d bulles d'aide contrôlées (%d remplie par le JS)", vues, sansCle)
}
