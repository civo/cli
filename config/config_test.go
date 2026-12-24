package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/civo/cli/common"
)

func TestLoadConfig_VersionCheckOptOut(t *testing.T) {
	origConfig := Current
	t.Cleanup(func() {
		Current = origConfig
	})

	tempDir := t.TempDir()

	tests := []struct {
		name       string
		jsonConfig string
		wantOptOut bool
	}{
		{
			name:       "default config keeps opt-out false",
			jsonConfig: `{"apikeys":{},"meta":{"current_apikey":""}}`,
			wantOptOut: false,
		},
		{
			name:       "disable_version_check in meta sets opt-out true",
			jsonConfig: `{"meta":{"disable_version_check":true}}`,
			wantOptOut: true,
		},
		{
			name:       "disable_version_check false in meta keeps opt-out false",
			jsonConfig: `{"meta":{"disable_version_check":false}}`,
			wantOptOut: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			common.VersionCheckOptOut = false
			SkipAPIInitialization = true
			defer func() {
				common.VersionCheckOptOut = false
				SkipAPIInitialization = false
			}()

			cfgPath := filepath.Join(tempDir, "config.json")
			if err := os.WriteFile(cfgPath, []byte(tt.jsonConfig), 0600); err != nil {
				t.Fatalf("failed to write test config: %v", err)
			}

			loadConfig(cfgPath)

			if common.VersionCheckOptOut != tt.wantOptOut {
				t.Errorf("got VersionCheckOptOut = %v, want %v", common.VersionCheckOptOut, tt.wantOptOut)
			}
		})
	}
}

func TestCheckConfigFile_StatError(t *testing.T) {
	origConfig := Current
	t.Cleanup(func() {
		Current = origConfig
	})
	Current = Config{}

	tempDir := t.TempDir()
	blocker := filepath.Join(tempDir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatalf("failed to create blocker file: %v", err)
	}

	err := checkConfigFile(filepath.Join(blocker, "civo.json"))
	if err == nil {
		t.Fatal("expected error from checkConfigFile when parent path is a file, got nil")
	}
}

func TestCheckConfigFile_CreatesWithPrivateMode(t *testing.T) {
	origConfig := Current
	t.Cleanup(func() {
		Current = origConfig
	})
	Current = Config{}

	cfgPath := filepath.Join(t.TempDir(), "civo.json")
	if err := checkConfigFile(cfgPath); err != nil {
		t.Fatalf("checkConfigFile returned unexpected error: %v", err)
	}

	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("expected config file to exist: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("expected newly created config file to be non-empty")
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Fatalf("got config file permissions %o, want 0600", perm)
	}
}
