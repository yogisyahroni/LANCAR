package worker

import (
	"context"
	"log"
	"time"

	"tembus/order-service/internal/domain"
)

// StartRideAudioPurgeWorker runs the F8 retention sweep.
//
// A recording is purged when its retention window has passed and it is not
// linked to a safety incident. The sweep lives in the worker package rather
// than in the request path because the deadline is a promise about storage,
// not about traffic: a quiet week must still delete the audio.
//
// The interval is configurable because the legal retention policy is not final
// yet. It defaults to one hour, which keeps the error on "deleted slightly
// later than promised" small enough for a five day window.
func StartRideAudioPurgeWorker(repo domain.RideAudioRepository) {
	// Purge only matters while the feature is switched on, and the flag can be
	// flipped later, so the worker always runs and the repository decides what
	// to do based on the stored deadlines.
	interval := time.Duration(envInt("RIDE_AUDIO_PURGE_INTERVAL_MINUTES", 60)) * time.Minute
	if interval <= 0 {
		interval = time.Hour
	}
	batch := envInt("RIDE_AUDIO_PURGE_BATCH_SIZE", 100)
	if batch <= 0 {
		batch = 100
	}
	if repo == nil {
		log.Println("[ride-audio] Purge worker not started: repository is nil")
		return
	}

	log.Printf("[ride-audio] Starting purge worker - interval=%v batch=%d", interval, batch)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		purgeRideAudio(repo, batch)
		for range ticker.C {
			purgeRideAudio(repo, batch)
		}
	}()
}

func purgeRideAudio(repo domain.RideAudioRepository, batch int) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	purged, err := repo.PurgeExpiredRideAudio(ctx, time.Now(), batch)
	if err != nil {
		log.Printf("[ride-audio] Purge failed: %v", err)
		return
	}
	if purged > 0 {
		log.Printf("[ride-audio] Purged %d expired recording(s)", purged)
	}
}
