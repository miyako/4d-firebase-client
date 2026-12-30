package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	tokenEndpoint     = "https://oauth2.googleapis.com/token"
	secureTokenPrefix = "https://securetoken.googleapis.com/v1/token?key="
	databaseScope     = "https://www.googleapis.com/auth/firebase.database https://www.googleapis.com/auth/userinfo.email"
)

type authObject struct {
	Kind            string `json:"kind"`
	CredentialsFile string `json:"credentialsFile,omitempty"`
	IDToken         string `json:"idToken,omitempty"`
	ExpiresAt       string `json:"expiresAt,omitempty"`
	Refresh         bool   `json:"refresh,omitempty"`
	RefreshToken    string `json:"refreshToken,omitempty"`
	APIKey          string `json:"apiKey,omitempty"`
}

type serviceAccount struct {
	Type         string `json:"type"`
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
	TokenURI     string `json:"token_uri"`
}

type tokenCache struct {
	mu      sync.Mutex
	token   string
	expires time.Time
}

type tokenProvider struct {
	auth authObject
	cache tokenCache
	// refreshIDToken asks the 4D host for a new token via authRefreshRequest.
	refreshIDToken func(reason string) (string, string, error)
}

func (p *tokenProvider) token(reason string) (string, error) {
	switch p.auth.Kind {
	case "none":
		return "", nil
	case "idToken":
		if p.auth.Refresh && p.auth.ExpiresAt != "" && p.refreshIDToken != nil {
			if expiry, err := time.Parse(time.RFC3339, p.auth.ExpiresAt); err == nil {
				if time.Until(expiry) < 5*time.Minute || reason == "revoked" {
					token, expires, err := p.refreshIDToken(reason)
					if err != nil {
						return "", err
					}
					p.auth.IDToken = token
					if expires != "" {
						p.auth.ExpiresAt = expires
					}
				}
			}
		}
		if p.auth.IDToken == "" {
			return "", errors.New("empty idToken")
		}
		return p.auth.IDToken, nil
	case "refreshToken":
		p.cache.mu.Lock()
		defer p.cache.mu.Unlock()
		if p.cache.token != "" && time.Until(p.cache.expires) > 5*time.Minute {
			return p.cache.token, nil
		}
		return p.exchangeRefreshTokenLocked()
	case "serviceAccount":
		p.cache.mu.Lock()
		defer p.cache.mu.Unlock()
		if p.cache.token != "" && time.Until(p.cache.expires) > 5*time.Minute {
			return p.cache.token, nil
		}
		return p.exchangeServiceAccountLocked()
	default:
		return "", errors.New("unsupported auth kind")
	}
}

func (p *tokenProvider) exchangeServiceAccountLocked() (string, error) {
	if p.auth.CredentialsFile == "" {
		return "", errors.New("credentialsFile is required")
	}
	data, err := os.ReadFile(p.auth.CredentialsFile)
	if err != nil {
		return "", errors.New("service account file could not be read")
	}
	var account serviceAccount
	if err := json.Unmarshal(data, &account); err != nil {
		return "", errors.New("service account file is invalid")
	}
	if account.Type != "service_account" || account.ClientEmail == "" || account.PrivateKey == "" || account.PrivateKeyID == "" {
		return "", errors.New("service account file is missing required fields")
	}
	if account.TokenURI != tokenEndpoint {
		return "", errors.New("service account token_uri is not the fixed Google endpoint")
	}
	block, _ := pem.Decode([]byte(account.PrivateKey))
	if block == nil {
		return "", errors.New("service account private_key is not PEM")
	}
	parseErr := error(nil)
	var key *rsa.PrivateKey
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return "", errors.New("service account private_key is not RSA")
		}
		key = rsaKey
	} else if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = rsaKey
	} else {
		parseErr = err
	}
	if key == nil {
		return "", fmt.Errorf("service account private_key could not be parsed: %v", parseErr)
	}
	now := time.Now().Unix()
	header := map[string]any{"alg": "RS256", "typ": "JWT", "kid": account.PrivateKeyID}
	claims := map[string]any{
		"iss": account.ClientEmail, "sub": account.ClientEmail, "aud": tokenEndpoint,
		"scope": databaseScope, "iat": now, "exp": now + 3600,
	}
	headerJSON, _ := json.Marshal(header)
	claimsJSON, _ := json.Marshal(claims)
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", errors.New("service account JWT could not be signed")
	}
	assertion := unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	token, expiresIn, err := postToken(tokenEndpoint, form)
	if err != nil {
		return "", err
	}
	p.cache.token = token
	p.cache.expires = time.Now().Add(time.Duration(expiresIn) * time.Second)
	return token, nil
}

func (p *tokenProvider) exchangeRefreshTokenLocked() (string, error) {
	if p.auth.RefreshToken == "" || p.auth.APIKey == "" {
		return "", errors.New("refreshToken and apiKey are required")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {p.auth.RefreshToken}}
	body, err := postForm(secureTokenPrefix+url.QueryEscape(p.auth.APIKey), form)
	if err != nil {
		return "", err
	}
	var parsed struct {
		IDToken   string `json:"id_token"`
		ExpiresIn string `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.IDToken == "" {
		return "", errors.New("refresh token exchange returned no id_token")
	}
	expires := 3600
	fmt.Sscanf(parsed.ExpiresIn, "%d", &expires)
	p.cache.token = parsed.IDToken
	p.cache.expires = time.Now().Add(time.Duration(expires) * time.Second)
	return parsed.IDToken, nil
}

func postToken(endpoint string, form url.Values) (string, int, error) {
	body, err := postForm(endpoint, form)
	if err != nil {
		return "", 0, err
	}
	var parsed struct {
		AccessToken string      `json:"access_token"`
		ExpiresIn   json.Number `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.AccessToken == "" {
		return "", 0, errors.New("token endpoint returned no access_token")
	}
	expires, _ := parsed.ExpiresIn.Int64()
	if expires <= 0 {
		expires = 3600
	}
	return parsed.AccessToken, int(expires), nil
}

func postForm(endpoint string, form url.Values) ([]byte, error) {
	request, err := http.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("token endpoint request failed")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, errors.New("token endpoint response could not be read")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, errors.New("token endpoint rejected the credentials")
	}
	return bytes.TrimSpace(data), nil
}
