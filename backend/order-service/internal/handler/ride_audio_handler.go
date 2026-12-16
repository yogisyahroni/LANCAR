package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// rideAudioService is the slice of the order service this handler needs. The
// interface lives here so the handler can be tested with a six-method double
// instead of the whole ride facade.
type rideAudioService interface {
	SubmitRideAudioConsent(ctx context.Context, userID, orderID string, req domain.RideAudioConsentRequest) error
	StartRideAudioRecording(ctx context.Context, courierUserID, orderID string) (domain.RideAudioSession, error)
	UploadRideAudioRecording(ctx context.Context, courierUserID, orderID string, req domain.RideAudioUploadRequest) error
	GetRideAudioStatus(ctx context.Context, userID, orderID string) (domain.RideAudioStatusView, error)
	AttachRideAudioIncident(ctx context.Context, actorID, orderID, incidentID string) error
	PlayRideAudio(ctx context.Context, requesterID, orderID string, purpose domain.RideAudioPurpose) (domain.RideAudioPlaybackResult, error)
}

// RideAudioHandler serves the F8 recording surface.
//
// The caller identity always comes from the session and the order from the
// path, so a body field can never name a different person or trip. The two
// write endpoints that record consent are open to either party because the
// party named in the body is checked against the order inside the service.
type RideAudioHandler struct {
	svc rideAudioService
}

func NewRideAudioHandler(svc rideAudioService) *RideAudioHandler {
	return &RideAudioHandler{svc: svc}
}

// maxRideAudioUpload caps the plaintext body at the domain maximum. The cap is
// below the HTTP server limit on purpose: an oversized body should be refused
// by this endpoint with a stable code, not by the server with a reset.
const maxRideAudioUpload = int(domain.MaxRideAudioSizeBytes)

// Consent handles POST /api/v1/ride/orders/{id}/audio/consent.
func (h *RideAudioHandler) Consent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	if orderID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Order ID is required", correlationID)
		return
	}
	userID := middleware.GetUserIDFromContext(ctx)
	if userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	var req domain.RideAudioConsentRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid consent body", correlationID)
		return
	}
	if err := h.svc.SubmitRideAudioConsent(ctx, userID, orderID, req); err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, map[string]string{"status": "recorded"})
}

// Status handles GET /api/v1/ride/orders/{id}/audio.
func (h *RideAudioHandler) Status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	userID := middleware.GetUserIDFromContext(ctx)
	if userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	view, err := h.svc.GetRideAudioStatus(ctx, userID, orderID)
	if err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, view)
}

// Start handles POST /api/v1/courier/orders/{id}/audio/start.
func (h *RideAudioHandler) Start(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	courierID := middleware.GetUserIDFromContext(ctx)
	if courierID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	session, err := h.svc.StartRideAudioRecording(ctx, courierID, orderID)
	if err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, session)
}

// Upload handles POST /api/v1/courier/orders/{id}/audio.
//
// The body is the raw recording rather than JSON or multipart: base64 would
// inflate a 64 MiB clip by a third, and multipart would make the size that
// flows through three layers differ from the size the domain checks.
func (h *RideAudioHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	courierID := middleware.GetUserIDFromContext(ctx)
	if courierID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	recordedAt, err := time.Parse(time.RFC3339, r.Header.Get("X-Recorded-At"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_AUDIO_RECORDED_AT_INVALID", "X-Recorded-At must be RFC3339", correlationID)
		return
	}
	duration, err := strconv.Atoi(r.Header.Get("X-Recording-Duration-Seconds"))
	if err != nil || duration <= 0 {
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_AUDIO_DURATION_INVALID", "X-Recording-Duration-Seconds must be a positive integer", correlationID)
		return
	}
	body, err := readLimited(r.Body, maxRideAudioUpload)
	if err != nil {
		middleware.WriteError(w, http.StatusRequestEntityTooLarge, "RIDE_AUDIO_TOO_LARGE", "Recording exceeds the accepted size", correlationID)
		return
	}
	if err := h.svc.UploadRideAudioRecording(ctx, courierID, orderID, domain.RideAudioUploadRequest{
		Audio:           body,
		DurationSeconds: duration,
		ContentType:     strings.TrimSpace(r.Header.Get("Content-Type")),
		RecordedAt:      recordedAt,
	}); err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, map[string]string{"status": "stored"})
}

// AttachIncident handles POST /api/v1/admin/ride/orders/{id}/audio/incident.
func (h *RideAudioHandler) AttachIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	actorID := middleware.GetUserIDFromContext(ctx)
	if actorID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	var req struct {
		IncidentID string `json:"incident_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid incident link body", correlationID)
		return
	}
	if err := h.svc.AttachRideAudioIncident(ctx, actorID, orderID, req.IncidentID); err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, map[string]string{"status": "linked"})
}

// Playback handles GET /api/v1/admin/ride/orders/{id}/audio/playback.
//
// The audio is returned as bytes, not wrapped in the JSON envelope: it is a
// recording, and base64 inside JSON would be the same audio with a third more
// bytes and no way to stream it. No-store keeps a safety recording out of
// browser and proxy caches.
func (h *RideAudioHandler) Playback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)
	orderID := r.PathValue("id")
	requesterID := middleware.GetUserIDFromContext(ctx)
	if requesterID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	result, err := h.svc.PlayRideAudio(ctx, requesterID, orderID, domain.RideAudioPurpose(r.URL.Query().Get("purpose")))
	if err != nil {
		writeRideAudioError(w, err, correlationID)
		return
	}
	w.Header().Set("Content-Type", result.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.Audio)
}

// readLimited reads at most limit+1 bytes so an oversized body is detected
// without buffering the whole stream.
func readLimited(body io.Reader, limit int) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(buf) > limit {
		return nil, errors.New("body exceeds limit")
	}
	return buf, nil
}

// writeRideAudioError maps sentinels onto stable codes. Disabled and forbidden
// are both 403 but carry different codes on purpose: a client that sees
// RIDE_AUDIO_DISABLED should hide the control, while RIDE_AUDIO_FORBIDDEN means
// the caller is not a party to this trip.
func writeRideAudioError(w http.ResponseWriter, err error, correlationID string) {
	switch {
	case errors.Is(err, domain.ErrRideAudioDisabled):
		middleware.WriteError(w, http.StatusForbidden, "RIDE_AUDIO_DISABLED", "Audio recording is not enabled", correlationID)
	case errors.Is(err, domain.ErrRideAudioPurposeForbidden):
		middleware.WriteError(w, http.StatusForbidden, "RIDE_AUDIO_PURPOSE_FORBIDDEN", "This recording can only be used to review a safety incident", correlationID)
	case errors.Is(err, domain.ErrForbidden):
		middleware.WriteError(w, http.StatusForbidden, "RIDE_AUDIO_FORBIDDEN", "This ride was not assigned to you", correlationID)
	case errors.Is(err, domain.ErrNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_AUDIO_NOT_FOUND", "That recording was not found", correlationID)
	case errors.Is(err, domain.ErrRideAudioConsentMissing):
		middleware.WriteError(w, http.StatusConflict, "RIDE_AUDIO_CONSENT_REQUIRED", "Both parties must consent before recording starts", correlationID)
	case errors.Is(err, domain.ErrConflict):
		middleware.WriteError(w, http.StatusConflict, "RIDE_AUDIO_CONFLICT", "That recording already exists", correlationID)
	case errors.Is(err, domain.ErrRideAudioNotPlayable):
		middleware.WriteError(w, http.StatusConflict, "RIDE_AUDIO_NOT_PLAYABLE", "That recording cannot be played", correlationID)
	case errors.Is(err, domain.ErrRideAudioInvalidInput):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_AUDIO_INVALID", "That request could not be accepted", correlationID)
	default:
		// Key misconfiguration lands here: it is an operator error, and the
		// message deliberately says nothing about the key itself.
		middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to process the recording", correlationID)
	}
}
