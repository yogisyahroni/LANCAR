package provider

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	dokuTokenPath = "/authorization/v1/access-token/b2b"
	dokuWIBOffset = 7 * time.Hour
)

var dokuExternalCounter atomic.Uint64

// dokuTimestamp renders the SNAP timestamp in Asia/Jakarta (+07:00), matching
// the DOKU requirement YYYY-MM-DDTHH:mm:ss+07:00.
func dokuTimestamp(now time.Time) string {
	return now.In(time.FixedZone("WIB", int(dokuWIBOffset/time.Second))).Format("2006-01-02T15:04:05+07:00")
}

// dokuExternalID produces a numeric id unique enough per day for X-EXTERNAL-ID.
func dokuExternalID(now time.Time) string {
	seq := dokuExternalCounter.Add(1) % 1000
	return fmt.Sprintf("%d%03d", now.UnixMilli(), seq)
}

func dokuEnvOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// dokuPrivateKeyLocked loads the RSA key used for B2B token signing. It is
// cached with its error so repeated misconfiguration stays fail-closed.
func (d *DokuProvider) dokuPrivateKeyLocked() (*rsa.PrivateKey, error) {
	if d.payoutKeyDone {
		return d.payoutKey, d.payoutKeyErr
	}
	d.payoutKeyDone = true
	raw := strings.TrimSpace(os.Getenv("DOKU_PRIVATE_KEY"))
	if raw == "" {
		path := strings.TrimSpace(os.Getenv("DOKU_PRIVATE_KEY_PATH"))
		if path == "" {
			d.payoutKeyErr = errors.New("DOKU_PRIVATE_KEY_PATH or DOKU_PRIVATE_KEY is required for DOKU payout")
			return nil, d.payoutKeyErr
		}
		data, err := os.ReadFile(path)
		if err != nil {
			d.payoutKeyErr = fmt.Errorf("read DOKU private key file: %w", err)
			return nil, d.payoutKeyErr
		}
		raw = string(data)
	}
	raw = strings.ReplaceAll(raw, `\n`, "\n")
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		d.payoutKeyErr = errors.New("DOKU private key is not valid PEM")
		return nil, d.payoutKeyErr
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			d.payoutKeyErr = errors.New("DOKU private key must be RSA")
			return nil, d.payoutKeyErr
		}
		d.payoutKey = rsaKey
		return d.payoutKey, nil
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		d.payoutKey = rsaKey
		return d.payoutKey, nil
	}
	d.payoutKeyErr = errors.New("DOKU private key must be PKCS8 or PKCS1 RSA")
	return nil, d.payoutKeyErr
}

// dokuB2BToken returns a cached B2B access token, acquiring one when expired.
func (d *DokuProvider) dokuB2BToken(ctx context.Context) (string, error) {
	d.payoutMu.Lock()
	defer d.payoutMu.Unlock()
	if d.payoutToken != "" && time.Now().Before(d.payoutExpires) {
		return d.payoutToken, nil
	}
	key, err := d.dokuPrivateKeyLocked()
	if err != nil {
		return "", err
	}
	timestamp := dokuTimestamp(time.Now())
	digest := sha256.Sum256([]byte(d.clientID + "|" + timestamp))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign DOKU B2B token request: %w", err)
	}
	body := []byte(`{"grantType":"client_credentials"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+dokuTokenPath, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CLIENT-KEY", d.clientID)
	req.Header.Set("X-TIMESTAMP", timestamp)
	req.Header.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(signature))
	resp, err := d.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("doku token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	var out struct {
		ResponseCode    string `json:"responseCode"`
		ResponseMessage string `json:"responseMessage"`
		AccessToken     string `json:"accessToken"`
		ExpiresIn       any    `json:"expiresIn"`
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 ||
		(out.ResponseCode != "" && out.ResponseCode != "2007300") ||
		strings.TrimSpace(out.AccessToken) == "" {
		return "", fmt.Errorf("doku token rejected (http %d, code %s): %s",
			resp.StatusCode, out.ResponseCode, strings.TrimSpace(out.ResponseMessage))
	}
	expires := dokuExpiresSeconds(out.ExpiresIn)
	margin := 60 * time.Second
	if expires <= margin {
		margin = expires / 4
	}
	d.payoutToken = out.AccessToken
	d.payoutExpires = time.Now().Add(expires - margin)
	return d.payoutToken, nil
}

func dokuExpiresSeconds(value any) time.Duration {
	seconds := 900
	switch v := value.(type) {
	case float64:
		if v > 0 {
			seconds = int(v)
		}
	case string:
		var parsed int
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &parsed); err == nil && parsed > 0 {
			seconds = parsed
		}
	}
	return time.Duration(seconds) * time.Second
}

// dokuSnapPost signs and sends one SNAP request. sent reports whether the HTTP
// request left the process, so callers can treat transport failures as
// ambiguous instead of definite rejections.
func (d *DokuProvider) dokuSnapPost(ctx context.Context, path string, payload any) (status int, raw []byte, sent bool, err error) {
	token, err := d.dokuB2BToken(ctx)
	if err != nil {
		return 0, nil, false, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, false, err
	}
	now := time.Now()
	timestamp := dokuTimestamp(now)
	digest := sha256.Sum256(body)
	stringToSign := "POST:" + path + ":" + token + ":" +
		strings.ToLower(hex.EncodeToString(digest[:])) + ":" + timestamp
	mac := hmac.New(sha512.New, []byte(d.secret))
	_, _ = mac.Write([]byte(stringToSign))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-TIMESTAMP", timestamp)
	req.Header.Set("X-PARTNER-ID", d.clientID)
	req.Header.Set("X-EXTERNAL-ID", dokuExternalID(now))
	req.Header.Set("CHANNEL-ID", dokuEnvOr("DOKU_PAYOUT_CHANNEL_ID", "H2H"))
	req.Header.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, nil, true, fmt.Errorf("doku snap request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err = io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return resp.StatusCode, nil, true, fmt.Errorf("read doku snap response: %w", err)
	}
	return resp.StatusCode, raw, true, nil
}
