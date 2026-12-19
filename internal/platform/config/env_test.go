package config

import "testing"

func TestEnvUsesValueOrFallback(t *testing.T) {
	t.Setenv("INSPECTOR_TEST_VALUE", "configured")
	if got := Env("INSPECTOR_TEST_VALUE", "default"); got != "configured" {
		t.Fatalf("got %q, want configured", got)
	}
	t.Setenv("INSPECTOR_TEST_VALUE", "")
	if got := Env("INSPECTOR_TEST_VALUE", "default"); got != "default" {
		t.Fatalf("got %q, want default", got)
	}
}

func TestRuntimeProfileEnabledDefaultsOnAndOnlyProductionCanDisable(t *testing.T) {
	t.Setenv("INSPECTOR_PROFILE_ENABLED", "false")
	t.Setenv("INSPECTOR_ENV", "development")
	if !RuntimeProfileEnabled() {
		t.Fatal("runtime profile must stay enabled outside production")
	}
	t.Setenv("INSPECTOR_ENV", "production")
	if RuntimeProfileEnabled() {
		t.Fatal("production override should disable runtime profile")
	}
	t.Setenv("INSPECTOR_PROFILE_ENABLED", "true")
	if !RuntimeProfileEnabled() {
		t.Fatal("explicit production enable should enable runtime profile")
	}
}
