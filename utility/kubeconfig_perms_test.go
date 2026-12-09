//go:build !windows

package utility

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWriteConfigPermissions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldMask := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(oldMask) })

	tests := []struct {
		name     string
		existing []byte
		mode     os.FileMode
	}{
		{name: "new file"},
		{name: "existing world-readable file", existing: []byte("old"), mode: 0o644},
		{name: "existing group-writable file", existing: []byte("old"), mode: 0o664},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			if tt.existing != nil {
				if err := os.WriteFile(path, tt.existing, tt.mode); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, tt.mode); err != nil {
					t.Fatal(err)
				}
			}

			want := []byte("apiVersion: v1\n")
			if err := writeConfig(path, want, true, false, false, "test"); err != nil {
				t.Fatalf("writeConfig: %v", err)
			}

			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Errorf("mode = %v, want %v", got, os.FileMode(0o600))
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Errorf("contents = %q, want %q", got, want)
			}
		})
	}
}

func TestCheckKubeDir(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(oldMask) })

	tests := []struct {
		name     string
		existing os.FileMode
		want     os.FileMode
	}{
		{name: "creates missing dir owner-only", want: 0o700},
		{name: "leaves existing dir mode alone", existing: 0o755, want: 0o755},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			dir := filepath.Join(home, ".kube")
			if tt.existing != 0 {
				if err := os.Mkdir(dir, tt.existing); err != nil {
					t.Fatal(err)
				}
			}

			if err := checkKubeDir(); err != nil {
				t.Fatalf("checkKubeDir: %v", err)
			}

			info, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != tt.want {
				t.Errorf("mode = %v, want %v", got, tt.want)
			}
		})
	}
}
