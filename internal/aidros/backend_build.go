//lint:file-ignore U1000 sous-système « compiler llama.cpp soi-même » débranché en bloc par l'amont à v0.20.0/v0.20.1 : ses appelants et ses tests sont supprimés chez lui, et aucune route ne mène ici chez nous.
package aidros

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	buildSinkMu sync.Mutex
	buildSink   func(string)
	buildPhase  func(string)
)

func setBuildSink(f func(string)) {
	buildSinkMu.Lock()
	buildSink = f
	buildSinkMu.Unlock()
}

func setBuildPhase(f func(string)) {
	buildSinkMu.Lock()
	buildPhase = f
	buildSinkMu.Unlock()
}

func emitBuildLine(line string) {
	buildSinkMu.Lock()
	f := buildSink
	buildSinkMu.Unlock()
	if f != nil {
		f(line)
	}
}

var (
	curCmdMu      sync.Mutex
	curCmd        *exec.Cmd
	buildCanceled bool
)

func setCurCmd(c *exec.Cmd) {
	curCmdMu.Lock()
	curCmd = c
	curCmdMu.Unlock()
}

func resetBuildCancel() {
	curCmdMu.Lock()
	buildCanceled = false
	curCmdMu.Unlock()
}

func buildWasCanceled() bool {
	curCmdMu.Lock()
	defer curCmdMu.Unlock()
	return buildCanceled
}

func cancelCurrentBuild() bool {
	curCmdMu.Lock()
	c := curCmd
	if c != nil && c.Process != nil {
		buildCanceled = true
	}
	curCmdMu.Unlock()
	if c == nil || c.Process == nil {
		return false
	}
	killTree(c.Process.Pid)
	return true
}

func emitBuildPhase(phase string) {
	buildSinkMu.Lock()
	f := buildPhase
	buildSinkMu.Unlock()
	if f != nil {
		f(phase)
	}
}

type sinkWriter struct {
	mu  sync.Mutex
	buf []byte
}

func (s *sinkWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	for {
		i := strings.IndexByte(string(s.buf), '\n')
		if i < 0 {
			break
		}
		emitBuildLine(strings.TrimRight(string(s.buf[:i]), "\r"))
		s.buf = s.buf[i+1:]
	}
	return len(p), nil
}

var buildBackends = []string{"cuda", "hip", "vulkan", "cpu"}

func isKnownBuildBackend(b string) bool {
	for _, k := range buildBackends {
		if k == b {
			return true
		}
	}
	return b == "metal"
}

func detectBuildPlan() buildPlan { return buildPlanFor("") }

func buildTools() []string {
	if runtime.GOOS == "windows" {
		return []string{"git", "cmake", "ninja"}
	}
	return []string{"git", "cmake"}
}

type buildEnv struct {
	order []string
	val   map[string]string
	seen  map[string]bool
}

func newBuildEnv() *buildEnv {
	return &buildEnv{val: map[string]string{}, seen: map[string]bool{}}
}

func envKeyCanon(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(k)
	}
	return k
}

func (b *buildEnv) set(name, v string) {
	c := envKeyCanon(name)
	if !b.seen[c] {
		b.seen[c] = true
		b.order = append(b.order, name)
	}
	b.val[c] = v
}

func (b *buildEnv) prependPath(dir string) {
	name := "PATH"
	if runtime.GOOS == "windows" {
		name = "Path"
	}
	cur, ok := b.val[envKeyCanon(name)]
	if !ok {
		cur = os.Getenv("PATH")
	}
	if cur != "" {
		b.set(name, dir+string(os.PathListSeparator)+cur)
	} else {
		b.set(name, dir)
	}
}

func (b *buildEnv) serialize() string {
	if len(b.order) == 0 {
		return ""
	}
	parts := make([]string, 0, len(b.order))
	for _, name := range b.order {
		parts = append(parts, name+"="+b.val[envKeyCanon(name)])
	}
	return strings.Join(parts, "\x00")
}

var reVerNum = regexp.MustCompile(`\d+(?:\.\d+)+`)

func pathVersion(s string) string { return reVerNum.FindString(filepath.ToSlash(s)) }

func cmpVersion(a, b string) int {
	if a == b {
		return 0
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func highestVersionedPath(paths []string) string {
	best, bestVer := "", ""
	for _, p := range paths {
		v := pathVersion(p)
		if best == "" || (v != "" && cmpVersion(v, bestVer) > 0) {
			best, bestVer = p, v
		}
	}
	return best
}

func sortByVersionDesc(paths []string) {
	sort.SliceStable(paths, func(i, j int) bool {
		return cmpVersion(pathVersion(paths[i]), pathVersion(paths[j])) > 0
	})
}

func cudaJobsCap(cpuJobs int) int {
	ram := totalRAMGB()
	if ram <= 0 {
		return cpuJobs
	}
	byRAM := int(ram / 2.0)
	if byRAM < 1 {
		byRAM = 1
	}
	if byRAM < cpuJobs {
		return byRAM
	}
	return cpuJobs
}

func buildPlanFor(force string) buildPlan {
	force = strings.ToLower(strings.TrimSpace(force))
	p := buildPlan{backend: "cpu", jobs: numJobs(), forced: force != ""}
	p.flags = []string{
		"-DCMAKE_BUILD_TYPE=Release",
		"-DGGML_NATIVE=ON",
		"-DLLAMA_BUILD_UI=OFF",
		"-DLLAMA_USE_PREBUILT_UI=OFF",
	}

	if runtime.GOOS == "windows" {
		p.gen = "Ninja"
		p.flags = append(p.flags, "-DCMAKE_DISABLE_PRECOMPILE_HEADERS=ON")
	}

	if runtime.GOOS == "darwin" && (force == "" || force == "metal") {
		p.backend = "metal"
		p.flags = append(p.flags, "-DGGML_METAL=ON")
		return p
	}

	if force == "cpu" {
		return p
	}
	if force == "vulkan" {
		p.backend = "vulkan"
		p.flags = append(p.flags, "-DGGML_VULKAN=ON")
		return p
	}
	if force == "hip" {
		p.backend = "hip"
		p.flags = append(p.flags, "-DGGML_HIP=ON")
		return p
	}
	if force == "cuda" {
		p.backend = "cuda"
		applyCudaPlan(&p)
		return p
	}

	if nvcc := findNvcc(); nvcc != "" && hasNvidiaGPU() {
		p.backend = "cuda"
		applyCudaPlan(&p)
		return p
	}

	if hasTool("hipcc") || isDir("/opt/rocm") {
		p.backend = "hip"
		p.flags = append(p.flags, "-DGGML_HIP=ON")
		return p
	}

	if (hasTool("glslc") && (hasVulkanLib() || hasTool("vulkaninfo"))) || windowsVulkanSDKReady() {
		p.backend = "vulkan"
		p.flags = append(p.flags, "-DGGML_VULKAN=ON")
		return p
	}

	return p
}

func applyCudaPlan(p *buildPlan) {
	p.jobs = cudaJobsCap(p.jobs)
	arch := detectCudaArch()
	nvcc, ver, ok := selectNvcc(arch)
	if nvcc == "" {
		nvcc = findNvcc()
		ver = cudaVersionOf(nvcc)
		ok = true
	}
	p.cudaCXX = nvcc
	p.cudaVer = ver
	if arch != "" && !ok {
		p.cudaArchUnsupported = true
	}
	p.flags = append(p.flags, "-DGGML_CUDA=ON", "-DGGML_CUDA_F16=ON", "-DGGML_CUDA_FA_ALL_QUANTS=ON")
	if root := cudaToolkitRoot(nvcc); root != "" && runtime.GOOS != "windows" {
		p.flags = append(p.flags, "-DCUDAToolkit_ROOT="+root, "-DCMAKE_CUDA_COMPILER="+nvcc)
	}
	if arch != "" {
		p.cudaArch = arch
		p.flags = append(p.flags, "-DCMAKE_CUDA_ARCHITECTURES="+arch)
	}
}

func buildLlamacpp(repo string, p buildPlan, clean bool) error {
	if p.backend == "cuda" && p.cudaArchUnsupported {
		return cudaArchUnsupportedError(p)
	}

	build := filepath.Join(repo, "build")

	if clean || cacheStale(build, repo) {
		if isDir(build) {
			fmt.Printf("%s reconfiguration propre (suppression de build/)\n", dim("[info]"))
			old := build + ".old"
			_ = os.RemoveAll(old)
			if err := os.Rename(build, old); err != nil {
				_ = os.RemoveAll(build)
			}
		}
	}

	be := newBuildEnv()

	if runtime.GOOS == "windows" && p.gen == "Ninja" {
		devEnv, err := msvcDevEnv()
		if err != nil {
			return err
		}
		for _, kv := range devEnv {
			if i := strings.IndexByte(kv, '='); i > 0 {
				be.set(kv[:i], kv[i+1:])
			}
		}
	}

	if p.backend == "cuda" && p.cudaCXX != "" {
		cudaBin := filepath.Dir(p.cudaCXX)
		be.set("CUDACXX", p.cudaCXX)
		be.prependPath(cudaBin)
		for _, kv := range cudaPathEnv(filepath.Dir(cudaBin)) {
			if i := strings.IndexByte(kv, '='); i > 0 {
				be.set(kv[:i], kv[i+1:])
			}
		}
		if strings.HasPrefix(p.gen, "Visual Studio") {
			if err := ensureCudaVSIntegration(filepath.Dir(cudaBin)); err != nil {
				return err
			}
		}
	}
	env := be.serialize()

	cfgArgs := []string{"-B", "build", "-S", "."}
	if p.gen != "" {
		cfgArgs = append(cfgArgs, "-G", p.gen)
		if p.genArch != "" {
			cfgArgs = append(cfgArgs, "-A", p.genArch)
		}
	}
	cfgArgs = append(cfgArgs, p.flags...)
	cfgLog := filepath.Join(repo, "configure.log")
	if err := runBuildStep("cmake configure", repo, env, "cmake", cfgLog, cfgArgs...); err != nil {
		hintMissingBuildDep(p, cfgLog)
		return fmt.Errorf("configuration CMake échouée: %w", err)
	}

	buildArgs := []string{"--build", "build", "--config", "Release",
		"-j", fmt.Sprintf("%d", p.jobs), "--target", "llama-server"}
	if strings.HasPrefix(p.gen, "Visual Studio") {
		buildArgs = append(buildArgs, "--", "/nologo", "/verbosity:minimal")
	}
	if err := runBuildStep("cmake build", repo, env, "cmake", filepath.Join(repo, "build.log"), buildArgs...); err != nil {
		return fmt.Errorf("compilation échouée: %w", err)
	}
	return nil
}

func cudaArchFamily(code int) string {
	switch {
	case code >= 50 && code < 60:
		return "Maxwell (GTX 900)"
	case code >= 60 && code < 70:
		return "Pascal (GTX 10xx)"
	case code >= 70 && code < 75:
		return "Volta"
	}
	return ""
}

func archDisplay(code int) string {
	s := strconv.Itoa(code)
	if len(s) < 2 {
		return s
	}
	return s[:len(s)-1] + "." + s[len(s)-1:]
}

func cudaArchUnsupportedError(p buildPlan) error {
	minArch := minArchCode(p.cudaArch)
	fam := cudaArchFamily(minArch)
	if fam != "" {
		fam = " — famille " + fam
	}
	ver := p.cudaVer
	if ver == "" {
		ver = "installé"
	} else {
		ver = "CUDA " + ver
	}
	lines := []string{
		"Le moteur ne peut pas être compilé pour ce GPU avec le CUDA présent sur la machine.",
		fmt.Sprintf("GPU détecté : compute capability %s%s.", archDisplay(minArch), fam),
		fmt.Sprintf("Toolkit trouvé : %s, qui ne compile plus que pour Turing (sm_75) et au-delà.", ver),
		"CUDA 13 a supprimé le support de Maxwell, Pascal et Volta.",
		"",
		"Solution : installe le CUDA Toolkit 12.x (par ex. 12.8), qui supporte encore ce GPU,",
		"puis relance l'installation du moteur. Les deux versions de CUDA peuvent cohabiter.",
	}
	for _, l := range lines {
		fmt.Println("  " + l)
		emitBuildLine(l)
	}
	return fmt.Errorf("GPU %s incompatible avec %s (CUDA 13 ne supporte plus cette génération) : installe un CUDA Toolkit 12.x", archDisplay(minArch), ver)
}

func hintMissingBuildDep(p buildPlan, cfgLog string) {
	data, err := os.ReadFile(cfgLog)
	if err != nil {
		return
	}
	log := string(data)
	if p.backend == "cuda" && strings.Contains(log, "No CUDA toolset found") {
		fmt.Printf("\n%s l'intégration Visual Studio de CUDA est absente (« No CUDA toolset found »).\n", yellow("[dépendance]"))
		fmt.Printf("            Relance l'installeur du CUDA Toolkit (installation personnalisée) en cochant « CUDA → Visual Studio Integration »\n")
		fmt.Printf("            (Visual Studio avec le workload C++ doit déjà être installé), ou copie les fichiers de\n")
		fmt.Printf("            <toolkit>\\extras\\visual_studio_integration\\MSBuildExtensions vers\n")
		fmt.Printf("            <VS>\\MSBuild\\Microsoft\\VC\\<version>\\BuildCustomizations, puis relance %s.\n", bold("aidros llamacpp install"))
	}
	if p.backend == "cuda" && strings.Contains(log, "CUDA Toolkit not found") {
		fmt.Printf("\n%s nvcc est présent mais le CUDA Toolkit complet (en-têtes + cudart) est introuvable.\n", yellow("[dépendance]"))
		fmt.Printf("            Installe le toolkit NVIDIA officiel (il se pose dans /usr/local/cuda), puis relance %s.\n", bold("aidros llamacpp install"))
	}
	if p.backend == "cuda" && (strings.Contains(log, "is not able to compile a simple test program") ||
		strings.Contains(log, "CMakeTestCUDACompiler")) {
		ver := p.cudaVer
		if ver != "" {
			ver = "CUDA " + ver + " "
		}
		fmt.Printf("\n%s nvcc %séchoue à compiler le programme de test de CMake.\n", yellow("[CUDA]"), ver)
		fmt.Printf("            Cause la plus fréquente : ton GPU est plus ancien que ce que ce CUDA supporte.\n")
		fmt.Printf("            CUDA 13 a supprimé Maxwell (GTX 900), Pascal (GTX 10xx) et Volta ; ils exigent un CUDA 12.x.\n")
		fmt.Printf("            Installe le CUDA Toolkit 12.x (par ex. 12.8) puis relance %s.\n", bold("aidros llamacpp install"))
	}
	if p.backend == "vulkan" && strings.Contains(log, "SPIRV-Headers") {
		fmt.Printf("\n%s dépendance manquante pour le backend %s : les en-têtes SPIR-V (paquet « SPIRV-Headers ») sont introuvables.\n",
			yellow("[dépendance]"), green("Vulkan"))
		if cmd := pkgInstallHint("spirv-headers"); cmd != "" {
			fmt.Printf("            installe-les puis relance %s : %s\n", bold("aidros llamacpp install"), bold(cmd))
		} else {
			fmt.Printf("            installe le paquet de développement « SPIRV-Headers » de ta distribution, puis relance %s.\n", bold("aidros llamacpp install"))
		}
	}
}

func pkgInstallHint(pkg string) string {
	for _, m := range []struct{ bin, cmd string }{
		{"pacman", "sudo pacman -S " + pkg},
		{"apt-get", "sudo apt-get install -y " + pkg},
		{"dnf", "sudo dnf install -y " + pkg},
		{"zypper", "sudo zypper install -y " + pkg},
		{"brew", "brew install " + pkg},
	} {
		if _, err := exec.LookPath(m.bin); err == nil {
			return m.cmd
		}
	}
	return ""
}

func cacheStale(build, repo string) bool {
	cache := filepath.Join(build, "CMakeCache.txt")
	b, err := os.ReadFile(cache)
	if err != nil {
		return false
	}
	absRepo, _ := filepath.Abs(repo)
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "CMAKE_HOME_DIRECTORY:") {
			if i := strings.IndexByte(line, '='); i >= 0 {
				home := strings.TrimSpace(line[i+1:])
				return home != "" && home != absRepo
			}
		}
	}
	return false
}

func findNvcc() string {
	if runtime.GOOS != "windows" {
		return findNvccUnix(exec.LookPath)
	}
	if p, err := exec.LookPath("nvcc"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		if cp := os.Getenv("CUDA_PATH"); cp != "" {
			if p := filepath.Join(cp, "bin", "nvcc.exe"); isFile(p) {
				return p
			}
		}
		for _, base := range []string{os.Getenv("ProgramFiles"), `C:\Program Files`} {
			if base == "" {
				continue
			}
			matches, _ := filepath.Glob(filepath.Join(base, "NVIDIA GPU Computing Toolkit", "CUDA", "v*", "bin", "nvcc.exe"))
			if len(matches) > 0 {
				return highestVersionedPath(matches)
			}
		}
		return ""
	}
	return ""
}

func findNvccUnix(lookPath func(string) (string, error)) string {
	if p := "/usr/local/cuda/bin/nvcc"; isFile(p) {
		return p
	}
	matches, _ := filepath.Glob("/usr/local/cuda-*/bin/nvcc")
	if len(matches) > 0 {
		return highestVersionedPath(matches)
	}
	if p := unixCudaToolkitNvcc(); p != "" {
		return p
	}
	if p, err := lookPath("nvcc"); err == nil {
		return p
	}
	return ""
}

func nvccCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" || !isFile(p) {
			return
		}
		ap, _ := filepath.Abs(p)
		key := strings.ToLower(ap)
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("nvcc"); err == nil {
			add(p)
		}
		if cp := os.Getenv("CUDA_PATH"); cp != "" {
			add(filepath.Join(cp, "bin", "nvcc.exe"))
		}
		for _, base := range []string{os.Getenv("ProgramFiles"), `C:\Program Files`} {
			if base == "" {
				continue
			}
			m, _ := filepath.Glob(filepath.Join(base, "NVIDIA GPU Computing Toolkit", "CUDA", "v*", "bin", "nvcc.exe"))
			for _, p := range m {
				add(p)
			}
		}
		return out
	}
	add("/usr/local/cuda/bin/nvcc")
	m, _ := filepath.Glob("/usr/local/cuda-*/bin/nvcc")
	for _, p := range m {
		add(p)
	}
	add(unixCudaToolkitNvcc())
	if p, err := exec.LookPath("nvcc"); err == nil {
		add(p)
	}
	return out
}

func unixCudaToolkitNvcc() string {
	for _, root := range []string{os.Getenv("CUDA_PATH"), os.Getenv("CUDA_HOME"), "/opt/cuda"} {
		if root == "" {
			continue
		}
		if p := filepath.Join(root, "bin", "nvcc"); isFile(p) {
			return p
		}
	}
	return ""
}

var reNvccRelease = regexp.MustCompile(`release (\d+\.\d+)`)

func cudaVersionOf(nvcc string) string {
	if nvcc == "" {
		return ""
	}
	if v := pathVersion(nvcc); v != "" {
		return v
	}
	out, err := hideCmd(exec.Command(nvcc, "--version")).Output()
	if err != nil {
		return ""
	}
	if m := reNvccRelease.FindStringSubmatch(string(out)); m != nil {
		return m[1]
	}
	return ""
}

func cudaMinArchForVersion(ver string) int {
	maj := 0
	if i := strings.IndexByte(ver, '.'); i > 0 {
		maj, _ = strconv.Atoi(ver[:i])
	} else {
		maj, _ = strconv.Atoi(ver)
	}
	switch {
	case maj >= 13:
		return 75
	case maj == 12:
		return 50
	case maj == 11:
		return 35
	}
	return 0
}

func minArchCode(archs string) int {
	min := 0
	for _, a := range strings.Split(archs, ";") {
		n, err := strconv.Atoi(strings.TrimSpace(a))
		if err != nil {
			continue
		}
		if min == 0 || n < min {
			min = n
		}
	}
	return min
}

func selectNvcc(archs string) (nvcc, ver string, compatible bool) {
	cands := nvccCandidates()
	if len(cands) == 0 {
		return "", "", false
	}
	sortByVersionDesc(cands)
	minGPU := minArchCode(archs)
	for _, c := range cands {
		v := cudaVersionOf(c)
		mn := cudaMinArchForVersion(v)
		if minGPU == 0 || mn == 0 || minGPU >= mn {
			return c, v, true
		}
	}
	best := cands[0]
	return best, cudaVersionOf(best), false
}

func cudaToolkitRoot(nvcc string) string {
	if nvcc == "" {
		return ""
	}
	if filepath.Base(filepath.Dir(nvcc)) != "bin" {
		return ""
	}
	root := filepath.Dir(filepath.Dir(nvcc))
	switch filepath.ToSlash(root) {
	case "", ".", "/", "/usr":
		return ""
	}
	return root
}

func detectCudaArch() string {
	out, err := hideCmd(exec.Command("nvidia-smi", "--query-gpu=compute_cap", "--format=csv,noheader")).Output()
	if err != nil {
		return ""
	}
	seen := map[string]bool{}
	var archs []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		cap := strings.TrimSpace(line)
		if cap == "" || strings.Contains(strings.ToLower(cap), "not supported") {
			continue
		}
		code := strings.ReplaceAll(cap, ".", "")
		if code != "" && !seen[code] {
			seen[code] = true
			archs = append(archs, code)
		}
	}
	return strings.Join(archs, ";")
}

func numJobs() int {
	n := runtime.NumCPU()
	if n < 1 {
		return 1
	}
	return n
}

func llamaServerBin(repo string) string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	for _, rel := range []string{
		filepath.Join("build", "bin", "Release", "llama-server"+ext),
		filepath.Join("build", "bin", "llama-server"+ext),
		filepath.Join("build", "Release", "llama-server"+ext),
		filepath.Join("build", "llama-server"+ext),
	} {
		if p := filepath.Join(repo, rel); isFile(p) {
			return p
		}
	}
	return ""
}

func requireTools(tools ...string) error {
	missing := missingTools(tools)
	if len(missing) == 0 {
		return nil
	}
	if parallelBuild() {
		return fmt.Errorf("prototype portable : outils de compilation requis (%s) ; les fournir séparément ou choisir un moteur précompilé", strings.Join(missing, ", "))
	}

	fmt.Printf("%s outils manquants: %s — installation automatique…\n", yellow("[info]"), strings.Join(missing, ", "))
	emitBuildLine("outils manquants : " + strings.Join(missing, ", ") + " — installation automatique…")
	for _, t := range missing {
		emitBuildPhase("installation de " + t + "…")
		if err := autoInstallTool(t); err != nil {
			fmt.Printf("  %s %s: %v\n", dim("•"), t, err)
			emitBuildLine("échec de l'installation de " + t + " : " + err.Error())
		} else {
			emitBuildLine(t + " installé")
		}
	}
	refreshToolPath()

	if still := missingTools(tools); len(still) > 0 {
		return fmt.Errorf("outils toujours manquants après tentative d'install: %s — installe-les à la main puis réessaie", strings.Join(still, ", "))
	}
	fmt.Printf("%s outils installés.\n", green("✓"))
	return nil
}

func missingTools(tools []string) []string {
	var missing []string
	for _, t := range tools {
		if !hasTool(t) {
			missing = append(missing, t)
		}
	}
	return missing
}

func gitOutput(dir string, args ...string) string {
	cmd := hideCmd(exec.Command("git", args...))
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func runStep(name, dir, bin string, args ...string) error {
	return runStepEnv(name, dir, "", bin, args...)
}

type lenientWriter struct{ w io.Writer }

func (l lenientWriter) Write(p []byte) (int, error) {
	_, _ = l.w.Write(p)
	return len(p), nil
}

func runStepEnv(name, dir, extraEnv, bin string, args ...string) error {
	fmt.Printf("\n%s %s %s\n", cyan("▶"), name, dim(strings.Join(args, " ")))
	cmd := hideCmd(exec.Command(bin, args...))
	cmd.Dir = dir
	var out io.Writer = os.Stdout
	var errw io.Writer = os.Stderr
	buildSinkMu.Lock()
	sinkOn := buildSink != nil
	buildSinkMu.Unlock()
	if sinkOn {
		sw := &sinkWriter{}
		out = io.MultiWriter(lenientWriter{os.Stdout}, sw)
		errw = io.MultiWriter(lenientWriter{os.Stderr}, sw)
	}
	cmd.Stdout = out
	cmd.Stderr = errw
	if !sinkOn {
		cmd.Stdin = os.Stdin
	}
	if extraEnv != "" {
		env := os.Environ()
		for _, kv := range strings.Split(extraEnv, "\x00") {
			if kv == "" {
				continue
			}
			env = upsertEnv(env, kv)
		}
		cmd.Env = env
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	setCurCmd(cmd)
	err := cmd.Wait()
	setCurCmd(nil)
	return err
}

func runBuildStep(name, dir, extraEnv, bin, logPath string, args ...string) error {
	fmt.Printf("\n%s %s\n", cyan("▶"), name)
	cmd := hideCmd(exec.Command(bin, args...))
	cmd.Dir = dir
	if extraEnv != "" {
		env := os.Environ()
		for _, kv := range strings.Split(extraEnv, "\x00") {
			if kv != "" {
				env = upsertEnv(env, kv)
			}
		}
		cmd.Env = env
	}

	var logf *os.File
	if logPath != "" {
		if f, err := os.Create(logPath); err == nil {
			logf = f
			defer logf.Close()
		}
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	setCurCmd(cmd)
	defer setCurCmd(nil)

	frames := []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}
	var (
		mu    sync.Mutex
		count int
		label = "préparation…"
		fi    int
	)
	clearLine := func() {
		if colorOn {
			fmt.Print("\r\033[K")
		}
	}
	draw := func() {
		if !colorOn {
			return
		}
		mu.Lock()
		fi = (fi + 1) % len(frames)
		fmt.Printf("\r\033[K  %c %s", frames[fi], label)
		mu.Unlock()
	}

	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if logf != nil {
				fmt.Fprintln(logf, line)
			}
			cf := compiledFile(line)
			pl := phaseLabel(line)
			isErr := reBuildError.MatchString(line) || strings.HasPrefix(strings.TrimSpace(line), "CMake Error")
			if cf != "" || pl != "" || isErr {
				emitBuildLine(line)
			}
			mu.Lock()
			if cf != "" {
				count++
				label = fmt.Sprintf("compilation… %d fichiers  %s", count, dim("("+cf+")"))
				mu.Unlock()
				continue
			}
			if pl != "" {
				label = pl
			}
			mu.Unlock()
			if isErr {
				mu.Lock()
				clearLine()
				fmt.Println("  " + strings.TrimSpace(line))
				mu.Unlock()
			}
		}
		close(done)
	}()

	stop := make(chan struct{})
	tickerDone := make(chan struct{})
	go func() {
		defer close(tickerDone)
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				draw()
			}
		}
	}()

	err := cmd.Wait()
	_ = pw.Close()
	<-done
	close(stop)
	<-tickerDone
	clearLine()
	if err == nil && count > 0 {
		fmt.Printf("  %s %d fichiers compilés\n", green("✓"), count)
	}
	if err != nil && logPath != "" {
		fmt.Printf("%s étape échouée — log complet : %s\n", yellow("[err]"), logPath)
		printLogTail(logPath, 30)
	}
	return err
}

func phaseLabel(line string) string {
	t := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(t, "-- "):
		return "configuration… " + truncLabel(strings.TrimPrefix(t, "-- "), 50)
	case strings.Contains(t, "Linking") || strings.Contains(t, "Build files have been written"):
		return "édition de liens…"
	}
	return ""
}

func truncLabel(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n-1] + "…"
	}
	return s
}

var (
	reCompilingCUDA = regexp.MustCompile(`Compiling .*?([\w.\-]+\.cu)\b`)
	reBareSource    = regexp.MustCompile(`^[\w.\-]+\.(c|cc|cpp|cxx|cu|cuh)$`)
	reBuildingObj   = regexp.MustCompile(`Building (?:C|CXX|CUDA|ASM)\w* object .*?/([^/]+?)\.o(?:bj)?\b`)
	reBuildError    = regexp.MustCompile(`(?i):\s*(fatal error|error)\b`)
)

func compiledFile(line string) string {
	t := strings.TrimSpace(line)
	if m := reCompilingCUDA.FindStringSubmatch(t); m != nil {
		return m[1]
	}
	if m := reBuildingObj.FindStringSubmatch(t); m != nil {
		return m[1]
	}
	if reBareSource.MatchString(t) {
		return t
	}
	return ""
}

func printLogTail(path string, n int) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for _, l := range lines {
		fmt.Println("  " + dim(l))
	}
}

func upsertEnv(env []string, kv string) []string {
	key := kv
	if i := strings.IndexByte(kv, '='); i >= 0 {
		key = kv[:i]
	}
	for i, e := range env {
		if strings.HasPrefix(e, key+"=") {
			env[i] = kv
			return env
		}
	}
	return append(env, kv)
}

func planLabel(p buildPlan) string {
	switch p.backend {
	case "cuda":
		arch := p.cudaArch
		if arch == "" {
			arch = "native"
		}
		return green("CUDA") + dim(" (arch="+arch+", nvcc="+p.cudaCXX+")")
	case "hip":
		return green("ROCm/HIP")
	case "metal":
		return green("Metal")
	case "vulkan":
		return green("Vulkan")
	default:
		return yellow("CPU") + dim(" (aucun accélérateur détecté)")
	}
}

func printPlan(p buildPlan, repo string) {
	fmt.Printf("\n%s configuration du build\n", bold("•"))
	fmt.Printf("  backend  : %s\n", planLabel(p))
	fmt.Printf("  jobs     : %d\n", p.jobs)
	fmt.Printf("  flags    : %s\n", dim(strings.Join(p.flags, " ")))
	for _, l := range cpuPlanHints(p) {
		fmt.Printf("  %s %s\n", yellow("[GPU]"), l)
	}
}

func windowsVulkanSDKReady() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	return vulkanSDKComplete(os.Getenv("VULKAN_SDK"), os.Getenv("SystemRoot"))
}

func vulkanSDKComplete(sdk, systemRoot string) bool {
	if sdk == "" || systemRoot == "" {
		return false
	}
	isFile := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	}
	if !isFile(filepath.Join(sdk, "Include", "vulkan", "vulkan.h")) ||
		!isFile(filepath.Join(sdk, "Lib", "vulkan-1.lib")) ||
		!isFile(filepath.Join(systemRoot, "System32", "vulkan-1.dll")) {
		return false
	}
	return hasTool("glslc") || isFile(filepath.Join(sdk, "Bin", "glslc.exe"))
}

var displayGPUs = func() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var names []string
	switch runtime.GOOS {
	case "windows":
		out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
			"(Get-CimInstance Win32_VideoController).Name").Output()
		if err != nil {
			return nil
		}
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				names = append(names, l)
			}
		}
	case "linux":
		out, err := exec.CommandContext(ctx, "lspci").Output()
		if err != nil {
			return nil
		}
		for _, l := range strings.Split(string(out), "\n") {
			if !strings.Contains(l, "VGA compatible controller") && !strings.Contains(l, "3D controller") &&
				!strings.Contains(l, "Display controller") {
				continue
			}
			if i := strings.Index(l, ": "); i >= 0 {
				names = append(names, strings.TrimSpace(l[i+2:]))
			}
		}
	}
	return names
}

var intelArcRe = regexp.MustCompile(`\barc\b`)

func cpuPlanHints(p buildPlan) []string {
	if p.backend != "cpu" || p.forced || runtime.GOOS == "darwin" {
		return nil
	}
	gpu, nvidia := "", false
	for _, n := range displayGPUs() {
		l := strings.ToLower(n)
		switch {
		case strings.Contains(l, "nvidia") || strings.Contains(l, "geforce"):
			gpu, nvidia = n, true
		case strings.Contains(l, "radeon") || strings.Contains(l, "amd") || strings.Contains(l, "advanced micro devices") ||
			intelArcRe.MatchString(l):
			if gpu == "" {
				gpu = n
			}
		}
	}
	if gpu == "" {
		return nil
	}
	lines := []string{"carte graphique détectée (" + gpu + ") mais aucun outil pour la compiler : le moteur tournera sur le CPU, beaucoup plus lentement."}
	switch {
	case nvidia:
		lines = append(lines, "installe le CUDA Toolkit NVIDIA (developer.nvidia.com/cuda-downloads), puis relance « aidros llamacpp install ».")
	case runtime.GOOS == "windows":
		lines = append(lines,
			"le plus simple : Vulkan. Installe le Vulkan SDK (winget install KhronosGroup.VulkanSDK),",
			"ouvre un NOUVEAU terminal, puis relance « aidros llamacpp install --backend=vulkan ».")
	default:
		pkgs := "les paquets glslc et les en-têtes Vulkan de ta distribution"
		if hasTool("apt-get") {
			pkgs = "« sudo apt-get install -y glslc libvulkan-dev »"
		} else if hasTool("dnf") {
			pkgs = "« sudo dnf install -y glslc vulkan-loader-devel »"
		} else if hasTool("pacman") {
			pkgs = "« sudo pacman -S shaderc vulkan-headers vulkan-icd-loader »"
		}
		lines = append(lines, "le plus simple : Vulkan. Installe "+pkgs+", puis relance « aidros llamacpp install --backend=vulkan ».")
	}
	return lines
}
