package service

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAppleTokenVerifierAcceptsValidES256Token(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const kid = "test-apple-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"keys": []map[string]string{{
			"kid": kid,
			"kty": "EC",
			"use": "sig",
			"alg": "ES256",
			"crv": "P-256",
			"x":   jwkCoordinate(key.X.Bytes()),
			"y":   jwkCoordinate(key.Y.Bytes()),
		}}})
	}))
	defer server.Close()

	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss":            "https://appleid.apple.com",
		"aud":            "com.tembus.web",
		"sub":            "apple-subject-1",
		"email":          "relay@example.com",
		"email_verified": true,
		"nonce":          "nonce-1",
		"iat":            now.Unix(),
		"exp":            now.Add(5 * time.Minute).Unix(),
	})
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	verifier := NewAppleTokenVerifier([]string{"com.tembus.web"})
	verifier.jwksURL = server.URL
	claims, err := verifier.VerifyIDToken(context.Background(), signed, "nonce-1")
	if err != nil {
		t.Fatalf("expected valid token, got %v", err)
	}
	if claims.Sub != "apple-subject-1" || claims.Email != "relay@example.com" || !claims.EmailVerified {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestAppleTokenVerifierRejectsAudienceAndNonce(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const kid = "test-apple-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"keys": []map[string]string{{
			"kid": kid, "kty": "EC", "alg": "ES256", "crv": "P-256",
			"x": jwkCoordinate(key.X.Bytes()),
			"y": jwkCoordinate(key.Y.Bytes()),
		}}})
	}))
	defer server.Close()

	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": "https://appleid.apple.com", "aud": "wrong-client", "sub": "subject",
		"email": "user@example.com", "email_verified": true, "nonce": "real-nonce",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	})
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	verifier := NewAppleTokenVerifier([]string{"expected-client"})
	verifier.jwksURL = server.URL
	if _, err := verifier.VerifyIDToken(context.Background(), signed, "real-nonce"); err == nil {
		t.Fatal("expected audience rejection")
	}

	// Use the expected audience but a mismatched nonce to verify replay binding.
	second := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": "https://appleid.apple.com", "aud": "expected-client", "sub": "subject",
		"email": "user@example.com", "email_verified": true, "nonce": "real-nonce",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	})
	second.Header["kid"] = kid
	secondSigned, err := second.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.VerifyIDToken(context.Background(), secondSigned, "other-nonce"); err == nil {
		t.Fatal("expected nonce rejection")
	}
}

// TestAppleTokenVerifierAcceptsShortCoordinateKey menangkap cacat fixtur yang
// membuat suite ini flaky: kira-kira 1 dari 125 kunci P-256 punya koordinat
// yang lebih pendek dari 32 byte, dan big.Int.Bytes() tidak mem-pad-nya.
//
// Akibatnya titik uncompressed menjadi 64 byte, bukan 65, sehingga
// ecdsa.ParseUncompressedPublicKey menolaknya dan verifier melaporkan
// "unknown key ID" — pesan yang menyamar sebagai kegagalan JWKS, padahal
// kuncinya sah.
//
// Test ini sengaja MEMAKSA kasus tersebut alih-alih menunggu kejadian acak,
// supaya cacatnya tidak lagi bergantung pada keberuntungan.
func TestAppleTokenVerifierAcceptsShortCoordinateKey(t *testing.T) {
	const kid = "short-coordinate-key"

	// Cari kunci yang benar-benar punya koordinat pendek. Dengan peluang 1/125,
	// 5000 percobaan praktis pasti menemukannya, dan batas ini mencegah loop
	// tanpa akhir kalau asumsinya ternyata salah.
	var key *ecdsa.PrivateKey
	for i := 0; i < 5000; i++ {
		candidate, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if len(candidate.X.Bytes()) < 32 || len(candidate.Y.Bytes()) < 32 {
			key = candidate
			break
		}
	}
	if key == nil {
		t.Skip("tidak menemukan koordinat pendek dalam 5000 percobaan")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"keys": []map[string]string{{
			"kid": kid,
			"kty": "EC",
			"use": "sig",
			"alg": "ES256",
			"crv": "P-256",
			"x":   jwkCoordinate(key.X.Bytes()),
			"y":   jwkCoordinate(key.Y.Bytes()),
		}}})
	}))
	defer server.Close()

	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss":            "https://appleid.apple.com",
		"aud":            "com.tembus.web",
		"sub":            "apple-subject-short",
		"email":          "relay@example.com",
		"email_verified": true,
		"nonce":          "nonce-short",
		"iat":            now.Unix(),
		"exp":            now.Add(5 * time.Minute).Unix(),
	})
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	verifier := NewAppleTokenVerifier([]string{"com.tembus.web"})
	verifier.jwksURL = server.URL
	if _, err := verifier.VerifyIDToken(context.Background(), signed, "nonce-short"); err != nil {
		t.Fatalf("kunci dengan koordinat pendek harus diterima, dapat %v "+
			"(len x=%d, y=%d sebelum padding)", err, len(key.X.Bytes()), len(key.Y.Bytes()))
	}
}

// jwkCoordinate mem-pad koordinat menjadi tepat 32 byte (format JWK P-256).
// big.Int.Bytes() membuang byte nol di depan, sehingga kunci dengan leading
// zero byte menghasilkan titik uncompressed 64 byte yang ditolak parser.
func jwkCoordinate(raw []byte) string {
	padded := make([]byte, 32)
	copy(padded[32-len(raw):], raw)
	return base64.RawURLEncoding.EncodeToString(padded)
}
