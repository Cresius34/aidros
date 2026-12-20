package aidros

import (
	"net"
	"net/url"
	"time"
)

func remoteEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return false
	}
	if ip := net.ParseIP(h); ip != nil {
		return !ip.IsLoopback() && !ip.IsUnspecified()
	}
	return true
}

func measuredGenRate(endpoint string, gen int, tReq, tFirst, tLast time.Time) float64 {
	if gen <= 1 || tFirst.IsZero() {
		return 0
	}
	if remoteEndpoint(endpoint) {
		if sec := tLast.Sub(tReq).Seconds(); sec > 0 {
			return float64(gen) / sec
		}
		return 0
	}
	if sec := tLast.Sub(tFirst).Seconds(); sec > 0 {
		return float64(gen-1) / sec
	}
	return 0
}
