package aidros

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	aidrosEmbedModelFile = "embeddinggemma-2-Q8_0.gguf"
	aidrosEmbedModelURL  = "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/resolve/" +
		"bfcd298762cc34d0357ece5ebdd31791a3a374d8/" + aidrosEmbedModelFile
	aidrosEmbedModelSize = 309855456
	aidrosEmbedModelSHA  = "2188ac1deca4b77dffefd603c2776a9d76d9d74ec01841392982ebb840b09135"
	aidrosEmbedTag       = "egemma2-q8-v1"
	jeanEmbedDims        = 768
	aidrosEmbedDocChars  = 1200
	aidrosEmbedBatch     = 8
	aidrosEmbedStartMB   = 1500
	aidrosEmbedStopMB    = 700
	jeanEmbedIdle        = time.Duration(0)
	aidrosEmbedPrefix    = "embed-"
)

func jeanEmbedModelPath() string {
	if p := strings.TrimSpace(readEmbeddingConfig().Model); filepath.Base(p) == aidrosEmbedModelFile {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Size() == aidrosEmbedModelSize {
			return p
		}
	}
	return filepath.Join(modelsDir(), aidrosEmbedModelFile)
}

const (
	aidrosEmbedKey    = "aidros_embed"
	jeanEmbedKeyAvant = "jean_embed"
)

func aidrosEmbedEnabled() bool { return getStrLa(bkState, aidrosEmbedKey, jeanEmbedKeyAvant) != "0" }

func setAidrosEmbedEnabled(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	if err := putStrLa(bkState, aidrosEmbedKey, jeanEmbedKeyAvant, v); err != nil {
		return err
	}
	if on {
		aidrosEmbedKick()
	} else {
		aidrosEmbedEngine.stop("désactivé")
	}
	return nil
}

func aidrosEmbedDocText(e aidrosEntry) string {
	return "title: none | text: " + clipRunes(e.Text, aidrosEmbedDocChars)
}
func aidrosEmbedQueryText(q string) string { return "task: search result | query: " + q }

type aidrosEmbedProc struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	port    int
	lastUse time.Time
	err     string
	until   time.Time
}

var aidrosEmbedEngine aidrosEmbedProc

var aidrosEmbedTestPort int

func jeanEmbedBin() string {
	exe := "llama-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if b := strings.TrimSpace(readEmbeddingConfig().Bin); isFile(b) && strings.EqualFold(filepath.Base(b), exe) {
		return b
	}
	if b := strings.TrimSpace(ReadConfig()["BIN"]); b != "" && strings.Contains(filepath.Base(b), "llama-server") && isFile(b) {
		return b
	}
	return ""
}

func availRAMMB() int {
	used, total := ramUsageMB()
	if total == 0 {
		return -1
	}
	return total - used
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (p *aidrosEmbedProc) running() (int, bool) {
	if aidrosEmbedTestPort > 0 {
		return aidrosEmbedTestPort, true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil && p.cmd.ProcessState == nil {
		p.lastUse = time.Now()
		return p.port, true
	}
	return 0, false
}

func (p *aidrosEmbedProc) ensure() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastUse = time.Now()
	if p.cmd != nil && p.cmd.ProcessState == nil {
		return p.port, nil
	}
	if time.Now().Before(p.until) {
		return 0, fmt.Errorf("%s", p.err)
	}
	fail := func(msg string, wait time.Duration) (int, error) {
		p.err, p.until = msg, time.Now().Add(wait)
		return 0, fmt.Errorf("%s", msg)
	}
	if !isFile(jeanEmbedModelPath()) {
		return fail("modèle d'embeddings absent", time.Minute)
	}
	bin := jeanEmbedBin()
	if bin == "" {
		return fail("llama.cpp introuvable pour le modèle d'embeddings", 5*time.Minute)
	}
	if a := availRAMMB(); a >= 0 && a < aidrosEmbedStartMB {
		return fail(fmt.Sprintf("RAM insuffisante (%d Mo libres, %d requis)", a, aidrosEmbedStartMB), 2*time.Minute)
	}
	port, err := freePort()
	if err != nil {
		return fail(err.Error(), time.Minute)
	}
	threads := max(1, min(4, runtime.NumCPU()/4))
	cmd := exec.Command(bin, "-m", jeanEmbedModelPath(), "--embedding", "--pooling", "mean", "-ngl", "0",
		"-c", "2048", "-b", "2048", "-ub", "2048", "-np", "1", "-t", strconv.Itoa(threads),
		"--host", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = filepath.Dir(bin)
	cmd.Env = append(os.Environ(), "CUDA_VISIBLE_DEVICES=", "HIP_VISIBLE_DEVICES=-1", "ROCR_VISIBLE_DEVICES=-1", "GGML_VK_VISIBLE_DEVICES=")
	aidrosEmbedSysProc(cmd)
	hideCmd(cmd)
	if err := cmd.Start(); err != nil {
		return fail("lancement : "+err.Error(), 5*time.Minute)
	}
	go func() { _ = cmd.Wait() }()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		if cmd.ProcessState != nil {
			return fail("le moteur d'embeddings s'est arrêté au démarrage", 5*time.Minute)
		}
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
		if err == nil {
			ok := resp.StatusCode == 200
			resp.Body.Close()
			if ok {
				p.cmd, p.port, p.err = cmd, port, ""
				fmt.Fprintf(os.Stderr, "[aidros] moteur d'embeddings prêt (processeur, port %d)\n", port)
				go p.watch(cmd)
				return port, nil
			}
		}
	}
	_ = cmd.Process.Kill()
	return fail("le moteur d'embeddings ne répond pas", 5*time.Minute)
}

func (p *aidrosEmbedProc) watch(cmd *exec.Cmd) {
	for {
		time.Sleep(2 * time.Second)
		p.mu.Lock()
		if p.cmd != cmd || cmd.ProcessState != nil {
			p.mu.Unlock()
			return
		}
		idle := jeanEmbedIdle > 0 && time.Since(p.lastUse) > jeanEmbedIdle
		p.mu.Unlock()
		if a := availRAMMB(); a >= 0 && a < aidrosEmbedStopMB {
			p.stopFor(fmt.Sprintf("arrêté : RAM trop basse (%d Mo)", a), 10*time.Minute)
			return
		}
		if idle {
			p.stop("inutilisé")
			return
		}
	}
}

func (p *aidrosEmbedProc) stop(why string) { p.stopFor(why, 0) }

func (p *aidrosEmbedProc) stopFor(why string, wait time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil && p.cmd.ProcessState == nil {
		_ = p.cmd.Process.Kill()
		fmt.Fprintf(os.Stderr, "[aidros] moteur d'embeddings %s\n", why)
	}
	p.cmd = nil
	if wait > 0 {
		p.err, p.until = why, time.Now().Add(wait)
	}
}

func aidrosEmbed(ctx context.Context, texts []string) ([][]float32, error) {
	port, ok := aidrosEmbedEngine.running()
	if !ok {
		type res struct {
			port int
			err  error
		}
		ch := make(chan res, 1)
		go func() { p, err := aidrosEmbedEngine.ensure(); ch <- res{p, err} }()
		select {
		case r := <-ch:
			if r.err != nil {
				return nil, r.err
			}
			port = r.port
		case <-ctx.Done():
			return nil, fmt.Errorf("moteur d'embeddings en cours de démarrage")
		}
	}
	body, _ := json.Marshal(map[string]any{"model": "embed", "input": texts})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/embeddings", port), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("embeddings : HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(texts) {
		return nil, fmt.Errorf("embeddings : %d vecteurs pour %d textes", len(out.Data), len(texts))
	}
	vs := make([][]float32, len(out.Data))
	for i, d := range out.Data {
		if len(d.Embedding) != jeanEmbedDims {
			return nil, fmt.Errorf("embeddings : %d dimensions pour le souvenir %d (768 attendues avec EMBD)", len(d.Embedding), i+1)
		}
		for _, x := range d.Embedding {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, fmt.Errorf("embeddings : vecteur non fini pour le souvenir %d", i+1)
			}
		}
		vs[i] = normVec(d.Embedding)
	}
	return vs, nil
}

func normVec(v []float64) []float32 {
	s := 0.0
	for _, x := range v {
		s += x * x
	}
	s = math.Sqrt(s)
	out := make([]float32, len(v))
	if s == 0 {
		return out
	}
	for i, x := range v {
		out[i] = float32(x / s)
	}
	return out
}

func dotVec(a, b []float32) float32 {
	var s float32
	for i := range a {
		if i >= len(b) {
			break
		}
		s += a[i] * b[i]
	}
	return s
}

func aidrosEmbedFile(journal string) string {
	return aidrosEmbedPrefix + strings.TrimSuffix(strings.TrimPrefix(journal, "journal-"), ".md") + ".txt"
}

func quantVec(v []float32) string {
	var m float32
	for _, x := range v {
		if a := float32(math.Abs(float64(x))); a > m {
			m = a
		}
	}
	buf := make([]byte, 4+len(v))
	scale := m / 127
	binary.LittleEndian.PutUint32(buf, math.Float32bits(scale))
	for i, x := range v {
		q := 0.0
		if scale > 0 {
			q = math.Round(float64(x / scale))
		}
		buf[4+i] = byte(int8(max(-127, min(127, q))))
	}
	return base64.RawStdEncoding.EncodeToString(buf)
}

func dequantVec(s string) []float32 {
	buf, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil || len(buf) < 5 {
		return nil
	}
	scale := math.Float32frombits(binary.LittleEndian.Uint32(buf))
	v := make([]float64, len(buf)-4)
	for i, b := range buf[4:] {
		v[i] = float64(int8(b)) * float64(scale)
	}
	return normVec(v)
}

func parseEmbedIndex(s string) map[string][]float32 {
	out := map[string][]float32{}
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "jean-embed "+aidrosEmbedTag {
		return out
	}
	for _, l := range lines[1:] {
		if id, b64, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
			if v := dequantVec(b64); v != nil {
				out[id] = v
			}
		}
	}
	return out
}

func formatEmbedIndex(m map[string][]float32) string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	b.WriteString("jean-embed " + aidrosEmbedTag + "\n")
	for _, id := range ids {
		b.WriteString(id + " " + quantVec(m[id]) + "\n")
	}
	return b.String()
}

var aidrosEmbedCache struct {
	sync.Mutex
	files map[string]map[string][]float32
}

func aidrosEmbedLoad(file string) map[string][]float32 {
	aidrosEmbedCache.Lock()
	defer aidrosEmbedCache.Unlock()
	if aidrosEmbedCache.files == nil {
		aidrosEmbedCache.files = map[string]map[string][]float32{}
	}
	if m, ok := aidrosEmbedCache.files[file]; ok {
		return m
	}
	s, err := aidrosRead(file)
	if err != nil {
		return nil
	}
	m := parseEmbedIndex(s)
	aidrosEmbedCache.files[file] = m
	return m
}

func jeanJournalMonths() []string {
	ents, _ := os.ReadDir(aidrosDir())
	var out []string
	for _, e := range ents {
		if n := e.Name(); !e.IsDir() && strings.HasPrefix(n, "journal-") && strings.HasSuffix(n, ".md") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func aidrosEmbedIndexOnce(ctx context.Context, budget int) (int, error) {
	done := 0
	months := jeanJournalMonths()
	for k := len(months) - 1; k >= 0 && done < budget; k-- {
		jm := months[k]
		aidrosMu.Lock()
		s, err := aidrosRead(jm)
		aidrosMu.Unlock()
		if err != nil {
			continue
		}
		file := aidrosEmbedFile(jm)
		idx := aidrosEmbedLoad(file)
		if idx == nil {
			continue
		}
		var todo []aidrosEntry
		for _, e := range parseAidrosJournal(s) {
			if _, ok := idx[e.ID]; !ok && strings.TrimSpace(e.Text) != "" {
				todo = append(todo, e)
			}
		}
		changed := false
		for len(todo) > 0 && done < budget {
			if aidrosEmbedBusy() {
				break
			}
			n := min(aidrosEmbedBatch, len(todo), budget-done)
			texts := make([]string, n)
			for i := range texts {
				texts[i] = aidrosEmbedDocText(todo[i])
			}
			vs, err := aidrosEmbed(ctx, texts)
			if err != nil {
				if changed {
					aidrosEmbedSave(file, idx)
				}
				return done, err
			}
			aidrosEmbedCache.Lock()
			for i := range vs {
				idx[todo[i].ID] = vs[i]
			}
			aidrosEmbedCache.Unlock()
			todo, done, changed = todo[n:], done+n, true
		}
		if changed {
			aidrosEmbedSave(file, idx)
		}
	}
	return done, nil
}

func aidrosEmbedSave(file string, idx map[string][]float32) {
	aidrosEmbedCache.Lock()
	s := formatEmbedIndex(idx)
	aidrosEmbedCache.Unlock()
	aidrosMu.Lock()
	err := aidrosWrite(file, s)
	aidrosMu.Unlock()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[aidros] index des embeddings non écrit : %v\n", err)
	}
}

func aidrosEmbedBusy() bool {
	c := conv
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Generating
}

var aidrosEmbedKickCh = make(chan struct{}, 1)
var aidrosEmbedLoopOnce sync.Once

func aidrosEmbedKick() {
	if !aidrosEmbedEnabled() {
		return
	}
	if !isFile(jeanEmbedModelPath()) {
		aidrosEmbedDL.Lock()
		retry := aidrosEmbedDL.err == "" || time.Since(aidrosEmbedDL.tried) > time.Hour
		aidrosEmbedDL.Unlock()
		if retry && len(jeanJournalMonths()) > 0 && !testing.Testing() {
			jeanEmbedDownload()
		}
		return
	}
	aidrosEmbedLoopOnce.Do(func() { go aidrosEmbedLoop() })
	select {
	case aidrosEmbedKickCh <- struct{}{}:
	default:
	}
}

func aidrosEmbedLoop() {
	for range aidrosEmbedKickCh {
		time.Sleep(3 * time.Second)
		for aidrosEmbedEnabled() {
			if aidrosEmbedBusy() {
				time.Sleep(10 * time.Second)
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			n, err := aidrosEmbedIndexOnce(ctx, 64)
			cancel()
			if err == nil && n == 0 {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
				n, err = aidrosFilesIndexOnce(ctx, aidrosFilesBudget)
				cancel()
			}
			if err != nil || n == 0 {
				break
			}
		}
	}
}

func aidrosJournalVecs() map[string][]float32 {
	vecs := map[string][]float32{}
	for _, m := range jeanJournalMonths() {
		if idx := aidrosEmbedLoad(aidrosEmbedFile(m)); idx != nil {
			aidrosEmbedCache.Lock()
			for id, v := range idx {
				vecs[id] = v
			}
			aidrosEmbedCache.Unlock()
		}
	}
	return vecs
}

func aidrosQueryVec(query string) []float32 {
	if !aidrosEmbedEnabled() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	vs, err := aidrosEmbed(ctx, []string{aidrosEmbedQueryText(query)})
	if err != nil {
		return nil
	}
	return vs[0]
}

func aidrosSemanticRank(q []float32, all []aidrosEntry) ([]int, map[int]float32) {
	if q == nil || len(all) == 0 {
		return nil, nil
	}
	vecs := aidrosJournalVecs()
	if len(vecs) == 0 {
		return nil, nil
	}
	cos := map[int]float32{}
	var ids []int
	for i, e := range all {
		if v, ok := vecs[e.ID]; ok {
			cos[i] = dotVec(q, v)
			ids = append(ids, i)
		}
	}
	sort.SliceStable(ids, func(a, b int) bool { return cos[ids[a]] > cos[ids[b]] })
	aidrosEmbedKick()
	return ids, cos
}

type aidrosEmbedStatus struct {
	Enabled bool   `json:"enabled"`
	Model   bool   `json:"model"`
	Running bool   `json:"running"`
	Indexed int    `json:"indexed"`
	Total   int    `json:"total"`
	Error   string `json:"error,omitempty"`
	Loading bool   `json:"loading,omitempty"`
}

var aidrosEmbedDL struct {
	sync.Mutex
	running bool
	err     string
	tried   time.Time
}

func aidrosEmbedState() aidrosEmbedStatus {
	st := aidrosEmbedStatus{Enabled: aidrosEmbedEnabled(), Model: isFile(jeanEmbedModelPath())}
	aidrosEmbedEngine.mu.Lock()
	st.Running = aidrosEmbedEngine.cmd != nil && aidrosEmbedEngine.cmd.ProcessState == nil
	st.Error = aidrosEmbedEngine.err
	aidrosEmbedEngine.mu.Unlock()
	aidrosEmbedDL.Lock()
	st.Loading = aidrosEmbedDL.running
	if aidrosEmbedDL.err != "" {
		st.Error = aidrosEmbedDL.err
	}
	aidrosEmbedDL.Unlock()
	aidrosMu.Lock()
	all := aidrosJournalAll()
	aidrosMu.Unlock()
	st.Total = len(all)
	have := map[string]bool{}
	for _, m := range jeanJournalMonths() {
		if idx := aidrosEmbedLoad(aidrosEmbedFile(m)); idx != nil {
			aidrosEmbedCache.Lock()
			for id := range idx {
				have[id] = true
			}
			aidrosEmbedCache.Unlock()
		}
	}
	for _, e := range all {
		if have[e.ID] {
			st.Indexed++
		}
	}
	return st
}

func jeanEmbedDownload() {
	aidrosEmbedDL.Lock()
	if aidrosEmbedDL.running {
		aidrosEmbedDL.Unlock()
		return
	}
	aidrosEmbedDL.running, aidrosEmbedDL.err, aidrosEmbedDL.tried = true, "", time.Now()
	aidrosEmbedDL.Unlock()
	go func() {
		defer func() {
			aidrosEmbedDL.Lock()
			aidrosEmbedDL.running = false
			aidrosEmbedDL.Unlock()
		}()
		dst := jeanEmbedModelPath()
		if jeanEmbedModelReady(dst) {
			aidrosEmbedKick()
			return
		}
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		tmp := dst + ".part"
		err := engineFetchOnce(context.Background(), aidrosEmbedModelURL, tmp, aidrosEmbedModelSize, func(string) {})
		if err == nil {
			if fi, e := os.Stat(tmp); e != nil || fi.Size() != aidrosEmbedModelSize {
				err = fmt.Errorf("téléchargement incomplet")
			}
		}
		if err == nil {
			if sum, e := sha256File(tmp); e != nil {
				err = fmt.Errorf("vérification du modèle : %w", e)
			} else if !strings.EqualFold(sum, aidrosEmbedModelSHA) {
				err = fmt.Errorf("empreinte du modèle inattendue")
			}
		}
		if err == nil {
			err = os.Rename(tmp, dst)
		}
		if err != nil {
			_ = os.Remove(tmp)
			aidrosEmbedDL.Lock()
			aidrosEmbedDL.err = "téléchargement du modèle : " + err.Error()
			aidrosEmbedDL.Unlock()
			return
		}
		aidrosEmbedKick()
	}()
}

func jeanEmbedModelReady(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir() && fi.Size() == aidrosEmbedModelSize
}

func handleAidrosEmbed(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "requête illisible"})
			return
		}
		if err := setAidrosEmbedEnabled(req.On); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if req.On {
			jeanEmbedDownload()
		}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "status": aidrosEmbedState()})
}
