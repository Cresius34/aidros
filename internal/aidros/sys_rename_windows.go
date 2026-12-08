//go:build windows

package aidros

import (
	"errors"
	"fmt"
	oserror "io/fs"
	"os"
	"strings"
	"syscall"
	"time"
)

var delaisRenommageLibere = []time.Duration{
	25 * time.Millisecond, 50 * time.Millisecond, 75 * time.Millisecond,
	100 * time.Millisecond, 150 * time.Millisecond, 200 * time.Millisecond,
	300 * time.Millisecond, 400 * time.Millisecond, 500 * time.Millisecond,
}

func estAccesRefuse(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EBUSY) || errors.Is(err, oserror.ErrPermission) {
		return true
	}
	var numero syscall.Errno
	if errors.As(err, &numero) {
		return numero == syscall.EACCES || numero == syscall.EBUSY || numero == 5 || numero == 32 || numero == 33
	}
	bas := strings.ToLower(err.Error())
	for _, motif := range []string{
		"access is denied", "accès refus",
		"used by another process", "utilisé par un autre processus",
		"processus en cours d'utilisation", "being used by another process",
	} {
		if strings.Contains(bas, motif) {
			return true
		}
	}
	return false
}

func renommageLibere(src, dst string) error {
	var derniere error
	for i, attente := range delaisRenommageLibere {
		err := os.Rename(src, dst)
		if err == nil {
			if i > 0 {
				fmt.Fprintf(os.Stderr, "[aidros] déplacement différé (%d essais) : %s\n", i+1, src)
			}
			return nil
		}
		derniere = err
		if !estAccesRefuse(err) {
			return err
		}
		time.Sleep(attente)
	}
	return fmt.Errorf("%w : piece encore tenue par un autre programme : %s -> %s", derniere, src, dst)
}
