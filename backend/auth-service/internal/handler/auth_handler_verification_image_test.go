package handler

import (
	"bytes"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 1x1 PNG, the same shape the courier app sends as a photo part.
var testPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func TestReadVerificationImageAcceptsMultipartPhoto(t *testing.T) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("verification_type", "onboarding")
	part, err := writer.CreateFormFile("photo", "face_1.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(testPNG); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-liveness", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	got, err := (&AuthHandler{}).readVerificationImage(req)
	if err != nil {
		t.Fatalf("readVerificationImage() error = %v", err)
	}
	if got != base64.StdEncoding.EncodeToString(testPNG) {
		t.Fatal("multipart photo was not returned as raw base64")
	}
}

func TestReadVerificationImageAcceptsJSONBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-liveness",
		bytes.NewBufferString(`{"image_base64":"abc123"}`))
	req.Header.Set("Content-Type", "application/json")

	got, err := (&AuthHandler{}).readVerificationImage(req)
	if err != nil {
		t.Fatalf("readVerificationImage() error = %v", err)
	}
	if got != "abc123" {
		t.Fatalf("readVerificationImage() = %q, want %q", got, "abc123")
	}
}

func TestReadVerificationImageRejectsMultipartWithoutPhoto(t *testing.T) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("verification_type", "onboarding")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-liveness", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	if _, err := (&AuthHandler{}).readVerificationImage(req); err == nil {
		t.Fatal("expected an error when the photo part is missing")
	}
}

func TestReadVerificationImageRejectsNonImagePhoto(t *testing.T) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("photo", "face_1.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = part.Write([]byte("<html>not an image</html>"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-liveness", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	if _, err := (&AuthHandler{}).readVerificationImage(req); err == nil {
		t.Fatal("expected an error for content that is not a supported image")
	}
}
