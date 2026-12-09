package cluster

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestAucunPaquetInterneNImporteLeSol : la frontiere n'existe que si elle mord.
// Le paquet cluster est le vocabulaire shared ; il ne connait ni l'interface, ni
// les moteurs, ni le sol. Ce fichier relit ses propres fichiers avec l'analyseur
// Go — pas une liste a la main, qui oublierait le fichier de demain.
func TestAucunPaquetInterneNImporteLeSol(t *testing.T) {
	entrees, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("le paquet ne peut pas relire son propre dossier : %v", err)
	}
	fset := token.NewFileSet()
	lus := 0
	for _, e := range entrees {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s : %v", n, err)
		}
		lus++
		for _, im := range f.Imports {
			ch := strings.Trim(im.Path.Value, `"`)
			if strings.Contains(ch, "/internal/aidros") {
				t.Errorf("%s importe le sol (%s) : cluster doit rester importe par tous, et n'importer personne", n, ch)
			}
			if strings.HasPrefix(ch, "github.com/cresius34/aidros/internal/") && ch != "github.com/cresius34/aidros/internal/cluster" {
				t.Errorf("%s importe un autre paquet interne (%s) : seul le sol a le droit de voir plusieurs paquets", n, ch)
			}
		}
	}
	if lus < 2 {
		t.Errorf("seulement %d fichier(s) .go relus : le filet ne surveille presque rien", lus)
	}
}

// TestLePlafondDeReservationSuitCeluiDuMoteur : le plafond a ete double pour que
// cluster n'appelle pas le sol. Un double qui diverge est un silo qui ment. Le
// filet relit la valeur DANS backend_moe.go (le sol) au lieu d'en recopier une
// troisieme : changer l'un des deux sans l'autre rougit.
func TestLePlafondDeReservationSuitCeluiDuMoteur(t *testing.T) {
	chemin := "../aidros/backend_moe.go"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, chemin, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("le sol n'a pas pu etre relu (%s) : %v", chemin, err)
	}
	declare := -1
	trouve := false
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, s := range gd.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, nom := range vs.Names {
				if nom.Name != "moeMaxReserveMiB" || i >= len(vs.Values) {
					continue
				}
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok {
					n, err := strconv.Atoi(lit.Value)
					if err != nil {
						t.Fatalf("%s : %v", lit.Value, err)
					}
					declare, trouve = n, true
				}
			}
		}
	}
	if !trouve {
		t.Fatalf("moeMaxReserveMiB est introuvable dans %s : le sol a change de nom, le filet ne surveille plus rien", chemin)
	}
	if PlafondReservationMiB != declare {
		t.Errorf("PlafondReservationMiB = %d, le sol declare moeMaxReserveMiB = %d : les deux doivent bouger ensemble", PlafondReservationMiB, declare)
	}
}
