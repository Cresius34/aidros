package aidros

// aidros_notes.go — prévenir Jean de ce que son arrière-plan a appris.
//
// Le bloc mémoire (profil, leçons, liste des fiches) est injecté une fois, en
// début de conversation, et n'est plus réécrit ensuite : c'est ce qui garde le
// cache du modèle. Mais la révision, la consolidation ou une tâche peuvent créer
// une fiche ou une leçon EN COURS de conversation : Jean ne la voyait pas et
// refaisait tout (vu en vrai : fiche youtube-vues créée en arrière-plan, puis
// même question, quinze appels et une 2ᵉ fiche en double).
//
// Ces changements sont donc mis en file et collés en tête du prochain message
// de l'utilisateur, comme la date. Ajout en FIN de conversation : le cache reste
// intact. Inutile sur un contexte neuf (le bloc mémoire est alors à jour).

import (
	"strings"
	"sync"
)

const aidrosNotesMax = 800

var aidrosNotes struct {
	mu    sync.Mutex
	items []string
}

func aidrosQueueNotes(items []string) {
	if len(items) == 0 {
		return
	}
	aidrosNotes.mu.Lock()
	defer aidrosNotes.mu.Unlock()
	aidrosNotes.items = append(aidrosNotes.items, items...)
	if len(aidrosNotes.items) > 20 {
		aidrosNotes.items = aidrosNotes.items[len(aidrosNotes.items)-20:]
	}
}

// jeanTakeNotes vide la file. fresh = contexte neuf : rien à signaler.
func aidrosTakeNotes(fresh bool) string {
	aidrosNotes.mu.Lock()
	items := aidrosNotes.items
	aidrosNotes.items = nil
	aidrosNotes.mu.Unlock()
	if fresh || len(items) == 0 {
		return ""
	}
	s := "[Memory updated in the background since your last answer (newer than your memory block): " + strings.Join(items, " · ")
	if r := []rune(s); len(r) > aidrosNotesMax {
		s = string(r[:aidrosNotesMax]) + "…"
	}
	return s + "]\n"
}

// jeanNoteFor : phrase courte pour une écriture d'arrière-plan réussie.
func aidrosNoteFor(tool, label string) string {
	switch tool {
	case "aidros_save":
		if f := aidrosFicheWhen(label); f != "" {
			return "fiche " + normFicheName(label) + " saved (when: " + f + ")"
		}
		return "fiche " + normFicheName(label) + " saved"
	case "aidros_patch":
		return "fiche " + normFicheName(label) + " updated"
	case "aidros_lesson":
		return "new lesson: " + clipRunes(label, 160)
	case "aidros_remember":
		return "profile " + label + " updated"
	case "aidros_rule":
		return "enforced rule changed"
	case "aidros_forget":
		return label + " removed or archived"
	}
	return ""
}

func aidrosFicheWhen(name string) string {
	aidrosMu.Lock()
	s, err := aidrosRead(ficheFile(normFicheName(name)))
	aidrosMu.Unlock()
	if err != nil || s == "" {
		return ""
	}
	return parseFiche(normFicheName(name), s).When
}
