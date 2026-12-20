//go:build !windows

package aidros

import (
	"fmt"
	"os"
)

func notifyUser(title, text string) {
	fmt.Fprintf(os.Stderr, "%s : %s\n", title, text)
}
