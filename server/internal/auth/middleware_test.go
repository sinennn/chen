package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret"

func claims(overrides jwt.MapClaims) jwt.MapClaims {
	c := jwt.MapClaims{
		"sub":  "user-123",
		"aud":  "authenticated",
		"role": "authenticated",
		"exp":  time.Now().Add(time.Hour).Unix(),
	}
	for k, v := range overrides {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	return c
}

func hsToken(t *testing.T, secret string, c jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func run(t *testing.T, token string) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/", JWTMiddleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestJWTMiddlewareHS256(t *testing.T) {
	t.Setenv("SUPABASE_JWT_SECRET", testSecret)
	t.Setenv("SUPABASE_URL", "")

	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims(nil)).SignedString(jwt.UnsafeAllowNoneSignatureType)

	cases := []struct {
		name  string
		token string
		want  int
	}{
		{"valid", hsToken(t, testSecret, claims(nil)), http.StatusOK},
		{"missing", "", http.StatusUnauthorized},
		{"forged signature", hsToken(t, "attacker", claims(nil)), http.StatusUnauthorized},
		{"alg none", none, http.StatusUnauthorized},
		{"expired", hsToken(t, testSecret, claims(jwt.MapClaims{"exp": time.Now().Add(-time.Minute).Unix()})), http.StatusUnauthorized},
		{"no exp", hsToken(t, testSecret, claims(jwt.MapClaims{"exp": nil})), http.StatusUnauthorized},
		{"wrong audience", hsToken(t, testSecret, claims(jwt.MapClaims{"aud": "other"})), http.StatusUnauthorized},
		{"anon role", hsToken(t, testSecret, claims(jwt.MapClaims{"role": "anon"})), http.StatusUnauthorized},
		{"no subject", hsToken(t, testSecret, claims(jwt.MapClaims{"sub": nil})), http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(t, tc.token); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestJWTMiddlewareES256ViaJWKS(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1", "kty": "EC", "crv": "P-256",
			"x": enc.EncodeToString(priv.X.FillBytes(make([]byte, 32))),
			"y": enc.EncodeToString(priv.Y.FillBytes(make([]byte, 32))),
		}}})
	}))
	defer srv.Close()

	t.Setenv("SUPABASE_JWT_SECRET", "")
	t.Setenv("SUPABASE_URL", srv.URL)

	sign := func(kid string, key *ecdsa.PrivateKey) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims(nil))
		tok.Header["kid"] = kid
		s, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if got := run(t, sign("k1", priv)); got != http.StatusOK {
		t.Fatalf("valid ES256: got %d", got)
	}
	if got := run(t, sign("k1", other)); got != http.StatusUnauthorized {
		t.Fatalf("wrong key: got %d", got)
	}
	if got := run(t, sign("missing", priv)); got != http.StatusUnauthorized {
		t.Fatalf("unknown kid: got %d", got)
	}
	// HS256 must not be accepted when no shared secret is configured.
	if got := run(t, hsToken(t, "", claims(nil))); got != http.StatusUnauthorized {
		t.Fatalf("HS256 without secret: got %d", got)
	}
}
