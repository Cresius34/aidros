package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMutationHandlersRefuseGet(t *testing.T) {
	tests := []struct {
		name string
		h    http.HandlerFunc
	}{
		{"preset save", handlePresetSave},
		{"preset delete", handlePresetDelete},
		{"presets order", handlePresetsOrder},
		{"compact toggle", handleCompactToggle},
		{"prewarm toggle", handlePrewarmToggle},
		{"agent toggle", handleAgentToggle},
		{"mcp save", handleMCPSave},
		{"mcp delete", handleMCPDelete},
		{"mcp toggle", handleMCPToggle},
		{"mcp tool", handleMCPTool},
		{"mcp test", handleMCPTest},
		{"mcp timeouts", handleMCPTimeoutsSave},
		{"memory save", handleMemSave},
		{"memory delete", handleMemDelete},
		{"memory encrypt", handleMemEncrypt},
		{"memory decrypt", handleMemDecrypt},
		{"memory unlock", handleMemUnlock},
		{"memory add key", handleMemAddKey},
		{"memory lock", handleMemLock},
		{"load flags migrate", handleLoadFlagsMigrate},
		{"switch", handleSwitch},
		{"task save", handleTaskSave},
		{"task delete", handleTaskDelete},
		{"task toggle", handleTaskToggle},
		{"task run", handleTaskRun},
		{"task stop", handleTaskStop},
		{"tasks pause", handleTasksPause},
		{"project create", handleProjectCreate},
		{"project rename", handleProjectRename},
		{"project describe", handleProjectDescribe},
		{"project move session", handleProjectMoveSession},
		{"project move memory", handleProjectMoveMem},
		{"project delete", handleProjectDelete},
		{"project switch", handleProjectSwitch},
		{"tracker add", handleTrackerAdd},
		{"tracker edit", handleTrackerEdit},
		{"tracker rename", handleTrackerRename},
		{"tracker move", handleTrackerMove},
		{"tracker delete", handleTrackerDelete},
		{"push subscribe", handlePushSubscribe},
		{"push unsubscribe", handlePushUnsubscribe},
		{"external save", handlePresetExternalSave},
		{"external test", handlePresetExternalTest},
		{"external models", handlePresetExternalModels},
		{"update apply", handleUpdateApply},
		{"chat send", handleChatSend},
		{"chat stop", handleChatStop},
		{"chat reset", handleChatReset},
		{"chat history restore", handleChatHistoryRestore},
		{"chat history delete", handleChatHistoryDelete},
		{"chat history rename", handleChatHistoryRename},
		{"chat history fav", handleChatHistoryFav},
		{"chat history clear", handleChatHistoryClear},
		{"chat compact", handleChatCompact},
		{"chat aidros", handleChatAidros},
		{"chat aidros clear", handleChatAidrosClear},
		{"chat upload", handleChatUpload},
		{"model delete", handleModelDelete},
		{"model download", handleModelDownload},
		{"model download probe", handleModelDownloadProbe},
		{"model download cancel", handleModelDownloadCancel},
		{"model download pause", handleModelDownloadPause},
		{"engine repair", handleEngineRepair},
		{"engine job dismiss", handleEngineJobDismiss},
		{"engine job cancel", handleEngineJobCancel},
		{"aidros profile", handleAidrosProfile},
		{"aidros journal delete", handleAidrosJournalDelete},
		{"aidros fiche delete", handleAidrosFicheDelete},
		{"aidros lesson delete", handleAidrosLessonDelete},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"ne-doit-pas-etre-ecrit"}`))
			tc.h(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("GET = %d, attendu 405", rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != http.MethodPost {
				t.Fatalf("Allow = %q, attendu POST", got)
			}
		})
	}
}

func TestGetDoesNotWriteMutationData(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		testHome(t)
		_ = setActiveProject(defaultProjectSlug)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"get-memory.md","content":"# ne pas ecrire"}`))
		handleMemSave(rec, req)
		for _, p := range MemList() {
			if p.Name == "get-memory.md" {
				t.Fatal("un GET a cree une page memoire")
			}
		}
	})
	t.Run("task", func(t *testing.T) {
		testHome(t)
		before := len(listTasks())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"get-task","prompt":"ne pas lancer","schedule":"* * * * *"}`))
		handleTaskSave(rec, req)
		if got := len(listTasks()); got != before {
			t.Fatalf("un GET a change le nombre de taches : %d -> %d", before, got)
		}
	})
	t.Run("project", func(t *testing.T) {
		testHome(t)
		before := len(listProjects())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"projet-get"}`))
		handleProjectCreate(rec, req)
		if got := len(listProjects()); got != before {
			t.Fatalf("un GET a change le nombre de projets : %d -> %d", before, got)
		}
	})
	t.Run("tracker", func(t *testing.T) {
		testHome(t)
		_ = setActiveProject(defaultProjectSlug)
		before := len(trackerList())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"tracker-get","when":"2026-12-28","text":"ne pas ecrire"}`))
		handleTrackerAdd(rec, req)
		if got := len(trackerList()); got != before {
			t.Fatalf("un GET a change le nombre de trackers : %d -> %d", before, got)
		}
	})
	t.Run("preset", func(t *testing.T) {
		testHome(t)
		before, err := ListPresets()
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(`{"name":"preset-get","content":"NAME=preset-get"}`))
		handlePresetSave(rec, req)
		after, err := ListPresets()
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Fatalf("un GET a change le nombre de presets : %d -> %d", len(before), len(after))
		}
	})
}
