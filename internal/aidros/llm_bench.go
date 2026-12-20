package aidros

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type benchResult struct {
	PromptN         int     `json:"prompt_n"`
	PromptMs        float64 `json:"prompt_ms"`
	PromptPerSecond float64 `json:"prompt_per_second"`
	PredictedN      int     `json:"predicted_n"`
	PredictedMs     float64 `json:"predicted_ms"`
	PredictedPerSec float64 `json:"predicted_per_second"`
	Elapsed         float64 `json:"elapsed_sec"`
}

const benchCorpus = `In the early hours of an October morning, Camille walked along the canal, watching the cargo barges slip past the iron bridge that spanned the water. She thought about the meeting she had skipped, the unanswered messages on her phone, the way the city always seemed to forget her name after summer ended. Three streets away, a pâtisserie opened its shutters and the smell of warm butter mixed with diesel exhaust from the waiting bus.
Pendant ce temps, à Marseille, un chercheur en biologie marine prépare son matériel pour une plongée. Il étudie les herbiers de posidonie, ces prairies sous-marines vieilles de plusieurs milliers d'années qui stockent autant de carbone qu'une forêt amazonienne. Le bateau quitte le port à six heures vingt-trois.
Quantum computers, properly engineered, can solve certain classes of problems exponentially faster than classical machines. The catch is that decoherence ruins everything. Engineers use dilution refrigerators to drop superconducting qubits to fifteen millikelvin, colder than deep space. The wires connecting the chip to room-temperature electronics must dissipate almost no heat, or the qubit state collapses before any useful computation finishes.
Le boulanger lève la pâte à quatre heures. Il regarde la balance numérique en plissant les yeux : six cent vingt-trois grammes, presque le compte. Son chien dort sur le tapis de farine près du four. Dehors, deux chats se disputent un poisson abandonné par le pêcheur de nuit.
Consider a recursive descent parser written in Go. The lexer emits tokens; the parser consumes them and produces an abstract syntax tree. Error recovery is hard: after a syntax error, the parser must resynchronize at a known boundary—a semicolon, a closing brace—without losing track of subsequent diagnostics. Tree-sitter solves this with incremental parsing and a glr-like algorithm.
Le philosophe stoïcien disait : "Ce qui nous trouble, ce n'est pas ce qui nous arrive, mais l'opinion que nous nous en faisons." Vingt siècles plus tard, la phrase apparaît dans un livre de poche au rayon développement personnel d'une librairie d'aéroport, à côté d'un roman policier suédois.
Mitochondria descended from ancient bacteria engulfed by archaeal cells roughly two billion years ago. They still keep their own ring of DNA, separate from the nuclear genome. Mutations in mitochondrial DNA accumulate with age and have been implicated in everything from Parkinson's disease to ordinary muscle fatigue. Yet they remain stubbornly difficult to repair therapeutically because each cell contains hundreds.
La marée descend lentement, exposant des rochers couverts d'huîtres et d'algues vertes. Un héron immobile surveille les flaques laissées par l'eau. Plus loin, deux enfants courent avec un cerf-volant rouge qui refuse de monter à cause de l'humidité dans la voile.
Compilers translate high-level languages into machine code through several intermediate representations. LLVM IR sits in the middle: typed, mostly static-single-assignment, suitable for both aggressive optimization and direct lowering to x86 or ARM. The optimizer runs dozens of passes—dead code elimination, loop-invariant code motion, induction variable simplification—each touching the IR in carefully ordered ways.
Le cuisinier ferme les yeux pour goûter la sauce. Trop salée. Il ajoute une pomme de terre crue coupée en quartiers, sachant qu'elle absorbera l'excès en mijotant vingt minutes. Sa grand-mère lui a appris ce geste un dimanche de novembre il y a très longtemps.
`

func runBench(nPrompt, nPredict int) (*benchResult, error) {
	if cfg := ReadConfig(); serviceCmdOf(cfg) != "" {
		if !serviceCmdReady(cfg) {
			return nil, fmt.Errorf("le service charge encore le modèle")
		}
		return runBenchStream(nPrompt, nPredict)
	} else if externalServiceOf(cfg) != "" {
		if ok, why := externalServiceReady(cfg); !ok {
			if why == "" {
				why = "le moteur charge encore le modèle"
			}
			return nil, fmt.Errorf("%s", why)
		}
		return runBenchStream(nPrompt, nPredict)
	}
	port := LLMPort()
	if !healthCheck() {
		return nil, fmt.Errorf("serveur injoignable sur :%d", port)
	}
	if nPrompt <= 0 {
		nPrompt = 2000
	}
	benchProgressStart(nPrompt, nPredict)
	defer benchProgressSet(func(p *benchProgress) { p.Running = false })
	stopSlots := benchWatchSlots(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), readAPIKey(), true)
	defer stopSlots()
	prompt := benchPrompt(nPrompt)
	payload := map[string]any{
		"model":        "aidros",
		"messages":     []Message{{Role: "user", Content: prompt + "\n\nContinue this passage with another 1000+ words of original varied prose, mixing French and English narrative paragraphs on different topics."}},
		"max_tokens":   nPredict,
		"stream":       false,
		"temperature":  0.7,
		"cache_prompt": false,
	}
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("http://localhost:%d/v1/chat/completions", port)
	t0 := time.Now()
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	authHeader(req)
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var parsed struct {
		Timings struct {
			PromptN         int     `json:"prompt_n"`
			PromptMs        float64 `json:"prompt_ms"`
			PromptPerSecond float64 `json:"prompt_per_second"`
			PredictedN      int     `json:"predicted_n"`
			PredictedMs     float64 `json:"predicted_ms"`
			PredictedPerSec float64 `json:"predicted_per_second"`
		} `json:"timings"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if parsed.Timings.PredictedN == 0 && parsed.Usage.CompletionTokens > 0 {
		elapsed := time.Since(t0).Seconds()
		parsed.Timings.PromptN = parsed.Usage.PromptTokens
		parsed.Timings.PredictedN = parsed.Usage.CompletionTokens
		parsed.Timings.PromptMs = elapsed * 1000 * 0.15
		parsed.Timings.PredictedMs = elapsed * 1000 * 0.85
		if parsed.Timings.PromptMs > 0 {
			parsed.Timings.PromptPerSecond = float64(parsed.Timings.PromptN) / (parsed.Timings.PromptMs / 1000)
		}
		if parsed.Timings.PredictedMs > 0 {
			parsed.Timings.PredictedPerSec = float64(parsed.Timings.PredictedN) / (parsed.Timings.PredictedMs / 1000)
		}
	}
	elapsed := time.Since(t0).Seconds()
	t := parsed.Timings
	res := &benchResult{
		PromptN: t.PromptN, PromptMs: t.PromptMs, PromptPerSecond: t.PromptPerSecond,
		PredictedN: t.PredictedN, PredictedMs: t.PredictedMs, PredictedPerSec: t.PredictedPerSec,
		Elapsed: elapsed,
	}
	if !usesRemoteEndpoint(ReadConfig()) {
		saveLastBench(res)
		saveBenchForActivePreset(res)
	}
	return res, nil
}

func benchPrompt(nPrompt int) string {
	corpusWords := strings.Fields(benchCorpus)
	target := nPrompt * 5
	var b strings.Builder
	for b.Len() < target {
		for _, w := range corpusWords {
			b.WriteString(w)
			b.WriteByte(' ')
			if b.Len() >= target {
				break
			}
		}
	}
	return strings.TrimSpace(b.String())
}

type savedBench struct {
	Result benchResult `json:"result"`
	Model  string      `json:"model"`
	At     int64       `json:"at"`
}

func saveLastBench(res *benchResult) {
	sb := savedBench{Result: *res, Model: benchModelKey(ReadConfig()), At: time.Now().Unix()}
	_ = putJSON(bkState, "last_bench", sb)
}

func loadLastBench() *savedBench {
	var sb savedBench
	if !getJSON(bkState, "last_bench", &sb) {
		return nil
	}
	return &sb
}

func benchMatchesPreset(sb savedBench, cfg map[string]string) bool {
	k := benchModelKey(cfg)
	return k != "" && sb.Model == k
}

func benchModelKey(cfg map[string]string) string {
	if externalServiceOf(cfg) != "" {
		return "ext:" + strings.TrimSpace(cfg[extKeyModel])
	}
	if serviceCmdOf(cfg) != "" {
		return "svc:" + strings.TrimSpace(cfg[extKeyModel]) + "|" + strings.TrimSpace(cfg[svcKeyCmd])
	}
	if usesRemoteEndpoint(cfg) {
		return ""
	}
	if m := strings.TrimSpace(cfg["MODEL"]); m != "" {
		return filepath.Base(m)
	}
	return ""
}

func deletePresetBench(id string) {
	m := loadBenchStore()
	if _, ok := m[id]; ok {
		delete(m, id)
		_ = putJSON(bkState, "bench_presets", m)
	}
}

func loadBenchStore() map[string]savedBench {
	m := map[string]savedBench{}
	getJSON(bkState, "bench_presets", &m)
	if m == nil {
		m = map[string]savedBench{}
	}
	return m
}

func saveBenchForActivePreset(res *benchResult) {
	list, err := ListPresets()
	if err != nil {
		return
	}
	id := ""
	for _, p := range list {
		if p.Active {
			id = p.ID
			break
		}
	}
	if id == "" {
		return
	}
	m := loadBenchStore()
	m[id] = savedBench{Result: *res, Model: benchModelKey(ReadConfig()), At: time.Now().Unix()}
	_ = putJSON(bkState, "bench_presets", m)
}

func cmdBench(args []string) error {
	nPredict, nPrompt := 300, 2000
	if len(args) >= 1 && args[0] != "" {
		if n, err := strconv.Atoi(args[0]); err == nil {
			nPredict = n
		} else {
			return fmt.Errorf("argument invalide: %s", args[0])
		}
	}
	if len(args) >= 2 && args[1] != "" {
		if n, err := strconv.Atoi(args[1]); err == nil {
			nPrompt = n
		} else {
			return fmt.Errorf("argument invalide: %s", args[1])
		}
	}
	fmt.Printf("[bench] prompt ~%d tokens, n_predict=%d…\n", nPrompt, nPredict)
	r, err := runBench(nPrompt, nPredict)
	if err != nil {
		return err
	}
	fmt.Println()
	fmt.Printf("  %s  %7.1f tok/s   (%d tokens en %.2fs)\n", cyan("Prefill"), r.PromptPerSecond, r.PromptN, r.PromptMs/1000)
	fmt.Printf("  %s  %7.1f tok/s   (%d tokens en %.2fs)\n", cyan("Decode "), r.PredictedPerSec, r.PredictedN, r.PredictedMs/1000)
	fmt.Printf("  Total                     %.2fs\n", r.Elapsed)
	fmt.Println()
	return nil
}

func benchNonce() string {
	return fmt.Sprintf("[bench %d-%d]\n", time.Now().UnixNano(), benchSeq.Add(1))
}

var benchSeq atomic.Int64

func runBenchStream(nPrompt, nPredict int) (*benchResult, error) {
	if nPrompt <= 0 {
		nPrompt = 2000
	}
	ep := resolveChatEndpoint()
	payload := map[string]any{
		"model":          ep.Model,
		"messages":       []Message{{Role: "user", Content: benchNonce() + benchPrompt(nPrompt) + "\n\nContinue this passage with another 1000+ words of original varied prose, mixing French and English narrative paragraphs on different topics."}},
		"max_tokens":     nPredict,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
		"temperature":    0.7,
		"cache_prompt":   false,
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", ep.URL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if ep.Key != "" {
		req.Header.Set("Authorization", "Bearer "+ep.Key)
	}
	benchProgressStart(nPrompt, nPredict)
	defer benchProgressSet(func(p *benchProgress) { p.Running = false })
	stopSlots := benchWatchSlots(ep.URL, ep.Key, false)
	defer stopSlots()
	t0 := time.Now()
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 400))
		return nil, fmt.Errorf("HTTP %d : %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var first, last time.Time
	var usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	}
	chunks := 0
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var ch struct {
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		if ch.Usage != nil && ch.Usage.CompletionTokens > 0 {
			usage.PromptTokens, usage.CompletionTokens = ch.Usage.PromptTokens, ch.Usage.CompletionTokens
		}
		for _, c := range ch.Choices {
			if c.Delta.Content != "" || c.Delta.ReasoningContent != "" {
				now := time.Now()
				if first.IsZero() {
					first = now
				}
				last = now
				chunks++
				n := chunks
				benchProgressSet(func(p *benchProgress) { p.Generated = n; p.PrefillDone = p.Prompt })
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if first.IsZero() {
		return nil, fmt.Errorf("aucun token reçu")
	}
	if usage.CompletionTokens == 0 {
		usage.CompletionTokens = chunks
	}
	prefill := first.Sub(t0).Seconds()
	gen := last.Sub(first).Seconds()
	res := &benchResult{
		PromptN:     usage.PromptTokens,
		PromptMs:    prefill * 1000,
		PredictedN:  usage.CompletionTokens,
		PredictedMs: gen * 1000,
		Elapsed:     time.Since(t0).Seconds(),
	}
	if prefill > 0 && usage.PromptTokens > 0 {
		res.PromptPerSecond = float64(usage.PromptTokens) / prefill
	}
	if gen > 0 && usage.CompletionTokens > 1 {
		res.PredictedPerSec = float64(usage.CompletionTokens-1) / gen
	}
	saveLastBench(res)
	saveBenchForActivePreset(res)
	return res, nil
}

type benchProgress struct {
	Running     bool  `json:"running"`
	Prompt      int   `json:"prompt"`
	PrefillDone int   `json:"prefill_done"`
	Generated   int   `json:"generated"`
	Output      int   `json:"output"`
	Started     int64 `json:"started"`
}

var (
	benchProgMu sync.Mutex
	benchProg   benchProgress
)

func benchProgressStart(prompt, output int) {
	benchProgMu.Lock()
	benchProg = benchProgress{Running: true, Prompt: prompt, Output: output, Started: time.Now().UnixMilli()}
	benchProgMu.Unlock()
}

func benchProgressSet(f func(*benchProgress)) {
	benchProgMu.Lock()
	f(&benchProg)
	benchProgMu.Unlock()
}

func benchProgressGet() benchProgress {
	benchProgMu.Lock()
	defer benchProgMu.Unlock()
	return benchProg
}

func benchWatchSlots(chatURL, key string, decoded bool) func() {
	root := chatURL
	if i := strings.Index(root, "/v1"); i > 0 {
		root = root[:i]
	}
	done := make(chan struct{})
	go func() {
		cl := &http.Client{Timeout: 800 * time.Millisecond}
		for {
			select {
			case <-done:
				return
			case <-time.After(500 * time.Millisecond):
			}
			if !decoded && benchProgressGet().Generated > 0 {
				return
			}
			req, err := http.NewRequest("GET", root+"/slots", nil)
			if err != nil {
				return
			}
			if key != "" {
				req.Header.Set("Authorization", "Bearer "+key)
			}
			resp, err := cl.Do(req)
			if err != nil {
				continue
			}
			var slots []struct {
				Busy        bool `json:"is_processing"`
				Prompt      int  `json:"prompt_tokens"`
				PrefillDone int  `json:"prefill_done"`
				NextToken   []struct {
					NDecoded int `json:"n_decoded"`
				} `json:"next_token"`
			}
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			if json.Unmarshal(raw, &slots) != nil {
				var alt []struct {
					Busy      bool `json:"is_processing"`
					NextToken struct {
						NDecoded int `json:"n_decoded"`
					} `json:"next_token"`
				}
				if json.Unmarshal(raw, &alt) != nil {
					return
				}
				for _, sl := range alt {
					if sl.Busy && decoded && sl.NextToken.NDecoded > 0 {
						n := sl.NextToken.NDecoded
						benchProgressSet(func(p *benchProgress) { p.Generated, p.PrefillDone = n, p.Prompt })
						break
					}
				}
				continue
			}
			for _, sl := range slots {
				if !sl.Busy {
					continue
				}
				if decoded && len(sl.NextToken) > 0 && sl.NextToken[0].NDecoded > 0 {
					n := sl.NextToken[0].NDecoded
					benchProgressSet(func(p *benchProgress) { p.Generated, p.PrefillDone = n, p.Prompt })
					break
				}
				if sl.Prompt > 0 {
					benchProgressSet(func(p *benchProgress) {
						if p.Generated == 0 {
							p.Prompt, p.PrefillDone = sl.Prompt, sl.PrefillDone
						}
					})
					break
				}
			}
		}
	}()
	return func() { close(done) }
}
