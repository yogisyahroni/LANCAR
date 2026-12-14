package handler

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// rideMinSupportedVersionCode reads the same environment key the admin service
// uses for client compatibility, so the two services cannot drift apart on
// which build counts as old. Zero means no requirement, which is also what an
// unpublished policy means.
func rideMinSupportedVersionCode() int {
	raw := strings.TrimSpace(os.Getenv("MOBILE_CUSTOMER_MIN_VERSION_CODE"))
	if raw == "" {
		return 0
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}

// writeRideQuoteClientError maps ride quote rejections the caller can act on onto
// 4xx. Before this, a stale service class came back as 500, which told the app to
// retry something that can never succeed and counted a client bug as an outage.
// It reports whether the error was handled.
func writeRideQuoteClientError(w http.ResponseWriter, r *http.Request, err error) bool {
	correlationID := middleware.GetCorrelationID(r.Context())
	switch {
	case errors.Is(err, domain.ErrRideServiceClassRequired):
		middleware.WriteError(w, http.StatusBadRequest, "ERR_RIDE_CLASS_REQUIRED",
			"Pilih kelas layanan ride terlebih dahulu.", correlationID)
		return true
	case errors.Is(err, domain.ErrRideServiceClassUnavailable):
		middleware.WriteError(w, http.StatusNotFound, "ERR_RIDE_CLASS_UNAVAILABLE",
			"Kelas layanan ini tidak tersedia. Muat ulang daftar kelas lalu coba lagi.", correlationID)
		return true
	case errors.Is(err, domain.ErrRideZoneUnresolved):
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_ZONE_UNAVAILABLE",
			"Lokasi jemput berada di luar area layanan ride.", correlationID)
		return true
	case errors.Is(err, domain.ErrRideTariffUnavailable):
		middleware.WriteError(w, http.StatusServiceUnavailable, "ERR_RIDE_TARIFF_UNAVAILABLE",
			"Tarif untuk kendaraan ini belum tersedia di area tersebut.", correlationID)
		return true
	}
	return false
}

// writeBoardingPINGateError maps the three boarding-PIN gate outcomes onto the
// status codes the driver app needs to tell "wrong PIN" from "locked" from
// "server down". It reports whether err was a gate outcome at all.
//
// Locked uses 423 so the client can stop offering a retry without pattern-matching
// message text. Both errors.Is and message comparison are checked because the
// transition repository returns the sentinel directly in one path and wrapped in
// another.
func writeBoardingPINGateError(w http.ResponseWriter, err error, correlationID string) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, domain.ErrBoardingPINLocked) || err.Error() == domain.ErrBoardingPINLocked.Error():
		middleware.WriteError(w, http.StatusLocked, "ERR_BOARDING_PIN_LOCKED",
			"PIN terkunci setelah beberapa percobaan. Hubungi dukungan bila penumpang tidak bisa menunjukkan PIN.", correlationID)
		return true
	case errors.Is(err, domain.ErrBoardingPINInvalid) || err.Error() == domain.ErrBoardingPINInvalid.Error():
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_BOARDING_PIN_INVALID",
			"PIN tidak cocok. Minta penumpang menyebutkan ulang PIN.", correlationID)
		return true
	case errors.Is(err, domain.ErrBoardingPINRequired) || err.Error() == domain.ErrBoardingPINRequired.Error():
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BOARDING_PIN_REQUIRED",
			"PIN naik wajib diisi untuk memulai perjalanan.", correlationID)
		return true
	}
	return false
}
