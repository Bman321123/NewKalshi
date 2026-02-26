package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"strconv"
	"time"
)

// SignRequest produces KALSHI-ACCESS-SIGNATURE for the given method and path.
// Path must be the path without query string (e.g. /trade-api/v2/events).
// Timestamp is Unix milliseconds; if 0, current time is used.
func SignRequest(privateKey *rsa.PrivateKey, timestamp int64, method, path string) (string, error) {
	if timestamp == 0 {
		timestamp = time.Now().UnixMilli()
	}
	msg := strconv.FormatInt(timestamp, 10) + method + path
	digest := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPSS(rand.Reader, privateKey, crypto.SHA256, digest[:], &rsa.PSSOptions{
		SaltLength: rsa.PSSSaltLengthEqualsHash,
	})
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// LoadPrivateKeyFromPEM parses a PEM-encoded RSA private key.
// Use the value of KALSHI_PRIVATE_KEY from .env (may be multi-line; replace \n with newline if needed).
func LoadPrivateKeyFromPEM(pemBlock []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBlock)
	if block == nil {
		return nil, fmt.Errorf("no PEM block found")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		// Try PKCS8
		k, e := x509.ParsePKCS8PrivateKey(block.Bytes)
		if e != nil {
			return nil, err
		}
		var ok bool
		key, ok = k.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("key is not RSA")
		}
		return key, nil
	}
	return key, nil
}
