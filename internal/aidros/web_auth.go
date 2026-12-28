package aidros

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

func hashWebKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])
}

var webKeyCache struct {
	sync.Mutex
	ok    bool
	path  string
	hash  string
	when  time.Time
	mtime time.Time
	size  int64
}

func webKeyHashErr() (string, error) {
	path := dbPath()
	mtime, size := dbStamp()
	c := &webKeyCache
	c.Lock()
	if c.ok && c.path == path && c.size == size && c.mtime.Equal(mtime) && time.Since(c.when) < cacheMaxAge {
		h := c.hash
		c.Unlock()
		return h, nil
	}
	c.Unlock()
	b, err := getBytesErr(bkState, "web_key_hash")
	if err != nil {
		return "", err
	}
	c.Lock()
	c.ok, c.path, c.hash, c.when, c.mtime, c.size = true, path, string(b), time.Now(), mtime, size
	c.Unlock()
	return string(b), nil
}

func webKeyCacheBust() {
	webKeyCache.Lock()
	webKeyCache.ok = false
	webKeyCache.Unlock()
}

func webKeyConfigured() bool { h, _ := webKeyHashErr(); return h != "" }

func storeWebKey(key string) error {
	_ = putStr(bkState, "web_key", "")
	hash := ""
	if key != "" {
		hash = hashWebKey(key)
	}
	defer webKeyCacheBust()
	return putStr(bkState, "web_key_hash", hash)
}

func migrateWebKeyToHash() {
	plain := getStr(bkState, "web_key")
	if plain == "" {
		return
	}
	if !webKeyConfigured() {
		_ = putStr(bkState, "web_key_hash", hashWebKey(plain))
		webKeyCacheBust()
	}
	_ = putStr(bkState, "web_key", "")
}

type ctxKey int

const e2eAuthedKey ctxKey = 1

func markE2EAuthed(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), e2eAuthedKey, true))
}

func isE2EAuthed(r *http.Request) bool {
	v, _ := r.Context().Value(e2eAuthedKey).(bool)
	return v
}

func requireWebAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isE2EAuthed(r) {
			next(w, r)
			return
		}
		hash, err := webKeyHashErr()
		if err != nil {
			sendJSON(w, http.StatusServiceUnavailable,
				map[string]any{"error": "configuration illisible — réessaie dans un instant"})
			return
		}
		if msg := crossSiteReject(r, hash != ""); msg != "" {
			sendJSON(w, http.StatusForbidden, map[string]any{"error": msg})
			return
		}
		if hash == "" {
			next(w, r)
			return
		}
		if !checkBearer(r, hash) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="aidros"`)
			sendJSON(w, http.StatusUnauthorized, map[string]any{"error": "non autorisé"})
			return
		}
		next(w, r)
	}
}

func checkBearer(r *http.Request, wantHash string) bool {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		got := hashWebKey(strings.TrimSpace(h[len("Bearer "):]))
		if subtle.ConstantTimeCompare([]byte(got), []byte(wantHash)) == 1 {
			return true
		}
	}
	return false
}

func cmdSetWebKey(args []string) error {
	var key string
	switch {
	case len(args) == 0:
		buf := make([]byte, 24)
		if _, err := io.ReadFull(rand.Reader, buf); err != nil {
			return err
		}
		key = "ajean-web-" + hex.EncodeToString(buf)
		fmt.Printf("%s clé générée : %s\n", green("[ok]"), bold(key))
	case args[0] == "" || args[0] == "off" || args[0] == "none":
		key = ""
	default:
		key = strings.TrimSpace(args[0])
	}
	if err := storeWebKey(key); err != nil {
		return err
	}
	if key == "" {
		fmt.Printf("%s clé de pilotage supprimée — l'API web n'est plus protégée\n", yellow("[info]"))
		return nil
	}
	fmt.Printf("%s clé de pilotage enregistrée\n", green("[ok]"))
	fmt.Printf("       les clients doivent envoyer : %s\n", dim("Authorization: Bearer "+key))
	fmt.Printf("       (relance 'aidros web' si le serveur web tourne déjà — non requis, lu à chaud)\n")
	return nil
}

func crossSiteReject(r *http.Request, keyed bool) string {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return "requête d'un site tiers refusée"
	}
	if o := r.Header.Get("Origin"); o != "" && o != "null" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return "origine non autorisée : " + o
		}
	} else if o == "null" {
		return "origine non autorisée"
	}
	if !keyed && !localHostName(r.Host) {
		return "hôte « " + r.Host + " » non autorisé sans clé de pilotage — définis-en une (aidros set-web-key) pour accéder à l'interface par ce nom"
	}
	return ""
}

func localHostName(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = strings.ToLower(strings.Trim(h, "[]."))
	if h == "" || net.ParseIP(h) != nil || !strings.Contains(h, ".") {
		return true
	}
	for _, suf := range []string{".localhost", ".local", ".lan", ".home", ".internal", ".home.arpa", ".localdomain"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	if me, err := os.Hostname(); err == nil && me != "" {
		me = strings.ToLower(me)
		if h == me || strings.HasPrefix(h, me+".") {
			return true
		}
	}
	return false
}
