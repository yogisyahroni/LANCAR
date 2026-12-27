package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
)

func (s *AuthService) Register(ctx context.Context, userID string, fullName, email, storeName, defaultPickupAddress, awbSenderName string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}

	user.FullName = fullName
	if email != "" {
		user.Email = &email
	}
	if storeName != "" {
		user.StoreName = &storeName
	}
	if defaultPickupAddress != "" {
		user.DefaultPickupAddress = &defaultPickupAddress
	}

	awbSenderName = strings.TrimSpace(awbSenderName)
	if awbSenderName != "" {
		if user.AWBSenderName == nil || *user.AWBSenderName != awbSenderName {
			exists, err := s.userRepo.CheckAWBSenderName(ctx, awbSenderName)
			if err != nil {
				return errors.New("failed to check awb sender name availability")
			}
			if exists {
				return errors.New("nama pengirim awb sudah digunakan, silakan pilih yang lain")
			}
		}
		user.AWBSenderName = &awbSenderName
	}

	user.Status = domain.StatusActive
	user.UpdatedAt = time.Now()

	return s.userRepo.Update(ctx, user)
}

func (s *AuthService) CheckSenderName(ctx context.Context, senderName string) error {
	senderName = strings.TrimSpace(senderName)
	if senderName == "" {
		return errors.New("nama pengirim awb tidak boleh kosong")
	}
	if len(senderName) < 3 || len(senderName) > 50 {
		return errors.New("nama pengirim awb harus 3-50 karakter")
	}

	// Check alphanumeric + space only
	isAlphaNumericSpace := true
	for _, char := range senderName {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != ' ' && char != '-' {
			isAlphaNumericSpace = false
			break
		}
	}
	if !isAlphaNumericSpace {
		return errors.New("nama pengirim awb hanya boleh berisi huruf, angka, spasi, dan strip")
	}

	exists, err := s.userRepo.CheckAWBSenderName(ctx, senderName)
	if err != nil {
		return err
	}
	if exists {
		return errors.New("nama pengirim awb sudah digunakan, silakan pilih yang lain")
	}
	return nil
}

func (s *AuthService) SetPIN(ctx context.Context, userID string, pin string) error {
	pinHash, err := utils.HashPassword(pin)
	if err != nil {
		return err
	}
	err = s.userRepo.SetPIN(ctx, userID, pinHash)
	if err != nil {
		return err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "set_pin",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	return s.userRepo.GetByID(ctx, id)
}

func (s *AuthService) UpdateProfilePhoto(ctx context.Context, userID string, filename string, content io.Reader) (string, error) {
	// Block couriers from updating photo if it has been locked by admin (basecamp photo)
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("user not found: %w", err)
	}
	if user.Role == domain.RoleCourier && user.ProfilePhotoLockedAt != nil {
		return "", fmt.Errorf("foto profil Anda telah dikunci oleh admin dan tidak dapat diubah secara mandiri")
	}

	url, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save profile photo: %w", err)
	}

	err = s.userRepo.UpdatePhotoURL(ctx, userID, url)
	if err != nil {
		return "", err
	}

	return url, nil
}

// AdminSetCourierProfilePhoto is the admin-only endpoint to take the courier's official
// profile photo at basecamp. After this, the courier's photo is permanently locked.
func (s *AuthService) AdminSetCourierProfilePhoto(ctx context.Context, adminID, courierUserID string, filename string, content io.Reader) (string, error) {
	// 1. Validate courier exists and is a courier
	courier, err := s.userRepo.GetByID(ctx, courierUserID)
	if err != nil || courier == nil {
		return "", fmt.Errorf("courier not found")
	}
	if courier.Role != domain.RoleCourier {
		return "", fmt.Errorf("user %s is not a courier", courierUserID)
	}

	// 2. Upload photo to storage
	photoURL, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save profile photo: %w", err)
	}

	// 3. Lock photo in DB atomically
	if err := s.userRepo.LockProfilePhoto(ctx, courierUserID, adminID, photoURL); err != nil {
		return "", fmt.Errorf("failed to lock profile photo: %w", err)
	}

	// 4. Audit log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  adminID,
		Action:   "admin_lock_courier_profile_photo",
		TargetID: courierUserID,
		Payload:  fmt.Sprintf(`{"photo_url": "%s"}`, photoURL),
	})

	// 5. Notify courier via email (FCM push will be wired in future sprint)
	if courier.Email != nil {
		_ = s.emailService.SendGenericNotification(*courier.Email, courier.FullName,
			"Foto Profil Anda Sudah Aktif",
			"Selamat! Foto profil Anda telah diambil oleh tim admin TEMBUS dan sudah aktif. Anda sekarang siap menerima order pertama Anda.",
		)
	}

	return photoURL, nil
}

func (s *AuthService) UpdateUserRole(ctx context.Context, userID string, role string) error {
	err := s.userRepo.UpdateRole(ctx, userID, role)
	if err != nil {
		return err
	}

	// Create Audit Log
	//
	// Pelaku diambil dari konteks, bukan di-hardcode "system". Jejak yang tidak
	// menyebut admin yang sebenarnya tidak berguna untuk pertanggungjawaban —
	// catatannya ada, tetapi tidak menjawab "siapa".
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  getActorIDFromContext(ctx),
		Action:   "update_user_role",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"role": "%s"}`, role),
	})

	return nil
}
func (s *AuthService) CreateAdminUser(ctx context.Context, actorID string, fullName, phoneNumber, role string) (*domain.User, error) {
	// Only super_admin can create admins (enforced in handler, but good to check here if needed)

	// Check if user already exists
	existing, _ := s.userRepo.GetByPhoneNumber(ctx, phoneNumber)
	if existing != nil {
		return nil, errors.New("user with this phone number already exists")
	}

	user := &domain.User{
		ID:          uuid.New().String(),
		PhoneNumber: phoneNumber,
		FullName:    fullName,
		Role:        domain.UserRole(role),
		Status:      domain.StatusActive,
		IsVerified:  true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err := s.userRepo.Create(ctx, user)
	if err != nil {
		return nil, err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "create_admin_user",
		TargetID: user.ID,
		Payload:  fmt.Sprintf(`{"role": "%s", "full_name": "%s"}`, role, fullName),
	})

	return user, nil
}

func (s *AuthService) GetRolePermissions(ctx context.Context, role string) ([]string, error) {
	return s.userRepo.GetPermissionsByRole(ctx, role)
}

// UpdateBankProfile memperbarui data rekening bank penjual/kurir untuk pencairan dana/settlement.
func (s *AuthService) UpdateBankProfile(ctx context.Context, userID, bankName, accountNumber, accountHolder string) error {
	bankName = strings.TrimSpace(bankName)
	accountNumber = strings.TrimSpace(accountNumber)
	accountHolder = strings.TrimSpace(accountHolder)

	if bankName == "" || accountNumber == "" || accountHolder == "" {
		return errors.New("bank_name, bank_account_number, and bank_account_holder are required")
	}

	return s.userRepo.UpdateBankProfile(ctx, userID, bankName, accountNumber, accountHolder)
}
