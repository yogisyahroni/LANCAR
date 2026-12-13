package domain

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type GPSLocation struct {
	Latitude  float64    `json:"latitude" validate:"required,latitude"`
	Longitude float64    `json:"longitude" validate:"required,longitude"`
	Accuracy  float64    `json:"accuracy"` // in meters
	Heading   float64    `json:"heading"`  // in degrees
	Speed     float64    `json:"speed"`    // in km/h
	Timestamp time.Time  `json:"timestamp" validate:"required"`
	OrderID   *uuid.UUID `json:"order_id,omitempty"` // Link to delivery context if active

	// Device-reported integrity signals. JSON keys mirror the Android client
	// LocationData payload, so the server reads what the device already sends
	// instead of requiring a second endpoint.
	ClientLocationID   string   `json:"client_location_id,omitempty"`
	BatteryLevel       *int     `json:"battery_level,omitempty"`
	NetworkType        string   `json:"network_type,omitempty"`
	IsMock             bool     `json:"is_mock"`
	IsRooted           bool     `json:"is_rooted"`
	RiskScore          float64  `json:"risk_score"`
	RiskLevel          string   `json:"risk_level"`
	MockSettingEnabled bool     `json:"mock_setting_enabled"`
	DeveloperOptions   bool     `json:"developer_options"`
	UsbDebugging       bool     `json:"usb_debugging"`
	FakeGpsApps        []string `json:"fake_gps_apps"`
	AccelerometerOK    bool     `json:"accelerometer_ok"`
	GyroscopeOK        bool     `json:"gyroscope_ok"`
	BarometerOK        bool     `json:"barometer_ok"`
	StepCounterOK      bool     `json:"step_counter_ok"`
	SensorAvailable    bool     `json:"sensor_available"`
}

// Integrity converts the flat device fields into the telemetry struct the
// anti-fake engine consumes. The second return value is false when the client
// sent no integrity signals at all, so a caller can tell "verified clean" apart
// from "device said nothing".
func (l GPSLocation) Integrity() (GPSIntegrityTelemetry, bool) {
	present := l.RiskLevel != "" || l.RiskScore > 0 || l.IsMock || l.IsRooted ||
		l.MockSettingEnabled || l.DeveloperOptions || l.UsbDebugging ||
		len(l.FakeGpsApps) > 0 || l.SensorAvailable
	if !present {
		return GPSIntegrityTelemetry{}, false
	}

	// Sensor flags default to false in Go. When the client reports no sensor
	// availability at all, absent flags mean "unknown", not "failed".
	if !l.SensorAvailable {
		l.AccelerometerOK, l.GyroscopeOK, l.BarometerOK, l.StepCounterOK = true, true, true, true
	}

	return GPSIntegrityTelemetry{
		RiskScore:          l.RiskScore,
		RiskLevel:          l.RiskLevel,
		IsMock:             l.IsMock,
		MockSettingEnabled: l.MockSettingEnabled,
		DeveloperOptions:   l.DeveloperOptions,
		UsbDebugging:       l.UsbDebugging,
		FakeGpsApps:        l.FakeGpsApps,
		AccelerometerOk:    l.AccelerometerOK,
		GyroscopeOk:        l.GyroscopeOK,
		BarometerOk:        l.BarometerOK,
		StepCounterOk:      l.StepCounterOK,
		SensorAvailable:    l.SensorAvailable,
		SensorIntegrity:    l.AccelerometerOK && l.GyroscopeOK && l.BarometerOK && l.StepCounterOK,
		IsRooted:           l.IsRooted,
	}, true
}

// GPSIntegrityTelemetry carries client-side anti-fake GPS detection results
// alongside each GPS location sample. Used for server-side behavioral analysis.
type GPSIntegrityTelemetry struct {
	RiskScore          float64  `json:"risk_score"`
	RiskLevel          string   `json:"risk_level"` // VALID, SUSPICIOUS, FAKE_GPS_DETECTED
	IsMock             bool     `json:"is_mock"`
	MockSettingEnabled bool     `json:"mock_setting_enabled"`
	DeveloperOptions   bool     `json:"developer_options"`
	UsbDebugging       bool     `json:"usb_debugging"`
	FakeGpsApps        []string `json:"fake_gps_apps"`
	AccelerometerOk    bool     `json:"accelerometer_ok"`
	GyroscopeOk        bool     `json:"gyroscope_ok"`
	BarometerOk        bool     `json:"barometer_ok"`
	StepCounterOk      bool     `json:"step_counter_ok"`
	SensorAvailable    bool     `json:"sensor_available"`
	SensorIntegrity    bool     `json:"sensor_integrity"`
	IsRooted           bool     `json:"is_rooted"`
	// AnomalyRules lists the server-side rules that fired for this sample
	// (see tracking_anomaly.go). Never populated from the client payload.
	AnomalyRules []string `json:"anomaly_rules,omitempty"`
}

type CourierLocationSyncRequest struct {
	CourierID uuid.UUID     `json:"courier_id" validate:"required"`
	DeviceID  string        `json:"device_id"`
	Locations []GPSLocation `json:"locations" validate:"required,min=1"`
}

// SyncLocationsResult reports what a buffered sync actually persisted.
//
// It exists so the response cannot claim more than was stored. A phone that was
// offline legitimately uploads a batch where some fixes are unusable (no
// timestamp, impossible coordinates); those are dropped individually rather
// than failing the whole batch, because losing 19 good fixes to reject 1 bad
// one is worse than reporting the drop.
type SyncLocationsResult struct {
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
}

// InvalidGPSFixError rejects a fix that cannot be placed on a timeline or a map.
//
// The reason strings come from domain.ClassifyGPSLocation, which is the single
// quality policy for this platform (timestamp_missing, timestamp_in_future,
// invalid_coordinates). Callers map it to a 400: the client sent data that will
// never become valid by retrying.
type InvalidGPSFixError struct {
	Reason string
	// Index is the position in a sync batch, or -1 for single-fix ingest.
	Index int
}

func (e *InvalidGPSFixError) Error() string {
	if e.Index >= 0 {
		return fmt.Sprintf("gps fix at index %d rejected: %s", e.Index, e.Reason)
	}
	return fmt.Sprintf("gps fix rejected: %s", e.Reason)
}

// IsInvalidGPSFix reports whether err is a rejected fix, so the HTTP layer can
// answer 400 instead of 500 without matching on message text.
func IsInvalidGPSFix(err error) bool {
	var target *InvalidGPSFixError
	return errors.As(err, &target)
}

type CourierLocationUpdate struct {
	CourierID uuid.UUID   `json:"courier_id" validate:"required"`
	OrderID   *uuid.UUID  `json:"order_id,omitempty"` // If on delivery
	Location  GPSLocation `json:"location" validate:"required"`
}

type TrackingResponse struct {
	CourierID       uuid.UUID           `json:"courier_id"`
	Location        GPSLocation         `json:"location"`
	DerivedLocation *DerivedGPSLocation `json:"derived_location,omitempty"`
	ETA             string              `json:"eta,omitempty"`
	RoutePolyline   string              `json:"route_polyline,omitempty"`
	// RH-011: recent passenger-safety alerts for ride orders (empty for
	// non-ride orders and when nothing fired recently).
	SafetyAlerts []RideSafetyAlertRecord `json:"safety_alerts,omitempty"`
}

type RideSafetyAlertRecord struct {
	Kind      RideSafetyAlertKind `json:"kind"`
	DetailKM  float64             `json:"detail_km,omitempty"`
	DetailMin int                 `json:"detail_min,omitempty"`
	Reason    string              `json:"reason,omitempty"`
	CreatedAt time.Time           `json:"created_at"`
}

// RideSafetyAlertRecord is one persisted ride-safety alert as surfaced to the
// customer tracking surface (no courier PII beyond what tracking already
// exposes; the raw reason text is capped upstream).

// GeofenceCheckResult contains the result of a PostGIS geofence spatial query.
type GeofenceCheckResult struct {
	IsInsideZone     bool    `db:"is_inside_zone"`
	OutOfZoneMinutes int     `db:"out_of_zone_minutes"` // minutes since first out-of-zone GPS log, 0 if inside
	AssignedZoneID   *string `db:"zone_id"`
}

// LiveCourierIndex is the real-time proximity index that dispatch candidate
// discovery reads through FindNearbyCouriers.
//
// Members are courier_profiles.id, the same id space as
// FindCouriersByCapability (`cp.id as courier_id`) and GetAvailabilityState.
// Ingest must use that id, not the users.id carried by the mobile session.
//
// Writing is best-effort: a Redis failure must never cost a GPS fix, so callers
// log and continue. Without a writer the index stays empty and matching finds no
// candidate at all, which is the defect RH-007 §5 recorded.
type LiveCourierIndex interface {
	UpdateCourierLocation(ctx context.Context, courierID string, lat, lng float64) error
}

// GPSLogEntry is one accepted fix bound for the courier_gps_logs audit trail.
//
// It exists so a buffered sync batch can be written in one statement instead of
// one INSERT per point. Every point is still stored: batching removes round
// trips, never data (ADR 0004 D2).
type GPSLogEntry struct {
	OrderID   *uuid.UUID
	Location  GPSLocation
	IsSpoofed bool
	Telemetry *GPSIntegrityTelemetry
}

// GPSLogBatchWriter is the optional batched counterpart of SaveGPSLog.
//
// ADR 0004 D2: on the 10.000 ping/s ingest target a per-point INSERT costs one
// network round trip and one parse/plan per fix. Repositories that implement
// this interface receive the whole sync batch as a single multi-row statement.
// Callers must fall back to SaveGPSLog when the repository does not implement
// it, so mocks and future backends keep working unchanged.
type GPSLogBatchWriter interface {
	SaveGPSLogBatch(ctx context.Context, courierID uuid.UUID, entries []GPSLogEntry) error
}

type TrackingRepository interface {
	SaveGPSLog(ctx context.Context, courierID uuid.UUID, orderID *uuid.UUID, loc GPSLocation, isSpoofed bool, telemetry *GPSIntegrityTelemetry) error
	// UpdateCourierLocation refreshes the live position and presence heartbeat,
	// and returns the courier_profiles.id it resolved. The id is returned
	// because ingest carries users.id while the live index and dispatch are
	// keyed by courier_profiles.id. An empty id with a nil error means the
	// session has no courier profile yet, which is not an ingest failure.
	UpdateCourierLocation(ctx context.Context, courierID uuid.UUID, loc GPSLocation) (string, error)
	// GetPreviousFix returns the courier's last accepted position, read from the
	// single-row profile rather than the partitioned GPS log. Ingest calls this
	// once per request purely to judge teleport/velocity anomalies, and reading
	// the log for that cost a plan across every partition (15.7 ms of planning
	// against 1.1 ms of execution). GetLatestLocation stays for the tracking
	// surfaces, which need the accuracy column the profile does not keep.
	GetPreviousFix(ctx context.Context, courierID uuid.UUID) (*GPSLocation, error)
	GetLatestLocation(ctx context.Context, courierID uuid.UUID) (*GPSLocation, error)
	GetIdleCouriers(ctx context.Context, thresholdMinutes int) ([]uuid.UUID, error)
	SetCourierOffline(ctx context.Context, courierID uuid.UUID) error
	GetActiveCourierForOrder(ctx context.Context, orderID uuid.UUID) (*uuid.UUID, error)

	// RH-011: ride passenger-safety monitoring.
	GetRideOrderRoute(ctx context.Context, orderID uuid.UUID) (pickupLat, pickupLng, dropoffLat, dropoffLng float64, status string, err error)
	GetRecentRideTrace(ctx context.Context, courierID uuid.UUID, since time.Time) ([]RideSafetyFix, error)
	GetLastRideSafetyAlertTimes(ctx context.Context, orderID uuid.UUID) (map[RideSafetyAlertKind]time.Time, error)
	SaveRideSafetyAlert(ctx context.Context, orderID uuid.UUID, courierID *uuid.UUID, verdict RideSafetyVerdict) error
	// RH-011: recent alerts surfaced to the ride customer through tracking.
	GetRecentRideSafetyAlerts(ctx context.Context, orderID uuid.UUID, since time.Time, limit int) ([]RideSafetyAlertRecord, error)

	// CheckGeofence performs a PostGIS ST_Contains spatial query to verify if the courier
	// is inside their assigned zone polygon. Returns IsInsideZone=true (safe default)
	// if the courier has no active order leg with an assigned zone.
	CheckGeofence(ctx context.Context, courierID uuid.UUID, lat, lng float64) (*GeofenceCheckResult, error)
}

type PublicTrackingEvent struct {
	Status      OrderStatus `json:"status"`
	Description string      `json:"description"`
	Location    string      `json:"location,omitempty"`
	Timestamp   time.Time   `json:"timestamp"`
}

type PublicTrackingResponse struct {
	ResiNumber     string                `json:"resi_number"`
	Status         OrderStatus           `json:"status"`
	Model          string                `json:"model"`
	Origin         string                `json:"origin"`
	Destination    string                `json:"destination"`
	LiveMap        *GPSLocation          `json:"live_map,omitempty"` // For ondemand
	LiveMapQuality *GPSQuality           `json:"live_map_quality,omitempty"`
	Timeline       []PublicTrackingEvent `json:"timeline"` // Sorted ascending
}

type TrackingService interface {
	UpdateLocation(ctx context.Context, req CourierLocationUpdate) error
	SyncLocations(ctx context.Context, req CourierLocationSyncRequest) (SyncLocationsResult, error)
	GetTrackingByOrder(ctx context.Context, orderID uuid.UUID) (*TrackingResponse, error)
	GetPublicTracking(ctx context.Context, resi string) (*PublicTrackingResponse, error)
	ProcessIdleCouriers(ctx context.Context) error
}

// ── Anti-Fake GPS Domain Types ─────────────────────────────────────

type GPSDatalakePublisher interface {
	Publish(ctx context.Context, msg interface{}) error
	Close() error
}

// RiskLevel represents the severity of a GPS integrity violation.
type RiskLevel string

const (
	RiskLevelValid           RiskLevel = "VALID"
	RiskLevelSuspicious      RiskLevel = "SUSPICIOUS"
	RiskLevelFakeGPSDetected RiskLevel = "FAKE_GPS_DETECTED"
)

// GraduatedAction represents an enforcement action in the graduated response system.
type GraduatedAction string

const (
	ActionNone           GraduatedAction = "NONE"
	ActionWarning        GraduatedAction = "WARNING"
	ActionTempSuspend1H  GraduatedAction = "TEMP_SUSPEND_1H"
	ActionTempSuspend24H GraduatedAction = "TEMP_SUSPEND_24H"
	ActionManualReview   GraduatedAction = "MANUAL_REVIEW"
)

// GPSViolationEvent records a single anti-fake GPS violation for audit trail.
type GPSViolationEvent struct {
	ID          uuid.UUID             `json:"id" db:"id"`
	CourierID   uuid.UUID             `json:"courier_id" db:"courier_id"`
	RiskScore   float64               `json:"risk_score" db:"risk_score"`
	RiskLevel   RiskLevel             `json:"risk_level" db:"risk_level"`
	Telemetry   GPSIntegrityTelemetry `json:"telemetry"`
	ActionTaken GraduatedAction       `json:"action_taken" db:"action_taken"`
	Latitude    float64               `json:"latitude" db:"latitude"`
	Longitude   float64               `json:"longitude" db:"longitude"`
	DeviceID    string                `json:"device_id" db:"device_id"`
	CreatedAt   time.Time             `json:"created_at" db:"created_at"`
}

// GraduatedResponseResult is the output of the graduated response engine.
type GraduatedResponseResult struct {
	Action            GraduatedAction `json:"action"`
	ViolationCount24H int             `json:"violation_count_24h"`
	ViolationCount7D  int             `json:"violation_count_7d"`
	ViolationCount30D int             `json:"violation_count_30d"`
	Message           string          `json:"message"`
}

// ViolationWindowCounts holds the three aggregates the graduated response
// ladder needs, already scoped to valid (non-VALID) violation rows.
//
// It exists so the ladder costs one indexed range scan instead of three. The
// previous shape ran COUNT(*) for 24h, 7d and 30d as separate round trips on
// every violation, inside the GPS ping hot path (ADR 0004, finding from the
// 2026-12-13 load test: 36.480 calls, 15,83 ms mean, 577 s of database time).
type ViolationWindowCounts struct {
	Last24H int `db:"last_24h"`
	Last7D  int `db:"last_7d"`
	Last30D int `db:"last_30d"`
}

// AntiFakeGPSRepository defines persistence for anti-fake GPS violation events.
type AntiFakeGPSRepository interface {
	InsertViolation(ctx context.Context, event GPSViolationEvent) error
	// CountViolationsInWindows returns the 24h, 7d and 30d counts in one query.
	// The 24h and 7d numbers are subsets of the 30d scan, so asking for them
	// separately reads the same rows up to three times for one answer.
	CountViolationsInWindows(ctx context.Context, courierID uuid.UUID, now time.Time) (ViolationWindowCounts, error)
	GetRecentViolations(ctx context.Context, courierID uuid.UUID, limit int) ([]GPSViolationEvent, error)
}

// AntiFakeGPSService defines the business logic for anti-fake GPS enforcement.
type AntiFakeGPSService interface {
	// EvaluateAndRespond processes incoming GPS telemetry, evaluates risk,
	// and applies graduated response if thresholds are exceeded.
	EvaluateAndRespond(ctx context.Context, courierID uuid.UUID, telemetry GPSIntegrityTelemetry, lat, lng float64, deviceID string) (*GraduatedResponseResult, error)
}
