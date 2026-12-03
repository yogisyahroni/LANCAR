package domain

import "testing"

func TestValidStaffRole(t *testing.T) {
	valid := []string{"manager", "kitchen", "cashier", "marketing", "finance", "kasir"}
	for _, role := range valid {
		if !ValidStaffRole(role) {
			t.Errorf("ValidStaffRole(%q) = false, want true", role)
		}
	}
	if ValidStaffRole("owner") {
		t.Error("ValidStaffRole(owner) = true, want false")
	}
}

func TestNormalizeStaffRole(t *testing.T) {
	if got := NormalizeStaffRole("kasir"); got != StaffRoleCashier {
		t.Errorf("NormalizeStaffRole(kasir) = %q, want %q", got, StaffRoleCashier)
	}
	if got := NormalizeStaffRole("manager"); got != StaffRoleManager {
		t.Errorf("NormalizeStaffRole(manager) = %q, want %q", got, StaffRoleManager)
	}
}

func TestValidPermissionMask(t *testing.T) {
	if !ValidPermissionMask(0) {
		t.Error("empty mask must be valid")
	}
	if !ValidPermissionMask(PermViewStore | PermManagePromo) {
		t.Error("known permission bits must be valid")
	}
	if ValidPermissionMask(-1) {
		t.Error("negative mask must be invalid")
	}
	if ValidPermissionMask(1 << 20) {
		t.Error("unknown permission bit must be invalid")
	}
}

func TestDefaultPermissionsForRole(t *testing.T) {
	for _, role := range []StaffRole{StaffRoleManager, StaffRoleCashier, StaffRoleKasir, StaffRoleKitchen, StaffRoleMarketing, StaffRoleFinance} {
		mask := DefaultPermissionsForRole(role)
		if mask == 0 {
			t.Errorf("DefaultPermissionsForRole(%q) = 0, want non-zero", role)
		}
		if !ValidPermissionMask(mask) {
			t.Errorf("DefaultPermissionsForRole(%q) = %d contains unknown bits", role, mask)
		}
	}
	if DefaultPermissionsForRole("owner") != 0 {
		t.Error("owner must not map to a staff permission mask")
	}
}

func TestHasPermissionRequiresActiveStaff(t *testing.T) {
	if (*MerchantStaff)(nil).HasPermission(PermViewStore) {
		t.Error("nil staff must not have permissions")
	}
	pending := &MerchantStaff{Status: string(StaffStatusPending), Permissions: PermViewStore}
	if pending.HasPermission(PermViewStore) {
		t.Error("pending staff must not have permissions")
	}
	active := &MerchantStaff{Status: string(StaffStatusActive), Permissions: PermViewStore}
	if !active.HasPermission(PermViewStore) {
		t.Error("active staff with the bit must have the permission")
	}
	if active.HasPermission(PermManageStaff) {
		t.Error("active staff without the bit must not have the permission")
	}
}

func TestHalalStatusValueFallsBackToCertificate(t *testing.T) {
	future := "2999-12-31"
	past := "2000-01-01"
	number := "CERT-123"
	blank := ""

	cases := []struct {
		name string
		m    Merchant
		want string
	}{
		{name: "explicit certified", m: Merchant{HalalStatus: "halal_certified"}, want: "halal_certified"},
		{name: "explicit non halal", m: Merchant{HalalStatus: "non_halal"}, want: "non_halal"},
		{name: "default unknown", m: Merchant{}, want: "unknown"},
		{name: "valid certificate", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &future}, want: "halal_certified"},
		{name: "expired certificate", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &past}, want: "unknown"},
		{name: "blank certificate number", m: Merchant{HalalCertNumber: &blank, HalalExpiryDate: &future}, want: "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.m.HalalStatusValue(); got != tc.want {
				t.Fatalf("HalalStatusValue() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHalalCertValid(t *testing.T) {
	future := "2999-12-31"
	past := "2000-01-01"
	invalid := "31-12-2999"
	number := "CERT-123"
	blank := ""
	empty := ""

	cases := []struct {
		name string
		m    Merchant
		want bool
	}{
		{name: "without certificate", m: Merchant{}, want: false},
		{name: "blank certificate number", m: Merchant{HalalCertNumber: &blank, HalalExpiryDate: &future}, want: false},
		{name: "empty expiry", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &empty}, want: false},
		{name: "unparsable expiry", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &invalid}, want: false},
		{name: "expired certificate", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &past}, want: false},
		{name: "future certificate", m: Merchant{HalalCertNumber: &number, HalalExpiryDate: &future}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.m.HalalCertValid(); got != tc.want {
				t.Fatalf("HalalCertValid() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHalalStatusPtrDefaultsToUnknown(t *testing.T) {
	var m Merchant
	if got := m.HalalStatusPtr(); got == nil || *got != "unknown" {
		t.Fatalf("HalalStatusPtr() = %v, want pointer to unknown", got)
	}
	m.HalalStatus = "non_halal"
	if got := m.HalalStatusPtr(); got == nil || *got != "non_halal" {
		t.Fatalf("HalalStatusPtr() = %v, want pointer to non_halal", got)
	}
}

func TestBusinessTypeHelpers(t *testing.T) {
	if !ValidBusinessType(BusinessTypePerorangan) || !ValidBusinessType(BusinessTypePerusahaan) {
		t.Error("known business types must be valid")
	}
	if ValidBusinessType("badan_lain") {
		t.Error("unknown business type must be invalid")
	}

	if got, err := NormalizeBusinessType(""); err != nil || got != BusinessTypePerorangan {
		t.Errorf("NormalizeBusinessType(empty) = %q, %v, want perorangan, nil", got, err)
	}
	if _, err := NormalizeBusinessType("badan_lain"); err == nil {
		t.Error("NormalizeBusinessType(unknown) must return an error")
	}
	if got, err := NormalizeBusinessType(BusinessTypePerusahaan); err != nil || got != BusinessTypePerusahaan {
		t.Errorf("NormalizeBusinessType(perusahaan) = %q, %v", got, err)
	}

	corporate := Merchant{BusinessType: BusinessTypePerusahaan}
	if !corporate.IsCorporate() {
		t.Error("perusahaan merchant must be corporate")
	}
	individual := Merchant{BusinessType: BusinessTypePerorangan}
	if individual.IsCorporate() {
		t.Error("perorangan merchant must not be corporate")
	}
}
