package kubernetes

import (
	"errors"
	"strings"
	"testing"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
)

func TestShouldRemoveKubeconfigContext(t *testing.T) {
	if !shouldRemoveKubeconfigContext(false) {
		t.Fatal("expected kubeconfig context removal by default")
	}
	if shouldRemoveKubeconfigContext(true) {
		t.Fatal("expected --keep-kubeconfig to retain the context")
	}
}

func TestShouldDeleteFirewall(t *testing.T) {
	if !shouldDeleteFirewall(false) {
		t.Fatal("expected firewall deletion by default")
	}
	if shouldDeleteFirewall(true) {
		t.Fatal("expected --keep-firewalls to retain the firewall")
	}
}

func TestVolumeNames(t *testing.T) {
	got := volumeNames([]pendingVolume{
		{ID: "vol-1", Name: "data"},
		{ID: "vol-2", Name: ""},
	})
	want := []string{"data", "vol-2"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("volumeNames() = %v, want %v", got, want)
	}
}

func TestLeftBehindVolumesInfo(t *testing.T) {
	if got := leftBehindVolumesInfo("demo", nil, true); got != "" {
		t.Fatalf("empty volumes should produce no message, got %q", got)
	}

	got := leftBehindVolumesInfo("demo", []pendingVolume{
		{ID: "abc", Name: "pvc-data"},
	}, true)
	for _, want := range []string{
		"Volumes left behind for Kubernetes cluster demo:",
		"- pvc-data (abc)",
		"--delete-volumes",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("message missing %q:\n%s", want, got)
		}
	}

	got = leftBehindVolumesInfo("demo", []pendingVolume{
		{ID: "abc", Name: "pvc-data"},
	}, false)
	if strings.Contains(got, "--delete-volumes") {
		t.Fatalf("failed --delete-volumes path should not suggest the flag again:\n%s", got)
	}
}

func TestFirewallSafeToDelete(t *testing.T) {
	if !firewallSafeToDelete(1, 0, 0) {
		t.Fatal("exclusive cluster firewall should be deletable")
	}
	if !firewallSafeToDelete(0, 0, 0) {
		t.Fatal("firewall with no other attachments should be deletable")
	}
	if firewallSafeToDelete(2, 0, 0) {
		t.Fatal("firewall shared by two clusters must not be auto-deleted")
	}
	if firewallSafeToDelete(1, 1, 0) {
		t.Fatal("firewall still attached to an instance must not be auto-deleted")
	}
	if firewallSafeToDelete(1, 0, 1) {
		t.Fatal("firewall still attached to a load balancer must not be auto-deleted")
	}
}

func TestFirewallLooksClusterCreated(t *testing.T) {
	if !firewallLooksClusterCreated("demo", "demo") {
		t.Fatal("same name should look cluster-created")
	}
	if !firewallLooksClusterCreated("Demo", "demo") {
		t.Fatal("name match should be case-insensitive")
	}
	// Documented / README form: "Kubernetes cluster: Demo"
	if !firewallLooksClusterCreated("Kubernetes cluster: Demo", "Demo") {
		t.Fatal("README-style firewall name should look cluster-created")
	}
	if !firewallLooksClusterCreated("kubernetes cluster: demo", "Demo") {
		t.Fatal("README-style name match should be case-insensitive")
	}
	if firewallLooksClusterCreated("Kubernetes cluster: other", "Demo") {
		t.Fatal("prefixed name for a different cluster must not match")
	}
	if firewallLooksClusterCreated("my-fw", "demo") {
		t.Fatal("--existing-firewall with a different name must not look cluster-created")
	}
	if firewallLooksClusterCreated("", "demo") {
		t.Fatal("empty firewall name must not look cluster-created")
	}
}

func TestShouldWaitForClusterGone(t *testing.T) {
	if shouldWaitForClusterGone(false, false) {
		t.Fatal("default delete must not wait")
	}
	if !shouldWaitForClusterGone(true, false) {
		t.Fatal("--wait should enable waiting")
	}
	if !shouldWaitForClusterGone(false, true) {
		t.Fatal("--delete-volumes should imply waiting")
	}
	// --wait is independent of whether remote cleanup will run (e.g. --keep-firewalls).
	if !shouldWaitForClusterGone(true, false) {
		t.Fatal("--wait with nothing to clean up must still wait")
	}
}

func TestDeleteThenWaitPhases(t *testing.T) {
	// Multi-cluster --wait: every delete is requested before any wait, so total
	// time is bounded by the slowest cluster rather than the sum of waits.
	order := deleteThenWaitOrder(3, true)
	want := []string{"delete:0", "delete:1", "delete:2", "wait:0", "wait:1", "wait:2"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", order, want)
	}
	order = deleteThenWaitOrder(2, false)
	want = []string{"delete:0", "delete:1"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("no-wait order = %v, want %v", order, want)
	}
}

func TestLeftBehindFirewallsInfo(t *testing.T) {
	if got := leftBehindFirewallsInfo("demo", nil); got != "" {
		t.Fatalf("empty list should produce no message, got %q", got)
	}
	got := leftBehindFirewallsInfo("Demo", []string{"Kubernetes cluster: Demo (fw-1)"})
	for _, want := range []string{
		"Firewall(s) left behind for Kubernetes cluster Demo:",
		"- Kubernetes cluster: Demo (fw-1)",
		"--wait",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("message missing %q:\n%s", want, got)
		}
	}
}

func TestDeletionPlanVolumeSplit(t *testing.T) {
	// Mirrors printDeletionPlan: without --delete-volumes, attached volumes are
	// kept (warned before confirm); with the flag they are queued for delete.
	vols := []pendingVolume{{ID: "v1", Name: "pvc"}}
	kept, deleting := planVolumes(false, vols)
	if len(kept) != 1 || len(deleting) != 0 {
		t.Fatalf("keep path: kept=%v deleting=%v", kept, deleting)
	}
	kept, deleting = planVolumes(true, vols)
	if len(kept) != 0 || len(deleting) != 1 {
		t.Fatalf("delete path: kept=%v deleting=%v", kept, deleting)
	}
}

func TestFirewallWillAutoDelete(t *testing.T) {
	if !firewallWillAutoDelete(false, true, true, true) {
		t.Fatal("exclusive cluster-owned firewall should auto-delete by default")
	}
	if firewallWillAutoDelete(true, true, true, true) {
		t.Fatal("--keep-firewalls must suppress auto-delete")
	}
	if firewallWillAutoDelete(false, true, true, false) {
		t.Fatal("user-supplied existing firewall must not auto-delete")
	}
	if firewallWillAutoDelete(false, true, false, true) {
		t.Fatal("shared firewall must not auto-delete")
	}
	if firewallWillAutoDelete(false, false, true, true) {
		t.Fatal("uninspected firewall must not auto-delete")
	}
}

func TestKubeconfigServerMatches(t *testing.T) {
	cases := []struct {
		server, endpoint, master string
		want                     bool
	}{
		{"https://1.2.3.4:6443", "", "1.2.3.4", true},
		{"https://k3s-demo.example.com", "https://k3s-demo.example.com", "", true},
		{"https://other.example.com:6443", "https://k3s-demo.example.com", "1.2.3.4", false},
		{"", "https://k3s-demo.example.com", "1.2.3.4", false},
		{"https://1.2.3.4:6443", "https://1.2.3.4", "", true},
		// Substring / prefix must not match.
		{"https://10.0.0.10:6443", "", "10.0.0.1", false},
		{"https://other-k8s.example.com", "k8s.example.com", "", false},
	}
	for _, tc := range cases {
		if got := kubeconfigServerMatches(tc.server, tc.endpoint, tc.master); got != tc.want {
			t.Fatalf("kubeconfigServerMatches(%q, %q, %q) = %v, want %v",
				tc.server, tc.endpoint, tc.master, got, tc.want)
		}
	}
}

func TestClusterIsGone(t *testing.T) {
	if clusterIsGone(nil) {
		t.Fatal("nil error is not gone")
	}
	if !clusterIsGone(civogo.DatabaseKubernetesClusterNotFoundError) {
		t.Fatal("typed not-found should count as gone")
	}
	if !clusterIsGone(civogo.HTTPError{Code: 404, Status: "404 Not Found", Reason: "missing"}) {
		t.Fatal("HTTP 404 should count as gone")
	}
	if clusterIsGone(civogo.HTTPError{Code: 500, Status: "500", Reason: "boom"}) {
		t.Fatal("HTTP 500 must not count as gone")
	}
	if clusterIsGone(errors.New("network down")) {
		t.Fatal("transient errors must not count as gone")
	}
}

func TestHumanReadableOutput(t *testing.T) {
	orig := common.OutputFormat
	t.Cleanup(func() { common.OutputFormat = orig })

	common.OutputFormat = ""
	if !humanReadableOutput() {
		t.Fatal("default format should be human-readable")
	}
	common.OutputFormat = "json"
	if humanReadableOutput() {
		t.Fatal("json should not be human-readable")
	}
	common.OutputFormat = "custom"
	if humanReadableOutput() {
		t.Fatal("custom should not be human-readable")
	}
}

func TestFirewallLabel(t *testing.T) {
	if got := firewallLabel("id-1", "demo"); got != "demo (id-1)" {
		t.Fatalf("firewallLabel() = %q", got)
	}
	if got := firewallLabel("id-1", ""); got != "id-1" {
		t.Fatalf("firewallLabel() empty name = %q", got)
	}
}

func TestKubeconfigEntriesForCluster(t *testing.T) {
	cfg := &kubeconfigFile{
		Contexts: []kubeconfigContext{{Name: "demo"}},
		Clusters: []kubeconfigCluster{{Name: "demo-cluster"}},
	}
	cfg.Contexts[0].Context.Cluster = "demo-cluster"
	cfg.Contexts[0].Context.User = "demo-user"
	cfg.Clusters[0].Cluster.Server = "https://1.2.3.4:6443"

	names, server, ok := kubeconfigEntriesForCluster(cfg, "demo")
	if !ok {
		t.Fatal("expected to find context")
	}
	if names.context != "demo" || names.cluster != "demo-cluster" || names.user != "demo-user" {
		t.Fatalf("unexpected names: %+v", names)
	}
	if server != "https://1.2.3.4:6443" {
		t.Fatalf("server = %q", server)
	}

	if _, _, ok := kubeconfigEntriesForCluster(cfg, "missing"); ok {
		t.Fatal("missing context should not match")
	}
}
