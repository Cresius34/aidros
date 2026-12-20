//go:build windows

package aidros

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func firewallRuleName(port int) string {
	return "Aidros moteur (port " + strconv.Itoa(port) + ")"
}

func netsh(args ...string) (string, error) {
	if firewallInert {
		return "", fmt.Errorf("pare-feu non piloté")
	}
	out, err := hideCmd(exec.Command("netsh", args...)).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func firewallOpen(port int) error {
	_ = firewallClose(port)
	out, err := netsh("advfirewall", "firewall", "add", "rule",
		"name="+firewallRuleName(port), "dir=in", "action=allow",
		"protocol=TCP", "localport="+strconv.Itoa(port), "profile=private,domain")
	if err != nil {
		return fmt.Errorf("règle de pare-feu refusée (droits administrateur requis) : %s", out)
	}
	return nil
}

func firewallClose(port int) error {
	_, _ = netsh("advfirewall", "firewall", "delete", "rule", "name="+firewallRuleName(port))
	return nil
}

func firewallState(port int) string {
	out, err := netsh("advfirewall", "firewall", "show", "rule", "name="+firewallRuleName(port))
	if err != nil || strings.TrimSpace(out) == "" {
		return "ferme"
	}
	return "ouvert"
}

func firewallManualHint(port int) string {
	return fmt.Sprintf("le pare-feu Windows bloque encore le port %d. Ouvre un terminal ADMINISTRATEUR et lance :\n"+
		`  netsh advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d profile=private,domain`,
		port, firewallRuleName(port), port)
}
