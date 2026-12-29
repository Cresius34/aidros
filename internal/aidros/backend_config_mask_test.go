package aidros

import "testing"

func TestMaskAPIKeyRefuseLesClesTropCourtes(t *testing.T) {
	cas := []struct {
		cle     string
		attendu string
	}{
		{cle: "", attendu: ""},
		{cle: "x", attendu: "…"},
		{cle: "xy", attendu: "…"},
		{cle: "xyz", attendu: "…yz"},
		{cle: "sk-ajean-0123456789abcdef", attendu: "sk-ajean-…cdef"},
	}
	for _, c := range cas {
		if obtenu := maskAPIKey(c.cle); obtenu != c.attendu {
			t.Fatalf("maskAPIKey(%q) = %q, attendu %q", c.cle, obtenu, c.attendu)
		}
	}
}
