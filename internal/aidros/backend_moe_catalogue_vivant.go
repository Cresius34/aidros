package aidros

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const strataCatalogueTTL = 90 * time.Second

const strataCatalogueTimeout = 20 * time.Second

type strataCatalogue struct {
	Source      string `json:"source"`
	Summary     string `json:"summary"`
	Contexts    []int  `json:"contexts"`
	ContextNote string `json:"context_note"`
	ThisPC      struct {
		RAMGB      float64 `json:"ram_gb"`
		EngineVend string  `json:"engine_vendor"`
		GPUs       []struct {
			Index  int     `json:"index"`
			Name   string  `json:"name"`
			VRAMGB float64 `json:"vram_gb"`
			Usable bool    `json:"usable"`
			Vendor string  `json:"vendor"`
		} `json:"gpus"`
	} `json:"this_pc"`
	Families []struct {
		Family       string           `json:"family"`
		Title        string           `json:"title"`
		About        string           `json:"about"`
		Experimental bool             `json:"experimental"`
		Images       bool             `json:"images"`
		Sizes        []strataSizeInfo `json:"sizes"`
	} `json:"families"`
	Recommendation *struct {
		Family       string   `json:"family"`
		Model        string   `json:"model"`
		Title        string   `json:"title"`
		Context      int      `json:"context"`
		Backend      string   `json:"backend"`
		DownloadGB   float64  `json:"download_gb"`
		Why          string   `json:"why"`
		Notes        []string `json:"notes"`
		SetupCommand string   `json:"setup_command"`
	} `json:"recommendation"`
}

var (
	strataCatMu    sync.Mutex
	strataCatAt    time.Time
	strataCatKey   string
	strataCatValue *strataCatalogue
	strataCatErr   error
)

func strataCatalogueGet() (*strataCatalogue, error) {
	return strataCatalogueDepuis(strataSourceDir(moeStrataEnvironment("").Backend, "13"))
}

func strataCatalogueDepuis(src string) (*strataCatalogue, error) {
	strataCatMu.Lock()
	defer strataCatMu.Unlock()
	if strataCatValue != nil && time.Since(strataCatAt) < strataCatalogueTTL && strataCatKey == src {
		return strataCatValue, strataCatErr
	}
	if strataCatValue != nil && strataCatKey != src {
		strataCatValue, strataCatErr = nil, nil
	}
	cat, err := strataAskModels(src)
	strataCatAt, strataCatKey, strataCatValue, strataCatErr = time.Now(), src, cat, err
	return cat, err
}

func strataCatalogueDuMoteur(mill, backend string) (*strataCatalogue, error) {
	return strataCatalogueDuMoteurDans(mill, backend, "")
}

func strataCatalogueDuMoteurDans(moteur, backend, dossier string) (*strataCatalogue, error) {
	moteur = strings.TrimSpace(moteur)
	if dossier != "" || (moteur != "" && moteur != moteurDuPoste()) {
		if pose, ok := moteurStrataTrouve(moteur, backend, dossier); ok {
			return strataCatalogueDepuis(filepath.Join(moeHome(), pose.Dossier))
		}
		if avis := avisMoteurNonResolu(moteur, backend, dossier, moteursStrataPoses()); avis != "" {
			return nil, errors.New(avis)
		}
	}
	return strataCatalogueGet()
}

func strataAskModels(src string) (*strataCatalogue, error) {
	py := filepath.Join(src, "python", "python.exe")
	mcp := filepath.Join(src, "tools", "strata_mcp.py")
	if !strataFileExists(py) || !strataFileExists(mcp) {
		return nil, fmt.Errorf("le serveur de catalogue du moteur est absent (%s)", mcp)
	}
	ctx, cancel := context.WithTimeout(context.Background(), strataCatalogueTimeout)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, py, mcp))
	cmd.Dir = src
	cmd.Env = upsertEnv(os.Environ(), "STRATA_NO_ACQUIRE=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	send := func(obj map[string]any) error {
		b, err := json.Marshal(obj)
		if err != nil {
			return err
		}
		_, err = stdin.Write(append(b, '\n'))
		return err
	}
	if err = send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
			"clientInfo": map[string]any{"name": "aidros", "version": "1"}}}); err != nil {
		cmd.Wait()
		return nil, err
	}
	if err = send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}}); err != nil {
		cmd.Wait()
		return nil, err
	}
	if err = send(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "strata_models", "arguments": map[string]any{}}}); err != nil {
		cmd.Wait()
		return nil, err
	}

	var out *strataCatalogue
	var rpcErr string
	var brutReçu string
	var decodage string
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var msg struct {
			ID     int `json:"id"`
			Result struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &msg) != nil {
			continue
		}
		if msg.Error.Message != "" {
			rpcErr = msg.Error.Message
			continue
		}
		if msg.ID != 3 {
			continue
		}
		for _, c := range msg.Result.Content {
			if c.Type != "text" || c.Text == "" {
				continue
			}
			brutReçu = c.Text
			var cat strataCatalogue
			if err := json.Unmarshal([]byte(c.Text), &cat); err != nil {
				decodage = err.Error()
				continue
			}
			if len(cat.Families) > 0 {
				out = &cat
			}
		}
		if out != nil || decodage != "" {
			break
		}
	}
	stdin.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		<-done
	}
	if out == nil {
		if decodage != "" {
			return nil, fmt.Errorf("catalogue du moteur : reponse recue mais indigeste (%s ; %d octets recus)", decodage, len(brutReçu))
		}
		if rpcErr != "" {
			return nil, errors.New(rpcErr)
		}
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("le catalogue du moteur n'a pas repondu en %s", strataCatalogueTimeout)
		}
		if e := strings.TrimSpace(stderr.String()); e != "" {
			return nil, fmt.Errorf("catalogue du moteur : %s", strataLastLine(e))
		}
		return nil, errors.New("le catalogue du moteur n'a rien rendu")
	}
	return out, nil
}

func strataFileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func strataLastLine(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

func strataFamilyBlocked(fam string, backend string) string {
	switch fam {
	case "nvfp4":
		if backend != "cuda" {
			return "reserve aux cartes NVIDIA : le moteur HIP n'a pas de noyaux NVFP4"
		}
	case "gyro":
		return ""
	}
	return ""
}

func strataQuantsFor(cat *strataCatalogue, fam, backend string) ([]moeQuant, string) {
	if cat == nil {
		return nil, "catalogue du moteur indisponible"
	}
	if why := strataFamilyBlocked(fam, backend); why != "" {
		return nil, why
	}
	for _, f := range cat.Families {
		if f.Family != fam {
			continue
		}
		if f.Experimental {
			return nil, "famille signalee experimentale par le moteur"
		}
		var qs []moeQuant
		for _, s := range f.Sizes {
			if s.Experimental || s.Model == "" {
				continue
			}
			qs = append(qs, moeQuant{
				ID:         s.Model,
				About:      s.About,
				DownloadGB: s.DownloadGB,
				ArenaGB:    s.ExpertsGB,
			})
		}
		return qs, ""
	}
	return nil, "le moteur ne connait pas cette famille"
}

func strataEngineMin(s string) string { return strings.TrimSpace(s) }

//lint:ignore U1000 remplacé par strataSize, qui rend déjà OnThisPC et Installed pour la même famille/taille (mesuré : 7 appelants vivants, dont backend_moe_strata.go:640 et :931). strataVerdict n'est qu'un déballage de ces deux champs ; le garder coûte un avertissement, l'appeler ne dirait rien de plus.
func strataVerdict(cat *strataCatalogue, fam, quant string) (why string, installed bool) {
	if cat == nil {
		return "", false
	}
	for _, f := range cat.Families {
		if f.Family != fam {
			continue
		}
		for _, s := range f.Sizes {
			if s.Model != quant {
				continue
			}
			return s.OnThisPC, s.Installed
		}
	}
	return "", false
}

func strataRecoDeLaFamille(cat *strataCatalogue, fam string, e moeEnv) string {
	if cat != nil {
		for i := range cat.Families {
			if cat.Families[i].Family != fam {
				continue
			}
			for j := range cat.Families[i].Sizes {
				s := &cat.Families[i].Sizes[j]
				if s.Recommande && !s.Experimental && strataVerdictDe(s.OnThisPC) {
					return s.Model
				}
			}
		}
		if r := cat.Recommendation; r != nil && r.Family == fam && r.Model != "" {
			return r.Model
		}
	}
	return moeRecommend(fam, e)
}

func strataVerdictDe(verdict string) bool {
	switch strings.ToLower(strings.TrimSpace(verdict)) {
	case "does not fit", "":
		return false
	}
	return true
}

func strataSize(cat *strataCatalogue, fam, quant string) *strataSizeInfo {
	if cat == nil {
		return nil
	}
	for i := range cat.Families {
		if cat.Families[i].Family != fam {
			continue
		}
		for j := range cat.Families[i].Sizes {
			if cat.Families[i].Sizes[j].Model == quant {
				s := cat.Families[i].Sizes[j]
				return &s
			}
		}
	}
	return nil
}

type strataSizeInfo struct {
	Model        string  `json:"model"`
	About        string  `json:"about"`
	DownloadGB   float64 `json:"download_gb"`
	ExpertsGB    float64 `json:"experts_gb"`
	RamNeededGB  float64 `json:"ram_needed_gb"`
	MemoryGB     float64 `json:"memory_gb"`
	DiskGB       float64 `json:"disk_gb"`
	MemTotal     bool    `json:"mem_total"`
	MultiFile    bool    `json:"multi_file"`
	Experimental bool    `json:"experimental"`
	Images       bool    `json:"images"`
	ImagesReader string  `json:"images_reader"`
	EngineMin    string  `json:"engine_min"`
	OnThisPC     string  `json:"on_this_pc"`
	Installed    bool    `json:"installed"`
	ID           string  `json:"id"`
	Recommande   bool    `json:"-"`
}

func strataTailleRecommande(brut map[string]json.RawMessage) bool {
	for _, val := range brut {
		var objet map[string]any
		if json.Unmarshal(val, &objet) != nil {
			continue
		}
		if reco, present := objet["recommended"]; present {
			if valeur, estBooleen := reco.(bool); estBooleen && valeur {
				return true
			}
		}
	}
	return false
}

func (s *strataSizeInfo) UnmarshalJSON(data []byte) error {
	type taille strataSizeInfo
	if err := json.Unmarshal(data, (*taille)(s)); err != nil {
		return err
	}
	var brut map[string]json.RawMessage
	if err := json.Unmarshal(data, &brut); err != nil {
		return nil
	}
	s.Recommande = strataTailleRecommande(brut)
	return nil
}

func strataQuant(s *strataSizeInfo) moeQuant {
	if s == nil {
		return moeQuant{}
	}
	return moeQuant{ID: s.Model, About: s.About, DownloadGB: s.DownloadGB, ArenaGB: s.ExpertsGB}
}

func strataHaveGB(cat *strataCatalogue, fam, quant string) float64 {
	tag := strataTag(fam, quant)
	if tag == "" {
		return 0
	}
	out := moeDirGB(filepath.Join(moeDataDir(), "models", tag)) +
		moeDirGB(filepath.Join(moeDataDir(), "packs", strings.ToLower(tag)))
	if s := strataSize(cat, fam, quant); s != nil && s.Installed {
		out += moeDirGB(filepath.Join(moeDataDir(), "mtp"))
	}
	return out
}

func strataTag(fam, quant string) string {
	switch fam {
	case "swift":
		return "swift-" + quant
	case "qwen":
		return quant
	default:
		return fam + "-" + quant
	}
}

func strataFamilies(cat *strataCatalogue, backend string) []moeFamily {
	if cat == nil {
		return nil
	}
	var out []moeFamily
	for _, f := range cat.Families {
		qs, _ := strataQuantsFor(cat, f.Family, backend)
		ids := make([]string, 0, len(qs))
		for _, q := range qs {
			ids = append(ids, q.ID)
		}
		out = append(out, moeFamily{ID: f.Family, Label: f.Title, About: f.About, Quants: ids})
	}
	return out
}
