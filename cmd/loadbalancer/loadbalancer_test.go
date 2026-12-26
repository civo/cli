package loadbalancer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/spf13/cobra"
)

const testLoadBalancers = `[
	{"id": "lb-1", "name": "web", "algorithm": "round_robin", "session_affinity": "ClientIP", "session_affinity_config_timeout": 10800},
	{"id": "lb-2", "name": "api", "algorithm": "round_robin"}
]`

// testLoadBalancerDetails is lb-1 when requested by ID. It has a service_name,
// which testLoadBalancers leaves out, so a test can tell which one was used.
const testLoadBalancerDetails = `{"id": "lb-1", "name": "web", "service_name": "web-svc", "algorithm": "round_robin", "session_affinity": "ClientIP", "session_affinity_config_timeout": 10800}`

// runWithFakeAPI points the CLI at a fake API that serves testLoadBalancers,
// runs cmd with the given output settings and returns what it printed.
func runWithFakeAPI(t *testing.T, cmd *cobra.Command, args []string, format, fields string) string {
	t.Helper()

	savedConfig := config.Current
	savedOutputFormat := common.OutputFormat
	savedOutputFields := common.OutputFields
	savedStdout := os.Stdout
	t.Cleanup(func() {
		config.Current = savedConfig
		common.OutputFormat = savedOutputFormat
		common.OutputFields = savedOutputFields
		os.Stdout = savedStdout
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var lbs []json.RawMessage
		if err := json.Unmarshal([]byte(testLoadBalancers), &lbs); err != nil {
			t.Errorf("bad test data: %v", err)
		}
		switch r.URL.Path {
		case "/v2/loadbalancers":
			_, _ = w.Write([]byte(testLoadBalancers))
		case "/v2/loadbalancers/lb-1":
			_, _ = w.Write([]byte(testLoadBalancerDetails))
		case "/v2/loadbalancers/lb-2":
			_, _ = w.Write(lbs[1])
		default:
			// The commands exit the test binary on an API error, which drops
			// buffered test logs, so say why on stderr as well.
			fmt.Fprintf(os.Stderr, "fake API: unexpected request %s %s\n", r.Method, r.URL.Path)
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	config.Current.Meta.URL = server.URL
	config.Current.Meta.CurrentAPIKey = "test-key"
	config.Current.APIKeys = map[string]string{"test-key": "dummy-token"}
	config.Current.Meta.DefaultRegion = "LON1"
	common.OutputFormat = format
	common.OutputFields = fields

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() failed: %v", err)
	}
	os.Stdout = w

	// Read while the command writes, so a full pipe buffer can't block it.
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()

	cmd.Run(cmd, args)
	_ = w.Close()
	<-done
	_ = r.Close()
	return buf.String()
}

func TestLoadBalancerListSessionAffinityTimeout(t *testing.T) {
	output := runWithFakeAPI(t, loadBalancerListCmd, []string{}, "json", "")

	var rows []map[string]string
	if err := json.Unmarshal([]byte(output), &rows); err != nil {
		t.Fatalf("output is not a JSON list of objects: %v\n%s", err, output)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2:\n%s", len(rows), output)
	}
	for _, row := range rows {
		got, ok := row["session_affinity_config_timeout"]
		switch row["name"] {
		case "web":
			if got != "10800" {
				t.Errorf("web: session_affinity_config_timeout = %q, want \"10800\"", got)
			}
		case "api":
			// No timeout set: left out, like the empty session_affinity.
			if ok {
				t.Errorf("api: session_affinity_config_timeout = %q, want it left out", got)
			}
		default:
			t.Errorf("unexpected row %v", row)
		}
	}
}

func TestLoadBalancerShowSessionAffinityTimeout(t *testing.T) {
	tests := []struct{ id, want string }{
		{"lb-1", "10800\n"},
		{"lb-2", "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := runWithFakeAPI(t, loadBalancerShowCmd, []string{tt.id}, "custom", "session_affinity_config_timeout")
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadBalancerShowByIDOrName(t *testing.T) {
	// ID, name and part of the name, as in the other show commands.
	for _, arg := range []string{"lb-1", "web", "we"} {
		t.Run(arg, func(t *testing.T) {
			output := runWithFakeAPI(t, loadBalancerShowCmd, []string{arg}, "json", "")

			var lb map[string]any
			if err := json.Unmarshal([]byte(output), &lb); err != nil {
				t.Fatalf("output is not a JSON object: %v\n%s", err, output)
			}
			if lb["id"] != "lb-1" {
				t.Errorf("id = %v, want lb-1", lb["id"])
			}
			if lb["service_name"] != "web-svc" {
				t.Errorf("service_name = %v, want web-svc", lb["service_name"])
			}
		})
	}
}
