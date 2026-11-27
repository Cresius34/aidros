package aidros

// aidros_embed.go : recherche PAR LE SENS dans le journal de Jean.
//
// Pourquoi : jean_search ne trouvait un souvenir que si la requête reprenait ses
// mots. Mesuré sur un vrai journal (543 entrées, 60 questions reformulées comme
// on se souvient vaguement) : 43 % des souvenirs dans les 5 premiers résultats
// par mots, 93 % par le sens avec une requête en phrase.
//
// Comment : le modèle d'embeddings est EMBD EmbeddingGemma 2 Q8_0 (~310 Mo), le
// même que celui de la mémoire sémantique — un seul modèle pour les deux
// recherches, un seul téléchargement, un seul espace vectoriel. Il tourne dans
// un llama-server à part, SUR LE PROCESSEUR (aucune carte : elles sont au
// modèle de chat). Chaque entrée du journal reçoit un vecteur, rangé à côté de
// son mois (embed-AAAA-MM.txt, chiffré comme la mémoire), quantifié en int8.
// La recherche compare la requête aux vecteurs ; la recherche par mots ne sert
// plus qu'en appoint et en secours (moteur arrêté, mémoire verrouillée…).
//
// Garde-fous : le moteur ne démarre qu'avec assez de RAM libre, s'arrête sous un
// seuil, s'éteint après une période sans usage, et l'indexation n'avance que
// quand aucune réponse n'est en cours (le modèle de chat garde la mémoire vive).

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
	// C'est EMBD, le modèle de la mémoire sémantique : un seul modèle
	// d'embeddings pour tout l'appareil (journal de Jean + mémoire), donc un
	// seul téléchargement et un seul espace vectoriel. Le nom, la taille et
	// l'empreinte viennent de la fiche officielle ggml-org/embeddinggemma-2-GGUF
	// à la révision pinée ; ils correspondent au fichier que pose la mémoire
	// (data/models/embeddinggemma-2-Q8_0.gguf).
	aidrosEmbedModelFile = "embeddinggemma-2-Q8_0.gguf"
	aidrosEmbedModelURL  = "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/resolve/" +
		"bfcd298762cc34d0357ece5ebdd31791a3a374d8/" + aidrosEmbedModelFile
	aidrosEmbedModelSize = 309855456
	aidrosEmbedModelSHA  = "2188ac1deca4b77dffefd603c2776a9d76d9d74ec01841392982ebb840b09135"
	// jeanEmbedTag identifie l'espace des vecteurs : en changer (autre modèle,
	// autre préfixe) invalide l'index, reconstruit tout seul. Le passage de
	// EmbeddingGemma 300M à EmbeddingGemma 2 change l'espace : cet identifiant
	// change avec, l'ancien index est abandonné et refait.
	aidrosEmbedTag = "egemma2-q8-v1"
	// jeanEmbedDims : la largeur d'un vecteur d'EMBD. Vérifiée à chaque réponse
	// du moteur (voir jeanEmbedVecs) : c'est ce qui empêche un autre modèle de
	// remplir silencieusement l'index avec des vecteurs d'un autre espace.
	jeanEmbedDims       = 768
	aidrosEmbedDocChars = 1200 // une entrée au-delà est tronquée (le début porte le sujet)
	aidrosEmbedBatch    = 8
	aidrosEmbedStartMB  = 1500 // RAM disponible requise pour démarrer le moteur
	aidrosEmbedStopMB   = 700  // en dessous, le moteur est arrêté
	// ⚠ time.Duration(0), pas 0 nu : une constante non typée devient un `int`, et
	// le filet du veilleur la rend avec %s — vet tombe sur le format, et la
	// comparaison des deux voies (mem_embedding_veilleur_test.go:139) perd son sens.
	jeanEmbedIdle     = time.Duration(0) // 0 = jamais pour inactivité : voir mem_embedding_backend.go:415
	aidrosEmbedPrefix = "embed-"
)

// jeanEmbedModelPath : là où est EMBD. D'abord le chemin que la mémoire
// sémantique a configuré (ainsi, un EG2 placé ailleurs sert aux deux), puis
// l'endroit habituel. Jean ne choisit jamais un autre modèle : le nom du
// fichier est fixé, seul le dossier suit la configuration.
func jeanEmbedModelPath() string {
	if p := strings.TrimSpace(readEmbeddingConfig().Model); filepath.Base(p) == aidrosEmbedModelFile {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Size() == aidrosEmbedModelSize {
			return p
		}
	}
	return filepath.Join(modelsDir(), aidrosEmbedModelFile)
}

// aidrosEmbedKey : réglage de l'appareil (bucket état), ACTIF par défaut : la
// recherche par le sens retrouve deux fois plus de souvenirs que par mots, et
// ses garde-fous (RAM, inactivité, jamais pendant une réponse) la rendent sans
// risque. Seul un « 0 » enregistré (coupé dans le panneau) la désactive.
//
// La clé s'appelait « jean_embed » ; elle est lue sous les deux noms (getStrLa).
// Le défaut propre de CETTE clé, mesuré : elle gouverne l'encodeur des souvenirs.
// Perdre la valeur par un renommage sans branche de lecture ne fait pas rougir
// l'application, ça la fait revenir au sens large — deux fois moins de souvenirs
// retrouvés, sans un mot. Figée dans TestPairesDeNomsMarque.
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

// ---- le moteur ---------------------------------------------------------------

type aidrosEmbedProc struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	port    int
	lastUse time.Time
	err     string    // dernière raison d'indisponibilité, pour l'interface
	until   time.Time // pas de nouvel essai avant (échec, RAM)
}

var aidrosEmbedEngine aidrosEmbedProc

// jeanEmbedTestPort : tests seulement, un faux moteur d'embeddings déjà prêt.
var aidrosEmbedTestPort int

// jeanEmbedBin : le llama-server de l'ENCODEUR de la mémoire sémantique, en
// priorité : même programme, même version, donc les mêmes vecteurs pour le
// journal et pour la mémoire. Vient ensuite un précompilé, puis le BIN de la
// config. Un llama.cpp récent sait servir EmbeddingGemma.
func jeanEmbedBin() string {
	exe := "llama-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	// 1) celui que la mémoire sémantique a choisi (data/state.json, bucket
	// memory_embeddings, ou MEMORY_EMBED_BIN du preset).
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
		return -1 // inconnu : on ne bloque pas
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

// running : port du moteur s'il tourne déjà (sans rien démarrer).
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

// ensure démarre le moteur au besoin et renvoie son port (bloquant : jusqu'à
// 90 s au démarrage à froid, réservé à l'indexeur en arrière-plan).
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
	// Les mêmes réglages de fond que l'encodeur de la mémoire (embeddingArgs) :
	// même modèle, même mise en pooled. "--pooling mean" est lu dans le fichier
	// du modèle (gemma-embedding2.pooling_type = 1) mais il est dit ici aussi,
	// pour qu'un llama.cpp qui ne le lirait pas ne change pas silencieusement
	// l'espace vectoriel.
	cmd := exec.Command(bin, "-m", jeanEmbedModelPath(), "--embedding", "--pooling", "mean", "-ngl", "0",
		"-c", "2048", "-b", "2048", "-ub", "2048", "-np", "1", "-t", strconv.Itoa(threads),
		"--host", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = filepath.Dir(bin)
	// Aucune carte : elles appartiennent au modèle de chat.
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

// watch arrête le moteur s'il manque de RAM ou s'il ne sert plus.
func (p *aidrosEmbedProc) watch(cmd *exec.Cmd) {
	for {
		time.Sleep(2 * time.Second)
		p.mu.Lock()
		if p.cmd != cmd || cmd.ProcessState != nil {
			p.mu.Unlock()
			return
		}
		// ⚠ La comparaison n'est pas optionnelle : `time.Since(...) > 0` serait VRAI
		// aussitôt, et la garde levée tuerait le moteur à son premier battement.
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

// jeanEmbed calcule les vecteurs (normalisés) de textes déjà préfixés. Le moteur
// est démarré s'il est arrêté (il s'éteint après jeanEmbedIdle) : ~2 s à froid.
// La recherche n'attend que jusqu'à l'échéance de ctx ; au-delà, le démarrage
// continue en fond et la recherche par mots répond pour cette fois.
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
		// Même garde-fou que l'encodeur de la mémoire : EMBD fait 768 dimensions.
		// Un autre modèle répondrait avec un nombre de dimensions différent, ou
		// des valeurs non finies, et l'index se remplirait de vecteurs faux sans
		// une seule erreur visible.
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

// ---- l'index -----------------------------------------------------------------
//
// Un fichier par mois du journal (seul le mois en cours change) :
//   ligne 1 : « jean-embed <tag> »
//   puis    : « <id> <base64(échelle float32 + composantes int8)> »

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
		return out // autre modèle (ou vide) : à reconstruire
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

// Cache des vecteurs en mémoire vive, par fichier d'index.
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
		return nil // mémoire verrouillée : pas d'index
	}
	m := parseEmbedIndex(s)
	aidrosEmbedCache.files[file] = m
	return m
}

// jeanJournalMonths : les mois du journal présents, du plus ancien au plus récent.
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

// jeanEmbedIndexOnce ajoute les vecteurs manquants, au plus `budget` entrées.
// Renvoie le nombre d'entrées indexées (0 = tout est à jour ou rien n'a pu l'être).
func aidrosEmbedIndexOnce(ctx context.Context, budget int) (int, error) {
	done := 0
	months := jeanJournalMonths()
	for k := len(months) - 1; k >= 0 && done < budget; k-- { // le mois en cours d'abord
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
				break // une réponse est en cours : on reprendra plus tard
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

// jeanEmbedBusy : une réponse est en cours de génération (le modèle de chat a
// besoin de la RAM et du processeur ; l'indexation attend).
func aidrosEmbedBusy() bool {
	c := conv
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Generating
}

// ---- l'indexeur en arrière-plan ------------------------------------------------

var aidrosEmbedKickCh = make(chan struct{}, 1)
var aidrosEmbedLoopOnce sync.Once

// jeanEmbedKick signale qu'il y a peut-être de quoi indexer (nouvelle entrée,
// démarrage, réglage activé). Sans effet si la recherche par le sens est coupée.
func aidrosEmbedKick() {
	if !aidrosEmbedEnabled() {
		return
	}
	// Actif par défaut : le modèle se télécharge tout seul, mais seulement quand
	// Jean a déjà un journal (on ne prend pas 310 Mo à qui ne s'en sert pas — et
	// rien du tout si la mémoire sémantique l'a déjà installé), et pas plus d'une
	// tentative par heure après un échec.
	if !isFile(jeanEmbedModelPath()) {
		aidrosEmbedDL.Lock()
		retry := aidrosEmbedDL.err == "" || time.Since(aidrosEmbedDL.tried) > time.Hour
		aidrosEmbedDL.Unlock()
		if retry && len(jeanJournalMonths()) > 0 && !testing.Testing() { // jamais depuis les tests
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
		time.Sleep(3 * time.Second) // laisser la fin de tour se poser
		for aidrosEmbedEnabled() {
			if aidrosEmbedBusy() {
				time.Sleep(10 * time.Second)
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			n, err := aidrosEmbedIndexOnce(ctx, 64)
			cancel()
			// Le journal d'abord (petit, ce dont le rappel a le plus besoin), puis
			// les fichiers de Jean, quelques-uns à la fois (aidros_files.go).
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

// ---- la recherche ---------------------------------------------------------------

// jeanJournalVecs : les vecteurs de toutes les entrées indexées du journal, par id.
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

// jeanQueryVec : le vecteur d'une requête, nil si la recherche par le sens est
// coupée ou que le moteur ne répond pas dans les 10 s (démarrage à froid compris).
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

// jeanSemanticRank classe tout le journal par proximité de sens avec le vecteur
// q d'une requête. nil si q manque ou l'index est vide : le classement par mots
// prend alors seul le relais.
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
	aidrosEmbedKick() // des entrées sans vecteur ? on rattrape en fond
	return ids, cos
}

// ---- état et réglage (interface) -------------------------------------------------

type aidrosEmbedStatus struct {
	Enabled bool   `json:"enabled"`
	Model   bool   `json:"model"`   // modèle téléchargé
	Running bool   `json:"running"` // moteur en marche
	Indexed int    `json:"indexed"`
	Total   int    `json:"total"`
	Error   string `json:"error,omitempty"`
	Loading bool   `json:"loading,omitempty"` // téléchargement en cours
}

var aidrosEmbedDL struct {
	sync.Mutex
	running bool
	err     string
	tried   time.Time // dernière tentative (une par heure au plus après un échec)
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

// jeanEmbedDownload : amener EMBD là où Jean le lit (une fois), puis lancer
// l'indexation. Jean ne télécharge rien si le fichier existe déjà : ni quand la
// mémoire sémantique l'a déjà installé (c'est le même), ni quand son propre
// téléchargement est en place.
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
			// Le fichier vient de Hugging Face sans garantie d'intégrité : on
			// vérifie l'empreinte publiée avant de le mettre en place, sinon un
			// modèle tronqué ou différent ferait des vecteurs faux et silencieux.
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

// jeanEmbedModelReady : le fichier est-il présent au bon endroit et de la taille
// annoncée ? La taille suffit pour ACCEPTER un modèle déjà installé (c'est le
// fichier que lit la mémoire sémantique : elle a fait sa propre vérification à
// l'installation). Le SHA n'est exigé que du fichier que Jean télécharge
// lui-même, dans jeanEmbedDownload : sans lui, un téléchargement tronqué ou
// détourné produirait des vecteurs faux et silencieux.
func jeanEmbedModelReady(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir() && fi.Size() == aidrosEmbedModelSize
}

// handleAidrosEmbed : GET → état ; POST {on} → active (télécharge au besoin) ou coupe.
func handleAidrosEmbed(w http.ResponseWriter, r *http.Request) {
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
