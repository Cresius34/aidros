package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// TestLeNoeudEteintEtSaNoteTraversentLEnregistrement juge la page du canevas sur
// le trajet de ces deux champs, dans les deux sens.
//
// Le défaut d'où vient ce filet, mesuré avant d'écrire : la page éteignait un
// nœud à l'écran, affichait l'extinction, la laissait régler — puis `sauverTrame`
// envoyait le nœud sans ces deux clés et `ouvrirTrame` relisait la même liste
// courte. L'extinction et la note mouraient donc au premier enregistrement :
// l'humain voyait son travail fait, le magasin n'en savait rien.
//
// Les gardes se jugent chacune DANS la fonction qui les porte, jamais sur la page
// entière : `desactive:!!n.desactive` vit maintenant à deux endroits, et une garde
// sur la page entière serait satisfaite par l'un des deux là où l'autre est cassé.
func TestLeNoeudEteintEtSaNoteTraversentLEnregistrement(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	for _, nom := range []string{"sauverTrame", "ouvrirTrame"} {
		corps := regexp.MustCompile(`(?s)(?:async\s+)?function\s+` + nom + `\([^)]*\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
		if corps == nil {
			t.Fatalf("%s est introuvable : le filet ne peut plus juger ce qui part et ce qui revient", nom)
		}
		// La FORME D'APPEL est exigée, pas le mot : un commentaire qui écrit
		// « desactive » doit rester rouge.
		if !strings.Contains(corps[1], "desactive:!!n.desactive") {
			t.Errorf("%s n'écrit pas l'extinction du nœud sous sa forme d'appel : un nœud éteint se rallumerait au rechargement", nom)
		}
		if !strings.Contains(corps[1], "note:n.note||''") {
			t.Errorf("%s n'écrit pas la note du nœud sous sa forme d'appel : une note s'effacerait au rechargement", nom)
		}
	}

	// Éteindre se lit comme un booléen, jamais comme une chaîne : la page envoie
	// `n.desactive` brut ailleurs (le brouillon), et le magasin attend un vrai.
	ouvrir := regexp.MustCompile(`(?s)async\s+function\s+ouvrirTrame\(id\)\s*\{(.*?)\n\}`).FindStringSubmatch(page)
	if ouvrir == nil {
		t.Fatal("ouvrirTrame est introuvable sous sa forme asynchrone : le filet ne peut plus juger la lecture")
	}
	if !strings.Contains(ouvrir[1], "noeuds:(d.noeuds||[]).map") {
		t.Error("ouvrirTrame ne relit plus la liste des nœuds depuis la route : la procédure s'ouvrirait sans ses briques")
	}

	// L'état rendu par le moteur pour un nœud sauté doit avoir son MOT et sa
	// COULEUR. Sans entrée dans ces deux tables, l'humain lit l'état brut de l'API
	// dans une couleur d'alerte : une extinction volontaire passerait pour une
	// panne. Les mots d'état de la page sont en français littéral, comme les sept
	// autres (la page ne les passe pas par son dictionnaire) : ce n'est pas un
	// oubli des sept langues, c'est la pratique de cette page.
	if !strings.Contains(page, "desactivee:'eteint'") {
		t.Error("l'état « desactivee » n'a pas de couleur à la table des états : il retomberait sur l'ambre, qui avertit d'un dégât")
	}
	if !strings.Contains(page, "desactivee:'désactivée'") {
		t.Error("l'état « desactivee » n'a pas de mot à la table des états : la supervision rendrait le mot brut de l'API")
	}

	// La couleur ne se déduit plus ligne à ligne : les deux lignes de la
	// supervision appelaient la même chaîne de trois conditions, qui ne connaissait
	// que le vert, le rouge et l'ambre. Une quatrième sortie a besoin d'un seul
	// endroit où elle se nomme, sinon chaque nouvelle ligne l'oubliera.
	if n := strings.Count(page, "function couleurDeEtat(etat){"); n != 1 {
		t.Errorf("couleurDeEtat définie %d fois, attendu 1 : deux définitions, c'est deux réponses pour un même état", n)
	}
	if n := strings.Count(page, "couleurDeEtat(e.etat)") + strings.Count(page, "couleurDeEtat(x.etat)"); n != 2 {
		t.Errorf("couleurDeEtat appelée %d fois aux deux lignes de la supervision, attendu 2 : une ligne retomberait sur sa propre chaîne de conditions et peindrait l'extinction en ambre", n)
	}
	if !strings.Contains(page, "if(c==='eteint')return 'var(--dim)'") {
		t.Error("la couleur de l'extinction n'est pas le gris du texte éteint : l'humain verrait une étape sautée dans la couleur d'un avertissement")
	}
}
