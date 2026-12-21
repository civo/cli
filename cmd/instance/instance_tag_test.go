package instance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
)

// Every field the command outputs has a non-empty value here: -o json leaves
// empty values out, and the tests read the keys from the JSON.
const tagTestInstances = `{"page": 1, "per_page": 20, "pages": 1, "items": [
	{"id": "i-1", "hostname": "web1", "reverse_dns": "web1.example.com", "notes": "frontend", "tags": ["old"]}
]}`

// runInstanceTag runs `civo instance tag` against a fake API with the given
// output settings. It returns what the command printed and the tags it sent.
func runInstanceTag(t *testing.T, args []string, format, fields string) (string, string) {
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

	var sentTags string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/instances":
			_, _ = w.Write([]byte(tagTestInstances))
		case r.Method == http.MethodPut && r.URL.Path == "/v2/instances/i-1/tags":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("bad tags request body: %v", err)
			}
			sentTags = body["tags"]
			_, _ = w.Write([]byte(`{"result": "success"}`))
		default:
			// The command exits the test binary on an API error, which drops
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

	instanceTagCmd.Run(instanceTagCmd, args)
	_ = w.Close()
	<-done
	_ = r.Close()
	return buf.String(), sentTags
}

func TestInstanceTagCustomOutputTags(t *testing.T) {
	got, sent := runInstanceTag(t, []string{"web1", "web", "prod"}, "custom", "id: tags")
	if sent != "web prod" {
		t.Errorf("sent tags %q, want \"web prod\"", sent)
	}
	if want := "i-1: web prod\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInstanceTagClearTags(t *testing.T) {
	// No tags clears them: the output must not show the old ones.
	got, sent := runInstanceTag(t, []string{"web1"}, "custom", "id=tags.")
	if sent != "" {
		t.Errorf("sent tags %q, want \"\"", sent)
	}
	if want := "i-1=.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInstanceTagJSONOutput(t *testing.T) {
	got, _ := runInstanceTag(t, []string{"web1", "web", "prod"}, "json", "")

	var obj map[string]string
	if err := json.Unmarshal([]byte(got), &obj); err != nil {
		t.Fatalf("output is not a JSON object: %v\n%s", err, got)
	}
	want := map[string]string{
		"id":          "i-1",
		"hostname":    "web1",
		"reverse_dns": "web1.example.com",
		// The new tags, not the ones the instance had before.
		"tags":  "web prod",
		"notes": "frontend",
	}
	for k, v := range want {
		if obj[k] != v {
			t.Errorf("%s = %q, want %q", k, obj[k], v)
		}
	}
	if len(obj) != len(want) {
		t.Errorf("got keys %v, want exactly %v", obj, want)
	}
}

// The fields listed in the help must be exactly the keys the command outputs,
// so every one of them works with -f.
func TestInstanceTagHelpListsOutputKeys(t *testing.T) {
	got, _ := runInstanceTag(t, []string{"web1", "web", "prod"}, "json", "")
	var obj map[string]string
	if err := json.Unmarshal([]byte(got), &obj); err != nil {
		t.Fatalf("output is not a JSON object: %v\n%s", err, got)
	}

	listed := map[string]bool{}
	for _, line := range strings.Split(instanceTagCmd.Long, "\n") {
		if field, ok := strings.CutPrefix(strings.TrimSpace(line), "* "); ok {
			listed[field] = true
		}
	}
	for field := range listed {
		if _, ok := obj[field]; !ok {
			t.Errorf("help lists %q, but the output has no such key", field)
		}
	}
	for key := range obj {
		if !listed[key] {
			t.Errorf("output key %q is not listed in the help", key)
		}
	}
}
