package filestore

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/civo/cli/common"
	"github.com/spf13/cobra"
)

// executeCLI runs the real registered command tree and reports the exit code
// (0, 1 for fail(), 2 for a cobra usage error).
func executeCLI(t *testing.T, api *fakeAPI, args ...string) (stdout string, code int) {
	t.Helper()
	return executeCLIAs(t, common.OutputFormatHuman, api, args...)
}

func executeCLIAs(t *testing.T, format string, api *fakeAPI, args ...string) (stdout string, code int) {
	t.Helper()
	oldFormat, oldPretty := common.OutputFormat, common.PrettySet
	common.OutputFormat = format
	if format == common.OutputFormatJSON {
		common.PrettySet = false
	}
	oldExit := exit
	exit = func(c int) { panic(exited(c)) }
	oldNetwork, oldMountIP, oldSize, oldProtocols := connectNetwork, connectMountIP, shareSizeGB, shareProtocols
	oldPath, oldLabel, oldAlias, oldWait, oldTimeout := sharePath, shareLabel, shareNFSv3Alias, waitCreate, waitTimeout
	t.Cleanup(func() {
		exit = oldExit
		common.OutputFormat, common.PrettySet = oldFormat, oldPretty
		connectNetwork, connectMountIP, shareSizeGB, shareProtocols = oldNetwork, oldMountIP, oldSize, oldProtocols
		sharePath, shareLabel, shareNFSv3Alias, waitCreate, waitTimeout = oldPath, oldLabel, oldAlias, oldWait, oldTimeout
		resetTree(FilestoreCmd)
	})
	FilestoreCmd.SilenceUsage, FilestoreCmd.SilenceErrors = true, true
	FilestoreCmd.SetOut(io.Discard)
	FilestoreCmd.SetErr(io.Discard)
	FilestoreCmd.SetArgs(args)
	stdout = runCommand(t, api, "", true, func() {
		defer func() {
			if r := recover(); r != nil {
				c, ok := r.(exited)
				if !ok {
					panic(r)
				}
				code = int(c)
			}
		}()
		if err := FilestoreCmd.Execute(); err != nil {
			code = 2
		}
	})
	return stdout, code
}

// resetTree returns every flag of c and its subcommands to its default. The
// flag type is pflag's, an indirect dependency, so VisitAll is driven by reflection.
func resetTree(c *cobra.Command) {
	visit := reflect.ValueOf(c.Flags()).MethodByName("VisitAll")
	cb := reflect.MakeFunc(visit.Type().In(0), func(args []reflect.Value) []reflect.Value {
		flag := args[0].Elem()
		value := flag.FieldByName("Value").Interface()
		if s, ok := value.(interface{ Replace([]string) error }); ok {
			_ = s.Replace(nil)
		} else if v, ok := value.(interface{ Set(string) error }); ok {
			_ = v.Set(flag.FieldByName("DefValue").String())
		}
		flag.FieldByName("Changed").SetBool(false)
		return nil
	})
	visit.Call([]reflect.Value{cb})
	for _, sub := range c.Commands() {
		resetTree(sub)
	}
}

func requestsMatching(api *fakeAPI, method, pathPrefix string) int {
	api.mu.Lock()
	defer api.mu.Unlock()
	n := 0
	for _, r := range api.requests {
		if r.Method == method && strings.HasPrefix(r.URL.Path, pathPrefix) {
			n++
		}
	}
	return n
}

func connectAPI(networks string) *fakeAPI {
	api := commandAPI()
	api.pages["/v2/networks?1"] = networks
	api.pages["/v2/filestores/fs-1/networks?1"] = connJSON("c-new", "net-prod")
	return api
}

const namedNetworks = `[{"id":"net-n","label":"label-n","name":"name-n"},{"id":"net-o","label":"other","name":"other"}]`

const prodNetworks = `[{"id":"net-prod","label":"prod","name":"prod"},{"id":"net-db","label":"production-db","name":"production-db"}]`

func TestNetworkConnectResolvesExactNetworkOnly(t *testing.T) {
	tests := []struct {
		name     string
		networks string
		ref      string
		wantBody string
		wantErr  bool
	}{
		{"prefix of another network is refused", prodNetworks, "production", "", true},
		{"substring of one network is refused", prodNetworks, "ion-db", "", true},
		{"padded ref is trimmed", prodNetworks, "  prod ", `{"network_id":"net-prod","mount_ip":"10.0.0.50"}`, false},
		{"exact name when name differs from label", namedNetworks, "name-n", `{"network_id":"net-n","mount_ip":"10.0.0.50"}`, false},
		{"exact label when name differs from label", namedNetworks, "label-n", `{"network_id":"net-n","mount_ip":"10.0.0.50"}`, false},
		{"ID beats another network's label", `[{"id":"net-a","label":"net-b","name":"x"},{"id":"net-b","label":"bee","name":"bee"}]`, "net-b", `{"network_id":"net-b","mount_ip":"10.0.0.50"}`, false},
		{"two networks sharing a name are refused", `[{"id":"net-1","label":"a","name":"twin"},{"id":"net-2","label":"b","name":"twin"}]`, "twin", "", true},
		{"exact name connects that network, not the longer one", prodNetworks, "prod", `{"network_id":"net-prod","mount_ip":"10.0.0.50"}`, false},
		{"exact label", prodNetworks, "production-db", `{"network_id":"net-db","mount_ip":"10.0.0.50"}`, false},
		{"exact ID", prodNetworks, "net-db", `{"network_id":"net-db","mount_ip":"10.0.0.50"}`, false},
		{"two networks with one name are refused", `[{"id":"net-1","label":"twin","name":"twin"},{"id":"net-2","label":"twin","name":"twin"}]`, "twin", "", true},
		{"same network matching by name and label is one match", `[{"id":"net-1","label":"twin","name":"twin"}]`, "twin", `{"network_id":"net-1","mount_ip":"10.0.0.50"}`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := connectAPI(tc.networks)
			_, code := executeCLI(t, api, "network", "connect", "mine", "--network", tc.ref, "--mount-ip", "10.0.0.50")
			posts := requestsMatching(api, http.MethodPost, "/v2/filestores/fs-1/networks")
			if tc.wantErr {
				if code != 1 || posts != 0 {
					t.Fatalf("exit %d, %d connect POSTs; want exit 1 and none", code, posts)
				}
				return
			}
			if code != 0 || posts != 1 {
				t.Fatalf("exit %d, %d connect POSTs; want exit 0 and one", code, posts)
			}
			var body string
			api.mu.Lock()
			for i, r := range api.requests {
				if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v2/filestores/fs-1/networks") {
					body = api.bodies[i]
				}
			}
			api.mu.Unlock()
			if body != tc.wantBody {
				t.Errorf("connect body %s, want %s", body, tc.wantBody)
			}
		})
	}
}

func TestNetworkConnectRejectsInvalidMountIPBeforeAnyRequest(t *testing.T) {
	for _, ip := range []string{"notanip", "10.0.0", "10.0.0.256", "10.0.0.5/24"} {
		t.Run(ip, func(t *testing.T) {
			api := connectAPI(prodNetworks)
			_, code := executeCLI(t, api, "network", "connect", "mine", "--network", "prod", "--mount-ip", ip)
			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if n := len(api.requests); n != 0 {
				t.Errorf("sent %d requests, want none", n)
			}
		})
	}
}

func TestNetworkConnectSendsTrimmedMountIP(t *testing.T) {
	for _, tc := range []struct{ name, ip, want string }{
		{"padded IPv4", "  10.0.0.50 ", "10.0.0.50"},
		{"IPv6", "fd00::50", "fd00::50"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := connectAPI(prodNetworks)
			_, code := executeCLI(t, api, "network", "connect", "mine", "--network", "prod", "--mount-ip", tc.ip)
			_, body := lastWrite(t, api)
			if want := `{"network_id":"net-prod","mount_ip":"` + tc.want + `"}`; code != 0 || body != want {
				t.Errorf("exit %d, body %s, want %s", code, body, want)
			}
		})
	}
}

func TestNetworkDisconnectOutput(t *testing.T) {
	t.Run("human", func(t *testing.T) {
		stdout, code := executeCLI(t, commandAPI(), "network", "disconnect", "mine", "c-1")
		if code != 0 || !strings.Contains(stdout, "The connection c-1 to network net-a has been deleted\n") {
			t.Errorf("exit %d, stdout %q", code, stdout)
		}
	})
	t.Run("json", func(t *testing.T) {
		stdout, code := executeCLIAs(t, common.OutputFormatJSON, commandAPI(), "network", "disconnect", "mine", "c-1")
		var obj map[string]string
		if err := json.Unmarshal([]byte(stdout), &obj); err != nil || code != 0 {
			t.Fatalf("exit %d, stdout %q, err %v", code, stdout, err)
		}
		if len(obj) != 2 || obj["id"] != "c-1" || obj["network_id"] != "net-a" {
			t.Errorf("got %v, want id c-1 and network_id net-a only", obj)
		}
	})
}

func TestShareRemoveJSONKeys(t *testing.T) {
	for _, tc := range []struct{ name, ref, key, value string }{
		{"labelled share", "beta", "share", "beta"},
		{"unlabelled share is named by its path", "sh-5", "path", "/data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := commandAPI()
			api.pages["/v2/filestores/fs-1/shares/sh-5?1"] = okResult
			stdout, code := executeCLIAs(t, common.OutputFormatJSON, api, "share", "rm", "mine", tc.ref)
			var obj map[string]string
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil || code != 0 {
				t.Fatalf("exit %d, stdout %q, err %v", code, stdout, err)
			}
			if len(obj) != 2 || obj[tc.key] != tc.value || obj["id"] == "" {
				t.Errorf("got %v, want id and %s=%s only", obj, tc.key, tc.value)
			}
		})
	}
}

func TestFindShareIDBeatsLabel(t *testing.T) {
	api := twoPageShares()
	api.pages["/v2/filestores/fs-1/shares?1"] = pageOf(1, 2, shareJSON("sh-1", "alpha")+","+shareJSON("sh-9", "sh-2"))
	_, c := clientFor(t, api)
	s, err := findShare(c, "fs-1", "sh-2")
	if err != nil || s.ID != "sh-2" {
		t.Fatalf("got %+v, %v; want the share with ID sh-2, not the one labeled sh-2", s, err)
	}
	s, err = findShare(c, "fs-1", "dup")
	if err == nil || s != nil || !strings.Contains(err.Error(), "more than one") {
		t.Errorf("two label matches must still be an error, got %+v, %v", s, err)
	}
}

func TestShareSizeFlagRange(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"share", "resize", "mine", "beta", "--size-gb", "0"}, 1},
		{[]string{"share", "resize", "mine", "beta", "--size-gb", "102401"}, 1},
		{[]string{"share", "resize", "mine", "beta", "--size-gb", "-3"}, 1},
		{[]string{"share", "resize", "mine", "beta", "--size-gb", "ten"}, 2},
		{[]string{"share", "resize", "mine", "beta"}, 2},
		{[]string{"share", "create", "mine", "--path", "/d", "--protocols", "nfsv4", "--size-gb", "0"}, 1},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			api := shareWriteAPI("/resize")
			api.pages["/v2/filestores/mine?1"] = filestoreJSON("fs-1", "mine")
			_, code := executeCLI(t, api, tc.args...)
			if code != tc.code {
				t.Errorf("exit %d, want %d", code, tc.code)
			}
			if n := len(api.requests); n != 0 {
				t.Errorf("sent %d requests, want none", n)
			}
		})
	}
	t.Run("a valid size reaches the API as a number", func(t *testing.T) {
		api := shareWriteAPI("/resize")
		_, code := executeCLI(t, api, "share", "resize", "mine", "beta", "--size-gb", "200")
		_, body := lastWrite(t, api)
		if code != 0 || body != `{"size_gb":200}` {
			t.Errorf("exit %d, body %s", code, body)
		}
	})
}

// waitAPI serves a share whose PUT returns pending and whose GET returns the
// given statuses in order, repeating the last one.
func waitAPI(putSuffix string, statuses ...string) (*fakeAPI, *atomic.Int32) {
	api := shareWriteAPI(putSuffix)
	polls := new(atomic.Int32)
	share := func(status string) string {
		return strings.Replace(shareJSON("sh-2", "beta"), `"status":"ready"`, `"status":"`+status+`"`, 1)
	}
	api.dynamic = map[string]func() string{
		"PUT /v2/filestores/fs-1/shares/sh-2" + putSuffix: func() string { return share("pending") },
		"GET /v2/filestores/fs-1/shares/sh-2": func() string {
			i := int(polls.Add(1)) - 1
			if i >= len(statuses) {
				i = len(statuses) - 1
			}
			return share(statuses[i])
		},
	}
	return api, polls
}

func fakeClock(t *testing.T) *time.Time {
	t.Helper()
	old := defaultWait
	now := time.Unix(0, 0)
	defaultWait.now = func() time.Time { return now }
	defaultWait.sleep = func(d time.Duration) { now = now.Add(d) }
	t.Cleanup(func() { defaultWait = old })
	return &now
}

const wantTimeoutPolls = 5

func TestShareWaitThroughRegisteredCommands(t *testing.T) {
	cmds := map[string]struct {
		args   []string
		suffix string
	}{
		"resize": {[]string{"share", "resize", "mine", "beta", "--size-gb", "20", "--wait"}, "/resize"},
		"update": {[]string{"share", "update", "mine", "beta", "--protocols", "nfsv3,nfsv4", "--wait"}, ""},
	}
	for name, c := range cmds {
		t.Run(name+" returns the ready share after pending polls", func(t *testing.T) {
			fakeClock(t)
			api, polls := waitAPI(c.suffix, "pending", "pending", "pending", "ready")
			stdout, code := executeCLI(t, api, c.args...)
			if code != 0 || polls.Load() != 4 {
				t.Fatalf("exit %d after %d polls, want exit 0 after 4", code, polls.Load())
			}
			if !strings.Contains(stdout, "ready") || strings.Contains(stdout, "pending") {
				t.Errorf("stdout %q must report the ready share", stdout)
			}
		})
		t.Run(name+" times out while still pending", func(t *testing.T) {
			now := fakeClock(t)
			start := *now
			api, polls := waitAPI(c.suffix, "pending")
			_, code := executeCLI(t, api, append(c.args, "--wait-timeout", "10s")...)
			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if elapsed := now.Sub(start); polls.Load() != wantTimeoutPolls || elapsed < 10*time.Second || elapsed > 10*time.Second+defaultWait.interval {
				t.Errorf("gave up after %d polls and %s, want %d polls ending within one interval of the 10s timeout", polls.Load(), elapsed, wantTimeoutPolls)
			}
		})
		t.Run(name+" fails when the share becomes failed", func(t *testing.T) {
			fakeClock(t)
			api, polls := waitAPI(c.suffix, "pending", "failed")
			stdout, code := executeCLI(t, api, c.args...)
			if code != 1 || polls.Load() != 2 {
				t.Errorf("exit %d after %d polls, want exit 1 after 2", code, polls.Load())
			}
			if strings.Contains(stdout, "was "+map[string]string{"resize": "resized", "update": "updated"}[name]) {
				t.Errorf("a failed share must not be reported as done: %q", stdout)
			}
		})
	}
}
