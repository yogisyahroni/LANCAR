package repository

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	goredis "github.com/redis/go-redis/v9"

	"tembus/order-service/internal/domain"
)

// RH-007 §5: proves the two halves of the live proximity index against real
// services, not stubs.
//
//   1. Postgres resolves the mobile session's users.id to courier_profiles.id.
//      Dispatch searches by courier_profiles.id, so indexing the session id
//      would produce an entry no matching query can ever find.
//   2. Redis GEO round-trip: the entry written by ingest is returned by the same
//      FindNearbyCouriers call order_matching_assign_service uses.
//
// Runs only when the fixture is available:
//
//	TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL=postgres://... \
//	TEMBUS_TEST_REDIS_ADDR=127.0.0.1:6379 \
//	go test ./internal/repository/ -run TestTrackingLiveIndex -count=1 -v
func TestTrackingLiveIndexRoundTripAgainstRealServices(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	redisAddr := os.Getenv("TEMBUS_TEST_REDIS_ADDR")
	if redisAddr == "" {
		t.Skip("TEMBUS_TEST_REDIS_ADDR is not configured")
	}

	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Skipf("skip: cannot open postgres: %v", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("skip: postgres unreachable: %v", err)
	}

	// Fixture: any courier whose user account still exists.
	var userID, profileID string
	err = db.QueryRowContext(ctx, `
		SELECT cp.user_id::text, cp.id::text
		FROM courier_profiles cp
		JOIN users u ON u.id = cp.user_id
		ORDER BY cp.updated_at DESC NULLS LAST
		LIMIT 1
	`).Scan(&userID, &profileID)
	if err != nil {
		t.Skipf("skip: no courier fixture available: %v", err)
	}
	if userID == profileID {
		t.Skip("skip: fixture has a shared user/profile id, so the id-space check proves nothing")
	}

	repo := NewPostgresTrackingRepo(db)
	resolved, err := repo.UpdateCourierLocation(ctx, uuidMustParse(t, userID), domain.GPSLocation{
		Latitude:  -6.20903,
		Longitude: 106.82043,
		Accuracy:  8,
		Timestamp: time.Now(),
	})
	if err != nil {
		t.Fatalf("UpdateCourierLocation() error = %v", err)
	}
	if resolved != profileID {
		t.Fatalf("resolved profile id = %q, want %q (dispatch indexes courier_profiles.id, not users.id)",
			resolved, profileID)
	}

	// Redis half: write through the same repository the service uses, then read
	// back through the query dispatch calls.
	client := goredis.NewClient(&goredis.Options{Addr: redisAddr})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("skip: redis unreachable: %v", err)
	}
	// GEO arrived in Redis 3.2. A host that runs the retired Windows Redis 3.0
	// on 0.0.0.0:6379 shadows the Docker container's published port, so a
	// host-side client reaches a server that cannot run this path at all. Skip
	// with the reason instead of reporting a false product failure; the app
	// containers always talk to tembus-redis over the Docker network.
	if err := client.GeoAdd(ctx, "courier_locations", &goredis.GeoLocation{
		Name: "rh007-probe", Longitude: 106.82043, Latitude: -6.20903,
	}).Err(); err != nil {
		version, _ := client.Do(ctx, "INFO", "server").Text()
		_ = client.ZRem(ctx, "courier_locations", "rh007-probe").Err()
		t.Skipf("skip: the Redis at %s cannot serve GEO (GEO needs >= 3.2). %v\n%s", redisAddr, err, firstLine(version))
	}
	_ = client.ZRem(ctx, "courier_locations", "rh007-probe").Err()

	geo := NewRedisRepository(client)
	member := "rh007-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_ = client.ZRem(cleanupCtx, "courier_locations", member).Err()
	})

	if err := geo.UpdateCourierLocation(ctx, member, -6.20903, 106.82043); err != nil {
		t.Fatalf("UpdateCourierLocation(redis) error = %v", err)
	}

	nearby, err := geo.FindNearbyCouriers(ctx, -6.20903, 106.82043, 1.0)
	if err != nil {
		t.Fatalf("FindNearbyCouriers() error = %v", err)
	}
	found := false
	for _, candidate := range nearby {
		if candidate == member {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("FindNearbyCouriers() = %v, want it to contain the entry ingest just wrote (%q)", nearby, member)
	}
}

// firstLine keeps the skip message readable when INFO is returned in bulk.
func firstLine(raw string) string {
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\n' || raw[i] == '\r' {
			return raw[:i]
		}
	}
	return raw
}

func uuidMustParse(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("invalid uuid %q in fixture: %v", raw, err)
	}
	return id
}
