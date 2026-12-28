package aidros

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	memDEKLen   = 32
	memNonceLen = 12
	memSaltLen  = 16
)

const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 1
)

var (
	memPageMagic       = []byte("AIDROSMEMv2")
	memPageMagicLegacy = []byte("AJEANMEMv1")
)

var errNotEncrypted = errors.New("contenu non chiffré (magic absent)")

func randBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return nil, fmt.Errorf("source aléatoire indisponible : %w", err)
	}
	return b, nil
}

func deriveKEK(password string, salt []byte, t, m uint32, p uint8) []byte {
	if t == 0 {
		t = argonTime
	}
	if m == 0 {
		m = argonMemory
	}
	if p == 0 {
		p = argonThreads
	}
	return argon2.IDKey([]byte(password), salt, t, m, p, memDEKLen)
}

func gcmSeal(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := memNewGCM(key)
	if err != nil {
		return nil, err
	}
	nonce, err := randBytes(memNonceLen)
	if err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, aad)
	out := make([]byte, 0, len(nonce)+len(ct))
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

func gcmOpen(key, blob, aad []byte) ([]byte, error) {
	gcm, err := memNewGCM(key)
	if err != nil {
		return nil, err
	}
	if len(blob) < memNonceLen {
		return nil, errors.New("blob trop court")
	}
	nonce, ct := blob[:memNonceLen], blob[memNonceLen:]
	pt, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, fmt.Errorf("déchiffrement refusé (clé erronée ou donnée altérée) : %w", err)
	}
	return pt, nil
}

func memNewGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != memDEKLen {
		return nil, fmt.Errorf("clé de %d octets, %d attendus", len(key), memDEKLen)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func encPage(dek, plaintext []byte) ([]byte, error) {
	sealed, err := gcmSeal(dek, plaintext, memPageMagic)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(memPageMagic)+len(sealed))
	out = append(out, memPageMagic...)
	out = append(out, sealed...)
	return out, nil
}

func memPageMagicOf(blob []byte) ([]byte, bool) {
	for _, magic := range [][]byte{memPageMagic, memPageMagicLegacy} {
		if bytes.HasPrefix(blob, magic) {
			return magic, true
		}
	}
	return nil, false
}

func hasCurrentMemPageMagic(blob []byte) bool {
	return bytes.HasPrefix(blob, memPageMagic)
}

func decPage(dek, blob []byte) ([]byte, error) {
	magic, ok := memPageMagicOf(blob)
	if !ok {
		return nil, errNotEncrypted
	}
	return gcmOpen(dek, blob[len(magic):], magic)
}

func looksEncrypted(blob []byte) bool {
	_, ok := memPageMagicOf(blob)
	return ok
}

func memCryptoSelfTest() error {
	dek, err := randBytes(memDEKLen)
	if err != nil {
		return err
	}
	sample := []byte("aidros auto-test — éàçùô — 0123456789 — ✔")

	enc, err := encPage(dek, sample)
	if err != nil {
		return fmt.Errorf("auto-test chiffrement page : %w", err)
	}
	dec, err := decPage(dek, enc)
	if err != nil {
		return fmt.Errorf("auto-test déchiffrement page : %w", err)
	}
	if !bytes.Equal(dec, sample) {
		return errors.New("auto-test : round-trip page incohérent")
	}
	badKey, _ := randBytes(memDEKLen)
	if _, err := decPage(badKey, enc); err == nil {
		return errors.New("auto-test : une clé erronée a déchiffré (GCM cassé ?!)")
	}

	salt, err := randBytes(memSaltLen)
	if err != nil {
		return err
	}
	kek := deriveKEK("mot-de-passe-auto-test", salt, argonTime, argonMemory, argonThreads)
	box, err := gcmSeal(kek, dek, []byte("ajean-vault-selftest"))
	if err != nil {
		return fmt.Errorf("auto-test wrap DEK : %w", err)
	}
	got, err := gcmOpen(kek, box, []byte("ajean-vault-selftest"))
	if err != nil {
		return fmt.Errorf("auto-test unwrap DEK : %w", err)
	}
	if !bytes.Equal(got, dek) {
		return errors.New("auto-test : DEK déballée ≠ DEK d'origine")
	}
	return nil
}
