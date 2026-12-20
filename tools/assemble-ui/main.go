package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/cresius34/aidros/internal/aidros"
)

func main() {
	uiDir := "internal/aidros/ui"
	if len(os.Args) > 1 {
		uiDir = os.Args[1]
	}
	if err := run(uiDir); err != nil {
		fmt.Fprintln(os.Stderr, "assemble-ui:", err)
		os.Exit(1)
	}
}

func run(uiDir string) error {
	srcDir := filepath.Join(uiDir, "src")
	tmpl, err := os.ReadFile(filepath.Join(srcDir, "index.tmpl.html"))
	if err != nil {
		return err
	}
	css, err := os.ReadFile(filepath.Join(srcDir, "styles.css"))
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(srcDir, "js"))
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".js") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var js []byte
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(srcDir, "js", n))
		if err != nil {
			return err
		}
		js = append(js, b...)
	}

	jsOut, err := stripJSComments(string(js))
	if err != nil {
		return fmt.Errorf("retrait des commentaires JS : %w", err)
	}
	if err := verifySameJS(string(js), jsOut); err != nil {
		return err
	}
	cssOut, err := stripCSSComments(string(css))
	if err != nil {
		return err
	}
	html := stripHTMLComments(string(tmpl))
	for marker, content := range map[string]string{"@@CSS@@": cssOut, "@@JS@@": jsOut} {
		re := regexp.MustCompile(regexp.QuoteMeta(marker) + "\r?\n")
		if !re.MatchString(html) {
			return fmt.Errorf("marqueur %s introuvable dans index.tmpl.html", marker)
		}
		html = re.ReplaceAllStringFunc(html, func(string) string { return content })
	}

	marque := aidros.BrandMarqueSVG()
	marqueNu := aidros.BrandMarqueSVGInline()
	marquePNG180 := base64.StdEncoding.EncodeToString(aidros.BrandIconPNG(180))
	for _, m := range []struct{ marqueur, valeur string }{
		{"@@MARQUE@@", marque},
		{"@@MARQUE_INLINE@@", marqueNu},
		{"@@MARQUE_PNG_180@@", marquePNG180},
	} {
		if !strings.Contains(html, m.marqueur) {
			return fmt.Errorf("marqueur %s introuvable dans index.tmpl.html : la marque ne serait plus dessinée là où l'interface l'attend", m.marqueur)
		}
		html = strings.ReplaceAll(html, m.marqueur, m.valeur)
	}

	// go:embed les embarque (web_server.go:22). Leurs commentaires sont GARDÉS :
	for _, nom := range []string{"manifest.webmanifest", "sw.js"} {
		brut, err := os.ReadFile(filepath.Join(srcDir, nom))
		if err != nil {
			return err
		}
		if n := strings.Count(string(brut), "@@MARQUE@@"); n == 0 {
			return fmt.Errorf("%s : aucun @@MARQUE@@ — la marque a disparu de cette source, et l'écrire sans elle produirait un fichier qui la nomme sans la dessiner", nom)
		}
		if err := os.WriteFile(filepath.Join(uiDir, nom),
			[]byte(strings.ReplaceAll(string(brut), "@@MARQUE@@", marque)), 0o644); err != nil {
			return err
		}
	}

	dst := filepath.Join(uiDir, "index.html")
	if err := os.WriteFile(dst, []byte(html), 0o644); err != nil {
		return err
	}
	fmt.Printf("OK -> %s (%d octets)\n", dst, len(html))
	return nil
}
