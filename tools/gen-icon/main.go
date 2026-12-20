package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/cresius34/aidros/internal/aidros"
)

func main() {
	out := "icon.ico"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	write(out, aidros.BrandICO(16, 20, 24, 32, 40, 48, 64, 96, 128, 256))

	write(strings.TrimSuffix(out, ".ico")+".png", aidros.BrandIconPNG(1024))
}

func write(path string, data []byte) {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen-icon:", err)
		os.Exit(1)
	}
	fmt.Println("OK ->", path)
}
