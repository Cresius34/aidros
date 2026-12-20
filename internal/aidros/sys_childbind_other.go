//go:build !windows && !linux

package aidros

import "os/exec"

func prepareBoundChild(cmd *exec.Cmd) {}

func bindChild(cmd *exec.Cmd) {}

func killProcessTree(cmd *exec.Cmd) { _ = cmd.Process.Kill() }
