//go:build windows

package aidros

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

func moeApplyPatch() error {
	marker := filepath.Join(moeSrcDir(), patchAppliqueMarqueur)
	if marqueurDejaLa(marker, filepath.Join(moeSrcDir(), patchAppliqueMarqueurAvant)) {
		return nil
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git introuvable sur le PATH : requis pour appliquer le patch remote-drop au moteur")
	}
	zp, err := moeFetch(moeEngineAsset)
	if err != nil {
		return fmt.Errorf("pack moteur (source du patch) : %w", err)
	}
	z, err := zip.OpenReader(zp)
	if err != nil {
		return err
	}
	defer z.Close()
	var patchPath string
	for _, f := range z.File {
		if filepath.Base(f.Name) == "remote-drop.patch" {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			patchPath = filepath.Join(moeHome(), "remote-drop.patch")
			if err := os.MkdirAll(moeHome(), 0o755); err != nil {
				return err
			}
			w, err := os.Create(patchPath)
			if err != nil {
				rc.Close()
				return err
			}
			if _, err := io.Copy(w, rc); err != nil {
				rc.Close()
				w.Close()
				return err
			}
			rc.Close()
			w.Close()
			break
		}
	}
	if patchPath == "" {
		return fmt.Errorf("remote-drop.patch absent du pack %s", moeEngineAsset)
	}
	if _, err := os.Stat(filepath.Join(moeSrcDir(), "CMakeLists.txt")); err != nil {
		return fmt.Errorf("sources du moteur absentes (%s) : relancer l'installation", moeSrcDir())
	}
	git := exec.Command("git", "apply", patchPath)
	git.Dir = moeSrcDir()
	if out, err := git.CombinedOutput(); err != nil {
		return fmt.Errorf("application du patch remote-drop : %s", strings.TrimSpace(string(out)))
	}
	return os.WriteFile(marker, []byte("1"), 0o644)
}

func moeEngineDir() string {
	if _, major, err := moeWinCuda(); err == nil && major < 13 {
		return filepath.Join(moeSrcDir(), "engine-cuda12")
	}
	return filepath.Join(moeSrcDir(), "engine")
}

func moePrepareEngine() error {
	eng := moeEngineDir()
	if moeEngineInstalled() == moeEngineAssetName() {
		if _, err := os.Stat(filepath.Join(eng, "strata.exe")); err == nil {
			return nil
		}
	}
	if err := moeApplyPatch(); err != nil {
		return err
	}
	cudaBin, major, err := moeWinCuda()
	if err != nil {
		return err
	}
	if _, err := msvcDevEnv(); err != nil {
		return err
	}
	for _, t := range []string{"cmake", "ninja"} {
		if !hasTool(t) {
			return fmt.Errorf("%s introuvable sur le PATH : requis pour compiler le moteur", t)
		}
	}
	jobs := cudaJobsCap(numJobs())
	bdir := filepath.Join(moeSrcDir(), "build-windows")
	lcPhase("compilation du moteur (CUDA " + strconv.Itoa(major) + ", ~15-40 min au premier passage)…")
	if err := moeWinStep(bdir, cudaBin, "cmake",
		"-G", "Ninja", "-S", moeSrcDir(), "-B", bdir, "-DCMAKE_BUILD_TYPE=Release",
		"-DSTRATA_ENABLE_CUDA=ON", "-DSTRATA_PORTABLE=ON", "-DSTRATA_BUILD_TESTS=OFF",
		"-DCMAKE_CUDA_ARCHITECTURES=75;80;86;89;120"); err != nil {
		return fmt.Errorf("configure : %w (voir le journal)", err)
	}
	if err := moeWinStep(bdir, cudaBin, "cmake",
		"--build", bdir, "--target", "strata", "-j", strconv.Itoa(jobs)); err != nil {
		return fmt.Errorf("compilation du moteur : %w (voir le journal)", err)
	}
	llama := filepath.Join(bdir, "_deps", "strata_llamacpp-src")
	if _, err := os.Stat(llama); err != nil {
		return fmt.Errorf("checkout llama.cpp introuvable (%s) : le build principal a-t-il échoué ?", llama)
	}
	vbdir := filepath.Join(moeSrcDir(), "build-windows-vision")
	if err := moeWinStep(vbdir, cudaBin, "cmake",
		"-G", "Ninja", "-S", filepath.Join(moeSrcDir(), "tools", "vision"), "-B", vbdir,
		"-DCMAKE_BUILD_TYPE=Release", "-DSTRATA_PORTABLE=ON", "-DSTRATA_VISION_CUDA=ON",
		"-DCMAKE_CUDA_ARCHITECTURES=75;80;86;89;120", "-DLLAMA_DIR="+llama); err != nil {
		return fmt.Errorf("configure vision : %w (voir le journal)", err)
	}
	if err := moeWinStep(vbdir, cudaBin, "cmake",
		"--build", vbdir, "--target", "strata-vision", "-j", strconv.Itoa(jobs)); err != nil {
		return fmt.Errorf("compilation de l'encodeur vision : %w (voir le journal)", err)
	}
	if err := os.MkdirAll(eng, 0o755); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(bdir, "strata.exe"), filepath.Join(eng, "strata.exe")); err != nil {
		return fmt.Errorf("pose du moteur : %w", err)
	}
	if err := copyFile(filepath.Join(vbdir, "bin", "strata-vision.exe"), filepath.Join(eng, "strata-vision.exe")); err != nil {
		return fmt.Errorf("pose de l'encodeur vision : %w", err)
	}
	srcs, err := moeSourceHash(moeSrcDir())
	if err != nil {
		return fmt.Errorf("empreinte des sources du moteur : %w", err)
	}
	bj := fmt.Sprintf(`{"version":"%s","source":"local","src":"%s","vision_src":"%s","archs":[75,80,86,89,120],"vision_archs":[75,80,86,89,120],"ptx":true,"cuda":"%d.x","toolkit":%d,"experimental":true,"vision":"gpu","portable":true}
`, moeVersion, srcs["engine"], srcs["vision"], major, major)
	if err := os.WriteFile(filepath.Join(eng, "BUILD.json"), []byte(bj), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(moeEngineMarker(), []byte(moeEngineAssetName()+"\n"), 0o644); err != nil {
		return err
	}
	lcAppend("moteur compilé : strata.exe + strata-vision.exe (CUDA " + strconv.Itoa(major) + ", remote-drop inclus)")
	return nil
}

func moeEnsureEngine() error {
	if moeEngineInstalled() == moeEngineAssetName() {
		return nil
	}
	eng := moeEngineDir()
	if _, err := os.Stat(filepath.Join(eng, "strata.exe")); err == nil {
		return nil
	}
	return fmt.Errorf("moteur MoE absent : installez-le d'abord depuis l'interface (compilation CUDA)")
}

func moeRunInstaller(family, quant string, env moeEnv, pre string) error {
	py, err := exec.LookPath("python")
	if err != nil {
		return fmt.Errorf("Python introuvable : installe-le (python.org, option « Add to PATH »)")
	}
	src := moeSrcDir()
	venvPy := filepath.Join(src, ".venv", "Scripts", "python.exe")
	if _, err := os.Stat(venvPy); err != nil {
		lcPhase("environnement Python du moteur…")
		if err := moeRunWinStep(src, "", "venv", py, "-m", "venv", filepath.Join(src, ".venv")); err != nil {
			return fmt.Errorf("création du venv : %w", err)
		}
		if err := moeRunWinStep(src, "", "pip", venvPy, "-m", "pip", "install", "--quiet",
			"--disable-pip-version-check", "-r", filepath.Join(src, "requirements.txt")); err != nil {
			return fmt.Errorf("dépendances Python : %w (voir le journal)", err)
		}
	}
	args := []string{
		"--setup", "--yes", "--no-start", "--no-browser",
		"--family", family, "--model", quant,
		"--context", "131072", "--vision", "gpu",
		"--data-dir", moeDataDir(),
		"--gpu", strconv.Itoa(env.Main),
	}
	if moeNvccMajor(moeWinCudaPath()) < 13 {
		args = append(args, "--cuda", "12")
	}
	args = append(args, "--low-ram", "off")
	return moeRunWinStep(src,
		"CUDA_DEVICE_ORDER=PCI_BUS_ID\x00PYTHONUNBUFFERED=1",
		"setup.py", venvPy, append([]string{filepath.Join(src, "setup.py")}, args...)...)
}

func moeWinCuda() (string, int, error) {
	candidates := nvccCandidates()
	if len(candidates) == 0 {
		return "", 0, fmt.Errorf("nvcc introuvable : installe le toolkit CUDA (12.x ou 13.x)")
	}
	nvcc := highestVersionedPath(candidates)
	cudaBin := filepath.Dir(nvcc)
	return cudaBin, moeNvccMajor(cudaBin), nil
}

func moeWinCudaPath() string {
	p, _, _ := moeWinCuda()
	return p
}

func moeRunWinStep(cwd, extraEnv, name, bin string, args ...string) error {
	logPath := filepath.Join(moeHome(), "logs", name+".log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	logf, _ := os.Create(logPath)
	if logf != nil {
		defer logf.Close()
	}

	cmd := hideCmd(exec.Command(bin, args...))
	cmd.Dir = cwd
	var (
		mu    sync.Mutex
		count int
	)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	go func() {
		buf := make([]byte, 32<<10)
		var partial []byte
		for {
			n, err := pr.Read(buf)
			if n > 0 {
				if logf != nil {
					_, _ = logf.Write(buf[:n])
				}
				partial = append(partial, buf[:n]...)
				for {
					i := strings.IndexByte(string(partial), '\n')
					if i < 0 {
						break
					}
					line := strings.TrimRight(string(partial[:i]), "\r")
					partial = partial[i+1:]
					if strings.TrimSpace(line) == "" {
						continue
					}
					mu.Lock()
					count++
					c := count
					mu.Unlock()
					lower := strings.ToLower(line)
					if strings.Contains(lower, "error") ||
						strings.Contains(lower, "fatal") ||
						strings.Contains(lower, "failed") ||
						c%50 == 1 {
						emitBuildLine(name + ": " + line)
					}
				}
			}
			if err != nil {
				if logf != nil && len(partial) > 0 {
					_, _ = logf.Write(partial)
				}
				break
			}
		}
	}()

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
	pw.Close()
	pr.Close()
	if err != nil {
		if logf != nil {
			_, _ = logf.Seek(-4096, io.SeekEnd)
			tail := make([]byte, 4096)
			n, _ := logf.Read(tail)
			for _, l := range strings.Split(string(tail[:n]), "\n") {
				if strings.TrimSpace(l) != "" {
					emitBuildLine(l)
				}
			}
		}
	}
	return err
}

func moeWinStep(cwd, cudaBin, bin string, args ...string) error {
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		return fmt.Errorf("création du dossier de build %s : %w", cwd, err)
	}
	be := newBuildEnv()
	devEnv, err := msvcDevEnv()
	if err != nil {
		return err
	}
	for _, kv := range devEnv {
		if i := strings.IndexByte(kv, '='); i > 0 {
			be.set(kv[:i], kv[i+1:])
		}
	}
	if cudaBin != "" {
		be.prependPath(cudaBin)
		be.set("CUDACXX", filepath.Join(cudaBin, "nvcc.exe"))
	}
	return moeRunWinStep(cwd, be.serialize(), filepath.Base(bin), bin, args...)
}

func moeVenvPython(srcDir string) string {
	return filepath.Join(srcDir, ".venv", "Scripts", "python.exe")
}

func moeWriteLauncher(srcDir, py string) (string, []string, error) {
	if _, err := os.Stat(py); err != nil {
		return "", nil, fmt.Errorf("python du venv du moteur absent (%s) : réinstaller le modèle", py)
	}
	return py, []string{filepath.Join(srcDir, "serve", "server.py"), "--engine", "strata"}, nil
}

func moeAlias(target, name string) string {
	dir := filepath.Join(moeHome(), "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return target
	}
	dst := filepath.Join(dir, name)
	if err := copyFile(target, dst); err != nil {
		return target
	}
	return dst
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

var reNvccMajor = regexp.MustCompile(`release (\d+)\.\d+`)

func moeNvccMajor(cudaBin string) int {
	if out, err := exec.Command(filepath.Join(cudaBin, "nvcc.exe"), "--version").CombinedOutput(); err == nil {
		if m := reNvccMajor.FindStringSubmatch(string(out)); m != nil {
			v, _ := strconv.Atoi(m[1])
			return v
		}
	}
	return 13
}
