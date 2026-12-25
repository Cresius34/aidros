package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le millésime ne designe plus un dossier : le control et le moteur n'y ont pas le meme
// age, et un NemoChonk y cotoie le classique. Ces filets jouent l'arbre tel qu'il est
// sur le poste, pas l'ancien reflexe moe/strata-<mill>-<backend>.

func moteurPoseSansExecutable(t *testing.T, dossier, mill, forme string) {
	t.Helper()
	src := filepath.Join(moeHome(), dossier)
	for _, p := range []string{
		filepath.Join(src, "python", "python.exe"),
		filepath.Join(src, "serve", "server.py"),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("fixture, jamais execute"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := map[string]any{"version": mill, "backend": "hip", "archs": "gfx1030;gfx1201"}
	if forme != "" {
		meta["shape"] = forme
	}
	if err := strataWriteJSON(filepath.Join(src, "engine", "BUILD.json"), meta); err != nil {
		t.Fatal(err)
	}
}

func TestLeMoteurSeResoutParSonDossierEtSonExecutable(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.93-hip", "0.1.93", "gfx1030;gfx1201", "", "strata.exe")
	moteurPoseFixture(t, "strata-0.1.93-nemochonk-hip", "0.1.94", "gfx1030;gfx1201", "nemochonk", "strata-nemochonk.exe")

	pose, ok := moteurStrataTrouve("", "hip", "strata-0.1.93-nemochonk-hip")
	if !ok || pose.Mill != "0.1.94" || pose.Forme != "nemochonk" {
		t.Fatalf("le dossier doit designer son moteur, got %+v ok=%v", pose, ok)
	}
	pose, ok = moteurStrataTrouve("", "hip", "strata-0.1.93-hip")
	if !ok || pose.Mill != "0.1.93" || pose.Forme != "" {
		t.Fatalf("le dossier du classique doit designer le classique, got %+v ok=%v", pose, ok)
	}
	if _, ok = moteurStrataTrouve("", "hip", "strata-0.1.94-hip"); ok {
		t.Error("un dossier absent ne doit pas se resoudre : c'est le defaut d'aujourd'hui")
	}

	pose, ok = moteurStrataTrouve("0.1.94", "hip", "")
	if !ok || pose.Dossier != "strata-0.1.93-nemochonk-hip" {
		t.Errorf("le millésime pose doit mener au dossier reel, jamais a strata-0.1.94-hip : got %+v ok=%v", pose, ok)
	}

	moteurPoseFixture(t, "strata-0.1.94-hip", "0.1.94", "gfx1030;gfx1201", "", "strata.exe")
	pose, ok = moteurStrataTrouve("0.1.94", "hip", "")
	if !ok || pose.Dossier != "strata-0.1.94-hip" || pose.Forme != "" {
		t.Errorf("deux moteurs poses du meme millésime : le millésime seul prend le classique, jamais l'autre au hasard : got %+v ok=%v", pose, ok)
	}
	if pose, ok = moteurStrataTrouve("", "hip", "strata-0.1.93-nemochonk-hip"); !ok || pose.Forme != "nemochonk" {
		t.Errorf("le dossier leve l'ambiguite et designe le NemoChonk, got %+v ok=%v", pose, ok)
	}

	moteurPoseSansExecutable(t, "strata-0.1.95-hip", "0.1.95", "")
	if _, ok = moteurStrataTrouve("0.1.95", "hip", ""); ok {
		t.Error("un dossier sans executable affine n'est pas un moteur")
	}
	if _, ok = moteurStrataTrouve("", "hip", "strata-0.1.95-hip"); ok {
		t.Error("un dossier sans executable affine n'est pas un moteur, meme designe par son nom")
	}
}

// catalogueAvecRecommandation passe par le JSON : Recommendation est un type anonyme,
// le recomposer a la main le figerait champ par champ.
func catalogueAvecRecommandation(t *testing.T, ctx int) *strataCatalogue {
	t.Helper()
	c := &strataCatalogue{}
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"recommendation":{"context":%d}}`, ctx)), c); err != nil {
		t.Fatalf("construire le catalogue : %v", err)
	}
	if c.Recommendation == nil || c.Recommendation.Context != ctx {
		t.Fatalf("la recommandation n'est pas portee : %+v", c.Recommendation)
	}
	return c
}

func TestLeReglageVientDeLaDonneePasDuHTML(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.93-hip", "0.1.93", "gfx1030;gfx1201", "", "strata.exe")

	resp := strataPanelResponse(moeEnv{}, []strataPanelFamily{}, nil, nil, nil, nil, "")
	if _, vue := resp["default_context"]; vue {
		t.Error("le panneau part avec un contexte : il doit venir du catalogue ou du preset")
	}
	if _, vue := resp["default_vram_reserve_mib"]; vue {
		t.Error("le panneau part avec une reserve : elle doit venir d'un preset")
	}

	ajouteReglagesDuMoteur(resp, nil, nil, nil, nil, "", "", "hip")
	if _, vue := resp["default_context"]; vue {
		t.Error("sans catalogue et sans preset, aucune cle de reglage : le champ reste vide")
	}

	ajouteReglagesDuMoteur(resp, catalogueAvecRecommandation(t, 131072), nil, nil, nil, "0.1.93", "", "hip")
	if got := resp["default_context"]; got != 131072 {
		t.Errorf("contexte %v, 131072 attendu du catalogue", got)
	}
	if src := resp["context_source"]; src != "catalogue du moteur" {
		t.Errorf("context_source %v, « catalogue du moteur » attendu", src)
	}

	siens := map[string]map[string]string{
		"p1": {"MOE_SOURCE": filepath.Join(moeHome(), "strata-0.1.93-hip", "engine", "strata.exe"),
			"MOE_VRAM_RESERVE": "1024"},
		"p2": {"MOE_SOURCE": filepath.Join(moeHome(), "strata-0.1.99-hip", "engine", "strata.exe"),
			"MOE_VRAM_RESERVE": "2048"},
	}
	resp = strataPanelResponse(moeEnv{}, []strataPanelFamily{}, nil, nil, nil, nil, "")
	ajouteReglagesDuMoteur(resp, nil, siens, []string{"p2"}, nil, "0.1.93", "", "hip")
	if got := resp["default_vram_reserve_mib"]; got != 2048 {
		t.Errorf("reserve %v, 2048 attendu du preset Strata du poste", got)
	}
	if src := resp["reserve_source"]; src != "reserve des presets Strata du poste" {
		t.Errorf("reserve_source %v, attendu le preset d'un autre moteur", src)
	}
	ajouteReglagesDuMoteur(resp, nil, siens, []string{"p1", "p2"}, nil, "0.1.93", "", "hip")
	if got := resp["default_vram_reserve_mib"]; got != 1024 {
		t.Errorf("reserve %v, 1024 attendu du preset de ce moteur", got)
	}
	if src := resp["reserve_source"]; src != "preset de ce moteur" {
		t.Errorf("reserve_source %v, attendu le preset de ce moteur", src)
	}
}

func feedPourLaCarte() *feedStrata {
	f := &feedStrata{}
	f.Engine.Packages = []paquetStrata{
		{Version: "0.1.93", Platform: "windows", Backend: "hip", Variant: "rx9070",
			Archs: []string{"gfx1030", "gfx1201"}, SHA256: "aa", Size: 10,
			URL: "https://exemple/strata-engine-0.1.93-windows-x86_64-hip.tar.gz"},
		{Version: "0.1.94", Platform: "windows", Backend: "hip", Variant: "rx9070",
			Archs: []string{"gfx1030", "gfx1201"}, SHA256: "bb", Size: 11,
			URL: "https://exemple/strata-engine-0.1.94-windows-x86_64-hip.tar.gz"},
	}
	f.ShapeEngines.Packages = []paquetStrata{
		{Shape: "NemoChonk Ultra", Version: "0.1.94", Platform: "windows", Backend: "hip",
			Archs: []string{"gfx1030", "gfx1201"}, SHA256: "cc", Size: 12,
			URL: "https://exemple/strata-nemochonk-0.1.94-windows-x86_64-hip.tar.gz"},
		{Shape: "NemoChonk Ultra", Version: "0.1.96", Platform: "windows", Backend: "hip",
			Archs: []string{"gfx1030"}, SHA256: "dd", Size: 13,
			URL: "https://exemple/strata-nemochonk-0.1.96-windows-x86_64-hip.tar.gz"},
	}
	return f
}

func proposition(out []map[string]any, forme string) map[string]any {
	for _, p := range out {
		if p["forme"] == forme {
			return p
		}
	}
	return nil
}

func TestLeGabaritNePosePlusLeContexteEnDur(t *testing.T) {
	gabarit := litLaSource(t, "index.tmpl.html")
	ancre := `id="moe-install-context"`
	if n := strings.Count(gabarit, ancre); n != 1 {
		t.Fatalf("%d champ de contexte dans le gabarit, 1 attendu : le filet n'a pas trouve la ligne", n)
	}
	for _, l := range strings.Split(gabarit, "\n") {
		if !strings.Contains(l, ancre) {
			continue
		}
		if i := strings.Index(l, ancre); strings.Contains(l[i:], `value="`) {
			t.Errorf("le gabarit porte une valeur de contexte en dur : %s", strings.TrimSpace(l))
		}
		if !strings.Contains(l, `placeholder="—"`) {
			t.Errorf("le champ vide doit le dire : %s", strings.TrimSpace(l))
		}
	}
	for _, l := range strings.Split(gabarit, "\n") {
		if !strings.Contains(l, `id="moe-install-reserve"`) {
			continue
		}
		if i := strings.Index(l, `id="moe-install-reserve"`); strings.Contains(l[i:], `value="`) {
			t.Errorf("le gabarit porte une reserve en dur : %s", strings.TrimSpace(l))
		}
	}

	js := litLaSource(t, "js/10b-moe.js")
	if n := strings.Count(js, "moeRemplirReglages("); n != 2 {
		t.Errorf("moeRemplirReglagesappelee %d fois, 2 attendues (la definition et l'appel depuis openMoe)", n)
	}
	if !strings.Contains(js, "installations_proposees") {
		t.Error("le JS ne lit pas installations_proposees : la derniere publication du fabricant resterait invisible")
	}
	if !strings.Contains(js, "if(ctx)body.context=ctx;") {
		t.Error("le JS envoie un contexte meme vide : le reglage ne viendrait plus de la donnee")
	}
}

func TestLeMillesimeDemandeDesigneSonPaquet(t *testing.T) {
	f := feedPourLaCarte()
	d := demandeMoteurStrata{Plateforme: "windows", Backend: "hip", Arch: "gfx1201", Moteur: "0.1.93"}
	p, err := choisirPaquetMoteur(f, d)
	if err != nil {
		t.Fatalf("choisir le paquet : %v", err)
	}
	if p.Version != "0.1.93" {
		t.Errorf("le paquet choisi est %s, le 0.1.93 demande attendu : le feed est parcouru dans son ordre, pas vers le millésime voulu", p.Version)
	}
	d.Moteur = "0.1.94"
	if p, err = choisirPaquetMoteur(f, d); err != nil || p.Version != "0.1.94" {
		t.Errorf("le 0.1.94 demande doit etre pose : %v %+v", err, p)
	}
	d.Moteur = ""
	if p, err = choisirPaquetMoteur(f, d); err != nil || p.Version == "" {
		t.Errorf("sans millésime demande, le repli du feed doit repondre : %v %+v", err, p)
	}
}

func TestLePlusRecentEstProposeQuandLeDossierAbsente(t *testing.T) {
	parallelTestHome(t)
	feed := feedPourLaCarte()

	out := installationsProposeesDuFeed(feed, "windows", "hip", "gfx1201", nil)
	if len(out) != 2 {
		t.Fatalf("%d propositions, 2 attendues : %+v", len(out), out)
	}
	if classique := proposition(out, ""); classique == nil || classique["version"] != "0.1.94" {
		t.Errorf("le classique propose devrait etre le 0.1.94, got %+v", classique)
	}
	if nemo := proposition(out, "nemochonk"); nemo == nil || nemo["version"] != "0.1.94" {
		t.Errorf("le nemochonk propose devrait etre le 0.1.94 nomme pour gfx1201, got %+v", nemo)
	}
	if nemo := proposition(out, "nemochonk"); nemo != nil && nemo["sha256"] != "cc" {
		t.Errorf("sha256 %v, « cc » attendu : la proposition doit porter de quoi verifier", nemo["sha256"])
	}

	poses := []moteurStrataPose{{Mill: "0.1.93", Dossier: "strata-0.1.93-hip", Complet: true}}
	out = installationsProposeesDuFeed(feed, "windows", "hip", "gfx1201", poses)
	if len(out) != 1 || proposition(out, "nemochonk") == nil {
		t.Errorf("le classique etant pose, seule la forme absente est proposee : %+v", out)
	}

	if out = installationsProposeesDuFeed(feed, "windows", "hip", "gfx9999", nil); len(out) != 0 {
		t.Errorf("une carte que le fabricant ne nomme pas ne recoit aucune proposition : %+v", out)
	}
	if out = installationsProposeesDuFeed(nil, "windows", "hip", "gfx1201", nil); len(out) != 0 {
		t.Errorf("sans feed, aucune proposition : %+v", out)
	}
}
