package aidros

import (
	"os"
	"strings"
	"testing"
)

func TestExportFilenamePorteLaMarqueAidros(t *testing.T) {
	name := exportFilename("md")
	if !strings.HasPrefix(name, "aidros-conversation-") || !strings.HasSuffix(name, ".md") {
		t.Fatalf("nom d'export inattendu : %q", name)
	}
	if strings.Contains(strings.ToLower(name), "ajean") {
		t.Fatalf("nom d'export encore marqué AJEAN : %q", name)
	}
}

func TestPushTagPorteLaMarqueAidros(t *testing.T) {
	if stPushTurnTag != "aidros-turn" {
		t.Fatalf("tag de push inattendu : %q", stPushTurnTag)
	}
}

func TestUIExportEtPushPortentLaMarqueAidros(t *testing.T) {
	checks := []struct {
		path    string
		present string
		absent  string
	}{
		{"ui/src/js/06-settings.js", "aidros-conversation.", "ajean-conversation."},
		{"ui/src/js/14-attach.js", "aidrosLocalUI", "ajeanLocalUI"},
		{"ui/src/sw.js", "aidros-turn", "ajean-turn"},
		{"ui/index.html", "aidros-conversation.", "ajean-conversation."},
		{"ui/sw.js", "aidros-turn", "ajean-turn"},
	}
	for _, check := range checks {
		data, err := os.ReadFile(check.path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, check.present) {
			t.Errorf("%s ne contient pas %q", check.path, check.present)
		}
		if strings.Contains(text, check.absent) {
			t.Errorf("%s contient encore %q", check.path, check.absent)
		}
	}
}
