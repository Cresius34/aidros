package aidros

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	langueSourceMarque    = "fr"
	langueTraduiteMarque  = "en"
	clesFamilleMarque     = 150
	clesHorsFamilleMarque = 4
	fichiersAppelsMarque  = 30
	sitesClesDansLeServi  = 496
)

func matiereAppelsMarque(t *testing.T) string {
	t.Helper()
	var bits []string
	for _, dossier := range []string{"ui/src", "ui/src/js"} {
		entrées, err := os.ReadDir(dossier)
		if err != nil {
			t.Fatalf("lire %s : %v", dossier, err)
		}
		for _, e := range entrées {
			if e.IsDir() {
				continue
			}
			n := e.Name()
			if !strings.HasSuffix(n, ".js") && !strings.HasSuffix(n, ".html") {
				continue
			}
			if n == "00a-i18n-data.js" {
				continue
			}
			b, err := os.ReadFile(dossier + "/" + n)
			if err != nil {
				t.Fatalf("relire %s/%s : %v", dossier, n, err)
			}
			bits = append(bits, "\n//@@ "+n+"\n"+string(b))
		}
	}
	if n := len(bits); n < fichiersAppelsMarque {
		t.Fatalf("%d fichier(s) d'appel lu(s), attendu au moins %d : l'interface a-t-elle déménagé ?", n, fichiersAppelsMarque)
	}
	return strings.Join(bits, "\n")
}

func clesMarque(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for langue, jeu := range clesI18N(t) {
		var vues []string
		for k := range jeu {
			if strings.Contains(k, "aidros") {
				vues = append(vues, k)
			}
		}
		sort.Strings(vues)
		out[langue] = vues
	}
	return out
}

func scindeFamilleMarque(cles []string) (famille, hors []string) {
	for _, k := range cles {
		if strings.HasPrefix(k, "aidros.") {
			famille = append(famille, k)
		} else {
			hors = append(hors, k)
		}
	}
	return famille, hors
}

var formesAppelClesMarque = []*regexp.Regexp{
	regexp.MustCompile(`tp?\(\s*'(aidros\.[a-z0-9_.]+)'`),
	regexp.MustCompile(`data-i18n(?:-[a-z-]+)?="(aidros\.[a-z0-9_.]+)"`),
	regexp.MustCompile(`[:=]\s*'(aidros\.[a-z0-9_.]+)'`),
	regexp.MustCompile(`tp?\(\s*'(chat\.mode_aidros[a-z_]*)'`),
	regexp.MustCompile(`data-i18n="(chat\.mode_aidros[a-z_]*)"`),
	regexp.MustCompile(`'(models\.[a-z]+\.aidros_folder)'`),
	regexp.MustCompile(`[{,]\s*'(aidros\.[a-z0-9_.]+)'\s*:`),
	regexp.MustCompile(`\?\s*'(aidros\.[a-z0-9_.]+)'`),
	regexp.MustCompile(`\?\s*'(chat\.mode_aidros[a-z_]*)'`),
}

func TestClesMarquePariteFrancaisAnglais(t *testing.T) {
	cles := clesMarque(t)
	fr := cles[langueSourceMarque]
	en := cles[langueTraduiteMarque]

	famFr, horsFr := scindeFamilleMarque(fr)
	if n := len(famFr); n != clesFamilleMarque {
		t.Errorf("famille aidros.* : %d clés en français, figé à %d — une clé renommée sans sa sœur, ou ajoutée dans une seule langue", n, clesFamilleMarque)
	}
	if n := len(horsFr); n != clesHorsFamilleMarque {
		t.Errorf("clés hors famille nommant la marque : %d en français, figé à %d — ces quatre se renomment une à une, pas en bloc", n, clesHorsFamilleMarque)
	}
	if manque := diffEnsembles(fr, en); len(manque) > 0 {
		t.Errorf("%d clé(s) française(s) sans pendant anglais — elle(s) resteraient française(s) sur un écran anglais : %v", len(manque), manque)
	}
	if manque := diffEnsembles(en, fr); len(manque) > 0 {
		t.Errorf("%d clé(s) anglaise(s) sans pendant français : %v", len(manque), manque)
	}
	t.Logf("parité ok : %d clés de la famille + %d hors famille, dans les deux langues", len(famFr), len(horsFr))
}

func TestAucuneCleMarqueMorte(t *testing.T) {
	cles := clesMarque(t)
	matiere := matiereAppelsMarque(t)

	var mortes []string
	for _, k := range cles[langueSourceMarque] {
		if !strings.Contains(matiere, "'"+k+"'") && !strings.Contains(matiere, `"`+k+`"`) {
			mortes = append(mortes, k)
		}
	}
	if len(mortes) > 0 {
		t.Errorf("%d clé(s) de la marque écrite(s) dans le dictionnaire et invoquée(s) nulle part — à l'écran elles ne coûtent rien, à la relecture tout : %v", len(mortes), mortes)
	}
	t.Logf("aucune clé morte : %d clés de la marque, toutes invoquées", len(cles[langueSourceMarque]))
}

func TestClesMarqueInvoqueesExistent(t *testing.T) {
	cles := clesMarque(t)
	matiere := matiereAppelsMarque(t)

	auFr := map[string]bool{}
	for _, k := range cles[langueSourceMarque] {
		auFr[k] = true
	}
	auEn := map[string]bool{}
	for _, k := range cles[langueTraduiteMarque] {
		auEn[k] = true
	}

	invoquees := map[string]bool{}
	for _, r := range formesAppelClesMarque {
		for _, m := range r.FindAllStringSubmatch(matiere, -1) {
			invoquees[m[1]] = true
		}
	}
	if n := len(invoquees); n < clesFamilleMarque-10 {
		t.Errorf("%d clé(s) de la marque invoquée(s) par le code, attendu autour de %d : une forme d'appel a cessé d'être lue, le filet ne voit plus rien", n, clesFamilleMarque)
	}

	var absentes []string
	for k := range invoquees {
		if !auFr[k] {
			absentes = append(absentes, k+" (absente du français)")
		}
		if !auEn[k] {
			absentes = append(absentes, k+" (absente de l'anglais)")
		}
	}
	sort.Strings(absentes)
	if len(absentes) > 0 {
		t.Errorf("%d clé(s) invoquée(s) par le code et absente(s) du dictionnaire — l'écran affichera la clé en toutes lettres : %v", len(absentes), absentes)
	}
	t.Logf("appels lus : %d clés distinctes, toutes définies dans les deux langues", len(invoquees))
}

func TestServisSansResiduMarqueAvant(t *testing.T) {
	brut, err := os.ReadFile(fichierI18N)
	if err != nil {
		t.Fatalf("relire le dictionnaire : %v", err)
	}
	dico := string(brut)

	servi, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatalf("relire le servi ui/index.html : %v", err)
	}
	texte := string(servi)

	for _, r := range []*regexp.Regexp{
		regexp.MustCompile(`['"]jean\.`),
		regexp.MustCompile(`chat\.mode_jean`),
		regexp.MustCompile(`ajean_folder`),
		regexp.MustCompile(`aaidros`),
	} {
		if n := len(r.FindAllString(texte, -1)); n > 0 {
			t.Errorf("le servi porte encore %d fois %s : la source est renommée, le généré non — régénérer (go generate ./... dans internal/aidros)", n, r.String())
		}
		if n := len(r.FindAllString(dico, -1)); n > 0 {
			t.Errorf("le dictionnaire porte encore %d fois %s", n, r.String())
		}
	}

	n := len(regexp.MustCompile(`['"]aidros\.`).FindAllString(texte, -1))
	if n < sitesClesDansLeServi {
		t.Errorf("le servi ne contient plus que %d sites de clés de la marque, attendu au moins %d : des clés ont disparu du généré", n, sitesClesDansLeServi)
	}
	t.Logf("servi propre : %d sites de clés de la marque, zéro résidu du nom d'hier", n)
}

func TestValeursMarqueDansLesDeuxLangues(t *testing.T) {
	brut, err := os.ReadFile(fichierI18N)
	if err != nil {
		t.Fatalf("relire le dictionnaire : %v", err)
	}
	lignes := strings.Split(string(brut), "\n")
	uneValeur := regexp.MustCompile(`^\s*"([a-z0-9_.]+)"\s*:\s*"(.*)"`)
	// Liste OUVERTE, comme chez tools/verify-i18n. Mesure de la faute fermée
	// « ^(fr|en)\s*:\s*\{ » : cinq blocs ajoutes au dictionnaire, leurs lignes ne
	// ouvraient aucun bloc, donc la variable « langue » restait figee sur la
	// derniere langue ouverte (en) et les 45 valeurs citant la marque de CHACUN
	// des cinq blocs sont tombees dans le compte anglais — 45 en francais, 270 en
	// anglais, et le test accusait « l'une des deux langues a ete traduite sans
	// l'autre ». Le compte etait faux, la traduction juste.
	debutBloc := regexp.MustCompile(`^(\w+)\s*:\s*\{`)

	langue := ""
	comptes := map[string]int{}
	fautesMarque := map[string][]string{
		langueSourceMarque:   {` de Aidros([^A-Za-z]|$)`, `que Aidros([^A-Za-z]|$)`},
		langueTraduiteMarque: {`Aidros's`},
	}
	for _, l := range lignes {
		if m := debutBloc.FindStringSubmatch(l); m != nil {
			langue = m[1]
			continue
		}
		m := uneValeur.FindStringSubmatch(l)
		if m == nil || langue == "" {
			continue
		}
		if strings.Contains(m[2], "Aidros") {
			comptes[langue]++
		}
		// Ces trois fautes sont des fautes de FRANÇAIS et d'ANGLAIS, pas des
		// fautes de traduction. Mesure, cinq langues ajoutées : onze valeurs
		// espagnoles et une portugaise sont ressorties « l'élision ou le génitif
		// n'ont pas été traités » — pour « Memoria de Aidros » (espagnol, juste),
		// « Memória do Aidros » (portugais, juste), « lo que Aidros… ». Ouvrir la
		// liste des langues sans restreindre la règle faisait porter une règle
		// grammaticale française à sept langues. Le test s'appelle « dans les
		// deux langues » : il les garde.
		if fautes := fautesMarque[langue]; fautes != nil {
			for _, faute := range fautes {
				if n := len(regexp.MustCompile(faute).FindAllString(m[2], -1)); n > 0 {
					t.Errorf("%s : %d fois %q dans la valeur de %s — l'élision ou le génitif n'ont pas été traités", langue, n, faute, m[1])
				}
			}
		}
	}

	if comptes[langueSourceMarque] == 0 {
		t.Fatal("aucune valeur ne cite la marque en français : le dictionnaire a-t-il perdu ses valeurs ?")
	}
	if comptes[langueSourceMarque] != comptes[langueTraduiteMarque] {
		t.Errorf("valeurs citant la marque : %d en français, %d en anglais — l'une des deux langues a été traduite sans l'autre",
			comptes[langueSourceMarque], comptes[langueTraduiteMarque])
	}
	t.Logf("valeurs citant la marque : %d en français, %d en anglais", comptes[langueSourceMarque], comptes[langueTraduiteMarque])
}
