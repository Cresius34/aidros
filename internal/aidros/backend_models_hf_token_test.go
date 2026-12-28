package aidros

import (
	"context"
	"net/http"
	"testing"
)

func TestDLRequestNEnvoiePasLeJetonHFHorsHuggingFace(t *testing.T) {
	t.Setenv("HF_TOKEN", "jeton-de-test")
	for _, raw := range []string{
		"https://example.com/model.gguf",
		"https://huggingface.co.evil.com/model.gguf",
		"https://huggingface.co@evil.com/model.gguf",
		"https://evil.com/huggingface.co/model.gguf",
		"http://huggingface.co/model.gguf",
	} {
		req, err := dlRequest(context.Background(), raw, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "" {
			t.Errorf("%s reçoit Authorization %q", raw, got)
		}
	}
}

func TestDLRequestEnvoieLeJetonHFSurHTTPSExact(t *testing.T) {
	t.Setenv("HF_TOKEN", "jeton-de-test")
	for _, raw := range []string{
		"https://huggingface.co/org/repo/resolve/main/model.gguf",
		"https://HUGGINGFACE.CO/org/repo/resolve/main/model.gguf",
		"https://huggingface.co:443/org/repo/resolve/main/model.gguf",
		"https://evil.com@huggingface.co/org/repo/resolve/main/model.gguf",
	} {
		req, err := dlRequest(context.Background(), raw, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer jeton-de-test" {
			t.Errorf("%s ne reçoit pas le jeton HF : %q", raw, got)
		}
	}
}

func TestDLClientRetireAuthorizationSurRedirectionEtrangere(t *testing.T) {
	if dlClient.CheckRedirect == nil {
		t.Fatal("politique de redirection absente")
	}
	for _, raw := range []string{
		"https://example.com/model.gguf",
		"https://huggingface.co.evil.com/model.gguf",
		"http://huggingface.co/model.gguf",
	} {
		req, err := http.NewRequest("GET", raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer jeton-de-test")
		if err := dlClient.CheckRedirect(req, nil); err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "" {
			t.Errorf("redirection %s conserve Authorization %q", raw, got)
		}
	}
	req, err := http.NewRequest("GET", "https://huggingface.co/model.gguf", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer jeton-de-test")
	if err := dlClient.CheckRedirect(req, nil); err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer jeton-de-test" {
		t.Fatalf("redirection HF perd le jeton : %q", got)
	}
}
