package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"time"

	"tembus/merchant-service/internal/domain"
)

// staffServiceImpl — implementasi domain.StaffService.
// SEMUA guard corporate-only + server-side authorization ada di sini
// (anti-BOLA: Enatega gagal karena authz client-trusted).
type staffServiceImpl struct {
	merchantRepo domain.MerchantRepository
	staffRepo    domain.StaffRepository
	notifier     domain.StaffNotifier
	accessRepo   domain.MerchantAccessRepository
}

func NewStaffService(mr domain.MerchantRepository, sr domain.StaffRepository, n domain.StaffNotifier, accessRepos ...domain.MerchantAccessRepository) domain.StaffService {
	var ar domain.MerchantAccessRepository
	if len(accessRepos) > 0 {
		ar = accessRepos[0]
	}
	return &staffServiceImpl{merchantRepo: mr, staffRepo: sr, notifier: n, accessRepo: ar}
}

// requireCorporateOwner — pastikan userID adalah OWNER merchant korporat.
// Individual (perorangan) TIDAK boleh punya staff → error explisit.
func (s *staffServiceImpl) requireCorporateOwner(ctx context.Context, userID, merchantID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByID(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	if !m.IsCorporate() {
		return nil, errors.New("staff management hanya untuk merchant tipe perusahaan")
	}
	if m.UserID != userID {
		return nil, errors.New("hanya owner toko yang boleh mengelola staff")
	}
	return m, nil
}

func genInviteToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Invite — owner mengundang staff baru (pending).
func (s *staffServiceImpl) Invite(ctx context.Context, ownerUserID, merchantID string, req domain.InviteStaffRequest) (*domain.MerchantStaff, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	m, err := s.requireCorporateOwner(ctx, ownerUserID, merchantID)
	if err != nil {
		return nil, err
	}
	token, err := genInviteToken()
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}
	role := domain.NormalizeStaffRole(req.Role)
	staff := &domain.MerchantStaff{
		MerchantID:      merchantID,
		Role:            string(role),
		InviteToken:     token,
		InvitedBy:       ownerUserID,
		Status:          string(domain.StaffStatusPending),
		Permissions:     domain.DefaultPermissionsForRole(role),
		InviteEmail:     req.Email,
		InvitePhone:     req.Phone,
		InviteExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	}
	if err := s.staffRepo.Create(ctx, staff); err != nil {
		return nil, err
	}
	if s.accessRepo != nil {
		branchIDs := req.BranchIDs
		if len(branchIDs) == 0 {
			branches, branchErr := s.accessRepo.ListBranches(ctx, merchantID)
			if branchErr != nil {
				return nil, fmt.Errorf("resolve default branch access: %w", branchErr)
			}
			for _, branch := range branches {
				if branch.IsActive {
					branchIDs = append(branchIDs, branch.ID)
				}
			}
		}
		if len(branchIDs) == 0 {
			return nil, errors.New("merchant belum memiliki branch aktif")
		}
		if err := s.accessRepo.ReplaceStaffBranches(ctx, merchantID, staff.ID, branchIDs); err != nil {
			return nil, fmt.Errorf("assign staff branch: %w", err)
		}
		staff.BranchIDs = append([]string(nil), branchIDs...)
	}
	// Kirim notifikasi (email/WA) best-effort; tidak gagal-kan invite kalau notif gagal.
	if s.notifier != nil {
		go func() {
			ctx := context.Background()
			if req.Email != "" {
				if err := s.notifier.SendInviteEmail(ctx, req.Email, req.Message, token, m.NamaToko); err != nil {
					log.Printf("[StaffInvite] email gagal: %v", err)
				}
			}
			if req.Phone != "" {
				if err := s.notifier.SendInviteWhatsApp(ctx, req.Phone, req.Message, token, m.NamaToko); err != nil {
					log.Printf("[StaffInvite] WA gagal: %v", err)
				}
			}
		}()
	}
	return staff, nil
}

// ListStaff — list staff toko. Akses: owner ATAU staff aktif dengan PermManageStaff.
func (s *staffServiceImpl) ListStaff(ctx context.Context, requesterUserID, merchantID string) (*domain.StaffListResult, error) {
	canManage := false
	// Owner selalu boleh lihat.
	m, err := s.merchantRepo.GetByID(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	if !m.IsCorporate() {
		return nil, errors.New("merchant perorangan tidak memiliki staff")
	}
	if m.UserID != requesterUserID {
		// Bukan owner → harus staff aktif dengan permission manage staff.
		st, err := s.staffRepo.GetActiveByUser(ctx, requesterUserID)
		if err != nil {
			return nil, err
		}
		if st == nil || st.MerchantID != merchantID || !st.HasPermission(domain.PermManageStaff) {
			return nil, errors.New("tidak memiliki akses ke staff toko ini")
		}
		if s.accessRepo != nil {
			access := domain.MerchantAccessFromContext(ctx)
			if _, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
				UserID: requesterUserID, MerchantID: merchantID, BranchID: access.BranchID,
				DeviceID: access.DeviceID, SessionToken: access.SessionToken,
				RequiredPermission: domain.PermManageStaff,
			}); err != nil {
				return nil, err
			}
		}
		canManage = true
	} else {
		canManage = true
	}
	list, err := s.staffRepo.ListByMerchant(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	// enrich nama/email (best-effort).
	if repo, ok := s.staffRepo.(interface {
		enrichNames(context.Context, []*domain.MerchantStaff) error
	}); ok {
		_ = repo.enrichNames(ctx, list)
	}
	if s.accessRepo != nil {
		for _, staff := range list {
			if branches, branchErr := s.accessRepo.ListStaffBranches(ctx, merchantID, staff.ID); branchErr == nil {
				staff.BranchIDs = branches
			}
		}
	}
	return &domain.StaffListResult{Staff: list, CanManage: canManage}, nil
}

// AcceptInvite — staff menerima undangan → user_id diset, status active, role merchant_staff.
func (s *staffServiceImpl) AcceptInvite(ctx context.Context, userID, token string) (*domain.MerchantStaff, error) {
	if atomicRepo, ok := s.staffRepo.(domain.InviteAcceptanceRepository); ok {
		st, err := atomicRepo.AcceptInvite(ctx, token, userID)
		if err != nil {
			return nil, err
		}
		if err := s.staffRepo.SetUserRole(ctx, userID, "merchant_staff"); err != nil {
			// Compensating rollback: staf sudah telanjur diaktifkan, jadi harus
			// dicabut lagi. Bila pencabutan GAGAL, hasil akhirnya staf tetap aktif
			// dengan role merchant_staff sementara pemanggil membaca bahwa undangan
			// gagal — akses yang tidak diinginkan tanpa jejak. Karena itu kegagalan
			// pencabutan dicatat, bukan dibuang.
			if revErr := s.staffRepo.UpdateStatus(ctx, st.ID, string(domain.StaffStatusRevoked)); revErr != nil {
				slog.ErrorContext(ctx, "staff invite rollback FAILED — staff may remain active with merchant_staff role",
					"staff_id", st.ID, "user_id", userID, "error", revErr)
			}
			return nil, fmt.Errorf("set staff user role: %w", err)
		}
		return st, nil
	}
	st, err := s.staffRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, errors.New("undangan tidak valid atau sudah tidak tersedia")
	}
	if st.Status != string(domain.StaffStatusPending) {
		return nil, errors.New("undangan sudah digunakan atau dicabut")
	}
	if !st.InviteExpiresAt.IsZero() && !time.Now().UTC().Before(st.InviteExpiresAt) {
		if revErr := s.staffRepo.UpdateStatus(ctx, st.ID, string(domain.StaffStatusRevoked)); revErr != nil {
			slog.ErrorContext(ctx, "expired invite NOT marked revoked — invite stays visible as pending",
				"staff_id", st.ID, "error", revErr)
		}
		return nil, errors.New("undangan sudah kedaluwarsa")
	}
	if err := s.staffRepo.SetUserAndActivate(ctx, st.ID, userID); err != nil {
		return nil, err
	}
	// Promote role user → merchant_staff (login sebagai staff).
	if err := s.staffRepo.SetUserRole(ctx, userID, "merchant_staff"); err != nil {
		if revErr := s.staffRepo.UpdateStatus(ctx, st.ID, string(domain.StaffStatusRevoked)); revErr != nil {
			slog.ErrorContext(ctx, "staff invite rollback FAILED — staff may remain active with merchant_staff role",
				"staff_id", st.ID, "user_id", userID, "error", revErr)
		}
		return nil, err
	}
	// Re-fetch untuk response.
	st, err = s.staffRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// UpdateStaff — owner ubah role/status staff. Guard: owner + scope merchant.
func (s *staffServiceImpl) UpdateStaff(ctx context.Context, ownerUserID, merchantID, staffID string, req domain.UpdateStaffRequest) (*domain.MerchantStaff, error) {
	if _, err := s.requireCorporateOwner(ctx, ownerUserID, merchantID); err != nil {
		return nil, err
	}
	st, err := s.staffRepo.GetByID(ctx, merchantID, staffID)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, errors.New("staff tidak ditemukan di toko ini")
	}
	if req.Permissions != nil && !domain.ValidPermissionMask(*req.Permissions) {
		return nil, errors.New("hak akses staff tidak valid")
	}
	if req.Role != nil {
		if !domain.ValidStaffRole(*req.Role) {
			return nil, errors.New("role staff tidak valid")
		}
		normalizedRole := domain.NormalizeStaffRole(*req.Role)
		perms := domain.DefaultPermissionsForRole(normalizedRole)
		if req.Permissions != nil {
			perms = *req.Permissions
		}
		if err := s.staffRepo.UpdateRole(ctx, staffID, string(normalizedRole), perms); err != nil {
			return nil, err
		}
		st.Role = string(normalizedRole)
		st.Permissions = perms
	} else if req.Permissions != nil {
		if err := s.staffRepo.UpdateRole(ctx, staffID, st.Role, *req.Permissions); err != nil {
			return nil, err
		}
		st.Permissions = *req.Permissions
	}
	if req.Status != nil {
		if *req.Status != string(domain.StaffStatusActive) && *req.Status != string(domain.StaffStatusRevoked) {
			return nil, errors.New("status harus active atau revoked")
		}
		// Tidak boleh revoke diri sendiri (owner tetap pegang toko).
		if *req.Status == string(domain.StaffStatusRevoked) && st.UserID != nil && *st.UserID == ownerUserID {
			return nil, errors.New("tidak dapat mencabut akses owner")
		}
		if err := s.staffRepo.UpdateStatus(ctx, staffID, *req.Status); err != nil {
			return nil, err
		}
		st.Status = *req.Status
	}
	return st, nil
}

// PermissionCheck — untuk endpoint lain (order/accept) cek staff punya perm.
func (s *staffServiceImpl) PermissionCheck(ctx context.Context, userID, merchantID string, perm int) (bool, error) {
	if s.accessRepo != nil {
		access := domain.MerchantAccessFromContext(ctx)
		if access.SessionToken != "" {
			_, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
				UserID: userID, MerchantID: merchantID, BranchID: access.BranchID,
				DeviceID: access.DeviceID, SessionToken: access.SessionToken,
				RequiredPermission: perm,
			})
			return err == nil, err
		}
	}
	st, err := s.staffRepo.GetActiveByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	if st == nil || st.MerchantID != merchantID {
		return false, nil
	}
	return st.HasPermission(perm), nil
}
