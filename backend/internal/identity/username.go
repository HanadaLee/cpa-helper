// Package identity defines CPA-Helper account names, not external provider subjects.
package identity

import (
	"strings"

	"golang.org/x/text/cases"
)

// UsernameKey is the locale-independent Unicode case-folded account identifier.
// Keep the original username for display, usage attribution and audit records.
func UsernameKey(name string) string { return cases.Fold().String(strings.TrimSpace(name)) }
