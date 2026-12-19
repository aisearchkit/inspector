package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformDataDir(t *testing.T) {
	tests := []struct {
		name, home, goos, xdg, local, want string
	}{
		{"linux default", "/home/test", "linux", "", "", "/home/test/.local/share/inspect"},
		{"linux XDG", "/home/test", "linux", "/mnt/data", "", "/mnt/data/inspect"},
		{"linux ignores relative XDG", "/home/test", "linux", "relative", "", "/home/test/.local/share/inspect"},
		{"macOS", "/Users/test", "darwin", "", "", "/Users/test/Library/Application Support/inspect"},
		{"Windows local app data", `C:\Users\test`, "windows", "", `C:\Users\test\AppData\Local`, filepath.Join(`C:\Users\test\AppData\Local`, "inspect")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := platformDataDir(tt.home, tt.goos, tt.xdg, tt.local)
			if got != tt.want {
				t.Fatalf("platformDataDir() = %q, want %q", got, tt.want)
			}
			if strings.Contains(strings.ToLower(got), "esinspector") {
				t.Fatalf("data directory contains legacy product-specific path: %q", got)
			}
		})
	}
}
