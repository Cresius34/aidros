//go:build !windows

package aidros

import "os"

func renommageLibere(src, dst string) error { return os.Rename(src, dst) }
