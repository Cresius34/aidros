package aidros

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type parallelEngineProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

var parallelEngine struct {
	sync.Mutex
	control sync.Mutex
	p       *parallelEngineProcess
}

func parallelEngineLogEcrire() string {
	ecrire, _ := journalMoteurSous(aidrosEngineTestLogNom, ajeanEngineTestLogAvant)
	return ecrire
}

func parallelEngineLogPath() string {
	_, lire := journalMoteurSous(aidrosEngineTestLogNom, ajeanEngineTestLogAvant)
	return lire
}

func parallelEngineActive() bool {
	parallelEngine.Lock()
	defer parallelEngine.Unlock()
	if parallelEngine.p == nil {
		return false
	}
	select {
	case <-parallelEngine.p.done:
		return false
	default:
		return true
	}
}

func parallelEngineLogTail(n int) string {
	b, _ := os.ReadFile(parallelEngineLogPath())
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func parallelServiceAction(action string) error {
	parallelEngine.control.Lock()
	defer parallelEngine.control.Unlock()
	if action == "status" {
		fmt.Printf("moteur du TEST actif : %v\n", parallelEngineActive())
		return nil
	}
	if action != "start" && action != "stop" && action != "restart" {
		return fmt.Errorf("action indisponible pour le moteur portable : %s", action)
	}
	if action == "stop" || action == "restart" || isExternalConfig(ReadConfig()) {
		if err := stopParallelEngine(); err != nil {
			return err
		}
	}
	if action == "stop" || isExternalConfig(ReadConfig()) {
		return nil
	}
	if parallelEngineActive() {
		return nil
	}
	if _, err := normalizeParallelConfig(ReadConfig()); err != nil {
		return err
	}
	if err := ensureParallelEnginePort(); err != nil {
		return err
	}
	if err := preflightEngine(); err != nil {
		return err
	}
	port := parallelLocalEnginePort()
	if err := waitPortFree("127.0.0.1", port, 0); err != nil {
		return fmt.Errorf("port moteur %s occupé : aucun processus arrêté ; %w", port, err)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(parallelEngineLogEcrire(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	cmd := hideCmd(exec.Command(self, "serve"))
	cmd.Dir = AidrosHome()
	cmd.Env = os.Environ()
	cmd.Stdout, cmd.Stderr = log, log
	prepareBoundChild(cmd)
	if err = cmd.Start(); err != nil {
		log.Close()
		return err
	}
	bindChild(cmd)
	p := &parallelEngineProcess{cmd: cmd, done: make(chan struct{})}
	parallelEngine.Lock()
	parallelEngine.p = p
	parallelEngine.Unlock()
	go func() { p.err = cmd.Wait(); log.Close(); close(p.done) }()
	select {
	case <-p.done:
		return fmt.Errorf("le moteur du TEST s’est arrêté (%v) : %s", p.err, parallelEngineLogTail(12))
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}

func stopParallelEngine() error {
	parallelEngine.Lock()
	p := parallelEngine.p
	parallelEngine.Unlock()
	if p == nil {
		return nil
	}
	select {
	case <-p.done:
	default:
		if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		select {
		case <-p.done:
		case <-time.After(10 * time.Second):
			return fmt.Errorf("arrêt du moteur TEST trop long")
		}
	}
	parallelEngine.Lock()
	if parallelEngine.p == p {
		parallelEngine.p = nil
	}
	parallelEngine.Unlock()
	return waitPortFree("127.0.0.1", parallelLocalEnginePort(), 15*time.Second)
}
