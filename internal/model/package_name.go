package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidPackageName means a package name could be interpreted as a
// package-manager option or command control text.
var ErrInvalidPackageName = errors.New("invalid package name")

// ValidatePackageName rejects names that can be interpreted as options or
// split into multiple command arguments by package managers.
func ValidatePackageName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: name is empty", ErrInvalidPackageName)
	case !utf8.ValidString(name):
		return fmt.Errorf("%w: name is not valid UTF-8", ErrInvalidPackageName)
	case strings.HasPrefix(name, "-"):
		return fmt.Errorf("%w: name must not start with '-'", ErrInvalidPackageName)
	case strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0:
		return fmt.Errorf("%w: name must not contain whitespace or control characters", ErrInvalidPackageName)
	default:
		return nil
	}
}
