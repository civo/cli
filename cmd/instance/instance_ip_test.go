package instance

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/civo/cli/config"
)

// TestInstancePublicIPExitsOnUpdateError checks that public-ip prints the API
// error and exits non-zero when the update fails, instead of also printing that
// the instance was updated. The command calls os.Exit, so it runs in a child process.
func TestInstancePublicIPExitsOnUpdateError(t *testing.T) {
	if os.Getenv("CIVO_TEST_PUBLIC_IP_CHILD") == "1" {
		config.Current.Meta.URL = os.Getenv("CIVO_TEST_API_URL")
		config.Current.Meta.DefaultRegion = "LON1"
		config.Current.Meta.CurrentAPIKey = "test"
		config.Current.APIKeys = map[string]string{"test": "placeholder"}
		instancePublicIPCmd.Run(instancePublicIPCmd, []string{"disable", "web1"})
		return
	}

	var updated atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/instances":
			_, _ = w.Write([]byte(`{"page":1,"per_page":20,"pages":1,"items":[{"id":"11111111-2222-3333-4444-555555555555","hostname":"web1"}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/v2/instances/11111111-2222-3333-4444-555555555555":
			updated.Store(true)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"instance_update_failed","reason":"simulated update failure"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestInstancePublicIPExitsOnUpdateError$")
	cmd.Env = append(os.Environ(), "CIVO_TEST_PUBLIC_IP_CHILD=1", "CIVO_TEST_API_URL="+srv.URL)
	out, err := cmd.CombinedOutput()

	if !updated.Load() {
		t.Fatalf("the update request never reached the server, output:\n%s", out)
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("want exit code 1, got err=%v\noutput:\n%s", err, out)
	}
	if strings.Contains(string(out), "has been updated") {
		t.Errorf("command reported success after a failed update:\n%s", out)
	}
	if !strings.Contains(string(out), "simulated update failure") {
		t.Errorf("want the API error in the output, got:\n%s", out)
	}
}
