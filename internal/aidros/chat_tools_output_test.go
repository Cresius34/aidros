package aidros

import (
	"os"
	"strings"
	"testing"
)

// Les codes de terminal et les barres de progression redessinées disparaissent ;
// le texte, les accents et les sauts de ligne restent.
func TestCleanTermOutput(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[32mok\x1b[0m terminé":             "ok terminé",
		"10%\r50%\r100%\nfini":                  "100%\nfini",
		"\x1b]0;titre\x07texte":                 "texte",
		"a\bb":                                  "b",
		"ligne\r\nsuivante\x1b(B":               "ligne\nsuivante",
		"café\x1b\nnormal":                      "café\nnormal",
		"rien à nettoyer\n\tindenté":            "rien à nettoyer\n\tindenté",
		"npm \x1b[1G\x1b[0K⠙\x1b[1G\x1b[0Kfait": "npm ⠙fait",
	} {
		if got := cleanTermOutput(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}

func toolOutputTestContext(t *testing.T, ctx string) {
	t.Helper()
	testHome(t)
	avant, avait := ReadConfig()["CTX"]
	if err := SetConfigKey("CTX", ctx); err != nil {
		t.Fatalf("régler CTX : %v", err)
	}
	t.Cleanup(func() {
		if avait {
			_ = SetConfigKey("CTX", avant)
		} else {
			_ = SetConfigKey("CTX", "")
		}
	})
}

// Une sortie trop longue garde son début et sa fin, et la sortie entière est
// enregistrée dans un fichier cité dans la coupe.
func TestCmdOutputKeepsHeadAndTail(t *testing.T) {
	toolOutputTestContext(t, "32768")
	long := "DEBUT" + strings.Repeat("x", 20000) + "FIN"
	out := cmdOutput(long)
	if !strings.HasPrefix(out, "DEBUT") || !strings.HasSuffix(out, "FIN") || !strings.Contains(out, "caractères coupés") {
		t.Fatalf("début ou fin perdu : %q…", out[:80])
	}
	i := strings.Index(out, "la sortie entière est dans ")
	if i < 0 {
		t.Fatal("pas de fichier cité")
	}
	path := strings.TrimSpace(strings.SplitN(out[i+len("la sortie entière est dans "):], " :", 2)[0])
	b, err := os.ReadFile(path)
	if err != nil || string(b) != long {
		t.Fatalf("fichier %s : %v", path, err)
	}
	os.Remove(path)
	if short := cmdOutput("court"); short != "court" {
		t.Errorf("une sortie courte reste entière : %q", short)
	}
}

func TestCmdOutputAtLargeContextKeepsHeadAndTail(t *testing.T) {
	toolOutputTestContext(t, "262144")
	long := "DEBUT" + strings.Repeat("x", 100000) + "FIN"
	out := cmdOutput(long)
	if !strings.HasPrefix(out, "DEBUT") || !strings.HasSuffix(out, "FIN") || !strings.Contains(out, "caractères coupés") {
		t.Errorf("la sortie longue ne garde pas son début et sa fin à grand CTX")
	}
	if got := capToolResultForTool("bash", out); got != out {
		t.Errorf("le plafond générique coupe encore la sortie bash à grand CTX")
	}
}

func TestCapToolResultForToolLeavesBashToCmdOutput(t *testing.T) {
	long := strings.Repeat("x", toolResultMax+1)
	if got := capToolResultForTool("bash", long); got != long {
		t.Errorf("le résultat bash passe par le plafond générique")
	}
	if got := capToolResultForTool("other", long); !strings.Contains(got, "tronqué") {
		t.Errorf("le plafond générique ne s'applique pas aux autres outils")
	}
}

func TestToolOutputLimitKeepsMinimumAndFollowsContext(t *testing.T) {
	toolOutputTestContext(t, "1024")
	for _, tc := range []struct {
		ctx  string
		want int
	}{
		{ctx: "1024", want: 8000},
		{ctx: "32768", want: 9175},
		{ctx: "262144", want: 73400},
	} {
		if err := SetConfigKey("CTX", tc.ctx); err != nil {
			t.Fatalf("régler CTX à %s : %v", tc.ctx, err)
		}
		if got := toolOutputLimit(); got != tc.want {
			t.Errorf("CTX %s : plafond %d, attendu %d", tc.ctx, got, tc.want)
		}
	}
}
