//go:build windows

package aidros

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
	createNoWindow        = 0x08000000
)

func pidFilePath() string { return filepath.Join(AidrosHome(), serviceName()+".pid") }

var engineLogInUse string

func logFilePath() string {
	if engineLogInUse != "" {
		return engineLogInUse
	}
	return filepath.Join(AidrosHome(), serviceName()+".log")
}

func openEngineLog() *os.File {
	primary := filepath.Join(AidrosHome(), serviceName()+".log")
	if err := os.MkdirAll(AidrosHome(), 0o755); err == nil {
		if f, err := os.OpenFile(primary, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			engineLogInUse = primary
			return f
		}
	}
	fb := filepath.Join(os.TempDir(), serviceName()+".log")
	if f, err := os.OpenFile(fb, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		engineLogInUse = fb
		return f
	}
	engineLogInUse = ""
	return nil
}

var svcMu sync.Mutex

func serviceAction(action string) error {
	if parallelBuild() {
		return parallelServiceAction(action)
	}
	svcMu.Lock()
	defer svcMu.Unlock()
	action = presetServiceAction(action)
	switch action {
	case "start":
		return svcStart()
	case "stop":
		return svcStop(true)
	case "restart":
		if err := svcStop(false); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
		return svcStart()
	case "status":
		return svcStatus()
	case "enable", "disable":
		fmt.Printf("%s '%s' n'est pas géré sur Windows (pas de service système).\n", yellow("[info]"), action)
		fmt.Printf("       Pour un démarrage au boot, crée une tâche planifiée ou un service via %s.\n", bold("sc.exe"))
		return nil
	default:
		return fmt.Errorf("action inconnue: %s", action)
	}
}

func svcStart() error {
	if pid := readServicePID(); pid > 0 && processAlive(pid) {
		fmt.Printf("%s déjà démarré (PID %d)\n", yellow("[info]"), pid)
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(AidrosHome(), 0o755); err != nil {
		return err
	}
	logf := openEngineLog()
	if logf != nil {
		defer logf.Close()
	}

	cmd := exec.Command(self, "serve")
	if logf != nil {
		cmd.Stdout = logf
		cmd.Stderr = logf
	}
	cmd.Dir = AidrosHome()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess | createNoWindow,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("démarrage de 'aidros serve': %w", err)
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(pidFilePath(), []byte(strconv.Itoa(pid)), 0o644); err != nil {
		fmt.Printf("%s PID non enregistré (%v) — le moteur tourne (PID %d) mais stop/status peuvent être imprécis\n", yellow("[avert]"), err, pid)
	}
	_ = cmd.Process.Release()
	return checkStarted(pid)
}

func checkStarted(pid int) error {
	time.Sleep(2 * time.Second)
	if processAlive(pid) {
		fmt.Printf("%s %s: démarré (PID %d)\n", green("[ok]"), serviceName(), pid)
		fmt.Printf("       logs: %s  (aidros logs pour suivre)\n", dim(logFilePath()))
		return nil
	}
	fmt.Printf("%s %s: le processus s'est arrêté — derniers logs :\n", red("[ERREUR]"), serviceName())
	fmt.Println("------------------------------------------------")
	fmt.Print(tailFile(logFilePath(), 20))
	fmt.Println("------------------------------------------------")
	fmt.Printf("→ aidros logs   pour plus de détails\n→ aidros edit   pour corriger config.env\n")
	_ = os.Remove(pidFilePath())
	return fmt.Errorf("service %s non démarré", serviceName())
}

func svcStop(verbose bool) error {
	pid := readServicePID()
	if pid <= 0 || !processAlive(pid) {
		_ = os.Remove(pidFilePath())
		if verbose {
			fmt.Println(yellow("[info]") + " aucun service en cours d'exécution")
		}
		return nil
	}
	cmd := hideCmd(exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("arrêt du PID %d: %w\n%s", pid, err, string(out))
	}
	waitServiceGone(pid, 30*time.Second)
	_ = os.Remove(pidFilePath())
	if verbose {
		fmt.Println(green("[ok]") + " arrêté")
	}
	return nil
}

func waitServiceGone(pid int, max time.Duration) {
	port := strings.TrimSpace(ReadConfig()["PORT"])
	if port == "" {
		port = "8080"
	}
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if !processAlive(pid) && !portListening(port) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func portListening(port string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func svcStatus() error {
	pid := readServicePID()
	if pid > 0 && processAlive(pid) {
		fmt.Printf("%s %s: actif (PID %d)\n", green("[ok]"), serviceName(), pid)
	} else {
		fmt.Printf("%s %s: arrêté\n", yellow("[info]"), serviceName())
	}
	fmt.Printf("  logs   : %s\n", logFilePath())
	return nil
}

func serviceLogs() error {
	path := logFilePath()
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("aucun log à %s (le service a-t-il déjà démarré ?): %w", path, err)
	}
	defer f.Close()
	fmt.Print(tailFile(path, 80))
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	buf := make([]byte, 4096)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			os.Stdout.Write(buf[:n])
		}
		if err == io.EOF {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if err != nil {
			return err
		}
	}
}

func serviceIsActive() bool {
	if parallelBuild() {
		return parallelEngineActive()
	}
	pid := readServicePID()
	return pid > 0 && processAlive(pid)
}

func readServicePID() int {
	b, err := os.ReadFile(pidFilePath())
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	const (
		queryLimitedInfo = 0x1000
		stillActive      = 259
	)
	k := syscall.NewLazyDLL("kernel32.dll")
	h, _, _ := k.NewProc("OpenProcess").Call(queryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer k.NewProc("CloseHandle").Call(h)
	var code uint32
	r, _, _ := k.NewProc("GetExitCodeProcess").Call(h, uintptr(unsafe.Pointer(&code)))
	if r == 0 {
		return false
	}
	return code == stillActive
}

func tailFile(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n") + "\n"
}

func serviceLogTail(n int) string { return tailFile(logFilePath(), n) }

func unitAction(unit, action string) error {
	return fmt.Errorf("EXTERNAL_SERVICE n'est pris en charge que sous Linux")
}

func waitGPUsReleased(pids []int, max time.Duration) {}

func unitPIDs(unit string) []int { return nil }

func unitActiveState(unit string) string { return "" }
