//go:build linux

package aidros

import (
	"fmt"
	"os"
	"os/exec"
)

const sudoersTemplate = `# Permet à %[1]s de piloter l'unité %[2]s sans mot de passe (posé par aidros install).
%[1]s ALL=(root) NOPASSWD: /bin/systemctl start %[2]s, /bin/systemctl stop %[2]s, /bin/systemctl restart %[2]s, /bin/systemctl enable %[2]s, /bin/systemctl disable %[2]s
`

const engineUnitTemplate = `[Unit]
Description=Aidros — moteur llama.cpp
After=network.target

[Service]
Type=simple
User=%s
WorkingDirectory=%s
ExecStart=%s
Restart=on-failure
RestartSec=3
# llama-server ignore SIGTERM tant qu'une génération est en cours : avec le
# défaut systemd (90 s), chaque bascule de preset en plein flux restait bloquée
# une minute et demie. Il n'a rien à sauvegarder, on le coupe au bout de 5 s.
TimeoutStopSec=5

# Priorité CPU : on remonte le process pour qu'il ne soit pas dépriorisé face
# aux tâches de fond (sampling/orchestration côté CPU pèsent sur le débit même
# en inference GPU). Nice négatif + scheduling normal réactif.
Nice=-10
CPUSchedulingPolicy=other

[Install]
WantedBy=multi-user.target
`

const uiUnitTemplate = `[Unit]
Description=Aidros — interface web + accès distant
After=network-online.target %s.service
Wants=network-online.target

[Service]
Type=simple
User=%s
WorkingDirectory=%s
ExecStart=%s
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`

func installServices(targetUser, ajeanHome string) error {
	svc, exe := serviceName(), installedExePath()
	units := map[string]string{
		svc:            fmt.Sprintf(engineUnitTemplate, targetUser, ajeanHome, exe+" serve"),
		aidrosUnitName: fmt.Sprintf(uiUnitTemplate, svc, targetUser, ajeanHome, exe+" web"),
	}
	for name, body := range units {
		path := "/etc/systemd/system/" + name + ".service"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
		fmt.Printf("  %s %s\n", green("✓"), path)

		sudoers := fmt.Sprintf(sudoersTemplate, targetUser, name)
		sudoersPath := "/etc/sudoers.d/" + name
		if err := os.WriteFile(sudoersPath, []byte(sudoers), 0o440); err != nil {
			return err
		}
		fmt.Printf("  %s %s\n", green("✓"), sudoersPath)
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	return nil
}

func uninstallServices() {
	svc := serviceName()
	noms := append([]string{aidrosUnitName, svc}, aidrosUnitNamesAvant()...)
	for _, name := range noms {
		_ = exec.Command("systemctl", "stop", name).Run()
		_ = exec.Command("systemctl", "disable", name).Run()
	}
	chemins := []string{
		"/etc/systemd/system/" + svc + ".service",
		"/etc/systemd/system/" + aidrosUnitName + ".service",
		"/etc/sudoers.d/" + svc,
		"/etc/sudoers.d/" + aidrosUnitName,
	}
	for _, anc := range aidrosUnitNamesAvant() {
		chemins = append(chemins, "/etc/systemd/system/"+anc+".service", "/etc/sudoers.d/"+anc)
	}
	for _, p := range chemins {
		if err := os.Remove(p); err == nil {
			fmt.Printf("  %s %s\n", green("✓"), p)
		}
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
}
