package aidros

// aidros_conv.go — la conversation UNIQUE et sans fin du mode Jean. Choisir le mode
// Jean rouvre toujours ce même fil (id fixe), jamais une conversation neuve : le
// compactage (mémoire longue) le garde léger, le journal garde tout le reste.
// Jean peut aussi y écrire DE LUI-MÊME : le compte-rendu d'une tâche créée en
// mode Jean (rappel, veille…) arrive dans ce fil comme un message de Jean, avec
// une notification push, et son travail s'y affiche en direct pendant qu'elle
// tourne.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	aidrosConvID    = "aidros"
	jeanConvIDAvant = "jean"
	// aidrosTaskSlug : « projet » des tâches du mode (pseudo-projet, jamais une
	// vraie mémoire de projet). Il s'appelait « _jean » avant la campagne du 26/11,
	// et c'est LA MÊME valeur que jeanDirNomAvant (aidros_memory.go), le dossier de
	// mémoire du mode : une seule paire pour les deux usages, surveillée par
	// TestPairesDeNomsMarque. ⚠ C'est une VALEUR DÉJÀ ÉCRITE DANS LA BASE de chaque
	// poste — le champ Project des tâches (tasks.go, en bbolt) et celui des archives
	// de conversation (chat_history.go:297/:357). migrate_noms.go ne migre que les
	// fichiers du disque, PAS les valeurs de bbolt : « _jean » y reste donc écrit, et
	// la lecture doit admettre les deux noms. Écrire le neuf, admettre l'ancien.
	aidrosTaskSlug    = "_aidros"
	jeanTaskSlugAvant = "_jean"
	// jeanSilence : réponse d'une tâche Jean qui n'a rien d'utile à dire (une
	// veille sans nouveauté). Rien n'est alors posté.
	jeanSilence = "SILENCE"

	// Les deltas du fil du mode, côté serveur et côté navigateur. Ils s'appelaient
	// « jean_task » / « jean_post » avant la campagne du 27/11, et ces noms sont
	// PERSISTÉS : chaque événement du champ Log d'une conversation archivée (bbolt)
	// porte le nom sous lequel il a été écrit. migrate_noms ne migre que les
	// fichiers du disque, PAS les valeurs de bbolt.
	// ⚠ LE RISQUE N'EST PAS UNE ERREUR, C'UNE DISPARITION. Le fil d'un poste d'avant
	// se rejoue depuis la base : lu sous un seul nom, un delta ne lève pas d'erreur,
	// il ne fait pas partie du fil. La conversation de Jean devient PLUS COURTE à
	// l'écran, sans que rien ne rougisse — exactement le piège des noms d'outils du
	// 27/11 (les fiches cessent de compter), au même endroit.
	// DONC : écrire le neuf, LIRE les deux, des deux côtés du contrat. La table
	// s'appelle ici deltasModeAvant ; le JavaScript a la sienne (09-stream.js), et
	// les deux sont surveillées par TestPairesDeNomsMarque.
	aidrosModeVal      = "aidros"
	jeanModeValAvant   = "jean"
	aidrosTaskDelta    = "aidros_task"
	jeanTaskDeltaAvant = "jean_task"
	aidrosPostDelta    = "aidros_post"
	jeanPostDeltaAvant = "jean_post"
	// aidrosScriptsCle : la clé de RÉPONSE HTTP qui porte les scripts du mode au
	// tableau des tâches (web_tasks.go ↔ 16-tasks.js). Elle n'est pas persistée,
	// mais elle traverse le contrat Go↔JS : la renommer des deux côtés sans le JS
	// rend la liste muette, et une interface d'un poste d'avant la relit sous son
	// nom d'hier.
	aidrosScriptsCle    = "aidros_scripts"
	jeanScriptsCleAvant = "jean_scripts"
)

// deltasModeAvant : les noms d'hier que la LECTURE admet, avec leur nom d'aujourd'hui.
// Lu par le filtre du journal (chat_conversation.go) — le seul endroit où le serveur
// LIT un delta. Un nom oublié ici : les tâches d'un poste d'avant restent collées
// dans le journal au lieu d'en sortir, et le fil grossit sans que personne s'en plaigne.
var deltasModeAvant = map[string]string{
	jeanTaskDeltaAvant: aidrosTaskDelta,
	jeanPostDeltaAvant: aidrosPostDelta,
}

// deltaDuMode : la valeur du delta `neuf` sous son nom d'aujourd'hui, ou sous celui
// d'hier si la conversation a été écrite avant la bascule. `trouvé` distingue une
// absence d'une valeur vide — pour un delta, les deux ne se traitent pas pareil.
func deltaDuMode(log map[string]any, neuf string) (v any, trouvé bool) {
	if v, ok := log[neuf]; ok {
		return v, true
	}
	for avant, courant := range deltasModeAvant {
		if courant != neuf {
			continue
		}
		if v, ok := log[avant]; ok {
			return v, true
		}
	}
	return nil, false
}

func modeDuJour(m string) string {
	if m == jeanModeValAvant {
		return aidrosModeVal
	}
	return m
}

func convIDDuJour(id string) string {
	if id == jeanConvIDAvant {
		return aidrosConvID
	}
	return id
}

func convIDAdmis(id string) bool { return convIDDuJour(id) == aidrosConvID }

func tousLesNomsDeConv(id string) []string {
	if convIDAdmis(id) {
		return []string{aidrosConvID, jeanConvIDAvant}
	}
	return []string{id}
}

// ---- ouvrir / vider la conversation ------------------------------------------

// OpenAidros fait de la conversation Jean la conversation active (créée au besoin).
func (c *Conversation) OpenAidros() error {
	if convIDAdmis(c.currentID()) {
		return nil
	}
	// Une tâche de Jean tourne déjà : on l'affiche dans le fil qu'on ouvre.
	defer c.jeanTaskReplay()
	// Le fil vivant enregistré est déjà celui de Jean (la RAM l'a perdu, par
	// exemple après une lecture ratée au démarrage) : il fait foi. L'archive de
	// Jean n'est presque jamais réécrite et peut dater de plusieurs jours ; la
	// rouvrir écrasait le fil vivant (#175).
	if live := liveConvOnDisk(); live != nil && convIDAdmis(live.ID) {
		c.restoreLive(live)
		return nil
	}
	if _, ok := loadArchive(aidrosConvID); ok {
		return c.OpenSession(aidrosConvID)
	}
	c.upsertSession()
	c.Reset()
	c.mu.Lock()
	c.ID = aidrosConvID
	c.Mode = aidrosModeVal
	c.ActiveTitle = nomDeLAssistant
	c.mu.Unlock()
	c.persist()
	return nil
}

// handleChatAidros (POST) : ouvre la conversation Jean.
func handleChatAidros(w http.ResponseWriter, r *http.Request) {
	if err := conv.OpenAidros(); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "active": aidrosConvID})
}

// ClearAidrosContext vide le contexte du MODÈLE dans le fil Jean, sans toucher au
// fil affiché : Jean repart léger (profil réinjecté au prochain message), et tout
// ce qui a été dit reste dans le journal et à l'écran.
func (c *Conversation) ClearAidrosContext() error {
	c.mu.Lock()
	if !convIDAdmis(c.ID) {
		c.mu.Unlock()
		return fmt.Errorf("la conversation %s n'est pas ouverte", nomDeLAssistant)
	}
	if c.Generating && c.runningTaskID == "" {
		c.mu.Unlock()
		return ErrBusy
	}
	old := c.Messages
	c.Messages = nil
	c.CtxUsed = 0
	epoch := c.epoch
	c.mu.Unlock()
	aidrosReflectBeforeClear(old) // rien de non révisé ne doit partir avec le contexte
	c.appendDelta(epoch, map[string]any{"ctx_cleared": true})
	c.appendDelta(epoch, map[string]any{"ctx_used": 0})
	c.persist()
	return nil
}

// handleChatAidrosClear (POST) : « Vider le contexte » du mode Jean.
func handleChatAidrosClear(w http.ResponseWriter, r *http.Request) {
	if err := conv.ClearAidrosContext(); err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

// ---- messages spontanés ------------------------------------------------------

// JeanPost dépose un message de Jean dans sa conversation, qu'elle soit affichée
// ou non. Si un tour y tourne, on attend qu'il finisse (le message ne doit pas
// s'intercaler au milieu d'une réponse).
func (c *Conversation) AidrosPost(text string) {
	text = strings.TrimSpace(aidrosApplyRules(text)) // règles appliquées aussi aux messages des tâches
	if text == "" || strings.EqualFold(strings.Trim(text, " .\n"), jeanSilence) {
		return
	}
	deadline := time.Now().Add(30 * time.Minute)
	for {
		c.mu.Lock()
		active := convIDAdmis(c.ID)
		if active && c.Generating && c.runningTaskID == "" && time.Now().Before(deadline) {
			c.mu.Unlock()
			time.Sleep(2 * time.Second)
			continue
		}
		if active {
			c.Messages = append(c.Messages, Message{Role: "assistant", Content: text})
			epoch := c.epoch
			c.mu.Unlock()
			c.appendDelta(epoch, map[string]any{aidrosPostDelta: text})
			c.persist()
			c.upsertSessionMeta()
		} else {
			c.mu.Unlock()
			if err := jeanPostToArchive(text); err != nil {
				fmt.Fprintf(os.Stderr, "[aidros] message non déposé : %v\n", err)
				return
			}
		}
		break
	}
	aidrosMu.Lock()
	_ = aidrosAppendLocked("message", nomDeLAssistant+" (de lui-même) : "+clipRunes(text, aidrosAutoExcerpt))
	aidrosMu.Unlock()
	// Corps générique : la notification transite par Apple/Google.
	if hasPushSubs() {
		go sendPushToAll(nomDeLAssistant, nomDeLAssistant+" t'a envoyé un message")
	}
}

// jeanPostToArchive ajoute le message à la conversation Jean archivée (pas
// affichée en ce moment). Elle est créée si elle n'existe pas encore.
func jeanPostToArchive(text string) error {
	a, ok := loadArchive(aidrosConvID)
	if !ok {
		a = &convArchive{ID: aidrosConvID, Project: aidrosTaskSlug, Title: nomDeLAssistant, Mode: aidrosModeVal}
	}
	now := time.Now().UnixMilli()
	a.Messages = append(a.Messages, Message{Role: "assistant", Content: text})
	a.Seq++
	a.Log = append(a.Log, LogEvent{Seq: a.Seq, TS: now, Delta: map[string]any{aidrosPostDelta: text}})
	a.SavedAt = now
	return saveArchive(a)
}

// ---- tâches de Jean ----------------------------------------------------------

// taskScope : à quelles tâches s'appliquent les outils task_* de ce tour. En mode
// Jean, celles de Jean ; sinon celles du projet actif.
func taskScope(args map[string]any) string {
	if args[aidrosTaskSlug] == true || args[jeanTaskSlugAvant] == true {
		// == true, et pas la valeur seule : args est une map[string]any (le JSON de
		// l'appel d'outil), une valeur d'une autre sorte n'est pas un faux.
		return aidrosTaskSlug
	}
	return activeProjectSlug()
}

// estTacheDuMode : ce slug est-il celui du mode, sous son nom d'aujourd'hui ou
// sous celui d'hier ? La base n'étant pas migrée, les deux y vivent.
func estTacheDuMode(slug string) bool {
	return slug == aidrosTaskSlug || slug == jeanTaskSlugAvant
}

// jeanTaskPrompt : consigne ajoutée à une tâche Jean. Son texte final devient un
// message dans la conversation Jean.
func aidrosTaskPrompt(p string) string {
	return p + "\n\n(Your final answer is sent to the user as a message in your conversation with them: write it directly to them, short and natural, in their language. If there is nothing worth telling them this time, answer exactly " + jeanSilence + ".)"
}

// Tâche de Jean en cours et son dernier outil, pour la montrer aussi à qui ouvre
// le fil Jean pendant qu'elle tourne.
var (
	aidrosTaskMu   sync.Mutex
	aidrosTaskName string
	aidrosTaskTool string
)

// jeanTaskDelta publie l'état de la tâche Jean dans le fil Jean, s'il est affiché.
// L'UI en fait la ligne d'activité animée (« Travaille sur… », « Cherche… »).
func (c *Conversation) jeanTaskDelta(d map[string]any) {
	c.mu.Lock()
	active, epoch := convIDAdmis(c.ID), c.epoch
	c.mu.Unlock()
	if active {
		c.appendDelta(epoch, map[string]any{aidrosTaskDelta: d})
	}
}

func (c *Conversation) aidrosTaskStart(name string) {
	aidrosTaskMu.Lock()
	aidrosTaskName, aidrosTaskTool = name, ""
	aidrosTaskMu.Unlock()
	c.jeanTaskDelta(map[string]any{"name": name})
}

// jeanTaskAct signale l'outil que la tâche vient d'appeler (une fois par changement).
func (c *Conversation) aidrosTaskAct(tool string) {
	aidrosTaskMu.Lock()
	same := tool == aidrosTaskTool
	aidrosTaskTool = tool
	name := aidrosTaskName
	aidrosTaskMu.Unlock()
	if !same {
		c.jeanTaskDelta(map[string]any{"name": name, "tool": tool})
	}
}

func (c *Conversation) aidrosTaskEnd() {
	aidrosTaskMu.Lock()
	aidrosTaskName, aidrosTaskTool = "", ""
	aidrosTaskMu.Unlock()
	c.jeanTaskDelta(map[string]any{"done": true})
}

// jeanTaskReplay republie la tâche en cours (s'il y en a une) dans le fil Jean.
func (c *Conversation) jeanTaskReplay() {
	aidrosTaskMu.Lock()
	name, tool := aidrosTaskName, aidrosTaskTool
	aidrosTaskMu.Unlock()
	if name != "" {
		c.jeanTaskDelta(map[string]any{"name": name, "tool": tool})
	}
}

// ---- contexte vidé après inactivité ------------------------------------------

// jeanIdleHours : délai d'inactivité (heures) au-delà duquel le prochain message
// repart d'un contexte vide. Clé de config JEAN_IDLE_HOURS, 0 = jamais. 3 h par
// défaut : une conversation reprise le lendemain n'a pas besoin de traîner celle
// de la veille (le journal et jean_search la retrouvent au besoin), et le fil
// unique de Jean ne grossit plus sans fin.
func aidrosIdleHours() float64 {
	if v := strings.TrimSpace(ReadConfig()["JEAN_IDLE_HOURS"]); v != "" {
		if h, err := strconv.ParseFloat(v, 64); err == nil && h >= 0 {
			return h
		}
	}
	return 3
}

// jeanIdleExpired : le dernier message de l'UTILISATEUR (pas les messages
// spontanés de Jean) date-t-il de plus que le délai ?
func aidrosIdleExpired(log []LogEvent, now time.Time) bool {
	h := aidrosIdleHours()
	if h <= 0 {
		return false
	}
	for i := len(log) - 1; i >= 0; i-- {
		if _, ok := log[i].Delta["user"]; ok {
			return now.Sub(time.UnixMilli(log[i].TS)) > time.Duration(h*float64(time.Hour))
		}
	}
	return false
}

// ---- plusieurs appareils -------------------------------------------------------

// errOtherConvBusy : l'envoi viserait une autre conversation que celle qui génère.
var errOtherConvBusy = fmt.Errorf("une réponse est en cours dans une autre conversation (sur un autre appareil ?) : attends qu'elle finisse")

// alignConvForMode garantit qu'un message part dans la BONNE conversation. Le
// serveur n'a qu'une conversation active, partagée par tous les appareils : un
// téléphone resté en mode Jean pendant qu'un autre appareil ouvrait une
// conversation de projet envoyait sa question DANS ce projet (et la réponse
// n'apparaissait jamais chez Jean). Ici :
//   - mode Jean demandé, conversation active ≠ Jean → on ouvre celle de Jean ;
//   - autre mode demandé, conversation active = Jean → nouvelle conversation.
//
// Jamais pendant une génération (on ne coupe pas une réponse en cours ailleurs).
func (c *Conversation) alignConvForMode(want string) error {
	onAidros := convIDAdmis(c.currentID())
	if (want == aidrosModeVal) == onAidros {
		return nil
	}
	if c.isGenerating() {
		return errOtherConvBusy
	}
	if want == aidrosModeVal {
		return c.OpenAidros()
	}
	c.NewSession()
	return nil
}

// liveConvOnDisk relit la conversation active enregistrée, ou nil si elle est
// absente ou illisible.
func liveConvOnDisk() *Conversation {
	b, err := getStoreBytesErr(bkChat, "conversation")
	if err != nil || len(b) == 0 {
		return nil
	}
	var live Conversation
	if json.Unmarshal(b, &live) != nil || live.ID == "" {
		return nil
	}
	return &live
}

// restoreLive recharge en RAM le fil vivant enregistré, sans le réécrire.
func (c *Conversation) restoreLive(live *Conversation) {
	c.upsertSession()
	c.Stop()
	c.mu.Lock()
	c.ID = live.ID
	c.Project = activeProjectSlug()
	c.Messages = live.Messages
	c.Log = live.Log
	c.Seq = live.Seq
	c.CtxUsed = live.CtxUsed
	c.CompactCount = live.CompactCount
	c.ActiveTitle = live.ActiveTitle
	c.ActiveFav = live.ActiveFav
	c.Mode = aidrosModeVal
	c.epoch++
	c.pendingReplay = true
	c.Generating = false
	c.cancel = nil
	c.cond.Broadcast()
	c.mu.Unlock()
	convLoadSuspect.Store(false) // fil retrouvé : rien à mettre de côté
}
