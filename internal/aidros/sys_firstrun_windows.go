//go:build windows

package aidros

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/mod/semver"
)

const (
	mbYesNo        = 0x00000004
	mbIconQuestion = 0x00000020
	mbIconInfo     = 0x00000040
	mbTopmost      = 0x00040000
	idYes          = 6
)

var (
	pMessageBoxW = u32s.NewProc("MessageBoxW")

	verDLL                   = syscall.NewLazyDLL("version.dll")
	pGetFileVersionInfoSizeW = verDLL.NewProc("GetFileVersionInfoSizeW")
	pGetFileVersionInfoW     = verDLL.NewProc("GetFileVersionInfoW")
	pVerQueryValueW          = verDLL.NewProc("VerQueryValueW")
)

func messageBox(text, title string, flags uintptr) int {
	if r, ok := taskDialog(text, title, flags); ok {
		return r
	}
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := pMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|mbTopmost)
	return int(r)
}

func appFirstRun() bool {
	_ = provisionDataDir()

	exe, err := os.Executable()
	if err != nil {
		return false
	}
	target := installedExePath()
	if canonPath(exe) == canonPath(target) {
		go ensureShortcuts(target)
		return false
	}
	if _, err := os.Stat(target); err == nil {
		return runAsInstaller(target)
	}

	if _, err := installSelf(filepath.Dir(target)); err != nil {
		messageBox("Installation impossible\n\n"+err.Error()+"\n\n"+uiBadgeLabel+" va démarrer depuis l'emplacement actuel.", uiBadgeLabel, mbIconInfo)
		return false
	}
	_, _ = addToUserPath(filepath.Dir(target))
	shortcuts := ensureShortcuts(target)

	messageBox(uiBadgeLabel+" est installé\n\n"+target+"\n\n"+shortcuts+
		"\n\nL'application va démarrer. Vous pouvez supprimer le fichier téléchargé.",
		uiBadgeLabel, mbIconInfo)

	return launch(target)
}

func exeSelf() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	if err1 != nil || err2 != nil {
		return false
	}
	if fa.Size() != fb.Size() {
		return false
	}
	ha, err1 := hashFile(a)
	hb, err2 := hashFile(b)
	return err1 == nil && err2 == nil && ha == hb
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func allowForeground() { u32s.NewProc("AllowSetForegroundWindow").Call(^uintptr(0)) }

func launch(target string) bool {
	allowForeground()
	cmd := hideCmd(exec.Command(target, "app"))
	cmd.Dir = filepath.Dir(target)
	return cmd.Start() == nil
}

func runAsInstaller(target string) bool {
	installed := binaryVersion(target)
	cmp := 1
	if installed != "" {
		cmp = semver.Compare(ensureV(Version), ensureV(installed))
	}
	if cmp == 0 && !sameFile(exeSelf(), target) {
		cmp = 1
	}
	running := runningPIDs(target)

	switch {
	case cmp < 0:
		if messageBox(
			"Démarrer "+uiBadgeLabel+" "+installed+" ?\n\n"+
				"Une version plus récente que ce fichier ("+Version+") est déjà installée sur cet ordinateur. Rien ne sera remplacé.\n\n"+
				"Non ferme simplement cette fenêtre.",
			uiBadgeLabel, mbYesNo|mbIconQuestion) != idYes {
			return true
		}
		ensureShortcuts(target)
		return launch(target)

	case cmp > 0 && len(running) > 0:
		question := "Mettre à jour " + uiBadgeLabel + " en version " + Version + " ?\n\n" +
			uiBadgeLabel + " est en cours d'exécution (version " + verLabel(installed) + "). Il sera fermé, mis à jour, puis relancé.\n\n" +
			"Non garde la version actuelle."
		if installed == Version {
			question = "Remplacer " + uiBadgeLabel + " " + Version + " par ce fichier ?\n\n" +
				uiBadgeLabel + " est en cours d'exécution, dans une autre copie de la version " + Version + ". Il sera fermé, remplacé, puis relancé.\n\n" +
				"Non garde la copie actuelle."
		}
		if messageBox(question, "Mise à jour d'"+uiBadgeLabel, mbYesNo|mbIconQuestion) != idYes {
			ensureShortcuts(target)
			return launch(target)
		}
		stopProcesses(running)
		if err := replaceInstalled(target); err != nil {
			messageBox("La mise à jour a échoué\n\n"+err.Error()+"\n\n"+uiBadgeLabel+" va redémarrer dans sa version actuelle.",
				uiBadgeLabel, mbIconInfo)
		}
		ensureShortcuts(target)
		return launch(target)

	case cmp > 0:
		_ = replaceInstalled(target)
		ensureShortcuts(target)
		return launch(target)
	}

	ensureShortcuts(target)
	return launch(target)
}

func verLabel(v string) string {
	if v == "" {
		return "inconnue"
	}
	return v
}

func replaceInstalled(target string) error {
	removeOldBinaries(target)
	old, err := renameAside(target)
	if err != nil {
		return err
	}
	if _, err := installSelf(filepath.Dir(target)); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	_ = os.Remove(old)
	return nil
}

func runningPIDs(target string) []int {
	want := canonPath(target)
	ps := `Get-Process -ErrorAction SilentlyContinue | ForEach-Object {
  try { if ($_.Path) { "$($_.Id)|$($_.Path)" } } catch { }
}`
	out, err := hideCmd(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)).Output()
	if err != nil {
		return nil
	}
	var pids []int
	self := os.Getpid()
	for _, line := range strings.Split(string(out), "\n") {
		i := strings.IndexByte(line, '|')
		if i < 0 {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(line[:i]))
		if err != nil || n == self {
			continue
		}
		if canonPath(strings.TrimSpace(line[i+1:])) == want {
			pids = append(pids, n)
		}
	}
	return pids
}

func canonPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if long, err := filepath.EvalSymlinks(p); err == nil {
		p = long
	}
	return strings.ToLower(filepath.Clean(p))
}

func stopProcesses(pids []int) {
	for _, pid := range pids {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}
	port := portDeLInterfaceEnEntier()
	for i := 0; i < 40; i++ {
		if !portBusy(port) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func portBusy(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func binaryVersion(path string) string {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	size, _, _ := pGetFileVersionInfoSizeW.Call(uintptr(unsafe.Pointer(p)), 0)
	if size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if r, _, _ := pGetFileVersionInfoW.Call(
		uintptr(unsafe.Pointer(p)), 0, size, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	sub, _ := syscall.UTF16PtrFromString(`\`)
	var info *vsFixedFileInfo
	var length uint32
	if r, _, _ := pVerQueryValueW.Call(
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(sub)),
		uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&length))); r == 0 || info == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d",
		info.FileVersionMS>>16, info.FileVersionMS&0xffff, info.FileVersionLS>>16)
}

type vsFixedFileInfo struct {
	Signature        uint32
	StrucVersion     uint32
	FileVersionMS    uint32
	FileVersionLS    uint32
	ProductVersionMS uint32
	ProductVersionLS uint32
	FileFlagsMask    uint32
	FileFlags        uint32
	FileOS           uint32
	FileType         uint32
	FileSubtype      uint32
	FileDateMS       uint32
	FileDateLS       uint32
}

func nomRaccourci() string { return uiBadgeLabel + ".lnk" }

func ensureShortcuts(target string) string {
	ps := fmt.Sprintf(`$t=%s
$w=New-Object -ComObject WScript.Shell
$done=@()
# Le nom du fichier .lnk EST le libellé que Windows affiche sur le Bureau et dans
# le menu Démarrer (l'extension est masquée). Il vient de uiBadgeLabel, la même
# source que l'infobulle de l'icône système (sys_marque_os.go:42) : un seul nom.
$nom=%s
# Le nom d'avant, figé ici comme « jean.exe » l'est ailleurs : c'est une date, pas
# une valeur à faire évoluer. Un poste installé d'avant porte « Aidros.lnk ».
$lnkVieux='AJEAN.lnk'
$progs=Join-Path ([Environment]::GetFolderPath('StartMenu')) 'Programs'
foreach ($d in @($progs, [Environment]::GetFolderPath('Desktop'))) {
  if (-not $d) { continue }
  if (-not (Test-Path $d)) { continue }
  # Le renommage du raccourci ne doit pas DOUBLONNER. Sans ce bloc, un poste
  # installé d'avant se réveille avec « Aidros.lnk » ET « Aidros.lnk » côte à côte
  # sur le Bureau : deux icônes pour une application, et plus personne ne sait
  # laquelle il a épinglée. On RENOMME ce qui existe ; si les deux existent déjà,
  # l'ancien est de trop et on le retire.
  $a=Join-Path $d $lnkVieux
  $lnk=Join-Path $d $nom
  if (Test-Path $a) {
    if (Test-Path $lnk) { try { Remove-Item $a -Force } catch {} }
    else { try { Move-Item $a $lnk -Force } catch {} }
  }
  # Un raccourci existant est REPOINTÉ s'il vise autre chose que le binaire
  # canonique — typiquement l'ancien « ajean.exe », qui n'est plus qu'un alias.
  # Le laisser en l'état condamnait l'utilisateur à relancer indéfiniment une
  # version périmée par son propre raccourci.
  if (Test-Path $lnk) {
    try {
      $s=$w.CreateShortcut($lnk)
      $chg=$false
      if ($s.TargetPath -and $s.TargetPath -ne $t -and (Test-Path $s.TargetPath)) {
        $s.TargetPath=$t
        $s.WorkingDirectory=(Split-Path $t)
        $chg=$true
      }
      # Les raccourcis posés avant le passage en sous-système console n'ont pas
      # le démarrage minimisé, et laissent donc apparaître une fenêtre noire.
      if ($s.WindowStyle -ne 7) { $s.WindowStyle=7; $chg=$true }
      # Icône épinglée sur l'exe : sans ça, Windows garde parfois en cache
      # l'icône d'un binaire remplacé et affiche un carré blanc.
      if ($s.IconLocation -ne "$t,0") { $s.IconLocation="$t,0"; $chg=$true }
      # Le libellé que Windows affiche au survol suit le nom de l'application.
      # Le réparer aussi pour un raccourci QUI EXISTE DÉJÀ : sans cette ligne,
      # le correctif ne touchait jamais la machine où le raccourci est posé
      # depuis des mois — il ne s'appliquait qu'aux créations. Le garde-fou
      # voulu par ce bloc (« ne pas défaire un déplacement volontaire ») porte
      # sur la cible du raccourci, pas sur son texte : réaligner le texte ne
      # déplace rien.
      if ($s.Description -ne 'Aidros') { $s.Description='Aidros'; $chg=$true }
      if ($chg) { $s.Save() }
    } catch {}
    $done+=$d; continue
  }
  try {
    $s=$w.CreateShortcut($lnk)
    $s.TargetPath=$t
    $s.WorkingDirectory=(Split-Path $t)
    $s.Description='Aidros'
    # Minimisé (7) : le binaire étant en sous-système console, Windows lui alloue
    # une console au lancement. Aidros la referme aussitôt, mais demander un
    # démarrage minimisé garantit qu'elle n'est jamais peinte à l'écran.
    $s.WindowStyle=7
    $s.IconLocation="$t,0"
    $s.Save()
    $done+=$d
  } catch {}
}
Write-Output ($done -join ';')`, psQuote(target), psQuote(nomRaccourci()))
	cmd := hideCmd(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps))
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "(raccourcis non créés — lancez " + uiBadgeLabel + " depuis " + target + ")"
	}
	return "Raccourci « " + uiBadgeLabel + " » ajouté au menu Démarrer et au Bureau."
}

func removeShortcuts() bool {
	nomC, nomV := nomRaccourci(), "AJEAN.lnk"
	ps := fmt.Sprintf(`$n=0
$sm=[Environment]::GetFolderPath('StartMenu')
foreach ($d in @($sm, (Join-Path $sm 'Programs'), [Environment]::GetFolderPath('Desktop'))) {
  if (-not $d) { continue }
  foreach ($nom in @(%s, %s)) {
    $p=Join-Path $d $nom
    if (Test-Path $p) { try { Remove-Item $p -Force; $n++ } catch {} }
  }
}
Write-Output $n`, psQuote(nomC), psQuote(nomV))
	out, err := hideCmd(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)).CombinedOutput()
	return err == nil && strings.TrimSpace(string(out)) != "0"
}
