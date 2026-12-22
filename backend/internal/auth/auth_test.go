package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

func validConfig() Config {
	return Config{Mode: "cognito", Issuer: "https://cognito-idp.eu-north-1.amazonaws.com/eu-north-1_Test", ClientID: "testclient", Domain: "https://kioskgo.auth.eu-north-1.amazoncognito.com"}
}


func signed(t *testing.T, key *rsa.PrivateKey, claims map[string]any, kid string) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	object, err := signer.Sign(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := object.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func claims() map[string]any {
	return map[string]any{"iss": validConfig().Issuer, "sub": "user-123", "client_id": "testclient", "token_use": "access", "exp": time.Now().Add(5 * time.Minute).Unix(), "iat": time.Now().Unix()}
}

func TestVerifyAccessToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	a := newWithKeys(validConfig(), &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}})
	tests := []struct {
		name, field string
		value       any
	}{
		{"issuer", "iss", "https://other.example.com"},
		{"client", "client_id", "another-client"},
		{"ID token", "token_use", "id"},
		{"missing token use", "token_use", nil},
		{"expired", "exp", time.Now().Add(-time.Minute).Unix()},
		{"missing expiration", "exp", nil},
		{"missing user", "sub", ""},
	}
	if err := a.Verify(context.Background(), signed(t, key, claims(), "test")); err != nil {
		t.Fatalf("valid access token: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := claims()
			c[tt.field] = tt.value
			if err := a.Verify(context.Background(), signed(t, key, c, "test")); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	for _, raw := range []string{"", "broken", signed(t, other, claims(), "test"), "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-123"}`)) + "."} {
		if err := a.Verify(context.Background(), raw); err == nil {
			t.Fatal("malformed/unsigned/forged token accepted")
		}
	}
}

func TestRemoteKeysCacheAndRotation(t *testing.T) {
	first, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	second, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var rotated atomic.Bool
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		key, kid := &first.PublicKey, "first"
		if rotated.Load() {
			key, kid = &second.PublicKey, "second"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key, KeyID: kid, Algorithm: "RS256", Use: "sig"}}})
	}))
	defer server.Close()
	a := newWithKeys(validConfig(), oidc.NewRemoteKeySet(context.Background(), server.URL))
	for i := 0; i < 2; i++ {
		if err := a.Verify(context.Background(), signed(t, first, claims(), "first")); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("key cache: got %d fetches, want 1", calls.Load())
	}
	rotated.Store(true)
	if err := a.Verify(context.Background(), signed(t, second, claims(), "second")); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("rotation: got %d fetches, want 2", calls.Load())
	}
	server.Close()
	if err := a.Verify(context.Background(), signed(t, second, claims(), "second")); err != nil {
		t.Fatalf("cached key must work during outage: %v", err)
	}
	if err := a.Verify(context.Background(), signed(t, first, claims(), "unknown")); err == nil {
		t.Fatal("uncached key accepted during outage")
	}
}

func TestConfigurationFailsClosed(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", ":8080", "localhost:8080", "192.168.1.2:8080"} {
		if _, err := New(context.Background(), Config{Mode: "local", ListenAddr: addr}); err == nil {
			t.Fatalf("local mode accepted %q", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		if _, err := New(context.Background(), Config{Mode: "local", ListenAddr: addr}); err != nil {
			t.Fatal(err)
		}
	}
	bad := []Config{{}, {Mode: "other"}, {Mode: "cognito"}, {Mode: "local", ListenAddr: "127.0.0.1:8080", ClientID: "ambiguous"}}
	cfg := validConfig()
	cfg.Issuer = "http://localhost/pool"
	bad = append(bad, cfg)
	cfg = validConfig()
	cfg.Domain = "https://example.com/path"
	bad = append(bad, cfg)
	cfg = validConfig()
	cfg.Domain = "http://example.com"
	bad = append(bad, cfg)
	for _, cfg := range bad {
		if _, err := New(context.Background(), cfg); err == nil {
			t.Fatalf("bad configuration accepted: %+v", cfg)
		}
	}
	if _, err := New(context.Background(), validConfig()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"AUTH_MODE", "COGNITO_ISSUER", "COGNITO_CLIENT_ID", "COGNITO_DOMAIN"} {
		t.Setenv(key, "")
	}
	if _, err := New(context.Background(), FromEnv("127.0.0.1:8080")); err == nil {
		t.Fatal("missing config must not disable auth")
	}
}
