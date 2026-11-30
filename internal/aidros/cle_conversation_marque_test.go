package aidros

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestPaireIDEConvModeFigee(t *testing.T) {
	if aidrosConvID != "aidros" || jeanConvIDAvant != "jean" {
		t.Fatalf("identifiant du mode : %q / %q", aidrosConvID, jeanConvIDAvant)
	}
	if aidrosConvID == jeanConvIDAvant {
		t.Fatal("les deux noms sont identiques : la migration ne peut rien déplacer")
	}
	if jeanModeValAvant != "jean" {
		t.Fatalf("la valeur d'hier du mode (%q) n'est plus l'identifiant d'hier (%q) : les deux surfaces ont divergé", jeanModeValAvant, jeanConvIDAvant)
	}
}

func TestConvIDDuJourTraduit(t *testing.T) {
	cas := []struct {
		entree, attendu string
	}{
		{jeanConvIDAvant, aidrosConvID},
		{aidrosConvID, aidrosConvID},
		{"", ""},
		{"1795675387176154100", "1795675387176154100"},
		{"Jean", "Jean"},
		{"_jean", "_jean"},
		{cleSecoursConv, cleSecoursConv},
	}
	for _, c := range cas {
		if got := convIDDuJour(c.entree); got != c.attendu {
			t.Errorf("convIDDuJour(%q) = %q, attendu %q", c.entree, got, c.attendu)
		}
	}
	if !convIDAdmis(jeanConvIDAvant) || !convIDAdmis(aidrosConvID) {
		t.Fatal("les deux noms ne désignent pas la conversation du mode")
	}
	if convIDAdmis("") || convIDAdmis("1795675387176154100") {
		t.Fatal("convIDAdmis admet une conversation qui n'est pas celle du mode")
	}
}

func TestTousLesNomsDeConvAdmetLesDeux(t *testing.T) {
	noms := tousLesNomsDeConv(aidrosConvID)
	if len(noms) != 2 {
		t.Fatalf("%d nom(s) pour la conversation du mode, attendu 2 — les pages écrites sous le nom d'hier resteraient introuvables", len(noms))
	}
	if noms[0] != aidrosConvID || noms[1] != jeanConvIDAvant {
		t.Fatalf("noms rendus : %v", noms)
	}
	if autres := tousLesNomsDeConv("1795675387176154100"); len(autres) != 1 || autres[0] != "1795675387176154100" {
		t.Fatalf("une conversation ordinaire rend %v, attendu un seul nom", autres)
	}
	if admis := tousLesNomsDeConv(jeanConvIDAvant); len(admis) != 2 {
		t.Fatalf("l'identifiant d'hier rend %d nom(s), attendu 2", len(admis))
	}
}

func TestMigrationCleConversation(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	archive := `{"id":"jean","title":"Jean","mode":"jean","messages":[],"log":[],"seq":7}`
	if err := putBytes(bkChatHist, jeanConvIDAvant, []byte(archive)); err != nil {
		t.Fatal(err)
	}
	if err := putBytes(bkChatMeta, jeanConvIDAvant, []byte(`{"id":"jean","title":"Jean","mode":"jean"}`)); err != nil {
		t.Fatal(err)
	}

	n, err := migreCleConversationMarque()
	if err != nil {
		t.Fatalf("migration : %v", err)
	}
	if n < 2 {
		t.Fatalf("%d clé(s) déplacée(s), attendu au moins 2 (contenu et méta)", n)
	}
	if brut := getBytes(bkChatHist, jeanConvIDAvant); len(brut) > 0 {
		t.Fatalf("l'archive est restée sous le nom d'hier (%d o)", len(brut))
	}
	if brut := getBytes(bkChatHist, aidrosConvID); string(brut) != archive {
		t.Fatalf("le contenu a bougé : %q", brut)
	}
	a, ok := loadArchive(aidrosConvID)
	if !ok {
		t.Fatal("l'archive est introuvable sous le nom neuf")
	}
	if a.Seq != 7 {
		t.Fatalf("l'archive relue porte seq %d, attendu 7", a.Seq)
	}
	if a.Mode != aidrosModeVal {
		t.Fatalf("le mode relu : %q, attendu %q", a.Mode, aidrosModeVal)
	}
	if brut := getBytes(bkChatMeta, jeanConvIDAvant); len(brut) > 0 {
		t.Fatal("la méta est restée sous le nom d'hier : elle ressortirait dans l'historique")
	}
	if n2, err2 := migreCleConversationMarque(); err2 != nil || n2 != 0 {
		t.Fatalf("seconde passe : %d clé(s), err %v — une migration finie ne doit rien déplacer de plus", n2, err2)
	}
	if a2, ok2 := loadArchive(aidrosConvID); !ok2 || a2.Seq != 7 {
		t.Fatal("la seconde passe a abîmé l'archive")
	}
}

func TestMigrationCleConversationCollision(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := putBytes(bkChatHist, jeanConvIDAvant, []byte(`{"id":"jean","seq":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := putBytes(bkChatHist, aidrosConvID, []byte(`{"id":"aidros","seq":99}`)); err != nil {
		t.Fatal(err)
	}

	if _, err := migreCleConversationMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	if a, ok := loadArchive(aidrosConvID); !ok || a.Seq != 99 {
		t.Fatal("la cible a été écrasée par l'archive d'hier")
	}
	if brut := getBytes(bkChatHist, jeanConvIDAvant); len(brut) > 0 {
		t.Fatal("la source est restée sous le nom d'hier : elle gênerait la liste")
	}
	garde := getBytes(bkState, cleSecoursConv)
	if len(garde) == 0 {
		t.Fatal("l'archive d'hier a disparu sans être gardée : rien ne doit être détruit")
	}
	if !cleConvEstUneSecours(cleSecoursConv) {
		t.Fatal("la clé de secours n'est pas reconnue comme telle")
	}
	for _, m := range listAllArchives() {
		if m.ID == cleSecoursConv {
			t.Fatal("la clé de secours ressort dans l'historique : elle serait effaçable par « Tout supprimer »")
		}
		if convIDAdmis(m.ID) {
			t.Fatalf("la conversation du mode (%q) ressort dans l'historique", m.ID)
		}
	}
}

func TestPagesDuModeSousLesDeuxNoms(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	ancienne := pageKey(jeanConvIDAvant, 10, 5)
	nouvelle := pageKey(aidrosConvID, 20, 5)
	for _, k := range []string{ancienne, nouvelle} {
		if err := putBytes(bkChatPages, k, []byte(`[{"seq":1}]`)); err != nil {
			t.Fatal(err)
		}
	}
	cles := pageKeys(aidrosConvID)
	if len(cles) != 2 {
		t.Fatalf("%d page(s) trouvée(s) sous le nom du mode, attendu 2 : %v — la moitié du journal aurait disparu", len(cles), cles)
	}
	if cles[0] != ancienne || cles[1] != nouvelle {
		t.Fatalf("l'ordre des pages : %v, attendu la plus ancienne d'abord", cles)
	}
	deletePages(aidrosConvID)
	if reste := pageKeys(aidrosConvID); len(reste) != 0 {
		t.Fatalf("deletePages laisse %d page(s) : %v", len(reste), reste)
	}
}

func TestFilVivantSousLancienNomEstAdmis(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	vivant := map[string]any{"id": jeanConvIDAvant, "mode": jeanModeValAvant, "seq": 4242,
		"messages": []map[string]any{{"role": "user", "content": "a"}}, "log": []any{}}
	b, err := json.Marshal(vivant)
	if err != nil {
		t.Fatal(err)
	}
	if err := putBytes(bkChat, "conversation", b); err != nil {
		t.Fatal(err)
	}
	live := liveConvOnDisk()
	if live == nil {
		t.Fatal("le fil vivant est illisible")
	}
	if live.ID != jeanConvIDAvant {
		t.Fatalf("le fil vivant porte %q, attendu %q", live.ID, jeanConvIDAvant)
	}
	if !convIDAdmis(live.ID) {
		t.Fatal("un fil vivant d'avant n'est plus reconnu : OpenAidros le remplacerait par une conversation neuve")
	}
	conv.mu.Lock()
	conv.ID, conv.Mode, conv.Messages, conv.Log, conv.Seq = "123", "", nil, nil, 0
	conv.mu.Unlock()
	if err := conv.OpenAidros(); err != nil {
		t.Fatal(err)
	}
	conv.mu.Lock()
	id, seq := conv.ID, conv.Seq
	conv.mu.Unlock()
	if seq != 4242 {
		t.Fatalf("le fil ouvert porte seq %d, attendu 4242 : le fil vivant d'avant n'a pas été gardé", seq)
	}
	if !convIDAdmis(id) {
		t.Fatalf("la conversation ouverte porte %q", id)
	}
}

func TestLoadArchiveRelitLesDeuxNoms(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := putStoreJSON(bkChatHist, jeanConvIDAvant, &convArchive{ID: jeanConvIDAvant, Title: "Jean", Seq: 3, Mode: jeanModeValAvant}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{jeanConvIDAvant, aidrosConvID} {
		a, ok := loadArchive(id)
		if !ok {
			t.Fatalf("l'archive est introuvable lue sous %q", id)
		}
		if a.Seq != 3 {
			t.Fatalf("lue sous %q : seq %d, attendu 3", id, a.Seq)
		}
		if a.ID != jeanConvIDAvant {
			t.Fatalf("lue sous %q : l'archive porte %q. La clé d'écriture doit rester celle de lecture, sinon saveArchive crée un doublon", id, a.ID)
		}
		if a.Mode != aidrosModeVal {
			t.Fatalf("lue sous %q : mode %q", id, a.Mode)
		}
	}
	if _, ok := loadArchive("1795675387176154100"); ok {
		t.Fatal("une conversation ordinaire inexistante se lit comme une archive")
	}
}

func TestDeleteArchiveEmporteLesDeuxNoms(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	for _, id := range []string{jeanConvIDAvant, aidrosConvID} {
		if err := putBytes(bkChatHist, id, []byte(`{"id":"`+id+`","seq":1}`)); err != nil {
			t.Fatal(err)
		}
		if err := putBytes(bkChatMeta, id, []byte(`{"id":"`+id+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := deleteArchive(aidrosConvID); err != nil {
		t.Fatalf("suppression : %v", err)
	}
	for _, id := range []string{jeanConvIDAvant, aidrosConvID} {
		if brut := getBytes(bkChatHist, id); len(brut) > 0 {
			t.Fatalf("%s : il reste %d o sous ce nom", id, len(brut))
		}
		if brut := getBytes(bkChatMeta, id); len(brut) > 0 {
			t.Fatalf("%s : la méta est restée, la conversation réapparaîtrait dans l'historique", id)
		}
	}
}

func TestMigrationCleConversationNeTouchePasLesOrdinaires(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	ordinaire := "1795675387176154100"
	if err := putBytes(bkChatHist, ordinaire, []byte(`{"id":"`+ordinaire+`","seq":5}`)); err != nil {
		t.Fatal(err)
	}
	if err := putBytes(bkToolRes, ordinaire+".abc", []byte("sortie d'outil")); err != nil {
		t.Fatal(err)
	}
	if _, err := migreCleConversationMarque(); err != nil {
		t.Fatalf("migration : %v", err)
	}
	if brut := getBytes(bkChatHist, ordinaire); len(brut) == 0 {
		t.Fatal("une conversation ordinaire a été déplacée par la migration du mode")
	}
	if brut := getBytes(bkToolRes, ordinaire+".abc"); string(brut) != "sortie d'outil" {
		t.Fatalf("les résultats « voir plus » d'une conversation ordinaire ont bougé : %q", brut)
	}
}

func TestMigrationCleConversationEstJoueeAuLancement(t *testing.T) {
	fichiers := sourcesMode(t)
	var appelee, definie []string
	var depuis string
	for nom, brut := range fichiers {
		for _, ligne := range strings.Split(brut, "\n") {
			ligne = strings.TrimSpace(ligne)
			if strings.HasPrefix(ligne, "func migreCleConversationMarque(") {
				definie = append(definie, filepath.Base(nom))
				continue
			}
			if strings.Contains(ligne, "migreCleConversationMarque()") && !strings.HasPrefix(ligne, "func ") {
				appelee = append(appelee, nom+": "+ligne)
				depuis = filepath.Base(nom)
			}
		}
	}
	if len(definie) != 1 {
		t.Fatalf("migreCleConversationMarque définie %d fois, attendu 1", len(definie))
	}
	if len(appelee) != 1 {
		t.Fatalf("migreCleConversationMarque appelée %d fois hors sa définition, attendu 1 : %v — déplacée et jamais jouée, la clé reste sous le nom d'hier chez l'humain", len(appelee), appelee)
	}
	if depuis != "run.go" {
		t.Fatalf("la migration est appelée depuis %q, attendu run.go (le lancement)", depuis)
	}
	run := fichiers[cheminDe("run.go", fichiers)]
	avant := strings.Index(run, "migrateNomsMarque()")
	apres := strings.Index(run, "migreCleConversationMarque()")
	if avant < 0 || apres < 0 {
		t.Fatalf("run.go : migrateNomsMarque %d, migreCleConversationMarque %d — les deux doivent être au lancement", avant, apres)
	}
	if apres < avant {
		t.Fatal("la clé se déplacerait AVANT les fichiers : la base du nom d'hier serait ouverte sous un chemin que la migration n'a pas encore renommé")
	}
}

func cheminDe(nom string, fichiers map[string]string) string {
	for chemin := range fichiers {
		if filepath.Base(chemin) == nom {
			return chemin
		}
	}
	return ""
}

func TestResiduIDEConvMode(t *testing.T) {
	fichiers := sourcesMode(t)
	motif := `"` + jeanConvIDAvant + `"`
	var sites []string
	for nom, brut := range fichiers {
		for _, ligne := range strings.Split(sansCommentaires(brut), "\n") {
			ligne = strings.TrimSuffix(ligne, "\r")
			if !strings.Contains(ligne, motif) {
				continue
			}
			if strings.Contains(ligne, "jeanConvIDAvant") || strings.Contains(ligne, "jeanModeValAvant") ||
				strings.Contains(ligne, "MODE_VAL_AVANT") || strings.Contains(ligne, `"jean": "aidros"`) ||
				strings.Contains(ligne, `"jean": true`) {
				continue
			}
			sites = append(sites, filepath.Base(nom)+": "+strings.TrimSpace(ligne))
		}
	}
	if len(sites) > 0 {
		t.Fatalf("le nom d'hier de l'identifiant reste écrit en dur en %d endroit(s) :\n  %s", len(sites), strings.Join(sites, "\n  "))
	}
}
