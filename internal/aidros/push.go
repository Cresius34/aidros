package aidros

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

func fmtDurFR(d time.Duration) string {
	secs := int(d.Round(time.Second).Seconds())
	if secs < 0 {
		secs = 0
	}
	h, m, s := secs/3600, (secs%3600)/60, secs%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d h %02d mn", h, m)
	case m > 0:
		return fmt.Sprintf("%d mn %02ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

const (
	stPushVAPIDPriv = "push_vapid_priv"
	stPushVAPIDPub  = "push_vapid_pub"
	stPushSubs      = "push_subs"
	stPushTurnTag   = "aidros-turn"
)

type pushSub struct {
	Endpoint string       `json:"endpoint"`
	Keys     webpush.Keys `json:"keys"`
}

var vapidMu sync.Mutex

func vapidKeys() (priv, pub string, err error) {
	vapidMu.Lock()
	defer vapidMu.Unlock()
	priv = getStr(bkState, stPushVAPIDPriv)
	pub = getStr(bkState, stPushVAPIDPub)
	if priv != "" && pub != "" {
		return priv, pub, nil
	}
	priv, pub, err = webpush.GenerateVAPIDKeys()
	if err != nil {
		return "", "", err
	}
	if err = putStr(bkState, stPushVAPIDPriv, priv); err != nil {
		return "", "", err
	}
	if err = putStr(bkState, stPushVAPIDPub, pub); err != nil {
		return "", "", err
	}
	return priv, pub, nil
}

var subsMu sync.Mutex

func loadSubs() []pushSub {
	var subs []pushSub
	getJSON(bkState, stPushSubs, &subs)
	return subs
}

func saveSubs(subs []pushSub) error { return putJSON(bkState, stPushSubs, subs) }

func addSub(s pushSub) error {
	if s.Endpoint == "" {
		return nil
	}
	subsMu.Lock()
	defer subsMu.Unlock()
	subs := loadSubs()
	for i, x := range subs {
		if x.Endpoint == s.Endpoint {
			subs[i] = s
			return saveSubs(subs)
		}
	}
	subs = append(subs, s)
	return saveSubs(subs)
}

func removeSub(endpoint string) {
	if endpoint == "" {
		return
	}
	subsMu.Lock()
	defer subsMu.Unlock()
	subs := loadSubs()
	out := subs[:0]
	for _, x := range subs {
		if x.Endpoint != endpoint {
			out = append(out, x)
		}
	}
	_ = saveSubs(out)
}

type pushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag"`
}

func hasPushSubs() bool { return len(loadSubs()) > 0 }

func sendPushToAll(title, body string) {
	subs := loadSubs()
	if len(subs) == 0 {
		fmt.Printf("[push] fin de tour : aucun abonné enregistré (rien à envoyer)\n")
		return
	}
	priv, pub, err := vapidKeys()
	if err != nil {
		fmt.Printf("[push] clés VAPID indisponibles : %v\n", err)
		return
	}
	msg, _ := json.Marshal(pushPayload{Title: title, Body: body, Tag: stPushTurnTag})
	opts := &webpush.Options{
		Subscriber:      "mail@nathaninline.com",
		VAPIDPublicKey:  pub,
		VAPIDPrivateKey: priv,
		TTL:             120,
		Urgency:         webpush.UrgencyHigh,
	}
	fmt.Printf("[push] envoi à %d abonné(s)…\n", len(subs))
	for _, s := range subs {
		sub := &webpush.Subscription{Endpoint: s.Endpoint, Keys: s.Keys}
		resp, err := webpush.SendNotification(msg, sub, opts)
		if err != nil {
			fmt.Printf("[push] échec envoi (%s) : %v\n", endpointHost(s.Endpoint), err)
			continue
		}
		if resp.StatusCode >= 300 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			fmt.Printf("[push] refus %d (%s) : %s\n", resp.StatusCode, endpointHost(s.Endpoint), strings.TrimSpace(string(body)))
		} else {
			fmt.Printf("[push] accepté %d (%s)\n", resp.StatusCode, endpointHost(s.Endpoint))
		}
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			removeSub(s.Endpoint)
		}
		resp.Body.Close()
	}
}

func endpointHost(endpoint string) string { return pushEndpointHost(endpoint) }
