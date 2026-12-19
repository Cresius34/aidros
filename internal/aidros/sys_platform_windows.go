//go:build windows

package aidros

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func init() {
	const (
		cpUTF8                          = 65001
		enableVirtualTerminalProcessing = 0x0004
		stdOutputHandle                 = ^uintptr(10)
	)
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	_, _, _ = kernel32.NewProc("SetConsoleOutputCP").Call(uintptr(cpUTF8))
	_, _, _ = kernel32.NewProc("SetConsoleCP").Call(uintptr(cpUTF8))

	getStdHandle := kernel32.NewProc("GetStdHandle")
	getConsoleMode := kernel32.NewProc("GetConsoleMode")
	setConsoleMode := kernel32.NewProc("SetConsoleMode")
	h, _, _ := getStdHandle.Call(stdOutputHandle)
	var mode uint32
	if r, _, _ := getConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode))); r != 0 {
		_, _, _ = setConsoleMode.Call(h, uintptr(mode|enableVirtualTerminalProcessing))
	}
}

func homeRoot() string {
	if pd := os.Getenv("ProgramData"); pd != "" {
		return pd
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		return la
	}
	return os.TempDir()
}

func defaultAidrosHome() string {
	racine := filepath.Join(homeRoot(), "Aidros")
	if porteLaBaseDeDonnees(racine) {
		return racine
	}
	if sous := filepath.Join(racine, sousDossierDonnees); porteLaBaseDeDonnees(sous) {
		return sous
	}
	if !isDir(racine) {
		if ancien := filepath.Join(homeRoot(), "ajean"); isDir(ancien) {
			return ancien
		}
	}
	return racine
}

func porteLaBaseDeDonnees(dossier string) bool {
	return isFile(filepath.Join(dossier, nomBase)) ||
		isFile(filepath.Join(dossier, nomBaseAvant))
}

func defaultEditor() string { return "notepad" }

func openBrowser(url string) error {
	return hideCmd(exec.Command("rundll32", "url.dll,FileProtocolHandler", url)).Start()
}

func hideCmd(cmd *exec.Cmd) *exec.Cmd {
	const createNoWindow = 0x08000000
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	return cmd
}

func totalRAMGB() float64 {
	var m struct {
		dwLength                uint32
		dwMemoryLoad            uint32
		ullTotalPhys            uint64
		ullAvailPhys            uint64
		ullTotalPageFile        uint64
		ullAvailPageFile        uint64
		ullTotalVirtual         uint64
		ullAvailVirtual         uint64
		ullAvailExtendedVirtual uint64
	}
	m.dwLength = uint32(unsafe.Sizeof(m))
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return float64(m.ullTotalPhys) / (1024 * 1024 * 1024)
}

func setLibraryPath(dir string) {
	_ = os.Setenv("PATH", libraryPathValue(dir, engineLibDirsFor(dir)))
}

func libraryPathValue(dir string, extra []string) string {
	parts := append([]string{dir}, extra...)
	if existing := os.Getenv("PATH"); existing != "" {
		parts = append(parts, existing)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func libraryPathEnv(dir string) []string {
	return libraryPathEnvWith(dir, engineLibDirsFor(dir))
}

func libraryPathEnvWith(dir string, extra []string) []string {
	return append(os.Environ(), "PATH="+libraryPathValue(dir, extra))
}

func execServer(bin string, args []string) error {
	cmd := hideCmd(exec.Command(bin, args[1:]...))
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return err
	}
	bindChild(cmd)
	return cmd.Wait()
}

var wingetIDs = map[string]string{
	"git":   "Git.Git",
	"cmake": "Kitware.CMake",
	"ninja": "Ninja-build.Ninja",
}

func autoInstallTool(name string) error {
	if _, err := exec.LookPath("winget"); err != nil {
		return fmt.Errorf("winget introuvable — installe %s manuellement", name)
	}
	id, ok := wingetIDs[name]
	if !ok {
		id = name
	}
	cmd := hideCmd(exec.Command("winget", "install", "--id", id, "-e",
		"--accept-source-agreements", "--accept-package-agreements",
		"--disable-interactivity", "--silent"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func refreshToolPath() {
	ps := `$m=[Environment]::GetEnvironmentVariable('Path','Machine')
$u=[Environment]::GetEnvironmentVariable('Path','User')
Write-Output ((@($m,$u) | Where-Object { $_ }) -join ';')`
	out, err := hideCmd(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)).Output()
	if err != nil {
		return
	}
	if merged := strings.TrimSpace(string(out)); merged != "" {
		_ = os.Setenv("PATH", merged)
	}
}

func vswherePath() string {
	base := os.Getenv("ProgramFiles(x86)")
	if base == "" {
		base = os.Getenv("ProgramFiles")
	}
	return filepath.Join(base, "Microsoft Visual Studio", "Installer", "vswhere.exe")
}

func vswhereProp(prop string) string {
	vs := vswherePath()
	if _, err := os.Stat(vs); err != nil {
		return ""
	}
	out, err := hideCmd(exec.Command(vs, "-latest", "-products", "*",
		"-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64",
		"-property", prop)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

//lint:ignore U1000 sa seule lectrice etait ensureCompiler (L269, mesuree ici meme) ; celle-ci a perdu ses cinq appelants quand l'amont a supprime backend_llamacpp.go et web_llamacpp.go a v0.20.0. Le detecteur de VS reste exact, il n'a plus de porte.
func msvcInstallVersion() string {
	ver := vswhereProp("installationVersion")
	if ver == "" {
		return ""
	}
	if i := strings.IndexByte(ver, '.'); i > 0 {
		return ver[:i]
	}
	return ver
}

//lint:ignore U1000 le machin de compilation de llama.cpp est debranche en bloc par l'amont : ses appelants (backend_llamacpp.go:182/:272/:571, web_llamacpp.go:503/:539, mesures en v0.18.17) n'existent plus depuis v0.20.0, et aucune route /api/build ne mene ici chez nous. La machinerie reste intacte pour qui la rebranche.
func ensureCompiler() error {
	if msvcInstallVersion() != "" {
		return nil
	}
	if parallelBuild() {
		return fmt.Errorf("prototype portable : compilateur C++ requis ; utiliser des Build Tools déjà installés ou un moteur précompilé")
	}
	if _, err := exec.LookPath("winget"); err != nil {
		return fmt.Errorf("compilateur C++ absent et winget introuvable — installe « Visual Studio Build Tools » (charge de travail C++) manuellement")
	}
	fmt.Printf("%s compilateur C++ absent — installation des Build Tools MSVC (gros téléchargement, une seule fois)…\n", yellow("[info]"))
	cmd := hideCmd(exec.Command("winget", "install", "--id", "Microsoft.VisualStudio.2022.BuildTools", "-e",
		"--accept-source-agreements", "--accept-package-agreements",
		"--disable-interactivity",
		"--override", "--quiet --wait --norestart --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installation des Build Tools MSVC échouée: %w", err)
	}
	if msvcInstallVersion() == "" {
		return fmt.Errorf("Build Tools installés mais toolchain C++ introuvable — relance la commande ou vérifie l'installation Visual Studio")
	}
	fmt.Printf("%s compilateur C++ prêt.\n", green("✓"))
	return nil
}

//lint:ignore U1000 appelee par les memes trois routes llama.cpp, parties avec elle a v0.20.0. A ne pas confondre avec msvcDevEnv, numJobs, nvccCandidates, qui eux sont APPELES par le chemin CUDA vivant de backend_moe_windows.go:131.
func ensureAccelerator() {
	if parallelBuild() {
		return
	}
	if !hasNvidiaGPU() {
		return
	}
	if findNvcc() != "" {
		return
	}
	if _, err := exec.LookPath("winget"); err != nil {
		fmt.Printf("%s GPU NVIDIA détecté mais CUDA Toolkit absent et winget introuvable — build CPU (installe le CUDA Toolkit pour l'accélération GPU)\n", yellow("[info]"))
		return
	}
	fmt.Printf("%s GPU NVIDIA détecté — installation du CUDA Toolkit pour l'accélération GPU (gros téléchargement, une seule fois)…\n", yellow("[info]"))
	cmd := hideCmd(exec.Command("winget", "install", "--id", "Nvidia.CUDA", "-e",
		"--accept-source-agreements", "--accept-package-agreements",
		"--disable-interactivity"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("%s installation du CUDA Toolkit échouée (%v) — on continue en CPU\n", yellow("[warn]"), err)
		return
	}
	refreshToolPath()
	if findNvcc() != "" {
		fmt.Printf("%s CUDA Toolkit prêt — build GPU activé.\n", green("✓"))
	} else {
		fmt.Printf("%s CUDA Toolkit installé mais nvcc introuvable dans cette session — relance la commande pour activer le GPU\n", yellow("[info]"))
	}
}

func vcvarsPath() string {
	ip := vswhereProp("installationPath")
	if ip == "" {
		return ""
	}
	name := "vcvars64.bat"
	if runtime.GOARCH == "arm64" {
		name = "vcvarsarm64.bat"
	}
	if p := filepath.Join(ip, "VC", "Auxiliary", "Build", name); isFile(p) {
		return p
	}
	return ""
}

func msvcDevEnv() ([]string, error) {
	vc := vcvarsPath()
	if vc == "" {
		return nil, fmt.Errorf("environnement MSVC introuvable : installe « Visual Studio Build Tools » avec le workload C++ (vcvars absent)")
	}
	cmd := hideCmd(exec.Command("cmd"))
	cmd.SysProcAttr.CmdLine = `cmd /S /c "call "` + vc + `" >nul 2>&1 && set"`
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("initialisation de l'environnement MSVC (vcvars) échouée : %w", err)
	}
	var env []string
	for _, line := range strings.Split(string(out), "\r\n") {
		line = strings.TrimRight(line, "\r\n")
		if i := strings.IndexByte(line, '='); i > 0 {
			env = append(env, line)
		}
	}
	if len(env) == 0 {
		return nil, fmt.Errorf("environnement MSVC vide après vcvars (%s)", vc)
	}
	return env, nil
}

func ensureCudaVSIntegration(toolkitDir string) error {
	vs := vswherePath()
	if _, err := os.Stat(vs); err != nil {
		return nil
	}
	out, err := hideCmd(exec.Command(vs, "-latest", "-products", "*",
		"-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64",
		"-property", "installationPath")).Output()
	if err != nil {
		return nil
	}
	installPath := strings.TrimSpace(string(out))
	if installPath == "" {
		return nil
	}
	dsts, _ := filepath.Glob(filepath.Join(installPath, "MSBuild", "Microsoft", "VC", "*", "BuildCustomizations"))
	if len(dsts) == 0 {
		return nil
	}
	ver := strings.TrimPrefix(filepath.Base(toolkitDir), "v")
	wantProps := "CUDA " + ver + ".props"
	for _, d := range dsts {
		if isFile(filepath.Join(d, wantProps)) {
			return nil
		}
	}
	src := filepath.Join(toolkitDir, "extras", "visual_studio_integration", "MSBuildExtensions")
	files, _ := filepath.Glob(filepath.Join(src, "*"))
	copied := 0
	for _, dst := range dsts {
		ok := len(files) > 0
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				ok = false
				break
			}
			if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), b, 0o644); err != nil {
				ok = false
				break
			}
		}
		if ok {
			copied++
		}
	}
	if copied > 0 {
		fmt.Printf("%s intégration Visual Studio de CUDA %s absente — réparée (fichiers copiés depuis %s)\n", yellow("[fix]"), ver, src)
		return nil
	}
	return fmt.Errorf(`l'intégration Visual Studio de CUDA %s est absente : aucun fichier « %s » sous
  %s\MSBuild\Microsoft\VC\<version>\BuildCustomizations
Sans elle, CMake échoue sur « No CUDA toolset found ». Pour corriger, au choix :
  1. relance l'installeur du CUDA Toolkit (installation personnalisée) et coche « CUDA → Visual Studio Integration » — Visual Studio doit déjà être installé à ce moment-là ;
  2. ou copie (en admin) les fichiers de
       %s
     vers le dossier BuildCustomizations ci-dessus, puis relance aidros llamacpp install`, ver, wantProps, installPath, src)
}

func cudaPathEnv(toolkitDir string) []string {
	out := []string{"CUDA_PATH=" + toolkitDir}
	ver := strings.TrimPrefix(filepath.Base(toolkitDir), "v")
	if ver != "" {
		out = append(out, "CUDA_PATH_V"+strings.ReplaceAll(ver, ".", "_")+"="+toolkitDir)
	}
	return out
}

func newShellCmd(ctx context.Context, command string) (*exec.Cmd, func()) {
	f, err := os.CreateTemp("", "ajean-cmd-*.bat")
	if err != nil {
		return hideCmd(exec.CommandContext(ctx, "cmd", "/C", command)), func() {}
	}
	batPath := f.Name()
	script := strings.ReplaceAll(command, "\r\n", "\n")
	script = strings.ReplaceAll(script, "\n", "\r\n")
	_, _ = f.WriteString("@echo off\r\n")
	_, _ = f.WriteString("chcp 65001 >nul\r\n")
	_, _ = f.WriteString(script + "\r\n")
	_, _ = f.WriteString("exit /b %errorlevel%\r\n")
	f.Close()
	cleanup := func() { _ = os.Remove(batPath) }
	return hideCmd(exec.CommandContext(ctx, "cmd", "/c", "call", batPath)), cleanup
}

func ramUsageMB() (used, total int) {
	var m struct {
		dwLength                uint32
		dwMemoryLoad            uint32
		ullTotalPhys            uint64
		ullAvailPhys            uint64
		ullTotalPageFile        uint64
		ullAvailPageFile        uint64
		ullTotalVirtual         uint64
		ullAvailVirtual         uint64
		ullAvailExtendedVirtual uint64
	}
	m.dwLength = uint32(unsafe.Sizeof(m))
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	if r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0
	}
	const mb = 1024 * 1024
	return int((m.ullTotalPhys - m.ullAvailPhys) / mb), int(m.ullTotalPhys / mb)
}

func spawnDetached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess | createNoWindow,
	}
	return cmd
}

func pidAlive(pid int) bool { return processAlive(pid) }

func killTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = hideCmd(exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")).Run()
}
