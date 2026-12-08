package model

import "testing"

func TestValidAdminPasswordLength(t *testing.T) {
	tests := []struct {
		password string
		valid    bool
	}{
		{password: "abc12!", valid: true},
		{password: "12345678901234", valid: true},
		{password: "12345", valid: false},
		{password: "123456789012345", valid: false},
		{password: "éééééé", valid: true},
	}

	for _, test := range tests {
		if got := ValidAdminPassword(test.password); got != test.valid {
			t.Errorf("ValidAdminPassword(%q) = %t, want %t", test.password, got, test.valid)
		}
	}
}
