package aidros

import (
	"strings"
	"testing"
)

// Filets du slug du mode : « _aidros » écrit, « _jean » ADMIS.
//
// ⭐ POURQUOI CE FICHIER EXISTE, et pas seulement le renommage : la mesure faite
//   avant d'écrire a montré que le Project des tâches et celui des archives de
//   conversation vivent en bbolt, et que migrate_noms.go ne migre QUE les fichiers
//   du disque — PAS les valeurs de bbolt. Donc « _jean » RESTE écrit dans la base
//   de chaque poste installé avant la campagne. Le cas qui arrive chez l'humain est
//   celui de l'ANCIEN nom, et aucun de mes filets ne le jouait : TestAidrosOnceTask
//   passait au nom neuf, vert sur un défaut réel. Leçon du 26/11, rejouée ici :
//   « un cas d'école ne prouve pas le cas qui arrive ».
//
// ⚠ Ces filets sont dans le paquet aidros (et non _test) pour appeler taskScope et
//   estTacheDuMode directement : ce sont les deux lectrices du contrat, l'une pour
//   le tour d'outil, l'autre pour la route HTTP.

// TestSlugModeAdmetNomAvant : le drapeau du tour, sous les DEUX noms. C'est le
// contrat entre llm_client.go (qui le pose) et taskScope (qui le lit) ; un tour
// rejoué par le garde anti-répétition peut porter celui d'hier.
func TestSlugModeAdmetNomAvant(t *testing.T) {
	if got := taskScope(map[string]any{aidrosTaskSlug: true}); got != aidrosTaskSlug {
		t.Errorf("drapeau %q : taskScope rend %q, veut %q", aidrosTaskSlug, got, aidrosTaskSlug)
	}
	if got := taskScope(map[string]any{jeanTaskSlugAvant: true}); got != aidrosTaskSlug {
		t.Errorf("drapeau %q (nom d'hier) : taskScope rend %q, veut %q — une tâche créée "+
			"depuis un tour d'avant atterrirait dans le projet actif", jeanTaskSlugAvant, got, aidrosTaskSlug)
	}
	// Les deux noms posés ensemble (ce que llm_client.go fait) : même réponse.
	if got := taskScope(map[string]any{aidrosTaskSlug: true, jeanTaskSlugAvant: true}); got != aidrosTaskSlug {
		t.Errorf("les deux drapeaux : taskScope rend %q", got)
	}
	// Rien posé = le projet actif, pas le mode. Un faux positif enverrait toutes les
	// tâches de projet dans la mémoire du mode.
	actif := activeProjectSlug()
	if got := taskScope(map[string]any{}); got != actif {
		t.Errorf("aucun drapeau : taskScope rend %q, veut le projet actif %q", got, actif)
	}
	// ⚠ Une valeur d'une AUTRE sorte n'est pas le drapeau : args vient du JSON de
	//   l'appel d'outil (map[string]any). « "_aidros": "true" » en chaîne est un
	//   tour qui n'est pas du mode.
	if got := taskScope(map[string]any{aidrosTaskSlug: "true"}); got != actif {
		t.Errorf("drapeau en chaîne : taskScope rend %q, veut le projet actif %q", got, actif)
	}
	if got := taskScope(map[string]any{aidrosTaskSlug: false}); got != actif {
		t.Errorf("drapeau à false : taskScope rend %q, veut le projet actif %q", got, actif)
	}
}

// TestEstTacheDuMode : la lectrice de la route HTTP, sur les deux noms.
// web_tasks.go s'en sert pour t.Jean et pour le dossier de scripts. Si elle
// refusait le nom d'hier, une tâche d'avant rouvertes depuis l'UI PERDRAIT son
// statut sans un mot, et tasks_run.go:188 la renverrait vers le projet PAR DÉFAUT
// — donc lire la mémoire d'un projet au lieu de celle du mode.
func TestEstTacheDuMode(t *testing.T) {
	if !estTacheDuMode(aidrosTaskSlug) {
		t.Errorf("%q refusé : le nom d'aujourd'hui doit être le mode", aidrosTaskSlug)
	}
	if !estTacheDuMode(jeanTaskSlugAvant) {
		t.Errorf("%q refusé : le nom d'hier vit dans bbolt, la base n'est pas migrée", jeanTaskSlugAvant)
	}
	for _, slug := range []string{"", "mon-projet", jeanDirNomAvant + "x", "aidros", "_aidros "} {
		if estTacheDuMode(slug) {
			t.Errorf("%q accepté comme mode : un projet dont le slug ressemble au "+
				"pseudo-projet lirait la mémoire du mode", slug)
		}
	}
}

// TestSlugModeEcritDuNeuf : ce que la base reçoit DÉSORMAIS est le nom neuf.
// Sans ce filet, « admettre l'ancien » pourrait devenir « écrire l'ancien », et le
// vieux slug survivrait partout où la bascule est déjà passée — le piège exactement
// inverse, celui d'un append sur le chemin de lecture (la tranche des journaux).
func TestSlugModeEcritDuNeuf(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	rememberUserTZ("Europe/Paris")
	out := toolTaskCreate(map[string]any{
		"name": "arrosage", "prompt": "Arroser", "in_minutes": float64(3), "_jean": true,
	})
	if !strings.Contains(out, "[ok]") {
		t.Fatalf("création d'une tâche du mode sous le nom d'hier : %s", out)
	}
	taches := listTasks()
	if len(taches) != 1 {
		t.Fatalf("tâches = %+v", taches)
	}
	if !taches[0].Aidros {
		t.Errorf("t.Jean faux : la tâche créée par un tour d'avant n'est pas du mode")
	}
	if got := taches[0].Project; got != aidrosTaskSlug {
		t.Errorf("Project écrit en base = %q, veut %q : écrire le nom d'hier le ferait "+
			"survivre éternellement là où la bascule est passée", got, aidrosTaskSlug)
	}
}
