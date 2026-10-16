package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// jwksCache holds the Supabase project's public signing keys (used when the
// project signs access tokens with asymmetric keys instead of the legacy
// shared HS256 secret). Keys are fetched lazily and refreshed when a token
// references an unknown key id, at most once per jwksMinRefresh.
type jwksCache struct {
	url string

	mu          sync.RWMutex
	keys        map[string]crypto.PublicKey
	lastFetched time.Time
}

const jwksMinRefresh = 1 * time.Minute

var httpClient = &http.Client{Timeout: 5 * time.Second}

func newJWKSCache(supabaseURL string) *jwksCache {
	base := strings.TrimRight(strings.TrimSpace(supabaseURL), "/")
	if base == "" {
		return nil
	}
	return &jwksCache{url: base + "/auth/v1/.well-known/jwks.json"}
}

func (j *jwksCache) key(kid string) (crypto.PublicKey, error) {
	j.mu.RLock()
	k, ok := j.keys[kid]
	stale := time.Since(j.lastFetched) > jwksMinRefresh
	j.mu.RUnlock()
	if ok {
		return k, nil
	}
	if !stale && j.keys != nil {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}

	if err := j.refresh(); err != nil {
		return nil, err
	}

	j.mu.RLock()
	defer j.mu.RUnlock()
	if k, ok := j.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("unknown signing key %q", kid)
}

func (j *jwksCache) refresh() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.keys != nil && time.Since(j.lastFetched) < jwksMinRefresh {
		return nil
	}
	j.lastFetched = time.Now()

	resp, err := httpClient.Get(j.url)
	if err != nil {
		return fmt.Errorf("fetch jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch jwks: status %d", resp.StatusCode)
	}

	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("decode jwks: %w", err)
	}

	keys := make(map[string]crypto.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		switch k.Kty {
		case "EC":
			if k.Crv != "P-256" {
				continue
			}
			x, errX := base64.RawURLEncoding.DecodeString(k.X)
			y, errY := base64.RawURLEncoding.DecodeString(k.Y)
			if errX != nil || errY != nil {
				continue
			}
			keys[k.Kid] = &ecdsa.PublicKey{
				Curve: elliptic.P256(),
				X:     new(big.Int).SetBytes(x),
				Y:     new(big.Int).SetBytes(y),
			}
		case "RSA":
			n, errN := base64.RawURLEncoding.DecodeString(k.N)
			e, errE := base64.RawURLEncoding.DecodeString(k.E)
			if errN != nil || errE != nil {
				continue
			}
			keys[k.Kid] = &rsa.PublicKey{
				N: new(big.Int).SetBytes(n),
				E: int(new(big.Int).SetBytes(e).Int64()),
			}
		}
	}
	j.keys = keys
	return nil
}
