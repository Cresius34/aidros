package aidros

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func hasTool(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func hasNvidiaGPU() bool {
	if !hasTool("nvidia-smi") {
		return false
	}
	out, err := hideCmd(exec.Command("nvidia-smi", "-L")).Output()
	return err == nil && strings.Contains(string(out), "GPU")
}

func driverCudaVersion() float64 {
	out, err := hideCmd(exec.Command("nvidia-smi")).Output()
	if err != nil {
		return 0
	}
	m := regexp.MustCompile(`CUDA Version:\s*([0-9]+\.[0-9]+)`).FindSubmatch(out)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(string(m[1]), 64)
	return v
}

func hasVulkanLib() bool {
	if out, err := exec.Command("ldconfig", "-p").Output(); err == nil {
		if strings.Contains(string(out), "libvulkan.so") {
			return true
		}
	}
	for _, p := range []string{
		"/usr/lib/x86_64-linux-gnu/libvulkan.so.1",
		"/usr/lib/aarch64-linux-gnu/libvulkan.so.1",
		"/usr/lib64/libvulkan.so.1",
		"/usr/lib/libvulkan.so.1",
		"/lib64/libvulkan.so.1",
	} {
		if isFile(p) {
			return true
		}
	}
	return false
}

type engineHW struct {
	OS, Arch     string
	Nvidia       bool
	DriverCuda   float64
	ROCm         bool
	RocmVersions []string
	Vulkan       bool
}

func detectEngineHW() engineHW {
	hw := engineHW{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if hw.OS == "darwin" {
		return hw
	}
	hw.Nvidia = hasNvidiaGPU()
	if hw.Nvidia {
		hw.DriverCuda = driverCudaVersion()
	}
	switch hw.OS {
	case "windows":
		racines := rocmWindowsRacines()
		hw.ROCm = rocmWindowsVu(hasTool("hipcc"), racines)
		hw.RocmVersions = rocmWindowsVersions(racines)
		hw.Vulkan = true
	default:
		hw.ROCm = hasTool("hipcc") || isDir("/opt/rocm")
		hw.Vulkan = hw.Nvidia || hasTool("vulkaninfo") || hasVulkanLib()
	}
	return hw
}

func rocmWindowsInstalle() bool {
	return rocmWindowsVu(hasTool("hipcc"), rocmWindowsRacines())
}

var reRocmDossierVer = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)*$`)

func rocmWindowsVersions(racines []string) []string {
	var vus []string
	for _, r := range racines {
		m := reRocmDossierVer.FindString(filepath.Base(filepath.Dir(r)))
		if m == "" {
			continue
		}
		neuf := true
		for _, v := range vus {
			if v == m {
				neuf = false
			}
		}
		if neuf {
			vus = append(vus, m)
		}
	}
	sort.Slice(vus, func(i, j int) bool { return rocmVersionEcarte(vus[i], vus[j]) })
	return vus
}

func rocmWindowsVu(toolTrouve bool, racines []string) bool {
	return toolTrouve || len(racines) > 0
}

func rocmWindowsRacines() []string {
	var out []string
	for _, base := range []string{`C:\Program Files\AMD\ROCm`, `C:\Program Files\ROCm`} {
		if !isDir(base) {
			continue
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				if p := filepath.Join(base, e.Name(), "bin"); isDir(p) {
					out = append(out, p)
				}
			}
		}
	}
	return out
}
