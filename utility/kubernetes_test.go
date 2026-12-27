package utility

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/civo/civogo"
)

func TestResolveKubeConfigWritePath(t *testing.T) {
	sep := string(filepath.ListSeparator)
	defaultPath := filepath.Join("home", ".kube", "config")
	first := filepath.Join("home", ".kube", "config")
	second := filepath.Join("home", ".kube", "other")

	tests := []struct {
		name     string
		explicit string
		env      string
		want     string
	}{
		{name: "default when empty", explicit: "", env: "", want: defaultPath},
		{name: "explicit wins", explicit: filepath.Join("tmp", "k"), env: first + sep + second, want: filepath.Join("tmp", "k")},
		{name: "first of multipath env", env: first + sep + second, want: first},
		// --local-path is a single file; do not SplitList (would truncate ":" on Unix).
		{name: "explicit path with list separator kept as-is", explicit: first + sep + second, want: first + sep + second},
		{name: "skips empty env segments", env: sep + first, want: first},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveKubeConfigWritePath(tt.explicit, tt.env, defaultPath)
			if got != tt.want {
				t.Fatalf("ResolveKubeConfigWritePath(%q, %q, %q) = %q, want %q", tt.explicit, tt.env, defaultPath, got, tt.want)
			}
		})
	}
}

func TestKubeConfigWritePath(t *testing.T) {
	sep := string(filepath.ListSeparator)
	explicit := filepath.Join("tmp", "explicit-kubeconfig")
	first := filepath.Join("tmp", "kube-a")
	second := filepath.Join("tmp", "kube-b")

	t.Run("explicit wins over KUBECONFIG", func(t *testing.T) {
		t.Setenv("KUBECONFIG", first+sep+second)
		got, err := KubeConfigWritePath(explicit)
		if err != nil {
			t.Fatalf("KubeConfigWritePath: %v", err)
		}
		if got != explicit {
			t.Fatalf("got %q, want %q", got, explicit)
		}
	})

	t.Run("first of multipath KUBECONFIG", func(t *testing.T) {
		t.Setenv("KUBECONFIG", first+sep+second)
		got, err := KubeConfigWritePath("")
		if err != nil {
			t.Fatalf("KubeConfigWritePath: %v", err)
		}
		if got != first {
			t.Fatalf("got %q, want %q", got, first)
		}
	})

	t.Run("falls back to ~/.kube/config", func(t *testing.T) {
		t.Setenv("KUBECONFIG", "")
		want, err := DefaultKubeConfigPath()
		if err != nil {
			t.Fatalf("DefaultKubeConfigPath: %v", err)
		}
		got, err := KubeConfigWritePath("")
		if err != nil {
			t.Fatalf("KubeConfigWritePath: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("explicit path with list separator kept as-is", func(t *testing.T) {
		t.Setenv("KUBECONFIG", "")
		pathWithSep := first + sep + second
		got, err := KubeConfigWritePath(pathWithSep)
		if err != nil {
			t.Fatalf("KubeConfigWritePath: %v", err)
		}
		if got != pathWithSep {
			t.Fatalf("got %q, want %q", got, pathWithSep)
		}
	})
}

func TestKubeConfigEnvContains(t *testing.T) {
	sep := string(filepath.ListSeparator)
	first := filepath.Join("tmp", "kube-a")
	second := filepath.Join("tmp", "kube-b")
	env := first + sep + second

	if !KubeConfigEnvContains(first, env) {
		t.Fatalf("expected %q to be in %q", first, env)
	}
	if !KubeConfigEnvContains(second, env) {
		t.Fatalf("expected %q to be in %q", second, env)
	}
	if KubeConfigEnvContains(filepath.Join("tmp", "other"), env) {
		t.Fatalf("did not expect unrelated path to match")
	}
	if KubeConfigEnvContains(first, "") {
		t.Fatalf("empty env should not contain paths")
	}
}

func TestRemoveApplicationFromInstalledListSimpleName(t *testing.T) {
	current := []civogo.KubernetesInstalledApplication{
		{
			Name: "mysql",
		},
	}
	uninstall := "mysql"

	ret := RemoveApplicationFromInstalledList(current, uninstall)

	if ret != "" {
		t.Errorf("expected '', got '%s'", ret)
	}
}

func TestRemoveApplicationFromInstalledListMissing(t *testing.T) {
	current := []civogo.KubernetesInstalledApplication{
		{
			Name: "mysql",
		},
	}
	uninstall := "postgresql"

	ret := RemoveApplicationFromInstalledList(current, uninstall)

	if ret != "mysql" {
		t.Errorf("expected 'mysql', got '%s'", ret)
	}
}

func TestRemoveApplicationFromInstalledListWithMultiple(t *testing.T) {
	current := []civogo.KubernetesInstalledApplication{
		{
			Name: "mysql",
		},
		{
			Name: "postgresql",
		},
		{
			Name: "redis",
		},
	}
	uninstall := "postgresql,mysql"

	ret := RemoveApplicationFromInstalledList(current, uninstall)

	if ret != "redis" {
		t.Errorf("expected 'redis', got '%s'", ret)
	}
}

// func TestRemoveApplicationFromInstalledListWithPlan(t *testing.T) {
// 	current := []civogo.KubernetesInstalledApplication{
// 		{
// 			Name: "mysql",
// 		},
// 	}
// 	uninstall := "mysql"

// 	ret := RemoveApplicationFromInstalledList(current, uninstall)

// 	if ret != "mysql" {
// 		t.Errorf("expected 'mysql', got '%s'", ret)
// 	}
// }

func TestMatchNodePools(t *testing.T) {
	tests := []struct {
		name    string
		ids     []string
		search  string
		partial func(id, search string) bool
		want    []string
	}{
		{
			name:    "prefix of one ID",
			ids:     []string{"aaaaaa-1", "bbbbbb-2", "cccccc-3"},
			search:  "bbbbbb",
			partial: strings.HasPrefix,
			want:    []string{"bbbbbb-2"},
		},
		{
			name:    "prefix of several IDs returns all of them",
			ids:     []string{"worker-cpu", "system", "worker-gpu"},
			search:  "worker",
			partial: strings.HasPrefix,
			want:    []string{"worker-cpu", "worker-gpu"},
		},
		{
			name:    "exact ID wins over a longer ID",
			ids:     []string{"worker-gpu", "worker"},
			search:  "worker",
			partial: strings.HasPrefix,
			want:    []string{"worker"},
		},
		{
			name:    "ID fragment in the middle does not match as a prefix",
			ids:     []string{"aaaaaa-bbbbbb", "cccccc-1"},
			search:  "bbbbbb",
			partial: strings.HasPrefix,
			want:    []string{},
		},
		{
			name:    "ID fragment in the middle matches with Contains",
			ids:     []string{"aaaaaa-bbbbbb", "cccccc-1"},
			search:  "bbbbbb",
			partial: strings.Contains,
			want:    []string{"aaaaaa-bbbbbb"},
		},
		{
			name:    "ID listed twice is one match",
			ids:     []string{"aaaaaa-1", "aaaaaa-1"},
			search:  "aaaaaa",
			partial: strings.HasPrefix,
			want:    []string{"aaaaaa-1"},
		},
		{
			name:    "unknown ID",
			ids:     []string{"aaaaaa-1", "bbbbbb-2"},
			search:  "zzzzzz",
			partial: strings.HasPrefix,
			want:    []string{},
		},
		{
			name:    "no pools",
			ids:     []string{},
			search:  "aaaaaa",
			partial: strings.HasPrefix,
			want:    []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchNodePools(tt.ids, tt.search, tt.partial); !slices.Equal(got, tt.want) {
				t.Errorf("MatchNodePools(%v, %q) = %v, want %v", tt.ids, tt.search, got, tt.want)
			}
		})
	}
}

func TestIsAppCompatibleWithClusterType(t *testing.T) {
	tests := []struct {
		name         string
		requestedApp string
		clusterType  string
		want         bool
	}{
		{
			name:         "metrics-server is not compatible with talos",
			requestedApp: "metrics-server",
			clusterType:  "talos",
			want:         false,
		},
		{
			name:         "metrics-server is compatible with k3s",
			requestedApp: "metrics-server",
			clusterType:  "k3s",
			want:         true,
		},
		{
			name:         "other app is compatible with talos",
			requestedApp: "traefik2-nodeport",
			clusterType:  "talos",
			want:         true,
		},
		{
			name:         "other app is compatible with k3s",
			requestedApp: "traefik2-nodeport",
			clusterType:  "k3s",
			want:         true,
		},
		{
			name:         "unknown cluster type has no restrictions",
			requestedApp: "metrics-server",
			clusterType:  "",
			want:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isAppCompatibleWithClusterType(tt.requestedApp, tt.clusterType); got != tt.want {
				t.Errorf("isAppCompatibleWithClusterType(%q, %q) = %v, want %v", tt.requestedApp, tt.clusterType, got, tt.want)
			}
		})
	}
}
