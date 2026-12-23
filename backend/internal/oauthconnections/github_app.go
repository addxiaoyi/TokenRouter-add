package oauthconnections

// GitHub App authentication: mint the short-lived RS256 app JWT and
// exchange it for an installation access token. The app private key is
// deployment configuration (never a user grant); it is held in memory
// only and never appears in errors or logs.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strconv"
	"strings"
	"time"
)

// GitHubApp holds an app id and its RSA private key.
type GitHubApp struct {
	core  httpCore
	appID string
	key   *rsa.PrivateKey
	base  string
}

// NewGitHubApp parses a PEM RSA private key (PKCS#1 or PKCS#8) for appID.
func NewGitHubApp(appID string, privateKeyPEM []byte, opts ...ClientOption) (*GitHubApp, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, errors.New("oauthconnections: GitHub App id is required")
	}
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return nil, errors.New("oauthconnections: GitHub App private key is not PEM")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = k
	} else if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("oauthconnections: GitHub App private key is not RSA")
		}
		key = rsaKey
	} else {
		return nil, errors.New("oauthconnections: cannot parse GitHub App private key")
	}
	if key.N.BitLen() < 2048 {
		return nil, errors.New("oauthconnections: GitHub App private key too small")
	}
	return &GitHubApp{core: newCore("github", opts), appID: appID, key: key,
		base: "https://api.github.com"}, nil
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// MintJWT creates the app JWT valid for ~9 minutes (GitHub caps at 10).
// iat is backdated 60s for clock skew, per GitHub guidance.
func (a *GitHubApp) MintJWT(now time.Time) (string, error) {
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(),
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": a.appID,
	})
	signingInput := b64url(header) + "." + b64url(claims)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", errors.New("oauthconnections: sign GitHub App JWT")
	}
	return signingInput + "." + b64url(sig), nil
}

// InstallationToken is an exchanged installation access token. String
// redacts the token so accidental logging does not leak it.
type InstallationToken struct {
	Token       string
	ExpiresAt   time.Time
	Permissions map[string]string
}

func (t InstallationToken) String() string {
	return "InstallationToken{Token:[redacted], ExpiresAt:" + t.ExpiresAt.Format(time.RFC3339) + "}"
}

// InstallationTokenOptions optionally narrows the token to specific
// repositories and/or a subset of the app's permissions.
type InstallationTokenOptions struct {
	RepositoryIDs []int64
	Permissions   map[string]string
}

// ExchangeInstallationToken trades the app JWT for an installation token
// (valid ~1 hour). The result can drive NewGitHubClient.
func (a *GitHubApp) ExchangeInstallationToken(ctx context.Context, installationID int64, opts InstallationTokenOptions) (InstallationToken, error) {
	if installationID <= 0 {
		return InstallationToken{}, errors.New("oauthconnections: invalid installation id")
	}
	jwt, err := a.MintJWT(time.Now())
	if err != nil {
		return InstallationToken{}, err
	}
	body := map[string]any{}
	if len(opts.RepositoryIDs) > 0 {
		body["repository_ids"] = opts.RepositoryIDs
	}
	if len(opts.Permissions) > 0 {
		body["permissions"] = opts.Permissions
	}
	var payload any
	if len(body) > 0 {
		payload = body
	}
	raw, err := joinURL(a.base, "app/installations/"+strconv.FormatInt(installationID, 10)+"/access_tokens")
	if err != nil {
		return InstallationToken{}, err
	}
	var resp struct {
		Token       string            `json:"token"`
		ExpiresAt   time.Time         `json:"expires_at"`
		Permissions map[string]string `json:"permissions"`
	}
	headers := map[string]string{
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}
	if err := a.core.doJSON(ctx, "POST", raw, "Bearer "+jwt, headers, payload, &resp); err != nil {
		return InstallationToken{}, err
	}
	if resp.Token == "" {
		return InstallationToken{}, errors.New("oauthconnections: GitHub returned an empty installation token")
	}
	return InstallationToken{Token: resp.Token, ExpiresAt: resp.ExpiresAt, Permissions: resp.Permissions}, nil
}
