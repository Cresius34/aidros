//go:build !windows

package aidros

import "errors"

var errWindowsOnly = errors.New("commande réservée à Windows")

func focusAppWindow() bool { return false }

func keepAppWindowIcon() {}

func cmdWindowIcon(args []string) error { return errWindowsOnly }

func cmdDialogTest(args []string) error { return errWindowsOnly }
