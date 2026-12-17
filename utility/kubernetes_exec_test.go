//go:build !windows

package utility

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fakeKubectl = `#!/bin/sh
printf '%s\0' "$@" > "$FAKE_KUBECTL_DIR/args"
printf '%s' "$KUBECONFIG" > "$FAKE_KUBECTL_DIR/kubeconfig"
echo merged
`

// installFakeKubectl puts a kubectl on PATH that records its argv and KUBECONFIG
// into the returned directory.
func installFakeKubectl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(fakeKubectl), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_KUBECTL_DIR", dir)
	return dir
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func recordedArgs(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(readFile(t, filepath.Join(dir, "args")), "\x00"), "\x00")
}

func TestSwitchKubernetesContextPassesContextAsSingleArgument(t *testing.T) {
	dir := installFakeKubectl(t)
	context := `a;b $(c) "d"`

	if _, err := switchKubernetesContext(context); err != nil {
		t.Fatal(err)
	}

	want := []string{"config", "use-context", context}
	if got := recordedArgs(t, dir); !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestMergeConfigsPassesKubeconfigToChildOnly(t *testing.T) {
	dir := installFakeKubectl(t)
	t.Setenv("HOME", t.TempDir())
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("KUBECONFIG", "unchanged")
	local := filepath.Join(t.TempDir(), "config")

	data, err := mergeConfigs(local, []byte("apiVersion: v1\n"), false, "cluster")
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "merged\n" {
		t.Errorf("output = %q, want %q", data, "merged\n")
	}
	if want := []string{"config", "view", "--merge", "--flatten"}; !slices.Equal(recordedArgs(t, dir), want) {
		t.Errorf("args = %q, want %q", recordedArgs(t, dir), want)
	}

	paths := filepath.SplitList(readFile(t, filepath.Join(dir, "kubeconfig")))
	if len(paths) != 2 || filepath.Dir(paths[0]) != tmp || paths[1] != local {
		t.Errorf("KUBECONFIG paths = %q, want [<file in %s> %s]", paths, tmp, local)
	}
	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Errorf("temporary kubeconfig %s was not removed", paths[0])
	}
	if got := os.Getenv("KUBECONFIG"); got != "unchanged" {
		t.Errorf("process KUBECONFIG = %q, want it unchanged", got)
	}
}
