package aidros

import (
	"strings"
	"testing"
)

// La rangée « Réglages » de l'éditeur de preset montrait tout à tout le monde :
// un preset Strata y affichait les couches sur GPU, le cache KV, le décodage
// spéculatif et les threads de llama-server. Ces filets tiennent la frontière,
// prouvée dans le Go : backend_serve.go lit NGL, BATCH, UBATCH, THREADS,
// THREADS_BATCH, REASONING et les drapeaux --flash-attn, --kv-unified,
// --spec-type, --n-cpu-moe, -np, --cache-type-k ; backend_moe.go et
// backend_moe_strata.go ne lisent pas EXTRA_ARGS, le véhicule de ces drapeaux.
// CTX est lu des deux côtés, il reste à l'écran pour les deux moteurs.

const marqueReglageLlama = "eng-llama-only"

const classeMoteurMoe = "eng-moe"

const reglagesLlama = `preset.ngl_label,preset.moe_label,preset.threads_label,
preset.threads_batch_label,preset.batch_label,preset.ubatch_label,preset.np_label,
preset.kv_label,preset.loadmode_label,preset.spec_label,preset.spec_draft_label,
preset.spec_n_label,preset.reasoning_label,preset.flash_label,preset.kvunified_label`

func reglagesACacher() []string {
	return strings.Split(strings.ReplaceAll(reglagesLlama, "\n", ""), ",")
}

// rangeeMarquee rend vrai si une rangée portant le libellé `cle` est marquée.
// Le libellé Raisonnement vit sur deux rangées (l'une à la rangée des réglages,
// l'autre au bloc EXL3) : exiger l'unicité de la clef aurait fait rougir un
// gabarit correct. Ce qui compte est qu'au moins une rangée de ce libellé soit
// marquée — celle de la rangée des réglages.
func rangeeMarquee(lignes []string, cle string) (marquee bool, vue int) {
	for i, l := range lignes {
		if !strings.Contains(l, `data-i18n="`+cle+`"`) {
			continue
		}
		vue++
		for j := i - 1; j >= 0 && j >= i-6; j-- {
			if strings.Contains(lignes[j], `<div class="pe-row`) {
				if strings.Contains(lignes[j], marqueReglageLlama) {
					marquee = true
				}
				break
			}
		}
	}
	return marquee, vue
}

func TestLesReglagesDeLEditeurSuiventLeMoteurChoisi(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	css := litLaSource(t, "styles.css")
	lignes := strings.Split(gabarit, "\n")

	for _, cle := range reglagesACacher() {
		marquee, vue := rangeeMarquee(lignes, cle)
		if vue == 0 {
			t.Errorf("le libellé %q ne se lit plus dans le gabarit : le réglage a-t-il changé de nom ? le filet ne saurait plus le juger", cle)
			continue
		}
		if !marquee {
			t.Errorf("la rangée du réglage %q ne porte pas %s : devant un preset Strata, ce bouton llama.cpp resterait à l'écran", cle, marqueReglageLlama)
		}
	}

	if n := strings.Count(gabarit, marqueReglageLlama); n != 16 {
		t.Errorf("%d rangées marquées, 16 attendues (quinze réglages llama.cpp et le segment de ses moteurs) : un réglage est entré ou sorti de la rangée sans qu'on ait décidé de son moteur", n)
	}

	seg := false
	for i, l := range lignes {
		if strings.Contains(l, `<div class="pe-seg `+marqueReglageLlama) &&
			i+1 < len(lignes) && strings.Contains(lignes[i+1], `name="m-be" value="fast"`) {
			seg = true
		}
	}
	if !seg {
		t.Error("le segment des moteurs llama.cpp (Précompilé, Compilé, Personnalisé) n'est pas marqué : un preset Strata afficherait ce vocabulaire")
	}

	regle := "#modal." + classeMoteurMoe + " ." + marqueReglageLlama + "{display:none!important}"
	if !strings.Contains(css, regle) {
		t.Errorf("la règle CSS %q est absente : la marque du gabarit ne cacherait rien, la feuille de style étant le seul juge", regle)
	}

	for _, cle := range []string{"preset.ctx_label", "preset.sampling_heading", "preset.temp_label"} {
		if marquee, vue := rangeeMarquee(lignes, cle); vue > 0 && marquee {
			t.Errorf("le réglage %q porte %s : il disparaîtrait devant un preset Strata alors que Strata le lit (CTX descend à --max-context, l'échantillonnage vient de sa configuration)", cle, marqueReglageLlama)
		}
	}

	début := strings.Index(gabarit, `id="m-sampling-row"`)
	if début < 0 {
		t.Fatal("le bloc de l'échantillonnage est introuvable dans le gabarit")
	}
	if n := strings.Count(gabarit[début:], marqueReglageLlama); n != 0 {
		t.Errorf("%d marques dans le bloc de l'échantillonnage et après : un réglage partagé sortirait de l'écran pour les deux moteurs", n)
	}
}

// TestLeLibelleLamaSeNommeBasique : le troisième choix ne se nomme plus
// « llama.cpp » seul ni « classique » — Julien l'a nommé. La valeur française
// se relit dans le fichier, et aucune langue ne garde le mot d'avant.
func TestLeLibelleLlamaSeNommeBasique(t *testing.T) {
	i18n := sourceJs(t, "00a-i18n-data.js")
	blocs := blocsDeLangue(t, i18n)
	if len(blocs) != 7 {
		t.Fatalf("%d blocs de langue trouvés, 7 attendus", len(blocs))
	}

	vieux := []string{"classic", "cl\u00e1sico", "cl\u00e1ssico", "classico", "klassische", "klassiek"}
	for _, langue := range []string{"fr", "en", "es", "de", "it", "nl", "pt"} {
		valeur, trouvée := valeurDeCle(blocs[langue], cleMoteurLlama)
		if !trouvée {
			t.Errorf("la clé %q est absente du bloc %q", cleMoteurLlama, langue)
			continue
		}
		if !strings.Contains(valeur, "llama.cpp") {
			t.Errorf("le choix llama.cpp ne nomme pas llama.cpp en %q : %q", langue, valeur)
		}
		basse := strings.ToLower(valeur)
		for _, mot := range vieux {
			if strings.Contains(basse, mot) {
				t.Errorf("le choix llama.cpp en %q porte encore le mot d'avant %q : %q", langue, mot, valeur)
			}
		}
	}

	if valeur, _ := valeurDeCle(blocs["fr"], cleMoteurLlama); !strings.Contains(strings.ToLower(valeur), "basique") {
		t.Errorf("le choix llama.cpp ne se nomme pas « llama.cpp basique » en français : %q", valeur)
	}
}

// TestLaMarqueAtteintLeFichierGenere : le gabarit et la feuille de style sont
// la source ; c'est ui/index.html qui est embarqué dans le binaire et servi au
// navigateur. Une règle qui ne passe pas l'assembleur n'existe pas pour l'humain.
func TestLaMarqueAtteintLeFichierGenere(t *testing.T) {
	genere := litLaSource(t, "../index.html")

	if n := strings.Count(genere, marqueReglageLlama); n < 16 {
		t.Errorf("%d marques dans le fichier généré, 16 attendues au moins : l'assembleur n'a pas rendu la marque du gabarit", n)
	}
	regle := "#modal." + classeMoteurMoe + " ." + marqueReglageLlama
	if !strings.Contains(genere, regle) {
		t.Errorf("le fichier généré ne porte pas la règle %q : la feuille de style s'est arrêtée avant notre règle", regle)
	}
	if valeur := `"presets.engine_llama": "llama.cpp basique"`; !strings.Contains(genere, valeur) {
		t.Errorf("le fichier généré ne porte pas %s : le libellé demandé resterait hors du binaire", valeur)
	}
}
