//go:build !windows

package aidros

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

func cmdInstall(args []string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("aidros install doit être exécuté en root (sudo aidros install)")
	}
	retire019Units()
	purge019Root()
	targetUser := os.Getenv("SUDO_USER")
	if targetUser == "" {
		targetUser = "root"
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--user=") {
			targetUser = strings.TrimPrefix(a, "--user=")
		}
	}
	u, err := user.Lookup(targetUser)
	if err != nil {
		return fmt.Errorf("utilisateur '%s' introuvable: %w", targetUser, err)
	}
	ajeanHome := defaultAidrosHome()
	for _, cle := range []string{aidrosHomeEnv, ajeanHomeAvant} {
		if v := os.Getenv(cle); v != "" {
			ajeanHome = v
			break
		}
	}

	fmt.Printf("Installation pour utilisateur %s\n", cyan(targetUser))
	fmt.Printf("  %s = %s\n", aidrosHomeEnv, ajeanHome)
	fmt.Printf("  services   = %s + %s\n", serviceName(), aidrosUnitName)

	if err := provisionDataDir(); err != nil {
		return err
	}
	fmt.Printf("  %s arborescence prête\n", green("✓"))

	if err := linkInstalledExe(); err != nil {
		return err
	}
	restoreconInstalledExe()

	if err := os.MkdirAll("/etc/default", 0o755); err != nil {
		return err
	}
	defaults := fmt.Sprintf("# Généré par aidros install — racine des données\n%s=%s\n", aidrosHomeEnv, ajeanHome)
	if err := os.WriteFile(aidrosDefautChemin, []byte(defaults), 0o644); err != nil {
		return err
	}
	fmt.Printf("  %s %s\n", green("✓"), aidrosDefautChemin)

	if err := installServices(targetUser, ajeanHome); err != nil {
		return err
	}

	chown(ajeanHome, u)

	fmt.Println()
	fmt.Printf("%s installation terminée.\n", green("[ok]"))
	fmt.Printf("\nProchaines étapes :\n")
	fmt.Printf("  1. démarre l'interface : %s   (http://localhost:8090)\n", bold("sudo aidros ui start"))
	fmt.Printf("  2. choisis un modèle dans l'interface (le moteur llama.cpp s'installe seul)\n")
	fmt.Printf("  3. vérifie :             %s\n", bold("aidros test"))
	return nil
}

func linkInstalledExe() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if rp, e := filepath.EvalSymlinks(self); e == nil {
		self = rp
	}
	target := installedExePath()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if tp, e := filepath.EvalSymlinks(target); e == nil && tp == self {
		fmt.Printf("  %s %s est déjà le binaire installé (aucun lien à créer)\n", green("✓"), target)
		return nil
	}
	_ = os.Remove(target)
	if err := os.Symlink(self, target); err != nil {
		data, rerr := os.ReadFile(self)
		if rerr != nil {
			return rerr
		}
		if werr := os.WriteFile(target, data, 0o755); werr != nil {
			return werr
		}
	}
	fmt.Printf("  %s %s -> %s\n", green("✓"), target, self)
	return nil
}

func restoreconInstalledExe() {
	if !isDir("/sys/fs/selinux") {
		return
	}
	if !hasTool("restorecon") {
		return
	}
	target := installedExePath()
	if rp, e := filepath.EvalSymlinks(target); e == nil {
		target = rp
	}
	if err := hideCmd(exec.Command("restorecon", "-F", target)).Run(); err != nil {
		fmt.Printf("  %s restorecon a échoué (%v) — si systemd refuse de démarrer (203/EXEC), lance : restorecon -v %s\n",
			yellow("[warn]"), err, target)
		return
	}
	fmt.Printf("  %s contexte SELinux rétabli (restorecon) sur %s\n", green("✓"), target)
}

func cmdUninstall(args []string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("aidros uninstall doit être exécuté en root")
	}
	uninstallServices()
	for _, p := range []string{aidrosDefautChemin, ajeanDefautAvant, installedExePath()} {
		if err := os.Remove(p); err == nil {
			fmt.Printf("  %s %s\n", green("✓"), p)
		}
	}
	fmt.Println(dim("(données utilisateur conservées — supprime $AIDROS_HOME manuellement si tu veux purger)"))
	fmt.Println(green("[ok]") + " désinstallé")
	return nil
}

func chown(path string, u *user.User) {
	var uid, gid int
	fmt.Sscanf(u.Uid, "%d", &uid)
	fmt.Sscanf(u.Gid, "%d", &gid)
	_ = filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err == nil {
			_ = os.Chown(p, uid, gid)
		}
		return nil
	})
}

func purge019Root() {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return
	}
	const dir = "/etc/systemd/system"
	units, _ := filepath.Glob(filepath.Join(dir, "ajean-svc-*.service"))
	if _, err := os.Stat(filepath.Join(dir, "ajean-guard.service")); err == nil {
		units = append(units, filepath.Join(dir, "ajean-guard.service"))
	}
	removed := 0
	for _, u := range units {
		name := filepath.Base(u)
		_ = exec.Command("systemctl", "disable", "--now", name).Run()
		if os.Remove(u) == nil {
			removed++
			fmt.Printf("  %s %s retiré (0.19)\n", green("✓"), name)
		}
	}
	for _, p := range []string{"/usr/local/sbin/ajean-svc", "/etc/sudoers.d/ajean-svc"} {
		if os.Remove(p) == nil {
			fmt.Printf("  %s %s retiré (0.19)\n", green("✓"), p)
		}
	}
	_ = os.RemoveAll("/etc/ajean-svc")
	if removed > 0 {
		_ = exec.Command("systemctl", "daemon-reload").Run()
	}
}

func aidrosUnitNamesAvant() []string { return []string{ajeanUnitNameAvant} }
