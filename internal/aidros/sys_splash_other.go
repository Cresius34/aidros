//go:build !windows

package aidros

type splash struct{}

func showSplash(text string) *splash { return &splash{} }
func (s *splash) close()             {}
