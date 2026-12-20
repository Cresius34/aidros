package aidros

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func cmdApp(args []string) error {
	port := portDeLInterfaceEnEntier()
	url := fmt.Sprintf("http://localhost:%d", port)

	if appFirstRun() {
		return nil
	}

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if aidrosAnswersOn(port) {
			if focusAppWindow() {
				fmt.Println("Aidros est déjà lancé — fenêtre ramenée au premier plan")
				return nil
			}
			fmt.Printf("Aidros est déjà lancé — ouverture de %s\n", url)
			return openAppWindow(url)
		}
		qui := "un autre logiciel"
		if pid, name := pidOnPort(port); pid != 0 {
			qui = fmt.Sprintf("%s (PID %d)", name, pid)
		}
		fmt.Fprintln(os.Stderr, "Aidros : port", port, "déjà utilisé par", qui)
		notifyUser("Aidros ne peut pas démarrer",
			fmt.Sprintf("Le port %d est déjà utilisé par %s.\n\nAidros ne peut pas ouvrir son interface tant que ce processus tourne.\nFerme-le, puis relance Aidros.", port, qui))
		return fmt.Errorf("port %d déjà utilisé par %s", port, qui)
	}
	noteLePortEcoule(ln.Addr())

	appWebMux = newWebMux()
	go func() { _ = http.Serve(ln, appWebMux) }()
	armerLesVeillesDuCluster()

	restarted := os.Getenv(envRestarted) == "1"
	os.Unsetenv(envRestarted)
	if (restarted && appWindowAlive()) || focusAppWindow() {
		waitServerReady(url)
	} else {
		sp := showSplash("Lancement d'Aidros en cours…")
		waitServerReady(url)
		_ = openAppWindow(url)
		time.Sleep(900 * time.Millisecond)
		sp.close()
	}

	go keepAppWindowIcon()
	runTray(url)
	return nil
}

func waitServerReady(url string) {
	c := &http.Client{Timeout: 400 * time.Millisecond}
	for i := 0; i < 20; i++ {
		if resp, err := c.Get(url); err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func aidrosAnswersOn(port int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/api/ping", port), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return strings.Contains(resp.Header.Get("WWW-Authenticate"), `realm="aidros"`)
	}
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return err == nil && bytes.Contains(body, []byte(`"service":"aidros"`))
}
