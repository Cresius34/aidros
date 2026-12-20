package aidros

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const echangeLimiteOctets int64 = 32 << 20

const echangeNomMax = 128

const echangeEnTeteRemplacer = "X-Aidros-Remplacer"
const echangeEnTeteSha = "X-Aidros-Sha256"
const echangeEnTeteNom = "X-Aidros-Fichier"

func echangeDir() string { return filepath.Join(AidrosHome(), "echange") }

func echangeRoute(p string) bool {
	return p == "/v1/files" || strings.HasPrefix(p, "/v1/files/")
}

func echangeNomAssaini(nom string) (string, error) {
	n := strings.TrimSpace(nom)
	if n == "" {
		return "", errors.New("nom de fichier absent")
	}
	if len(n) > echangeNomMax {
		return "", fmt.Errorf("nom trop long (%d octets, %d maximum)", len(n), echangeNomMax)
	}
	if strings.ContainsAny(n, `/\:*?"<>|`) {
		return "", fmt.Errorf("nom refusé : un séparateur ou un caractère réservé (%s)", n)
	}
	if n == "." || n == ".." || strings.HasPrefix(n, ".") {
		return "", fmt.Errorf("nom refusé : commence par un point ou désigne un dossier (%s)", n)
	}
	if filepath.IsAbs(n) || filepath.VolumeName(n) != "" {
		return "", fmt.Errorf("nom refusé : chemin absolu ou lecteur (%s)", n)
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("nom refusé : caractère de contrôle")
		}
	}
	if cleaned := filepath.Base(filepath.Clean(n)); cleaned != n {
		return "", fmt.Errorf("nom refusé : nettoyé il change (%s devient %s)", n, cleaned)
	}
	return n, nil
}

func echangeChemin(nom string) (string, error) {
	n, err := echangeNomAssaini(nom)
	if err != nil {
		return "", err
	}
	dir := echangeDir()
	p := filepath.Join(dir, n)
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == "" || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("chemin hors du dossier d'échange : %s", n)
	}
	return p, nil
}

func echangeEmpreinte(chemin string) (string, int64, error) {
	f, err := os.Open(chemin)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func handleEchangeListe(w http.ResponseWriter) {
	dir := echangeDir()
	out := []map[string]any{}
	entrees, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var total int64
	for _, e := range entrees {
		if e.IsDir() {
			continue
		}
		chemin := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		empreinte, taille, err := echangeEmpreinte(chemin)
		if err != nil {
			continue
		}
		total += taille
		out = append(out, map[string]any{
			"nom":           e.Name(),
			"taille_octets": taille,
			"sha256":        empreinte,
			"ecrit_le":      info.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := out[i]["nom"].(string)
		b, _ := out[j]["nom"].(string)
		return a < b
	})
	sendJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"dossier":       "echange",
		"entrees":       len(out),
		"total_octets":  total,
		"limite_octets": int64(echangeLimiteOctets),
		"fichiers":      out,
	})
}

func handleEchangeGet(w http.ResponseWriter, r *http.Request) {
	nom := strings.TrimPrefix(r.URL.Path, "/v1/files/")
	p, err := echangeChemin(nom)
	if err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	empreinte, taille, err := echangeEmpreinte(p)
	if err != nil {
		if os.IsNotExist(err) {
			sendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "fichier absent du dossier d'échange"})
			return
		}
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	w.Header().Set(echangeEnTeteSha, empreinte)
	w.Header().Set(echangeEnTeteNom, filepath.Base(p))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", taille))
	w.WriteHeader(http.StatusOK)
	f, err := os.Open(p)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = io.Copy(w, f)
}

func handleEchangePost(w http.ResponseWriter, r *http.Request) {
	nom := strings.TrimPrefix(r.URL.Path, "/v1/files/")
	if nom == "" || nom == r.URL.Path {
		nom = strings.TrimSpace(r.Header.Get(echangeEnTeteNom))
	}
	p, err := echangeChemin(nom)
	if err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if r.ContentLength > echangeLimiteOctets {
		sendJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"ok": false, "error": fmt.Sprintf("fichier trop volumineux : %d octets, %d maximum", r.ContentLength, echangeLimiteOctets),
		})
		return
	}
	if r.ContentLength == 0 {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "aucun octet reçu"})
		return
	}
	if err := os.MkdirAll(echangeDir(), 0o700); err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		ancien, _, _ := echangeEmpreinte(p)
		enTete := strings.ToLower(lireEnTeteProtocole(r.Header, echangeEnTeteRemplacer))
		if enTete != "1" && enTete != "true" && enTete != "oui" {
			sendJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "nom": filepath.Base(p), "sha256": ancien,
				"taille_octets": info.Size(),
				"error":         "fichier déjà présent avec un autre contenu : en-tête " + echangeEnTeteRemplacer + ": 1 pour remplacer",
			})
			return
		}
	}
	tmp := p + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	h := sha256.New()
	lu, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, echangeLimiteOctets+1))
	fermeErr := f.Close()
	if err == nil && lu > echangeLimiteOctets {
		err = fmt.Errorf("fichier trop volumineux : plus de %d octets", echangeLimiteOctets)
	}
	if err != nil {
		_ = os.Remove(tmp)
		code := http.StatusServiceUnavailable
		if strings.Contains(err.Error(), "volumineux") {
			code = http.StatusRequestEntityTooLarge
		}
		sendJSON(w, code, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if fermeErr != nil {
		_ = os.Remove(tmp)
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": fermeErr.Error()})
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	relu, taille, err := echangeEmpreinte(p)
	if err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "posé mais relisible : " + err.Error()})
		return
	}
	recu := hex.EncodeToString(h.Sum(nil))
	if relu != recu {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "error": "empreinte différente après relecture", "recu": recu, "sur_le_disque": relu,
		})
		return
	}
	sendJSON(w, http.StatusOK, map[string]any{
		"ok": true, "nom": filepath.Base(p), "taille_octets": taille, "sha256": relu,
	})
}

func handleEchange(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Path == "/v1/files" {
			handleEchangeListe(w)
			return
		}
		handleEchangeGet(w, r)
	case http.MethodPost, http.MethodPut:
		handleEchangePost(w, r)
	case http.MethodDelete:
		if r.URL.Path == "/v1/files" {
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "suppression : donner le nom du fichier"})
			return
		}
		p, err := echangeChemin(strings.TrimPrefix(r.URL.Path, "/v1/files/"))
		if err != nil {
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := os.Remove(p); err != nil {
			if os.IsNotExist(err) {
				sendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "fichier absent"})
				return
			}
			sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"ok": true, "nom": filepath.Base(p)})
	default:
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "méthode non admise sur le dossier d'échange"})
	}
}

func echangeDecodageListe(corps []byte) ([]map[string]any, int64, error) {
	var rep struct {
		OK          bool             `json:"ok"`
		Error       string           `json:"error"`
		TotalOctets int64            `json:"total_octets"`
		Fichiers    []map[string]any `json:"fichiers"`
	}
	if err := json.Unmarshal(corps, &rep); err != nil {
		return nil, 0, err
	}
	if !rep.OK {
		return nil, 0, fmt.Errorf("refusé par le pair : %s", rep.Error)
	}
	return rep.Fichiers, rep.TotalOctets, nil
}
