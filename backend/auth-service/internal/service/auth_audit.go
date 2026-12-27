package service

import (
	"context"
	"log/slog"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/internal/middleware"
	"time"
)

func (s *AuthService) LogLocalSecurityEvent(ctx context.Context, userID string, actionType string, method string, orderID *string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return err
	}

	log := &domain.CourierLocalSecurityLog{
		CourierID:  profile.ID,
		ActionType: actionType,
		Method:     method,
		OrderID:    orderID,
		CreatedAt:  time.Now(),
	}

	return s.courierRepo.LogLocalSecurityEvent(ctx, log)
}

// getActorIDFromContext membaca user ID dari JWT context yang di-set oleh AuthMiddleware.
// Digunakan di audit log agar actorID mencerminkan admin yang benar-benar melakukan aksi,
// bukan hardcoded "admin".
// Fallback ke "system" jika context tidak mengandung user ID (misal: background job).
//
// PENTING: kunci konteks harus memakai `middleware.UserIDKey`, bukan tipe lokal di
// berkas ini. `context.WithValue` membandingkan TIPE dan nilai sekaligus, sehingga
// tipe `contextKey` lokal — meski nilainya sama-sama "user_id" — tidak akan pernah
// cocok dengan yang disimpan middleware. Sebelum diperbaiki, fungsi ini SELALU
// mengembalikan "system", dan seluruh audit log auth-service mencatat pelaku yang
// salah meski penulisannya berhasil.
func getActorIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(middleware.UserIDKey).(string); ok && v != "" {
		return v
	}
	return "system"
}

// writeAuditLog menulis audit log dan TIDAK menelan kegagalannya.
//
// Audit log adalah satu-satunya cara menjawab "siapa melakukan apa". Bila
// penulisannya gagal tanpa jejak, sebuah penangguhan atau perubahan peran terjadi
// tanpa pertanggungjawaban — berbeda dari celah akses: dampaknya pada kemampuan
// mengaudit, bukan pada akses langsung.
//
// Kegagalannya TIDAK menggagalkan tindakan yang sudah terjadi. Penangguhan yang
// sudah tersimpan tidak boleh dibatalkan hanya karena baris auditnya gagal; yang
// diperlukan adalah jejak yang bisa ditindaklanjuti.
func (s *AuthService) writeAuditLog(ctx context.Context, log *domain.AuditLog) {
	if s.auditRepo == nil || log == nil {
		return
	}
	if err := s.auditRepo.CreateAuditLog(ctx, log); err != nil {
		slog.ErrorContext(ctx, "audit log NOT persisted — action has no accountability trail",
			"action", log.Action,
			"actor_id", log.ActorID,
			"target_id", log.TargetID,
			"error", err)
	}
}
