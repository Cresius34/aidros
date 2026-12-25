package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type moteurStrataPose struct {
	Mill    string   `json:"mill"`
	Dossier string   `json:"dossier,omitempty"`
	Control string   `json:"control,omitempty"`
	Backend string   `json:"backend,omitempty"`
	Configs []string `json:"configs,omitempty"`
	Forme   string   `json:"forme,omitempty"`
	Piece   string   `json:"piece,omitempty"`
	Arches  []string `json:"archs,omitempty"`
	ROCm    string   `json:"rocm,omitempty"`
	Complet bool     `json:"complet"`
	Defaut  bool     `json:"defaut"`
}

var reArchPointVirgule = regexp.MustCompile(`[;\s]+`)

func archesDuMoteur(meta map[string]any) []string {
	switch v := meta["archs"].(type) {
	case string:
		var out []string
		for _, a := range reArchPointVirgule.Split(v, -1) {
			if a = strings.TrimSpace(a); a != "" {
				out = append(out, a)
			}
		}
		return out
	case []any:
		var out []string
		for _, a := range v {
			if s := strings.TrimSpace(fmt.Sprint(a)); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

var reMoteurStrataEcarte = regexp.MustCompile(`(?i)^strata-(device|vision)(-hip)?\.exe$`)

func pieceDuMoteur(dossier string) string {
	exes, err := filepath.Glob(filepath.Join(dossier, "engine", "*.exe"))
	if err != nil || len(exes) == 0 {
		return ""
	}
	var nom string
	var poids int64 = -1
	for _, e := range exes {
		if reMoteurStrataEcarte.MatchString(filepath.Base(e)) {
			continue
		}
		st, err := os.Stat(e)
		if err != nil {
			continue
		}
		if st.Size() > poids {
			poids, nom = st.Size(), filepath.Base(e)
		}
	}
	return nom
}

func lireVersionControl(dossier string) string {
	brut, err := os.ReadFile(filepath.Join(dossier, "VERSION"))
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(brut))
	if len(v) > 32 {
		return ""
	}
	return v
}

func configsDuMoteur(dossier string) []string {
	fichiers, err := filepath.Glob(filepath.Join(dossier, "*.json"))
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range fichiers {
		n := filepath.Base(f)
		if strings.EqualFold(n, "BUNDLE.json") {
			continue
		}
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func lireMoteurStrata(dossier string) (moteurStrataPose, bool) {
	meta, err := strataReadConfig(filepath.Join(dossier, "engine", "BUILD.json"))
	if err != nil {
		return moteurStrataPose{}, false
	}
	m := moteurStrataPose{
		Mill:    strings.TrimSpace(fmt.Sprint(meta["version"])),
		Dossier: filepath.Base(dossier),
		Control: lireVersionControl(dossier),
		Configs: configsDuMoteur(dossier),
	}
	if m.Mill == "" || m.Mill == "<nil>" {
		return moteurStrataPose{}, false
	}
	if b := strings.TrimSpace(fmt.Sprint(meta["backend"])); b != "" && b != "<nil>" {
		m.Backend = b
	}
	if f := strings.TrimSpace(fmt.Sprint(meta["shape"])); f != "" && f != "<nil>" {
		m.Forme = f
	}
	if r := strings.TrimSpace(fmt.Sprint(meta["rocm"])); r != "" && r != "<nil>" {
		m.ROCm = r
	}
	m.Arches = archesDuMoteur(meta)
	m.Piece = pieceDuMoteur(dossier)
	m.Defaut = m.Mill == moteurRepliMuet()
	py := filepath.Join(dossier, "python", "python.exe")
	srv := filepath.Join(dossier, "serve", "server.py")
	m.Complet = m.Piece != "" && isFile(py) && isFile(srv) &&
		isFile(filepath.Join(dossier, "engine", m.Piece))
	return m, true
}

func moteurDemandeDejaPose(moteur, dossier string) (moteurStrataPose, bool) {
	m := strings.TrimSpace(moteur)
	d := strings.TrimSpace(dossier)
	if d != "" {
		for _, p := range moteursStrataPoses() {
			if strings.EqualFold(p.Dossier, d) {
				return p, p.Complet
			}
		}
		return moteurStrataPose{}, false
	}
	if m == "" {
		return moteurStrataPose{}, false
	}
	for _, p := range moteursStrataPoses() {
		if p.Mill == m && p.Complet {
			return p, true
		}
	}
	return moteurStrataPose{}, false
}

func moteursStrataPoses() []moteurStrataPose {
	entrees, err := os.ReadDir(moeHome())
	if err != nil {
		return nil
	}
	var out []moteurStrataPose
	for _, e := range entrees {
		if !e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasPrefix(n, "strata-") {
			continue
		}
		if m, ok := lireMoteurStrata(filepath.Join(moeHome(), n)); ok {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := cmpVersion(out[i].Mill, out[j].Mill); c != 0 {
			return c > 0
		}
		return out[i].Mill < out[j].Mill
	})
	return out
}

func moteurStrataTrouve(mill, backend, dossier string) (moteurStrataPose, bool) {
	mill = strings.TrimSpace(mill)
	dossier = strings.TrimSpace(dossier)
	if dossier != "" {
		for _, m := range moteursStrataPoses() {
			if strings.EqualFold(m.Dossier, dossier) {
				return m, m.Complet
			}
		}
		return moteurStrataPose{}, false
	}
	if mill == "" {
		return moteurStrataPose{}, false
	}
	var candidates []moteurStrataPose
	for _, m := range moteursStrataPoses() {
		if strings.EqualFold(m.Dossier, mill) || m.Mill == mill {
			candidates = append(candidates, m)
		}
	}
	if len(candidates) == 0 {
		return moteurStrataPose{}, false
	}
	if backend != "" {
		var tries []moteurStrataPose
		for _, m := range candidates {
			if strings.EqualFold(m.Backend, backend) {
				tries = append(tries, m)
			}
		}
		if len(tries) > 0 {
			candidates = tries
		}
	}
	if len(candidates) > 1 {
		var tries []moteurStrataPose
		for _, m := range candidates {
			if m.Complet {
				tries = append(tries, m)
			}
		}
		if len(tries) > 0 {
			candidates = tries
		}
	}
	if len(candidates) > 1 {
		var tries []moteurStrataPose
		for _, m := range candidates {
			if m.Forme == "" {
				tries = append(tries, m)
			}
		}
		if len(tries) == 1 {
			candidates = tries
		}
	}
	if len(candidates) > 1 {
		return moteurStrataPose{}, false
	}
	return candidates[0], candidates[0].Complet
}

func avisMoteurNonResolu(moteur, backend, dossier string, poses []moteurStrataPose) string {
	moteur = strings.TrimSpace(moteur)
	dossier = strings.TrimSpace(dossier)
	if dossier != "" {
		for _, m := range poses {
			if !strings.EqualFold(m.Dossier, dossier) {
				continue
			}
			if !m.Complet {
				return "le moteur pose " + m.Dossier + " n'est pas complet : son executable est absent"
			}
			return ""
		}
		return "le dossier " + dossier + " ne designe aucun moteur pose"
	}
	if moteur == "" {
		return ""
	}
	var candidats []moteurStrataPose
	for _, m := range poses {
		if strings.EqualFold(m.Dossier, moteur) || m.Mill == moteur {
			candidats = append(candidats, m)
		}
	}
	if backend != "" {
		var tries []moteurStrataPose
		for _, m := range candidats {
			if strings.EqualFold(m.Backend, backend) {
				tries = append(tries, m)
			}
		}
		if len(tries) > 0 {
			candidats = tries
		}
	}
	if len(candidats) == 0 {
		return ""
	}
	if len(candidats) > 1 {
		var noms []string
		for _, m := range candidats {
			noms = append(noms, m.Dossier)
		}
		return "deux moteurs poses portent " + moteur + " (" + strings.Join(noms, ", ") + ") : le choisir dans la liste"
	}
	if !candidats[0].Complet {
		return "le moteur pose " + candidats[0].Dossier + " n'est pas complet : son executable est absent"
	}
	return ""
}
