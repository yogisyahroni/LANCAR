package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// releaseLockLogged melepas lock dan mencatat bila gagal.
//
// Rilis lock hampir selalu dipanggil lewat `defer`, dan itu tempat paling mudah
// menelan error: `defer func(){ _ = Release(...) }()`. Kegagalannya tidak
// menggagalkan operasi yang sudah selesai, tetapi lock yang tertahan membuat
// pekerjaan BERIKUTNYA untuk objek yang sama ditolak dengan alasan yang salah:
//
//   - lock refund tertahan 30 detik → refund berikutnya ditolak "sudah berjalan"
//     padahal tidak ada yang berjalan;
//   - lock pencocokan tertahan → order itu tidak bisa dicocokkan ulang, sementara
//     sistem melaporkan "matching might be in progress".
//
// Kuncinya bukan menggagalkan operasi, melainkan meninggalkan jejak.
func releaseLockLogged(ctx context.Context, repo domain.RedisRepository, key string) {
	if repo == nil {
		return
	}
	if err := repo.ReleaseLock(ctx, key); err != nil {
		slog.ErrorContext(ctx, "lock NOT released — next operation on this object will be rejected until TTL expires",
			"lock_key", key, "error", err)
	}
}

// releaseMatchLockLogged melakukan hal yang sama untuk lock pencocokan kurir.
//
// Dipisahkan karena lock ini hidup di repository kurir, bukan Redis: dua sumber
// berbeda tidak boleh disatukan hanya agar pemanggilannya terlihat seragam.
func releaseMatchLockLogged(ctx context.Context, repo domain.CourierPerformanceRepository, orderID uuid.UUID) {
	if repo == nil {
		return
	}
	if err := repo.ReleaseMatchLock(ctx, orderID); err != nil {
		slog.ErrorContext(ctx, "match lock NOT released — this order cannot be matched again until TTL expires",
			"order_id", orderID, "error", err)
	}
}
