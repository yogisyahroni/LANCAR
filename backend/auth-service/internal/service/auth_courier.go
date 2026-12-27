package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"time"
)

func (s *AuthService) RegisterCourier(ctx context.Context, userID string, vehicleType, vehiclePlate string) error {
	// FOOD-BIKE-039: validasi vehicle type — 'sepeda' diizinkan (FOOD-BIKE-001),
	// dan sepeda tidak wajib plat nomor (tidak seperti motor).
	switch vehicleType {
	case "bebek", "matic", "sport", "sepeda":
		// valid
	default:
		return fmt.Errorf("vehicle_type tidak valid: %s (harus bebek/matic/sport/sepeda)", vehicleType)
	}
	if vehicleType != "sepeda" && strings.TrimSpace(vehiclePlate) == "" {
		return fmt.Errorf("vehicle_plate wajib diisi untuk kendaraan %s", vehicleType)
	}

	profile := &domain.CourierProfile{
		UserID:       userID,
		VehicleType:  vehicleType,
		VehiclePlate: vehiclePlate,
		Status:       domain.CourierStatusPending,
		CourierScore: 100.0,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	err := s.courierRepo.CreateProfile(ctx, profile)
	if err != nil {
		return err
	}

	// Update user role to courier
	//
	// Bila ini gagal, profil kurir SUDAH terlanjur ada tetapi pengguna tetap
	// berperan customer: akun tampak terdaftar sebagai kurir (kendaraan, dokumen,
	// skor) namun tidak bisa menerima pekerjaan karena perannya belum berubah.
	// Tidak menggagalkan seluruh registrasi (profil sudah tersimpan dan tidak
	// boleh dihapus diam-diam), tetapi kegagalannya WAJIB terlihat agar bisa
	// ditindaklanjuti.
	if roleErr := s.userRepo.UpdateRole(ctx, userID, string(domain.RoleCourier)); roleErr != nil {
		slog.ErrorContext(ctx, "courier role NOT changed — profile exists but user is still customer",
			"user_id", userID, "profile_id", profile.ID, "error", roleErr)
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "register_courier",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"vehicle_type": "%s", "vehicle_plate": "%s"}`, vehicleType, vehiclePlate),
	})

	return nil
}

func (s *AuthService) UploadCourierDocument(ctx context.Context, userID string, docType string, filename string, content io.Reader) (string, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return "", errors.New("courier profile not found")
	}

	url, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save document: %w", err)
	}

	doc := &domain.CourierDocument{
		CourierID:    profile.ID,
		DocumentType: docType,
		DocumentURL:  url,
		IsVerified:   false,
		CreatedAt:    time.Now(),
	}

	err = s.courierRepo.AddDocument(ctx, doc)
	if err != nil {
		return "", err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "upload_document",
		TargetID: profile.ID,
		Payload:  fmt.Sprintf(`{"doc_type": "%s", "verification_status": "pending_review"}`, docType),
	})

	return url, nil
}

func (s *AuthService) GetCourierProfile(ctx context.Context, userID string) (*domain.CourierProfile, error) {
	return s.courierRepo.GetProfileByUserID(ctx, userID)
}

func (s *AuthService) GetAuditLogs(ctx context.Context, limit, offset int) ([]*domain.AuditLog, error) {
	return s.auditRepo.GetAuditLogs(ctx, limit, offset)
}

func (s *AuthService) ListCouriers(ctx context.Context, limit, offset int) ([]*domain.CourierProfile, error) {
	return s.courierRepo.ListProfiles(ctx, limit, offset)
}

func (s *AuthService) VerifyCourier(ctx context.Context, userID string) error {
	if err := s.courierRepo.ActivateProfile(ctx, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("courier profile not found")
		}
		return err
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "verify_courier",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) SuspendCourier(ctx context.Context, userID string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return errors.New("courier profile not found")
	}

	profile.Status = domain.CourierStatusSuspended
	err = s.courierRepo.UpdateStatus(ctx, profile.ID, domain.CourierStatusSuspended)
	if err != nil {
		return err
	}

	// Also suspend user account
	//
	// Kegagalan di sini TIDAK ditelan lagi. Sebelumnya status kurir sudah berubah
	// menjadi suspended sementara akun penggunanya masih aktif, sehingga pemilik
	// akun bisa tetap login dengan keadaan setengah jadi: profil kurir tersuspend,
	// akses akun tidak. Error-nya dikembalikan supaya pemanggil tahu suspend belum
	// utuh dan dapat mengulang atau melaporkannya.
	if err := s.userRepo.Update(ctx, &domain.User{ID: userID, Status: domain.StatusSuspended}); err != nil {
		return fmt.Errorf("suspend courier %s: status kurir sudah diubah tetapi akun pengguna gagal disuspend: %w", userID, err)
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "suspend_courier",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) AssignCourierZone(ctx context.Context, userID string, zoneID string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return errors.New("courier profile not found")
	}

	err = s.courierRepo.SetZone(ctx, profile.ID, zoneID)
	if err != nil {
		return err
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "assign_courier_zone",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"zone_id": "%s"}`, zoneID),
	})

	return nil
}
