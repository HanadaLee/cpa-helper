package app

import "strings"

// BuildVersion is injected at build time with -ldflags. Local development
// builds stay on "dev", which the browser client treats as non-comparable.
var BuildVersion = "dev"

func RuntimeVersion() string {
	version := strings.TrimSpace(BuildVersion)
	version = strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V")
	if version == "" {
		return "dev"
	}
	return version
}
