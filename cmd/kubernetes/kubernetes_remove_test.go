package kubernetes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/civo/cli/config"
)

const removeTestClusterID = "11111111-2222-3333-4444-555555555555"

// TestKubernetesRemoveExitsOnFindError checks that delete prints the API error and
// exits non-zero, instead of panicking, when the cluster is listed but fetching it fails.
// The command calls os.Exit, so it runs in a child process.
func TestKubernetesRemoveExitsOnFindError(t *testing.T) {
	if os.Getenv("CIVO_TEST_K8S_REMOVE_CHILD") == "1" {
		config.Current.Meta.URL = os.Getenv("CIVO_TEST_API_URL")
		config.Current.Meta.DefaultRegion = "LON1"
		config.Current.Meta.CurrentAPIKey = "test"
		config.Current.APIKeys = map[string]string{"test": "placeholder"}
		kubernetesRemoveCmd.Run(kubernetesRemoveCmd, []string{"my-cluster"})
		return
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/kubernetes/clusters":
			_, _ = w.Write([]byte(`{"page":1,"per_page":20,"pages":1,"items":[{"id":"` + removeTestClusterID + `","name":"my-cluster"}]}`))
		case "/v2/kubernetes/clusters/" + removeTestClusterID:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"database_firewall_not_found","reason":"The requested firewall could not be found"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestKubernetesRemoveExitsOnFindError$")
	cmd.Env = append(os.Environ(), "CIVO_TEST_K8S_REMOVE_CHILD=1", "CIVO_TEST_API_URL="+srv.URL)
	out, err := cmd.CombinedOutput()

	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("want exit code 1, got err=%v\noutput:\n%s", err, out)
	}
	if strings.Contains(string(out), "panic") {
		t.Fatalf("command panicked:\n%s", out)
	}
	if !strings.Contains(string(out), "firewall") {
		t.Errorf("want the API error in the output, got:\n%s", out)
	}
}
