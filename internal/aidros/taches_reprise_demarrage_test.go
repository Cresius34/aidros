package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// La reprise automatique au lancement d'Aidros devient un réglage par tâche, un
// interrupteur du même ordre que « Tâche active ».
//
// Le champ se stocke en NEGATION (no_catchup), la convention deja posee a tasks.go
// pour no_mem et no_web : une tache creee avant ce champ a le zero JSON, donc elle
// garde le comportement historique — la reprise. Inverser (catchup, zero = pas de
// reprise) auraitete la reprise de toutes les taches d'avant sans un mot.
//
// Ces filets passent par la ROUTE, pas par la table Go : un champ qui n'est pas
// declare sur la structure de la requete traverse handleTaskSave en silence et ne
// rougit aucun test qui ne regarde que la structure en memoire.

// corpsTache serialize la demande de sauvegarde, la cle du reglage en plus.
func corpsTache(id, nom string, actif, sansReprise bool) string {
	c := `{"id":"` + id + `","name":"` + nom + `","prompt":"ecrire","schedule":"@every 2h",` +
		`"enabled":` + bstr(actif) + `,"kind":"agent"`
	if sansReprise {
		c += `,"no_catchup":true`
	}
	return c + `}`
}

func bstr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// sauvegardeLaTache joue la route d'enregistrement et echoue si elle refuse.
func sauvegardeLaTache(t *testing.T, corps string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/save",
		strings.NewReader(corps))
	req.Header.Set("Content-Type", "application/json")
	handleTaskSave(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("l'enregistrement est refuse (%d) : %s", rec.Code, rec.Body.String())
	}
}

// tacheRelue relit la tache depuis le magasin, pas depuis la demande envoyee.
func tacheRelue(t *testing.T, nom string) Task {
	t.Helper()
	for _, tk := range listTasks() {
		if tk.Name == nom {
			return tk
		}
	}
	t.Fatalf("la tache %q n'est pas dans le magasin", nom)
	return Task{}
}

func TestRepriseAuDemarrageSeRegleParTache(t *testing.T) {
	testHome(t)

	// Une tache neuve, qui ne nomme pas le reglage : la reprise reste ACTIVE, le
	// comportement d'avant. C'est le cas de toute tache deja enregistree sur le
	// poste, et du zero JSON.
	sauvegardeLaTache(t, corpsTache("", "sans-reglage", true, false))
	if tk := tacheRelue(t, "sans-reglage"); tk.NoCatchup {
		t.Errorf("une tache muette sur le reglage a la reprise eteinte : le reglage neuf aurait coupe la reprise de toutes les taches d'avant")
	}

	// La tache qui le demande est enregistree sans reprise.
	sauvegardeLaTache(t, corpsTache("", "sans-reprise", true, true))
	tk := tacheRelue(t, "sans-reprise")
	if !tk.NoCatchup {
		t.Fatal("no_catchup n'a pas traverse la route : le champ n'est pas declare sur la structure de la requete, et la demande est avalee en silence")
	}

	// Et le reglage se LIT a l'ecran : la route de la liste rend la cle, sinon
	// l'interrupteur ne pourra pas etre re coche a la prochaine ouverture.
	rec := httptest.NewRecorder()
	handleTasks(rec, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la liste des taches rend %d", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la liste n'est pas du JSON : %v", err)
	}
	ligne, _ := rendu["tasks"].([]any)
	trouve := false
	for _, e := range ligne {
		m, estCarte := e.(map[string]any)
		if !estCarte {
			continue
		}
		nom, _ := m["name"].(string)
		if nom != "sans-reprise" {
			continue
		}
		trouve = true
		if valeur, _ := m["no_catchup"].(bool); !valeur {
			t.Errorf("la liste rend no_catchup = %v, attendu true : l'interface n'afficherait pas le reglage", m["no_catchup"])
		}
	}
	if !trouve {
		t.Fatal("la liste ne rend pas la tache enregistree")
	}

	// Le reglage se RETIRE : le cocher de nouveau doit le rendre, sinon l'humain
	// est captive d'un reglage qu'il ne peut plus annuler.
	id := tk.ID
	sauvegardeLaTache(t, corpsTache(id, "sans-reprise", true, false))
	if relu := tacheRelue(t, "sans-reprise"); relu.NoCatchup {
		t.Error("le reglage ne se retire pas : decocher laisse la tache sans reprise")
	}
}

// Une tache dont l'heure est passee pendant qu'Aidros etait eteint : c'est la
// reprise. Eteinte, la meme tache saute son occurrence et repart a sa prochaine
// echeance — sans se declencher, et sans rester « due » pour toujours.
func TestRepriseAuDemarrageSeDeclencheOuSaute(t *testing.T) {
	testHome(t)

	// Une tache a intervalle de deux heures, dont l'echeance est passee d'une heure.
	retardee := func(tk Task) Task {
		t.Helper()
		tk.NextRun = time.Now().Add(-time.Hour).UnixMilli()
		if err := saveTask(tk); err != nil {
			t.Fatal(err)
		}
		return tk
	}

	sauvegardeLaTache(t, corpsTache("", "reprise-voulue", true, false))
	retardee(tacheRelue(t, "reprise-voulue"))

	sauvegardeLaTache(t, corpsTache("", "reprise-refusee", true, true))
	retardee(tacheRelue(t, "reprise-refusee"))

	// Le premier tour du planificateur apres un lancement.
	primeNextRuns()

	// La tache muette : NextRun etait deja pose, donc primeNextRuns ne la touche
	// PAS — c'est ce qui fait la reprise, son echeance reste dans le passe et
	// tickTasks la juge due au premier tick.
	if tk := tacheRelue(t, "reprise-voulue"); tk.NextRun >= time.Now().UnixMilli() {
		t.Errorf("la tache avec reprise a vu son echeance poussee a %d : primeNextRuns lui a fait sauter son tour", tk.NextRun)
	}

	// La tache sans reprise : primeNextRuns la reporte. Elle ne se declenchera pas.
	tk := tacheRelue(t, "reprise-refusee")
	if tk.NextRun <= time.Now().UnixMilli() {
		t.Errorf("la tache sans reprise a une echeance encore dans le passe (%d) : elle se declencherait au premier tick, le reglage ne sert a rien", tk.NextRun)
	}

	// Et elle n'est pas pour autant eteinte, ni privee de ses tours FUTURS :
	// l'echeance reportee est bien dans l'avenir, a un tour de son horaire.
	maintenant := time.Now().UnixMilli()
	dansTroisHeures := time.Now().Add(3 * time.Hour).UnixMilli()
	if tk.NextRun < maintenant || tk.NextRun > dansTroisHeures {
		t.Errorf("l'echeance reportee vaut %d, attendue entre %d et %d",
			tk.NextRun, maintenant, dansTroisHeures)
	}
	if !tk.Enabled {
		t.Error("la tache sans reprise a ete desactivee : le reglage n'est pas une coupure")
	}
}

// La couture JS. Mes filets Go jugent le magasin et la route : ils resteraient
// VERTS si le JavaScript oubliait d'envoyer la cle, et l'oubli se voit a l'ecran
// sans qu'aucun test le dise. Le precedent du 12/12 l'a nomme : la cle et le JS
// restent hors du binaire si l'interface n'est pas regeneree.
//
// Ces gardes lisent ui/index.html, le GENéré : strip.go en a depouille les
// commentaires de developpement, donc un commentaire qui ecrit « no_catchup » ne
// peut pas les satisfaire. Et c'est lui qui est go:embed, donc servi.
func TestLeReglageDeLaRepriseTraverseLInterface(t *testing.T) {
	b, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)

	// Les deux libelles, une fois chacun dans le gabarit servi (leur texte vit
	// sept fois dans les langues, son EMPLOI une seule fois a l'ecran).
	for _, cle := range []string{`data-i18n="task.catchup_label"`, `data-i18n="task.catchup_sub"`} {
		if n := strings.Count(page, cle); n != 1 {
			t.Errorf("la ligne de reglage porte %s %d fois, attendu 1", cle, n)
		}
	}

	// L'interrupteur, coche par defaut : une tache qui ne nomme pas le reglage
	// doit le montrer ACTIVE, sinon l'humain croirait la reprise deja coupee.
	if n := strings.Count(page, `<input type="checkbox" id="task-catchup" checked>`); n != 1 {
		t.Errorf("l'interrupteur de la reprise apparait coche %d fois, attendu 1 : sans le coche par defaut, une tache d'avant s'afficherait sans reprise", n)
	}

	// La LECTURE du reglage se fait en NEGATION, comme no_mem et no_web. Sans le
	// `!`, l'interrupteur afficherait l'inverse du reglage enregistre.
	lire := regexp.MustCompile(`getElementById\('task-catchup'\)\.checked\s*=\s*tk\s*\?\s*!tk\.no_catchup`)
	if n := len(lire.FindAllString(page, -1)); n != 1 {
		t.Errorf("l'interface lit le reglage en negation %d fois, attendu 1 (!tk.no_catchup) : %d", n, n)
	}

	// L'ENVOI, la piece qui manque en silence : la cle doit etre NOMMEE dans la
	// demande d'enregistrement. Absente, elle n'atteint jamais la route.
	envoi := regexp.MustCompile(`jpost\('/api/tasks/save',[^)]*[^a-z_]no_catchup[,}][^)]*\}\)`)
	if n := len(envoi.FindAllString(page, -1)); n != 1 {
		t.Errorf("la demande d'enregistrement nomme no_catchup %d fois, attendu 1 : le reglage ne partirait pas au serveur", n)
	}

	// Et l'interface doit rester en accord avec sa source : le JS qui lit le
	// reglage est le meme que celui de la modale d'edition.
	for _, cle := range []string{"task.catchup_label", "task.catchup_sub"} {
		if n := strings.Count(page, `"`+cle+`":`); n != 7 {
			t.Errorf("la cle %s est traduite %d fois, attendu 7 langues", cle, n)
		}
	}
}
