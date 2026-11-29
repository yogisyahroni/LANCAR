package service

import "testing"

func TestNormalizeCustomerGender(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"male", "male", false},
		{"female", "female", false},
		{"other", "other", false},
		{"  Female  ", "female", false},
		{"", "", false},
		{"   ", "", false},
		{"laki-laki", "", true},
		{"unknown", "", true},
		{"m", "", true},
	}

	for _, tc := range cases {
		got, err := normalizeCustomerGender(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeCustomerGender(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeCustomerGender(%q) returned unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeCustomerGender(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
