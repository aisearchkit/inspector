// Package config contains process-level configuration helpers shared by platform services.
package config

import "os"

// Env returns a non-empty environment value or its fallback.
func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// RuntimeProfileEnabled enables the live process monitor by default. Disabling
// it is honored only when INSPECTOR_ENV=production, so development and test
// environments cannot accidentally lose their diagnostic visibility.
func RuntimeProfileEnabled() bool {
	if os.Getenv("INSPECTOR_ENV") != "production" {
		return true
	}
	return Env("INSPECTOR_PROFILE_ENABLED", "true") != "false"
}
