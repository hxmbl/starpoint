package model

import (
	"errors"
	"testing"
)

func TestValidatePackageName(t *testing.T) {
	tests := []struct {
		name  string
		valid bool
	}{
		{name: "ripgrep", valid: true},
		{name: "@scope/package", valid: true},
		{name: "", valid: false},
		{name: "-oAPT::Update::Pre-Invoke::=touch /tmp/PWNED", valid: false},
		{name: "two words", valid: false},
		{name: "line\nbreak", valid: false},
		{name: "tab\tname", valid: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePackageName(tt.name)
			if (err == nil) != tt.valid {
				t.Fatalf("ValidatePackageName(%q) error = %v, valid = %t", tt.name, err, tt.valid)
			}
			if !tt.valid && !errors.Is(err, ErrInvalidPackageName) {
				t.Fatalf("ValidatePackageName(%q) error = %v, want ErrInvalidPackageName", tt.name, err)
			}
		})
	}
}
