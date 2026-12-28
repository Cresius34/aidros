package aidros

import (
	"encoding/json"
	"errors"
)

var errStoreLocked = errors.New("valeur chiffrée, mémoire verrouillée")

func putStoreBytes(bucket, key string, plain []byte) error {
	out, err := encodeMemContent(plain)
	if err != nil {
		return errStoreLocked
	}
	return putBytes(bucket, key, out)
}

func getStoreBytes(bucket, key string) ([]byte, bool) {
	raw := getBytes(bucket, key)
	if len(raw) == 0 {
		return nil, false
	}
	dec, err := decodeMemContent(raw)
	if err != nil {
		return nil, false
	}
	return dec, true
}

func getStoreBytesErr(bucket, key string) ([]byte, error) {
	raw, err := getBytesErr(bucket, key)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	dec, err := decodeMemContent(raw)
	if err != nil {
		return nil, nil
	}
	return dec, nil
}

func putStoreJSON(bucket, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return putStoreBytes(bucket, key, b)
}

func getStoreJSON(bucket, key string, dst any) bool {
	b, ok := getStoreBytes(bucket, key)
	if !ok {
		return false
	}
	return json.Unmarshal(b, dst) == nil
}

func reencryptBucket(bucket string) error {
	for k, v := range allKV(bucket) {
		raw := []byte(v)
		if looksEncrypted(raw) {
			if hasCurrentMemPageMagic(raw) {
				continue
			}
			plain, err := decodeMemContent(raw)
			if err != nil {
				return err
			}
			dek, err := currentDEK()
			if err != nil {
				return err
			}
			enc, err := encPage(dek, plain)
			if err != nil {
				return err
			}
			if err := putBytes(bucket, k, enc); err != nil {
				return err
			}
			back, err := decPage(dek, getBytes(bucket, k))
			if err != nil || string(back) != string(plain) {
				return errors.New("vérification post-migration échouée pour " + bucket + "/" + k)
			}
			continue
		}
		if err := putStoreBytes(bucket, k, raw); err != nil {
			return err
		}
		back, ok := getStoreBytes(bucket, k)
		if !ok || string(back) != v {
			return errors.New("vérification post-chiffrement échouée pour " + bucket + "/" + k)
		}
	}
	return nil
}

func bucketFullyEncrypted(bucket string) bool {
	for _, v := range allKV(bucket) {
		if v != "" && !looksEncrypted([]byte(v)) {
			return false
		}
	}
	return true
}

var encryptedBuckets = []string{bkChat, bkChatHist, bkChatMeta, bkChatSearch, bkTracker}

func reencryptChatStores() error {
	for _, b := range encryptedBuckets {
		if err := reencryptBucket(b); err != nil {
			return err
		}
	}
	return nil
}

type unreadableValue struct {
	Bucket string `json:"bucket"`
	Key    string `json:"key"`
	Blob   []byte `json:"blob"`
	Error  string `json:"error"`
}

func decryptChatStoresSkipping() ([]unreadableValue, error) {
	var bad []unreadableValue
	for _, b := range encryptedBuckets {
		u, err := decryptBucket(b)
		if err != nil {
			return bad, err
		}
		bad = append(bad, u...)
	}
	return bad, nil
}

func decryptBucket(bucket string) ([]unreadableValue, error) {
	var bad []unreadableValue
	for k, v := range allKV(bucket) {
		raw := []byte(v)
		if !looksEncrypted(raw) {
			continue
		}
		plain, err := decodeMemContent(raw)
		if err != nil {
			bad = append(bad, unreadableValue{Bucket: bucket, Key: k, Blob: raw, Error: err.Error()})
			continue
		}
		if err := putBytes(bucket, k, plain); err != nil {
			return bad, err
		}
	}
	return bad, nil
}
