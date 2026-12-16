package aidros

// aidros_consolidate.go — le SOMMEIL de Jean : la consolidation de sa mémoire.
//
// La révision (aidros_reflect.go) ajoute au fil de l'eau. Sans ménage, au bout de
// quelques mois la mémoire devient un tas : un même fait dans le profil ET une
// fiche, une leçon contredite par une correction plus récente, une fiche dont la
// moitié des étapes ont été rapiécées. La consolidation relit TOUTE la mémoire
// d'un coup, à froid, et la remet d'aplomb : fusionner, trancher les
// contradictions (la plus récente gagne), ranger chaque chose à sa place.
//
// Quand : une fois que Jean est resté inactif assez longtemps pour que son
// contexte soit vidé au prochain message (JEAN_IDLE_HOURS). Le tour part d'un
// contexte neuf, ce qui évince le cache de la conversation ; mais ce cache-là
// serait jeté de toute façon au prochain message. Coût réel : nul. Et seulement
// si la mémoire a bougé depuis la dernière consolidation.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	aidrosConsolidateMaxIter   = 24
	aidrosConsolidateFullChars = 16000 // fiches données en entier sous ce total, sinon leur index
	aidrosConsolidateLogLines  = 40    // derniers changements de mémoire montrés
)

// jeanMemDirty : la mémoire durable (profil, leçons, fiches) a changé depuis la
// dernière consolidation. Posé par jeanWrite.
var aidrosMemDirty atomic.Bool

var aidrosConsolidateTimer struct {
	t   *time.Timer
	due time.Time // échéance à l'heure murale
	gen uint64    // un pas d'un minuteur remplacé ne relance rien
}

// jeanConsolidateStep : le minuteur avance par pas d'au plus une minute et compare
// l'heure murale à l'échéance. Un seul time.AfterFunc suit l'horloge monotone, qui
// s'arrête pendant une veille (WSL2, Mac, Linux en S3) : la consolidation partait
// en retard de toute la durée de la veille, parfois hors de la nuit (#159).
const jeanConsolidateStep = time.Minute

// jeanLockedLogged : « mémoire verrouillée » n'est écrit qu'une fois par attente.
var jeanLockedLogged atomic.Bool

func aidrosConsolidateDelay() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("AJEAN_JEAN_CONSOLIDATE_DELAY")); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	h := aidrosIdleHours()
	if h <= 0 {
		h = 3
	}
	return time.Duration(h*float64(time.Hour)) + 2*time.Minute
}

// jeanConsolidateArm : (re)programme la consolidation après la dernière activité.
// Appelée sous jeanReflect.mu.
func aidrosConsolidateArmLocked(d time.Duration) {
	if aidrosConsolidateTimer.t != nil {
		aidrosConsolidateTimer.t.Stop()
	}
	aidrosConsolidateTimer.gen++
	aidrosConsolidateTimer.due = time.Now().Round(0).Add(d) // Round(0) : sans lecture monotone
	aidrosConsolidateTimer.t = time.AfterFunc(min(d, jeanConsolidateStep), jeanConsolidateTick(aidrosConsolidateTimer.gen))
}

// jeanConsolidateTick : un pas du minuteur ; lance la consolidation une fois
// l'échéance murale passée, sinon reprogramme le pas suivant.
func jeanConsolidateTick(gen uint64) func() {
	return func() {
		aidrosReflect.mu.Lock()
		if gen != aidrosConsolidateTimer.gen {
			aidrosReflect.mu.Unlock()
			return
		}
		if left := aidrosConsolidateTimer.due.Sub(time.Now().Round(0)); left > 0 {
			aidrosConsolidateTimer.t = time.AfterFunc(min(left, jeanConsolidateStep), jeanConsolidateTick(gen))
			aidrosReflect.mu.Unlock()
			return
		}
		aidrosReflect.mu.Unlock()
		runAidrosConsolidate()
	}
}

// jeanConsolidateArmAtStart : au démarrage du serveur. Le minuteur ne vit qu'en
// mémoire et n'était armé que par un échange avec Jean : une machine relancée
// sans lui parler ne consolidait jamais, même si sa mémoire avait changé la
// veille. On l'arme donc ici dès que la mémoire a bougé depuis la dernière
// consolidation (comparaison des dates, qui survit au redémarrage).
func aidrosConsolidateArmAtStart() {
	if !aidrosReflectEnabled() || !jeanMemChangedSinceConsolidation() {
		return
	}
	now := time.Now()
	d, why := aidrosUntilSleepWindow(now), "mémoire modifiée depuis la dernière"
	if aidrosSleepWindowMissed(now) {
		// une nuit est passée sans elle (machine éteinte, en veille, mémoire
		// verrouillée à 3 h) : rattrapage, après le démarrage du moteur (#166)
		d, why = 10*time.Minute, "nuit manquée, rattrapage"
	}
	if d == 0 {
		d = 5 * time.Minute // déjà dans la plage : laisser le moteur démarrer
	}
	aidrosReflect.mu.Lock()
	aidrosConsolidateArmLocked(d)
	aidrosReflect.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[aidros] consolidation programmée vers %s (%s)\n", now.Add(d).In(loc(defaultTaskTZ())).Format("02/01 15:04"), why)
}

// jeanSleepWindowMissed : une plage de nuit s'est terminée après un changement de
// mémoire sans qu'aucune consolidation n'ait suivi. Sur un poste éteint la nuit, la
// consolidation était sinon reportée à chaque démarrage au 3 h suivant, lui aussi
// manqué : jamais faite (#166). Une machine allumée la nuit a consolidé dans sa
// plage, donc rien ne change pour elle.
func aidrosSleepWindowMissed(now time.Time) bool {
	last, changed := aidrosMemTimes()
	if !changed.After(last) {
		return false
	}
	n := now.In(loc(defaultTaskTZ()))
	end := time.Date(n.Year(), n.Month(), n.Day(), jeanSleepHour(), 0, 0, 0, n.Location()).Add(aidrosSleepSpan * time.Hour)
	if end.After(n) {
		end = end.AddDate(0, 0, -1) // la dernière plage terminée
	}
	return changed.Before(end)
}

// jeanTurnCaps : les réglages du dernier tour Jean, ou ceux d'un tour Jean par
// défaut si aucun n'a eu lieu depuis le démarrage (consolidation armée par
// jeanConsolidateArmAtStart). Sans ça elle serait partie sans aucun outil.
// Appelée sous jeanReflect.mu.
func aidrosTurnCapsLocked() (Caps, float64) {
	caps, temp := aidrosReflect.caps, aidrosReflect.temp
	if !caps.Aidros {
		caps = globalCaps()
		caps.Mem = MemOff
		caps.Aidros = true
	}
	if temp == 0 {
		temp = 0.7
	}
	return caps, temp
}

// Le sommeil ne démarre que dans sa plage de deux heures, à l'heure de
// l'utilisateur (3 h par défaut, réglable) : en journée il occupait les cartes et
// faisait croire à une utilisation inconnue.
const (
	aidrosSleepDefaultHour = 3
	aidrosSleepSpan        = 2 // heures
)

// Les deux clés de réglage du sommeil portaient le nom d'hier ; elles sont lues sous
// les deux (getStrLa) et écrites sous celui d'aujourd'hui, l'ancienne retirée
// (putStrLa). Leurs défauts propres, mesurés et nommés :
//
//	aidros_sleep_hour   — perdu, l'heure retombe sur aidrosSleepDefaultHour (3 h) :
//	                      la consolidation se joue à une heure que l'humain n'a pas
//	                      choisie, et rien ne le dit.
//	aidros_sleep_preset — perdu, la consolidation repart sur le preset ACTIF : elle
//	                      consomme le moteur que l'humain a sélectionné pour lui.
//
// Figées dans TestPairesDeNomsMarque.
const (
	aidrosSleepHourKey      = "aidros_sleep_hour"
	jeanSleepHourKeyAvant   = "jean_sleep_hour"
	aidrosSleepPresetKey    = "aidros_sleep_preset"
	jeanSleepPresetKeyAvant = "jean_sleep_preset"
)

// jeanSleepHour : heure de début du sommeil (0-23), réglée par l'utilisateur.
func jeanSleepHour() int {
	v := strings.TrimSpace(getStrLa(bkState, aidrosSleepHourKey, jeanSleepHourKeyAvant))
	if h, err := strconv.Atoi(v); err == nil && h >= 0 && h < 24 {
		return h
	}
	return aidrosSleepDefaultHour
}

// jeanSleepForce : sommeil demandé à la main (bouton) ; passe outre la plage
// horaire et l'absence de changement en mémoire, une seule fois.
var jeanSleepForce atomic.Bool

// jeanSleeping : consolidation en cours ; l'interface montre Jean endormi.
var aidrosSleeping atomic.Bool

// jeanInSleepWindow : l'heure tombe dans la plage (qui peut passer minuit).
func jeanInSleepWindow(h int) bool { return (h-jeanSleepHour()+24)%24 < aidrosSleepSpan }

// jeanUntilSleepWindow : 0 si on est dans la plage du sommeil, sinon le délai
// jusqu'à sa prochaine ouverture.
func aidrosUntilSleepWindow(now time.Time) time.Duration {
	now = now.In(loc(defaultTaskTZ()))
	if jeanInSleepWindow(now.Hour()) {
		return 0
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), jeanSleepHour(), 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Sub(now)
}

func runAidrosConsolidate() {
	forced := jeanSleepForce.Load()
	if !forced && !aidrosMemDirty.Load() && !jeanMemChangedSinceConsolidation() {
		return
	}
	if !forced && os.Getenv("AJEAN_JEAN_CONSOLIDATE_DELAY") == "" {
		if d := aidrosUntilSleepWindow(time.Now()); d > 0 && !aidrosSleepWindowMissed(time.Now()) {
			aidrosReflect.mu.Lock()
			aidrosConsolidateArmLocked(d)
			aidrosReflect.mu.Unlock()
			fmt.Fprintf(os.Stderr, "[aidros] consolidation reportée à la plage de nuit (%s)\n", time.Now().Add(d).In(loc(defaultTaskTZ())).Format("02/01 15:04"))
			return
		}
	}
	// Occupé ou mémoire verrouillée : on repasse plus tard SANS rien basculer. La
	// bascule vers le preset du sommeil redémarre le moteur ; faite avant ce
	// contrôle, elle coupait une réponse en cours pour rien (#162).
	busy := conv.isGenerating()
	aidrosReflect.mu.Lock()
	if busy || aidrosReflect.cancel != nil {
		aidrosConsolidateArmLocked(10 * time.Minute)
		aidrosReflect.mu.Unlock()
		return
	}
	aidrosReflect.mu.Unlock()
	if memEncActive() && !memUnlocked() {
		// Après un démarrage à froid, la clé n'arrive qu'au déverrouillage (qui
		// reprogramme aussi) : on réessaie, au lieu d'abandonner jusqu'au prochain
		// échange avec Jean (#159).
		if !jeanLockedLogged.Swap(true) {
			fmt.Fprintf(os.Stderr, "[aidros] consolidation en attente : mémoire verrouillée\n")
		}
		aidrosReflect.mu.Lock()
		aidrosConsolidateArmLocked(30 * time.Minute)
		aidrosReflect.mu.Unlock()
		return
	}
	jeanLockedLogged.Store(false)

	// Une révision encore due passe d'abord : elle voit le fil, pas nous.
	aidrosReflect.mu.Lock()
	pending := aidrosReflect.pending + aidrosReflect.orphanN
	aidrosReflect.mu.Unlock()
	if pending > 0 {
		runAidrosReflect()
	}

	// Preset du sommeil : la nuit tourne sur le modèle choisi pour ça, pas sur
	// celui laissé actif la veille (un petit modèle rapide raserait la mémoire).
	// On revient ensuite au preset de la veille, sauf si quelqu'un a changé entre-temps.
	if id := jeanSleepPreset(); id != "" {
		if prev := activePresetID(); prev != id {
			if err := ensurePreset(id, 15*time.Minute); err != nil {
				fmt.Fprintf(os.Stderr, "[aidros] consolidation reportée, preset du sommeil : %v\n", err)
				aidrosReflect.mu.Lock()
				aidrosConsolidateArmLocked(time.Hour)
				aidrosReflect.mu.Unlock()
				return
			}
			defer func() {
				if prev != "" && activePresetID() == id {
					if err := ensurePreset(prev, 15*time.Minute); err != nil {
						fmt.Fprintf(os.Stderr, "[aidros] retour au preset %s après le sommeil : %v\n", prev, err)
					}
				}
			}()
		}
	}

	// Ordre des verrous : c.mu jamais sous jeanReflect.mu (voir runAidrosReflect).
	// (Revu après la bascule : une conversation a pu démarrer pendant le chargement.)
	c := conv
	c.mu.Lock()
	busy = c.Generating
	c.mu.Unlock()
	aidrosReflect.mu.Lock()
	if busy || aidrosReflect.cancel != nil || !healthCheck() {
		aidrosConsolidateArmLocked(10 * time.Minute)
		aidrosReflect.mu.Unlock()
		return
	}
	caps, temp := aidrosTurnCapsLocked()
	ctx, cancel := context.WithTimeout(context.Background(), aidrosSleepTimeout())
	ctx = context.WithValue(ctx, aidrosReflectKey{}, true)
	aidrosReflect.cancel = cancel
	aidrosReflect.mu.Unlock()
	defer cancel()
	defer jeanSleepForce.Store(false) // sommeil manuel : servi
	aidrosSleeping.Store(true)
	defer aidrosSleeping.Store(false)

	sum, rerr := aidrosConsolidateRun(ctx, cancel, caps, temp)
	aidrosReflect.mu.Lock()
	aidrosReflect.cancel = nil
	if rerr != nil {
		if rerr == errAidrosSleepRetry {
			aidrosConsolidateArmLocked(30 * time.Minute) // à retenter, pas perdue (#159)
		} else {
			aidrosMemDirty.Store(true) // à refaire
			aidrosConsolidateArmLocked(aidrosConsolidateDelay())
		}
		aidrosReflect.mu.Unlock()
		fmt.Fprintf(os.Stderr, "[aidros] consolidation interrompue : %v\n", rerr)
		return
	}
	aidrosReflect.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[aidros] consolidation : %s\n", sum)
}

var errAidrosSleepRetry = fmt.Errorf("mémoire illisible, à retenter")

// jeanSleepGroups : groupes de fiches donnés en entier au dernier dump (v2).
var aidrosSleepGroups int

// jeanConsolidateRun : le sommeil lui-même, sans planification ni bascule de
// preset (partagé avec le banc d'essai « aidros jean-sleep-test »). Renvoie le
// bilan lisible.
func aidrosConsolidateRun(ctx context.Context, cancel context.CancelFunc, caps Caps, temp float64) (string, error) {
	start := time.Now()
	aidrosSleepGroups = 0
	ctx = context.WithValue(ctx, aidrosSleepCtxKey{}, true)
	before := aidrosSnapMemory()
	dump, err := aidrosMemoryDump()
	if err != nil {
		return "", errAidrosSleepRetry
	}
	aidrosMemDirty.Store(false) // ce que la consolidation écrit la re-salira : normal, on ne relance pas pour ça
	prompt, maxIter, ver := aidrosConsolidatePrompt(), aidrosConsolidateMaxIter, "v1"
	if !aidrosSleepV1 {
		prompt, ver = aidrosSleepV2Prompt(), "v2"
		if aidrosSleepGroups > 0 {
			maxIter = aidrosSleepV2MaxIter
		}
	}
	msgs := []Message{{Role: "user", Content: prompt + "\n\n" + dump}}
	if sp := readSysPrompt(); sp != "" {
		msgs = append([]Message{{Role: "system", Content: sp}}, msgs...)
	}
	r := aidrosSilentRun(ctx, cancel, InjectSkills(msgs, caps), caps, temp, maxIter, "consolidation")
	aborted := ctx.Err() == context.Canceled && r.iter < maxIter
	if ver == "v2" && errors.Is(ctx.Err(), context.Canceled) && r.iter < maxIter { // plafond d'actions ou délai : fin normale, le travail reste
		// Tout ou rien : un sommeil coupé ne laisse pas une mémoire à moitié rangée.
		if err := aidrosRollback(before); err == nil && len(r.used) > 0 {
			aidrosMu.Lock()
			_ = aidrosAppendLocked("consolidation", "Sommeil interrompu : ses changements ont été annulés ("+strings.Join(r.used, " · ")+")")
			aidrosMu.Unlock()
		}
		aidrosMemDirty.Store(true)
		aidrosSleepSaveAfter(aidrosLastSnapID)
		aidrosSleepSaveMeta(aidrosLastSnapID, "sommeil", "interrompu", fmt.Sprintf("Sommeil interrompu, ses %d changement(s) ont été annulés", len(r.used)))
		return "", fmt.Errorf("interrompu (%d écriture(s) annulée(s))", len(r.used))
	}
	// Même interrompue (v1), une consolidation a pu écrire : le garde-fou passe toujours.
	if rep := aidrosGuardReport(aidrosGuardCheck(before)); rep != "" {
		aidrosMu.Lock()
		_ = aidrosAppendLocked("consolidation", rep)
		aidrosMu.Unlock()
		fmt.Fprintf(os.Stderr, "[aidros] %s\n", rep)
	}
	aidrosMemDirty.Store(false)
	aidrosMarkConsolidated()
	if aborted || (r.err != nil && r.iter == 0) {
		aidrosMemDirty.Store(true)
		return "", fmt.Errorf("interrompu")
	}
	stats := fmt.Sprintf("%s · %d écriture(s) · %d action(s) · %d groupe(s) · prompt %d tokens · %s", ver, len(r.used), r.iter, aidrosSleepGroups, r.totalToks, time.Since(start).Round(time.Second))
	sum := "rien à changer"
	if len(r.used) > 0 {
		sum = strings.Join(r.used, " · ")
		if r.said != "" && !strings.EqualFold(r.said, "ok") {
			sum = clipRunes(r.said, 400) + " (" + sum + ")"
		}
	}
	if len(r.used) > 0 || ver == "v2" {
		aidrosMu.Lock()
		_ = aidrosAppendLocked("consolidation", "Mémoire consolidée : "+sum)
		aidrosMu.Unlock()
	}
	aidrosSleepSaveAfter(aidrosLastSnapID)
	aidrosSleepSaveMeta(aidrosLastSnapID, "sommeil", "ok", sum)
	return stats + " · " + sum, nil
}

// jeanMemoryDump : toute la mémoire durable, en un texte lisible par le modèle.
func aidrosMemoryDump() (string, error) {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	facts, err := aidrosProfile()
	if err != nil {
		return "", err
	}
	ls, err := aidrosLessons()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("## PROFILE\n")
	for _, f := range facts {
		b.WriteString("- " + f.Key + ": " + f.Value + "\n")
	}
	b.WriteString("\n## LESSONS\n" + numberedLessons(ls) + "\n")
	if rs := aidrosRulesLocked(); len(rs) > 0 {
		b.WriteString("\n## RULES YOUR HARNESS ENFORCES (aidros_rule)\n")
		for _, r := range rs {
			b.WriteString(r.String() + "\n")
		}
	}
	fs := aidrosFiches(true)
	total := 0
	for _, f := range fs {
		total += len(f.Content)
	}
	userLoc := loc(defaultTaskTZ())
	usage := aidrosUsageLocked()
	if !aidrosSleepV1 {
		aidrosSleepGroups = aidrosSleepV2Fiches(&b, fs, usage)
		fs = nil // la v2 a écrit la partie fiches
	} else {
		b.WriteString("\n## FICHES (most recently changed first)\n")
	}
	for _, f := range fs {
		use := aidrosFicheUsageLine(f.Name, usage)
		changed := time.UnixMilli(f.ModTime).In(userLoc).Format("2006-01-02 15:04")
		if total <= aidrosConsolidateFullChars {
			fmt.Fprintf(&b, "\n### fiche %s (when: %s) · changed %s · %s\n%s\n", f.Name, f.When, changed, use, f.Content)
		} else {
			fmt.Fprintf(&b, "- %s (when: %s) · changed %s · %s · %d chars, aidros_read to open\n", f.Name, f.When, changed, use, len([]rune(f.Content)))
		}
	}
	// Ce qui existe vraiment dans son espace : une fiche qui cite un script
	// disparu se repère sans outil (la consolidation n'a pas bash).
	for _, d := range []struct{ label, dir string }{{"SCRIPTS FOLDER", aidrosScriptsDir()}, {"WORKSPACE", aidrosWorkspace()}} {
		ents, err := os.ReadDir(d.dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() {
				n += "/"
			}
			names = append(names, n)
			if len(names) == 60 {
				names = append(names, "…")
				break
			}
		}
		fmt.Fprintf(&b, "\n## FILES IN YOUR %s (top level)\n%s\n", d.label, strings.Join(names, ", "))
	}
	// Les derniers changements, datés : c'est ce qui permet de trancher une
	// contradiction (la version la plus récente l'emporte).
	var log []aidrosEntry
	for _, e := range aidrosJournalAll() {
		switch e.Kind {
		case "profil", "lecon", "fiche", "revision", "consolidation":
			log = append(log, e)
		}
	}
	if len(log) > aidrosConsolidateLogLines {
		log = log[len(log)-aidrosConsolidateLogLines:]
	}
	if len(log) > 0 {
		// Un texte du journal qui n'est plus dans la mémoire a été retiré ou
		// corrigé depuis (par Jean, l'utilisateur ou une correction à la main).
		// Vu en test : sans ce marquage, le ménage a remis dans une fiche une
		// fausse croyance corrigée le matin même, en la croyant « plus récente ».
		current := b.String()
		b.WriteString("\n## RECENT MEMORY CHANGES (oldest first)\n")
		for _, e := range log {
			text := strings.ReplaceAll(e.Text, "\n", " ")
			mark := ""
			if aidrosStaleChange(text, current) {
				mark = " [NO LONGER IN MEMORY: removed or corrected since, never bring it back]"
			}
			fmt.Fprintf(&b, "- %s %s: %s%s\n", e.When.In(userLoc).Format("2006-01-02 15:04"), e.Kind, clipRunes(text, 300), mark)
		}
	}
	// Les erreurs qui reviennent (aidros_consolidate_brief.go).
	b.WriteString(aidrosBriefSections())
	return b.String(), nil
}

func aidrosConsolidatePrompt() string {
	return `[MEMORY CONSOLIDATION. Silent maintenance while the user is away: nobody reads your answer.]
Below is your whole long-term memory. Tidy it so that future you finds the right thing at once and is never misled. Work through it:
1. Duplicates: the same information in two places → keep it only where it belongs (facts about the user → profile; a rule learned from a mistake → lessons; how to do a task → that task's fiche), remove the other copy (aidros_forget, or aidros_patch the fiche). Never move a lesson into the profile: lessons are the rules you must never break again (often after a repeated mistake); when a profile line repeats a lesson, remove the profile line.
2. Contradictions between two places of the CURRENT memory: the most recent change wins (see RECENT MEMORY CHANGES). The current memory is the truth: never bring back something that only appears in RECENT MEMORY CHANGES, it was removed or corrected on purpose.
3. A lesson that only concerns one fiche → aidros_lesson with fiche=<name>, then aidros_forget lecon-N.
4. Profile lines that are guessed, vague or outdated → fix (aidros_remember same key) or aidros_forget.
5. Fiches: make unclear or patched-up steps clean and precise with aidros_patch. Keep every step and pitfall that is still true. When a value changed (a number, a duration, a rate, a path, a method), replace the old value: never leave the new one next to the old, and check that the rest of the line still agrees with it.
6. Overlapping fiches (same task, or one tool/method replaced by a newer one): the newer fiche is the reference. Merge what is still true into it, then make the older one point to it (aidros_patch) or aidros_forget it if nothing is left. A fiche must never send you to an outdated method.
7. A fiche section "## Restauré (à réintégrer)" holds lines a past tidy-up lost by mistake: put each back where it belongs in that fiche (aidros_patch), then remove the section.
8. Dead weight: a fiche not opened for 60+ days and not changed recently, about something that is over or replaced (an old one-off project, an abandoned method) → aidros_forget it: it is archived, not lost (aidros_search still finds it, reading it brings it back). Keep fiches for things that come back from time to time (yearly events, rare but real procedures). Profile lines about things that are over → aidros_forget.
9. ERRORS MET AGAIN AND AGAIN (if listed): make sure a lesson, or the fiche of that task, says what works, so the error is not met again.
Rules: never invent anything; never delete something true and useful; prefer few precise edits. If everything is already clean, change nothing.
When done, reply with one short line saying what you changed (or just OK).`
}

// Marqueur de la dernière consolidation : sa date seule compte. Le drapeau
// jeanMemDirty ne survit pas à un redémarrage ; la comparaison des dates, si.
const aidrosConsolidatedMark = ".consolidated"

func aidrosMarkConsolidated() {
	p := filepath.Join(aidrosDir(), aidrosConsolidatedMark)
	_ = os.WriteFile(p, nil, 0o600)
	now := time.Now()
	_ = os.Chtimes(p, now, now)
}

// jeanMemChangedSinceConsolidation : un fichier du profil, des leçons ou d'une
// fiche est-il plus récent que la dernière consolidation ?
func jeanMemChangedSinceConsolidation() bool {
	last, changed := aidrosMemTimes()
	return changed.After(last)
}

// jeanMemTimes : la date de la dernière consolidation et celle du dernier
// changement du profil, des leçons ou d'une fiche.
func aidrosMemTimes() (last, changed time.Time) {
	if st, err := os.Stat(filepath.Join(aidrosDir(), aidrosConsolidatedMark)); err == nil {
		last = st.ModTime()
	}
	ents, _ := os.ReadDir(aidrosDir())
	for _, e := range ents {
		n := e.Name()
		if n != aidrosProfileFile && n != aidrosLessonsFile && !(strings.HasPrefix(n, aidrosFichePrefix) && strings.HasSuffix(n, ".md")) {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(changed) {
			changed = info.ModTime()
		}
	}
	return last, changed
}

// jeanStaleChange : le contenu d'une entrée du journal (après « : ») a-t-il
// disparu de la mémoire actuelle ? Comparaison par mots, comme les autres
// garde-fous. Une entrée sans contenu (« Fiche « x » retouchée ») n'est jamais
// marquée.
func aidrosStaleChange(text, current string) bool {
	i := strings.Index(text, " : ")
	if i < 0 {
		return false
	}
	content := text[i+3:]
	if j := strings.Index(content, "Maintenant : "); j >= 0 {
		content = content[j+len("Maintenant : "):] // profil remplacé : seule la nouvelle valeur compte
	}
	cw := aidrosWords(content)
	if len(cw) < 5 {
		return false
	}
	for _, line := range strings.Split(current, "\n") {
		if aidrosSimilar(cw, aidrosWords(line)) >= 0.6 {
			return false
		}
	}
	return true
}

// jeanSleepPreset : id du preset qui fait la consolidation ("" = preset actif).
// En base et non dans la config : une bascule de preset réécrit la config.
func jeanSleepPreset() string {
	return getStrLa(bkState, aidrosSleepPresetKey, jeanSleepPresetKeyAvant)
}

// GET : preset du sommeil + presets disponibles. POST {preset} : le règle.
func handleAidrosSleep(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var b struct {
			Preset *string `json:"preset"`
			Hour   *int    `json:"hour"`
			Now    bool    `json:"now"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Preset != nil {
			if err := putStrLa(bkState, aidrosSleepPresetKey, jeanSleepPresetKeyAvant, strings.TrimSpace(*b.Preset)); err != nil {
				sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if b.Hour != nil {
			if *b.Hour < 0 || *b.Hour > 23 {
				sendJSON(w, 400, map[string]any{"ok": false, "error": "heure invalide"})
				return
			}
			if err := putStrLa(bkState, aidrosSleepHourKey, jeanSleepHourKeyAvant, strconv.Itoa(*b.Hour)); err != nil {
				sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			aidrosConsolidateArmAtStart() // reprogramme sur la nouvelle plage
		}
		if b.Now {
			aidrosReflect.mu.Lock()
			running := aidrosReflect.cancel != nil
			if !running {
				jeanSleepForce.Store(true)
				aidrosConsolidateArmLocked(time.Second)
			}
			aidrosReflect.mu.Unlock()
			if running {
				sendJSON(w, 409, map[string]any{"ok": false, "error": nomDeLAssistant + " est déjà en train de réfléchir ou de dormir"})
				return
			}
			fmt.Fprintf(os.Stderr, "[aidros] sommeil lancé à la main\n")
		}
		sendJSON(w, 200, map[string]any{"ok": true, "hour": jeanSleepHour()})
		return
	}
	list, _ := ListPresets()
	ps := make([]map[string]string, 0, len(list))
	for _, p := range list {
		ps = append(ps, map[string]string{"id": p.ID, "name": p.Name})
	}
	aidrosReflect.mu.Lock()
	sleeping := aidrosReflect.cancel != nil && jeanSleepForce.Load()
	aidrosReflect.mu.Unlock()
	sendJSON(w, 200, map[string]any{"ok": true, "preset": jeanSleepPreset(), "presets": ps, "hour": jeanSleepHour(), "sleeping": sleeping || jeanSleepForce.Load()})
}
