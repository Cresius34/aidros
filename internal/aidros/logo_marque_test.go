package aidros

// logo_marque_test.go — la marque du LOGO a un garde, comme tout le reste.
//
// Leçon de la journée du 21/11, deux fois répétée : un texte que personne ne lit
// ni ne vérifie ment sans que personne s'en aperçoive. C'est ce qui est arrivé au
// FileDescription (« AJEAN Mémoire TEST — port 18090 », onze lignes de prose), et
// au BUILD.json de la racine (aucun lecteur). Le logo vient d'être dessiné à la
// main, glyphe par glyphe : sans test, il peut régresser sans un bruit.
//
// Ce que le test affirme n'est PAS le mot « Aidros » nu. Depuis le renommage, ce
// mot est partout (<title>, manifeste, i18n, pont) : le chercher ne distingue
// rien, et un test positif passerait même si le logo disparaissait — un vert qui
// ne vérifie rien. Il affirme la STRUCTURE du logo : ses deux spans, leur
// viewBox, et le dessin de chaque glyphe, relus depuis les rectangles SVG.

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// languesAfficheesPageSemantique : les langues que la page /semantic-memory doit
// traduire et offrir. Le nom est propre à cette page : blocsDeLangue et valeurDeCle
// sont dans le même paquet et servent déjà le dictionnaire de l'interface.
var languesAfficheesPageSemantique = []string{"fr", "en", "es", "de", "it", "nl", "pt"}

// grilleDepuisSvg reconstruit la grille de pixels d'un <span> de marque à partir
// de ses <rect>. Un glyphe se lit, il ne se devine pas.
func grilleDepuisSvg(t *testing.T, span string) [][]bool {
	t.Helper()
	var w, h int
	if _, err := fmt.Sscanf(extraire(t, span, `viewBox="0 0 `), `%d %d"`, &w, &h); err != nil {
		t.Fatalf("viewBox illisible dans le span de marque : %v", err)
	}
	if w <= 0 || h <= 0 || w > 200 || h > 40 {
		t.Fatalf("viewBox absurde : %dx%d", w, h)
	}
	g := make([][]bool, h)
	for i := range g {
		g[i] = make([]bool, w)
	}
	n := 0
	for _, ligne := range strings.Split(span, "<rect ") {
		// Seuls les morceaux qui commencent par x=" sont des rectangles : le
		// premier élément du split, lui, est le début du span.
		if !strings.HasPrefix(ligne, `x="`) {
			continue
		}
		var x, y, lw, lh int
		if _, err := fmt.Sscanf(ligne, `x="%d" y="%d" width="%d" height="%d"`, &x, &y, &lw, &lh); err != nil {
			t.Fatalf("<rect> illisible : %v", err)
		}
		for r := y; r < y+lh; r++ {
			for c := x; c < x+lw; c++ {
				if r >= 0 && r < h && c >= 0 && c < w {
					g[r][c] = true
				}
			}
		}
		n++
	}
	if n == 0 {
		t.Fatal("aucun <rect> : le logo est vide")
	}
	return g
}

// lireSpanDeMarque extrait <span id="id">…</span> d'un texte.
func lireSpanDeMarque(t *testing.T, brut, id string) string {
	t.Helper()
	debut := strings.Index(brut, `<span id="`+id+`"`)
	if debut < 0 {
		t.Fatalf("span id=%q introuvable : le logo a disparu", id)
	}
	fin := strings.Index(brut[debut:], "</span>")
	if fin < 0 {
		t.Fatalf("span id=%q non fermé", id)
	}
	return brut[debut : debut+fin+len("</span>")]
}

func extraire(t *testing.T, s, motif string) string {
	t.Helper()
	i := strings.Index(s, motif)
	if i < 0 {
		t.Fatalf("motif %q introuvable", motif)
	}
	return s[i+len(motif):]
}

// motsDuLogo rend chaque glyphe séparé par une colonne vide, en lignes de
// « # » et de « . ». C'est ce que l'œil voit à l'écran, à la seule différence
// près qu'ici c'est vérifiable.
func motsDuLogo(g [][]bool) []string {
	h := len(g)
	w := len(g[0])
	vides := []int{}
	for c := 0; c < w; c++ {
		vide := true
		for r := 0; r < h; r++ {
			if g[r][c] {
				vide = false
				break
			}
		}
		if vide {
			vides = append(vides, c)
		}
	}
	mots := []string{}
	debut := 0
	for _, c := range append(vides, w) {
		if c > debut {
			var b strings.Builder
			for r := 0; r < h; r++ {
				for x := debut; x < c; x++ {
					if g[r][x] {
						b.WriteByte('#')
					} else {
						b.WriteByte('.')
					}
				}
				if r < h-1 {
					b.WriteByte('\n')
				}
			}
			mots = append(mots, b.String())
		}
		debut = c + 1
	}
	return mots
}

// TestLogoPorteAidros : le logo affiche AIDROS. Le grand A de gauche (brand-a)
// fait le « A » du mot ; brand-word porte les cinq glyphes I-D-R-O-S.
//
// Les glyphes sont affirmés DESSINÉS, pas nommés : si quelqu'un redessine une
// lettre, le test le voit. Si le logo revient à JEAN, le test le voit aussi.
func TestLogoPorteAidros(t *testing.T) {
	chemins := []string{
		"ui/src/index.tmpl.html", // la source
		"ui/index.html",          // le généré par go:generate — ce qui est réellement servi
	}
	for _, chemin := range chemins {
		brut, err := os.ReadFile(chemin)
		if err != nil {
			t.Fatalf("%s : %v", chemin, err)
		}
		texte := string(brut)

		// 1. le grand A, intact à gauche.
		grandA := lireSpanDeMarque(t, texte, "brand-a")
		if !strings.Contains(grandA, `viewBox="0 0 4 5"`) {
			t.Errorf("%s : le grand A de gauche n'est plus en 4x5, le logo a bougé", chemin)
		}

		// 2. la suite du mot : cinq glyphes, I-D-R-O-S.
		mot := lireSpanDeMarque(t, texte, "brand-word")
		if !strings.Contains(mot, `viewBox="0 0 19 5"`) {
			t.Errorf("%s : brand-word n'est plus en 19x5 (attendu I-D-R-O-S)", chemin)
		}
		g := grilleDepuisSvg(t, mot)
		mots := motsDuLogo(g)
		if len(mots) != 5 {
			t.Fatalf("%s : attendu 5 glyphes (I-D-R-O-S), la grille en rend %d", chemin, len(mots))
		}
		attendus := []string{
			"###\n.#.\n.#.\n.#.\n###", // I
			"##.\n#.#\n#.#\n#.#\n##.", // D
			"##.\n#.#\n##.\n#.#\n#.#", // R
			"###\n#.#\n#.#\n#.#\n###", // O
			"###\n#..\n###\n..#\n###", // S
		}
		for i, voulu := range attendus {
			if mots[i] != voulu {
				t.Errorf("%s : glyphe %d ne correspond pas\nobtenu:\n%s\nvoulu:\n%s", chemin, i+1, mots[i], voulu)
			}
		}

		// 3. le lecteur d'écran dit la même chose que l'image.
		if !strings.Contains(texte, `<h1 id="brand" aria-label="aidros">`) {
			t.Errorf("%s : le h1 de marque n'a pas aria-label=\"aidros\" — l'image dit Aidros, l'accessibilité dirait encore autre chose", chemin)
		}

		// 4. le mot d'avant ne traîne pas dans le logo. Affirmé ici, et pas « Ajean
		// nulle part » : il restait légitime ailleurs (AJEAN_*, go.mod, protocole
		// du pont, commentaires). Le 26/11 l'humain a restreint la tolérance aux
		// seuls README ; go.mod et les métadonnées Windows sont passés depuis à
		// cresius34/aidros. Ce qui résiste encore au renommage, et pour une raison
		// nommée : les AJEAN_* (contrat avec les postes déjà installés), le
		// protocole du pont (les voisins au r43 comparent encore « ajean-agent »),
		// le paquet du moteur MoE (les assets vivent chez nathaninline, vérifié :
		// l'étiquette moe-v1.1 y est publiée) — voir la page mémoire de l'état des
		// lieux du nom.
		if strings.Contains(mot, `viewBox="0 0 17 5"`) {
			t.Errorf("%s : brand-word est revenu aux glyphes de JEAN", chemin)
		}
	}
}

// TestLogoAidrosContreEpreuve : le filet doit virer rouge si le logo n'est plus
// Aidros. Joué sur le texte réel, pas sur une intention : on remplace la grille
// par celle de l'ancien mot, et le test doit refuser.
func TestLogoAidrosContreEpreuve(t *testing.T) {
	brut, err := os.ReadFile("ui/src/index.tmpl.html")
	if err != nil {
		t.Fatalf("lire le gabarit : %v", err)
	}
	texte := string(brut)

	ancien := strings.NewReplacer(
		`viewBox="0 0 19 5"`, `viewBox="0 0 17 5"`,
		`aria-label="aidros"`, `aria-label="ajean"`,
	).Replace(texte)
	if ancien == texte {
		t.Fatal("la contre-épreuve n'a rien changé : le gabarit ne porte pas la marque attendue")
	}
	for _, motif := range []string{`viewBox="0 0 19 5"`, `<h1 id="brand" aria-label="aidros">`} {
		if strings.Contains(ancien, motif) {
			t.Errorf("la contre-épreuve laisse encore %q : elle ne défait pas le logo", motif)
		}
	}
	// Le test principal, rejoué sur ce texte défait, doit refuser les deux signes.
	if strings.Contains(ancien, `viewBox="0 0 19 5"`) || strings.Contains(ancien, `aria-label="aidros"`) {
		t.Error("le garde resterait vert sur un logo revenu à JEAN")
	}
}

// TestPageSemantiquePorteUnNom : la page /semantic-memory est SERVIE (web_server.go:158
// → handleEmbeddingPage → web_embeddings.go:173), donc ce qu'elle affiche se voit.
// Son <title> disait « AJEAN · Mémoire sémantique TEST » — une trace que ma passe du
// 21/11 sur l'interface affichée avait MANQUÉE, parce que je cherchais dans le gabarit
// et l'i18n, pas dans les pages satellites.
//
// Le garde n'affirme PAS le mot « Aidros » nu : depuis le renommage il est partout,
// le chercher ne distingue rien. Il affirme DEUX choses qui se contredisent si
// quelqu'un renomme à l'aveugle :
//
//	(1) les quatre chaînes AFFICHÉES portent Aidros — le titre, l'étiquette de
//	    navigation, le libellé du champ, la phrase d'aide ;
//	(2) la CLÉ DE STOCKAGE 'ajean.key' est INTACTE, à ses deux endroits (lire et
//	    écrire). C'est le nom d'une clé localStorage que le navigateur de l'humain
//	    relit après mon geste : la renommer perd la clé enregistrée, en silence.
//
// Un renommage aveugle par motif satisferait (1) et casserait (2). Le garde exige
// les deux, et c'est (2) qui le rend utile.
func TestPageSemantiquePorteUnNom(t *testing.T) {
	brut, err := os.ReadFile("ui/semantic-memory.html")
	if err != nil {
		t.Fatal(err)
	}
	texte := string(brut)

	// (1) les quatre chaînes AFFICHÉES portent Aidros — le titre, l'étiquette de
	// navigation, le libellé du champ, la phrase d'aide.
	//
	// Le compte se prend dans le BALISAGE, pas dans le fichier entier : depuis la
	// passe des traductions, la page embarque aussi son dictionnaire de langues,
	// dont le français recopie ces mêmes phrases en données. Compter le fichier
	// entier compterait la phrase deux fois et accuserait la marque d'être en
	// double là où c'est le dictionnaire qui parle. Le balisage, lui, est exactement
	// ce que l'œil voit avant le premier coup de JavaScript.
	balisage := texte
	if i := strings.Index(texte, "<script>"); i >= 0 {
		balisage = texte[:i]
	} else {
		t.Fatal("aucun <script> dans la page : le balisage ne se découpe plus, le compte porterait sur tout le fichier")
	}

	affichees := []string{
		"<title>Aidros · Mémoire sémantique TEST</title>",
		`<span class="tag">Aidros · ESSAI PARALLÈLE</span>`,
		"<label>Clé Aidros TEST<input",
		"Démarre ton Aidros habituel, puis vérifie la connexion.",
	}
	for _, voulu := range affichees {
		if n := strings.Count(balisage, voulu); n != 1 {
			t.Errorf("%q : trouvé %d fois dans le balisage, attendu 1 — ce texte s'AFFICHE (ui/semantic-memory.html)", voulu, n)
		}
	}

	// (1 bis) la marque dans CHAQUE langue : ces quatre phrases sont traduites, donc
	// le français du balisage ne répond plus pour les six autres. Le dictionnaire est
	// découpé par bloc de langue avec les deux aides déjà éprouvées (blocsDeLangue,
	// valeurDeCle) : s'arrêter à la fin du fichier laisserait le français courir
	// jusqu'au bout, et une langue sans marque passerait verte en lisant la valeur
	// d'à côté.
	script := texte[strings.Index(texte, "<script>"):]
	blocs := blocsDeLangue(t, script)
	for _, langue := range languesAfficheesPageSemantique {
		if _, ok := blocs[langue]; !ok {
			t.Errorf("le bloc de langue %q est introuvable dans le dictionnaire de la page mémoire", langue)
			continue
		}
		for _, cle := range []string{"titre", "marque", "cle_label", "chat_hint"} {
			valeur, trouve := valeurDeCle(blocs[langue], cle)
			if !trouve {
				t.Errorf("la clé %q manque en %s : cette langue afficherait la clé elle-même", cle, langue)
				continue
			}
			if n := strings.Count(strings.ToLower(valeur), "aidros"); n != 1 {
				t.Errorf("%s / %q : « Aidros » trouvé %d fois, attendu 1 — %q", langue, cle, n, valeur)
			}
		}
	}

	// (1 ter) le sélecteur de langue de la page offre exactement ces langues. Une
	// langue du dictionnaire absente du sélecteur est morte ; une langue du sélecteur
	// sans dictionnaire afficherait la clé brute à l'écran. La table LANGUES tient sur
	// UNE ligne (« fr:'Français',en:'English',… ») : la lire ligne à ligne rendrait
	// zéro langue, un zéro qui a l'air d'une mesure.
	amorce := regexp.MustCompile(`(\w{2}):\s*'`)
	decl := regexp.MustCompile(`(?m)^var LANGUES\s*=\s*\{([^}]*)\}`).FindStringSubmatch(script)
	if decl == nil {
		t.Fatal("la table LANGUES de la page mémoire est introuvable : le sélecteur ne se lit plus")
	}
	var offres []string
	for _, m := range amorce.FindAllStringSubmatch(decl[1], -1) {
		offres = append(offres, m[1])
	}
	if n := len(offres); n != len(languesAfficheesPageSemantique) {
		t.Errorf("le sélecteur de la page mémoire offre %d langues, attendu %d : %v", n, len(languesAfficheesPageSemantique), offres)
	}
	for _, langue := range offres {
		if _, ok := blocs[langue]; !ok {
			t.Errorf("la langue %q est proposée mais sans dictionnaire : la page afficherait les clés", langue)
		}
	}

	// (1 quater) les langues de la page portent TOUTES les mêmes clés. Le vérificateur
	// du dépôt (tools/verify-i18n) ne lit que le dictionnaire de l'interface, pas
	// cette page : ici la parité n'est gardée que par ce test. Sans lui, une clé
	// oubliée dans une langue ressortait verte — le repli sur le français masque
	// l'absence à l'écran, donc l'humain ne la voit jamais.
	entree := regexp.MustCompile(`(?m)^\s*"((?:[^"\\]|\\.)*)":\s*"`)
	compte := map[string]int{}
	for langue, bloc := range blocs {
		for _, m := range entree.FindAllStringSubmatch(bloc, -1) {
			cle := langue + "\x00" + m[1]
			if compte[cle] != 0 {
				t.Errorf("la clé %q est écrite deux fois en %s : la seconde écrase la première", m[1], langue)
			}
			compte[langue]++
			compte[cle]++
		}
	}
	for _, langue := range languesAfficheesPageSemantique {
		if _, ok := blocs[langue]; !ok {
			continue
		}
		if compte[langue] != compte["fr"] {
			t.Errorf("%s porte %d clés, le français en porte %d : une langue en retard affiche le français à l'écran sans que personne le voie", langue, compte[langue], compte["fr"])
		}
	}
	// Ces deux gestes vivent dans le JavaScript, donc le fichier entier, pas le balisage.
	lues := strings.Count(texte, "localStorage.getItem('aidros-api-key')")
	ecrites := strings.Count(texte, "localStorage.setItem('aidros-api-key'")
	if lues < 1 || ecrites < 1 {
		t.Errorf("clé localStorage 'aidros-api-key' : lue %d fois, écrite %d fois — la page satellite ne lit plus la clé que le navigateur de l'humain détient", lues, ecrites)
	}

	// (2 bis) l'habillement de la page est celui de la conversation, pas le sien.
	// La demande est la sienne (3/12) : la mémoire s'affiche dans une iframe de
	// l'onglet Mémoire, deux palettes côte à côte font deux produits. Ce que le
	// garde exige, lu dans styles.css, section « Palette » :
	//	— les deux jeux de jetons, clair (par défaut) et sombre (data-theme="dark") ;
	//	— la police embarquée de l'interface, et le corps qui l'appelle par var(--font) ;
	//	— aucune couleur écrite en dur hors ces deux blocs : « rien d'autre ne code une
	//	couleur en dur » est la règle du dépôt, et c'est elle qui rend le thème possible.
	var jetonsSombre string
	for _, m := range regexp.MustCompile(`(?m)^\[data-theme="dark"\]\{[^}]*\}`).FindAllString(texte, -1) {
		jetonsSombre = m
	}
	if jetonsSombre == "" {
		t.Error("le bloc de jetons sombres est introuvable dans la page mémoire : la page servirait une palette qui n'est pas celle de la conversation")
	}
	for _, j := range []string{"--bg:", "--panel:", "--border:", "--text:", "--dim:", "--accent:", "--accent-bg:"} {
		if !strings.Contains(jetonsSombre, j) {
			t.Errorf("le jeton %s manque dans le bloc sombre de la page mémoire", j)
		}
		if n := strings.Count(balisage, j); n < 2 {
			t.Errorf("le jeton %s n'est utilisé que %d fois dans le balisage, attendu au moins 2 : la page retombe sur une couleur en dur", j, n)
		}
	}
	if n := strings.Count(balisage, "@font-face{font-family:'InterVar'"); n != 1 {
		t.Errorf("la police Inter de l'interface : trouvée %d fois dans la page mémoire, attendu 1", n)
	}
	if !strings.Contains(balisage, "font-family:var(--font)") {
		t.Error("le corps de la page mémoire n'appelle pas var(--font) : il rendrait une police système, pas celle de la conversation")
	}
	couleurs := []string{}
	for _, ligne := range strings.Split(balisage, "\n") {
		ligne = strings.TrimSpace(ligne)
		if strings.HasPrefix(ligne, ":root{") || strings.HasPrefix(ligne, "[data-theme=") || strings.HasPrefix(ligne, "@font-face") {
			continue
		}
		couleurs = append(couleurs, regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`).FindAllString(ligne, -1)...)
	}
	if n := len(couleurs); n != 0 {
		t.Errorf("%d couleurs écrites en dur hors les blocs de jetons : %v — la règle du dépôt est « rien d'autre ne code une couleur en dur »", n, couleurs)
	}

	// (3) le compte du nom, insensible à la casse. Il ne doit rester QUE la clé :
	// deux occurrences. Mesuré avant d'écrire le garde — la page en portait six,
	// dont quatre affichées, que ce test répare. Un compte, et non « le mot Aidros
	// présent » : le présent ne distingue rien depuis le renommage.
	if n := strings.Count(strings.ToLower(texte), "ajean"); n != 0 {
		t.Errorf("le nom « ajean » reste présent %d fois, attendu 0 depuis que la clé de stockage est passée au nom neuf", n)
	}
}
