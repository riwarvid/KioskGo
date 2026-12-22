
package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)


type Config struct {
	Mode       string `json:"mode"`
	Issuer     string `json:"issuer,omitempty"`
	ClientID   string `json:"client_id,omitempty"`
	Domain     string `json:"domain,omitempty"`
	ListenAddr string `json:"-"`
}

type Auth struct {
	config   Config
	verifier *oidc.IDTokenVerifier
}

func FromEnv(addr string) Config {
	mode := os.Getenv("AUTH_MODE")
	if mode == "" {
		mode = "cognito"
	}
	return Config{Mode: mode, ListenAddr: addr,
		Issuer: os.Getenv("COGNITO_ISSUER"), ClientID: os.Getenv("COGNITO_CLIENT_ID"),
		Domain: os.Getenv("COGNITO_DOMAIN")}
}

func New(ctx context.Context, cfg Config) (*Auth, error) {
	if cfg.Mode == "local" {

		host, _, err := net.SplitHostPort(cfg.ListenAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() {
			return nil, errors.New("AUTH_MODE=local kräver HTTP_ADDR med loopback-IP, exempelvis 127.0.0.1:8080")
		}
		if cfg.Issuer != "" || cfg.ClientID != "" || cfg.Domain != "" {
			return nil, errors.New("ta bort AUTH_MODE=local när Cognito konfigureras")
		}
		return &Auth{config: cfg}, nil
	}
	if cfg.Mode != "cognito" {
		return nil, errors.New("AUTH_MODE måste vara cognito eller local")
	}

	issuerPattern := `^https://cognito-idp\.([a-z]{2}(?:-[a-z]+)+-\d)\.amazonaws\.com(?:\.cn)?/([a-z]{2}(?:-[a-z]+)+-\d)_[A-Za-z0-9]+$`
	parts := regexp.MustCompile(issuerPattern).FindStringSubmatch(cfg.Issuer)
	if len(parts) != 3 || parts[1] != parts[2] || cfg.ClientID == "" || strings.TrimSpace(cfg.ClientID) != cfg.ClientID {
		return nil, errors.New("ange giltiga COGNITO_ISSUER och COGNITO_CLIENT_ID")
	}
	domain, err := url.Parse(cfg.Domain)
	if err != nil || domain.Scheme != "https" || domain.Hostname() == "" || domain.User != nil || domain.Port() != "" || domain.Path != "" || domain.RawQuery != "" || domain.Fragment != "" {
		return nil, errors.New("COGNITO_DOMAIN måste vara en HTTPS-origin utan avslutande snedstreck")
	}

	keyCtx := oidc.ClientContext(ctx, &http.Client{Timeout: 5 * time.Second})
	keys := oidc.NewRemoteKeySet(keyCtx, cfg.Issuer+"/.well-known/jwks.json")
	return newWithKeys(cfg, keys), nil
}

func newWithKeys(cfg Config, keys oidc.KeySet) *Auth {
	return &Auth{config: cfg, verifier: oidc.NewVerifier(cfg.Issuer, keys, &oidc.Config{
		SupportedSigningAlgs: []string{oidc.RS256},

		SkipClientIDCheck: true,
	})}
}

func (a *Auth) PublicConfig() Config { return a.config }

func (a *Auth) Verify(ctx context.Context, raw string) error {
	if a.config.Mode == "local" {
		return nil
	}
	token, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return err
	}
	var claims struct {
		ClientID string `json:"client_id"`
		TokenUse string `json:"token_use"`
	}
	if err := token.Claims(&claims); err != nil {
		return err
	}
	if claims.TokenUse != "access" || claims.ClientID != a.config.ClientID || token.Subject == "" {
		return errors.New("fel tokentyp, app-klient eller saknad användare")
	}
	return nil
}
