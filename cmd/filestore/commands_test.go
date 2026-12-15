package filestore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
)

const okResult = `{"result":"success"}`

func commandAPI() *fakeAPI {
	api := twoPageShares()
	api.pages["/v2/filestores/mine?1"] = filestoreJSON("fs-1", "mine")
	api.pages["/v2/filestores/fs-1/networks?1"] = pageOf(1, 1, connJSON("c-1", "net-a"))
	api.pages["/v2/networks?1"] = `[{"id":"net-a","label":"alpha","name":"alpha"}]`
	api.pages["/v2/filestores/fs-1?1"] = okResult
	api.pages["/v2/filestores/fs-1/shares/sh-2?1"] = okResult
	api.pages["/v2/filestores/fs-1/networks/c-1?1"] = okResult
	return api
}

func runCommand(t *testing.T, api *fakeAPI, stdin string, yes bool, run func()) string {
	t.Helper()
	stdout, _ := runCommandStreams(t, api, stdin, yes, run)
	return stdout
}

func runCommandStreams(t *testing.T, api *fakeAPI, stdin string, yes bool, run func()) (string, string) {
	t.Helper()
	_, c := clientFor(t, api)
	oldClient, oldYes, oldStdin := newClient, common.DefaultYes, os.Stdin
	newClient = func() *civogo.Client { return c }
	common.DefaultYes = yes
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(stdin); err != nil {
		t.Fatal(err)
	}
	w.Close()
	os.Stdin = r
	t.Cleanup(func() { newClient, common.DefaultYes, os.Stdin = oldClient, oldYes, oldStdin; r.Close() })
	return capture(t, run)
}

func deletes(api *fakeAPI) []string {
	api.mu.Lock()
	defer api.mu.Unlock()
	var paths []string
	for _, req := range api.requests {
		if req.Method == http.MethodDelete {
			paths = append(paths, req.URL.Path)
		}
	}
	return paths
}

func TestDeleteCommandsConfirmation(t *testing.T) {
	cmds := []struct {
		name     string
		run      func()
		wantPath string
	}{
		{"filestore rm", func() { filestoreRemoveCmd.Run(filestoreRemoveCmd, []string{"mine"}) }, "/v2/filestores/fs-1"},
		{"share rm", func() { shareRemoveCmd.Run(shareRemoveCmd, []string{"mine", "beta"}) }, "/v2/filestores/fs-1/shares/sh-2"},
		{"network disconnect by network ID", func() { networkDisconnectCmd.Run(networkDisconnectCmd, []string{"mine", "net-a"}) }, "/v2/filestores/fs-1/networks/c-1"},
		{"network disconnect by network name", func() { networkDisconnectCmd.Run(networkDisconnectCmd, []string{"mine", "alpha"}) }, "/v2/filestores/fs-1/networks/c-1"},
		{"network disconnect by connection ID", func() { networkDisconnectCmd.Run(networkDisconnectCmd, []string{"mine", "c-1"}) }, "/v2/filestores/fs-1/networks/c-1"},
	}
	for _, cmd := range cmds {
		for _, input := range []string{"n\n", "no\n", "\n", "maybe\n"} {
			t.Run(fmt.Sprintf("%s declined %q", cmd.name, input), func(t *testing.T) {
				api := commandAPI()
				stdout := runCommand(t, api, input, false, cmd.run)
				if got := deletes(api); len(got) != 0 {
					t.Errorf("DELETE sent without confirmation: %v", got)
				}
				if !strings.Contains(stdout, "Operation aborted.") {
					t.Errorf("stdout %q lacks Operation aborted.", stdout)
				}
			})
		}
		t.Run(cmd.name+" answered yes", func(t *testing.T) {
			api := commandAPI()
			runCommand(t, api, "y\n", false, cmd.run)
			if got := deletes(api); len(got) != 1 || got[0] != cmd.wantPath {
				t.Errorf("want exactly one DELETE to %s, got %v", cmd.wantPath, got)
			}
		})
		t.Run(cmd.name+" EOF exits non-zero", func(t *testing.T) {
			api := commandAPI()
			runExpectingExitWith(t, api, "", false, cmd.run)
			if got := deletes(api); len(got) != 0 {
				t.Errorf("DELETE sent without confirmation: %v", got)
			}
		})
		t.Run(cmd.name+" with --yes", func(t *testing.T) {
			api := commandAPI()
			runCommand(t, api, "", true, cmd.run)
			got := deletes(api)
			if len(got) != 1 || got[0] != cmd.wantPath {
				t.Errorf("want exactly one DELETE to %s, got %v", cmd.wantPath, got)
			}
		})
	}
}

func TestNetworkDisconnectDoesNotMatchPartialNames(t *testing.T) {
	for _, ref := range []string{"alp", "net", "ALPHA", "alpha-ne"} {
		t.Run(ref, func(t *testing.T) {
			api := commandAPI()
			api.pages["/v2/networks?1"] = `[{"id":"net-a","label":"alpha-label","name":"alpha-net"}]`
			runExpectingExitWith(t, api, "y\n", true, func() { networkDisconnectCmd.Run(networkDisconnectCmd, []string{"mine", ref}) })
			if got := deletes(api); len(got) != 0 {
				t.Errorf("DELETE sent for the partial name %q: %v", ref, got)
			}
		})
	}
	for _, ref := range []string{"alpha-net", "alpha-label"} {
		t.Run(ref, func(t *testing.T) {
			api := commandAPI()
			api.pages["/v2/networks?1"] = `[{"id":"net-a","label":"alpha-label","name":"alpha-net"}]`
			runCommand(t, api, "", true, func() { networkDisconnectCmd.Run(networkDisconnectCmd, []string{"mine", ref}) })
			if got := deletes(api); len(got) != 1 || got[0] != "/v2/filestores/fs-1/networks/c-1" {
				t.Errorf("want one DELETE of c-1, got %v", got)
			}
		})
	}
}

func TestConfirmDeletionAnswers(t *testing.T) {
	run := func() { shareRemoveCmd.Run(shareRemoveCmd, []string{"mine", "beta"}) }
	for _, in := range []string{"y\n", "ye\n", "yes\n", "Y\n", "YES\n", " y \n"} {
		t.Run(fmt.Sprintf("accept %q", in), func(t *testing.T) {
			api := commandAPI()
			runCommand(t, api, in, false, run)
			if got := deletes(api); len(got) != 1 {
				t.Errorf("want one DELETE, got %v", got)
			}
		})
	}
	for _, in := range []string{"yn\n", "y n\n", "yes please\n", "yikes\n", "n\n", "nope\n"} {
		t.Run(fmt.Sprintf("decline %q", in), func(t *testing.T) {
			api := commandAPI()
			runCommand(t, api, in, false, run)
			if got := deletes(api); len(got) != 0 {
				t.Errorf("DELETE sent for %q: %v", in, got)
			}
		})
	}
	for _, in := range []string{"y", "yes", "ye"} {
		t.Run(fmt.Sprintf("truncated %q fails closed", in), func(t *testing.T) {
			api := commandAPI()
			runExpectingExitWith(t, api, in, false, run)
			if got := deletes(api); len(got) != 0 {
				t.Errorf("DELETE sent for the unterminated answer %q: %v", in, got)
			}
		})
	}
}

func TestFilestoreRemoveWarnsAboutConnections(t *testing.T) {
	run := func() { filestoreRemoveCmd.Run(filestoreRemoveCmd, []string{"mine"}) }
	const warning = "This also disconnects"
	const listWarning = "Could not list the filestore's network connections"
	cases := []struct {
		name        string
		pages       map[string]string
		status      map[string]int
		wantWarning string
	}{
		{"no connections", map[string]string{"/v2/filestores/fs-1/networks?1": pageOf(1, 1, "")}, nil, ""},
		{"two connections", map[string]string{"/v2/filestores/fs-1/networks?1": pageOf(1, 1, connJSON("c-1", "net-a")+","+connJSON("c-2", "net-b"))}, nil,
			"This also disconnects 2 network connection(s); clients on those networks can no longer mount it."},
		{"one connection", map[string]string{"/v2/filestores/fs-1/networks?1": pageOf(1, 1, connJSON("c-1", "net-a"))}, nil,
			"This also disconnects 1 network connection(s); clients on those networks can no longer mount it."},
		{"list error", nil, map[string]int{"/v2/filestores/fs-1/networks?1": 500},
			"Could not list the filestore's network connections"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := commandAPI()
			for k, v := range tc.pages {
				api.pages[k] = v
			}
			api.status = tc.status
			stdout, stderr := runCommandStreams(t, api, "y\n", false, run)
			if tc.wantWarning == "" && (strings.Contains(stderr, warning) || strings.Contains(stderr, listWarning)) {
				t.Errorf("unexpected warning in %q", stderr)
			}
			if tc.wantWarning != "" && !strings.Contains(stderr, tc.wantWarning) {
				t.Errorf("stderr %q lacks %q", stderr, tc.wantWarning)
			}
			if got := deletes(api); len(got) != 1 || got[0] != "/v2/filestores/fs-1" {
				t.Errorf("want one DELETE to the filestore, got %v (stdout %q)", got, stdout)
			}
		})
	}
	t.Run("warning is shown when the removal is declined", func(t *testing.T) {
		api := commandAPI()
		stdout, stderr := runCommandStreams(t, api, "n\n", false, run)
		if !strings.Contains(stderr, "This also disconnects 1 network connection(s)") {
			t.Errorf("stderr %q lacks the warning", stderr)
		}
		if !strings.Contains(stdout, "Operation aborted.") {
			t.Errorf("stdout %q lacks Operation aborted.", stdout)
		}
		if got := deletes(api); len(got) != 0 {
			t.Errorf("DELETE sent after a decline: %v", got)
		}
	})
	t.Run("with --yes the connections are not listed", func(t *testing.T) {
		api := commandAPI()
		_, stderr := runCommandStreams(t, api, "", true, run)
		if strings.Contains(stderr, warning) {
			t.Errorf("unexpected warning in %q", stderr)
		}
		for _, req := range api.requests {
			if strings.Contains(req.URL.Path, "/networks") {
				t.Errorf("unexpected request %s", req.URL.Path)
			}
		}
	})
}

func TestResultJSONIsASingleObject(t *testing.T) {
	oldFormat, oldPretty := common.OutputFormat, common.PrettySet
	oldSize, oldProtocols, oldPath, oldLabel := shareSizeGB, shareProtocols, sharePath, shareLabel
	oldNetwork, oldMountIP := connectNetwork, connectMountIP
	t.Cleanup(func() {
		common.OutputFormat, common.PrettySet = oldFormat, oldPretty
		shareSizeGB, shareProtocols, sharePath, shareLabel = oldSize, oldProtocols, oldPath, oldLabel
		connectNetwork, connectMountIP = oldNetwork, oldMountIP
	})
	connectNetwork, connectMountIP = "netlabel", "10.0.0.5"
	common.OutputFormat, common.PrettySet = common.OutputFormatJSON, false
	shareSizeGB, shareProtocols, sharePath, shareLabel = "10", []string{"nfsv4"}, "/data", "beta"

	cases := []struct {
		name string
		api  *fakeAPI
		run  func()
		want string
	}{
		{"filestore create", &fakeAPI{pages: map[string]string{"/v2/filestores?1": filestoreJSON("fs-1", "mine")}},
			func() { filestoreCreateCmd.Run(filestoreCreateCmd, []string{"mine"}) }, "fs-1"},
		{"share create", &fakeAPI{pages: map[string]string{
			"/v2/filestores/mine?1":        filestoreJSON("fs-1", "mine"),
			"/v2/filestores/fs-1/shares?1": shareJSON("sh-2", "beta"),
		}}, func() { shareCreateCmd.Run(shareCreateCmd, []string{"mine"}) }, "sh-2"},
		{"share update", shareWriteAPI(""), func() { shareUpdateCmd.Run(shareUpdateCmd, []string{"mine", "beta"}) }, "sh-2"},
		{"share resize", shareWriteAPI("/resize"), func() { shareResizeCmd.Run(shareResizeCmd, []string{"mine", "beta"}) }, "sh-2"},
		{"network connect", &fakeAPI{pages: map[string]string{
			"/v2/filestores/mine?1":          filestoreJSON("fs-1", "mine"),
			"/v2/networks?1":                 `[{"id":"net-a","label":"netlabel","name":"netlabel"}]`,
			"/v2/filestores/fs-1/networks?1": connJSON("c-1", "net-a"),
		}}, func() { networkConnectCmd.Run(networkConnectCmd, []string{"mine"}) }, "c-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout := runCommand(t, tc.api, "", true, tc.run)
			var obj map[string]string
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Fatalf("stdout is not a JSON object: %v\n%s", err, stdout)
			}
			if obj["id"] != tc.want {
				t.Errorf("id = %q, want %q", obj["id"], tc.want)
			}
		})
	}
}

func TestConnectHasNoWaitFlags(t *testing.T) {
	for _, name := range []string{"wait", "wait-timeout"} {
		if networkConnectCmd.Flags().Lookup(name) != nil {
			t.Errorf("network connect must not have --%s", name)
		}
	}
}

func TestShowJSONIsASingleObject(t *testing.T) {
	oldFormat, oldPretty := common.OutputFormat, common.PrettySet
	t.Cleanup(func() { common.OutputFormat, common.PrettySet = oldFormat, oldPretty })
	common.OutputFormat, common.PrettySet = common.OutputFormatJSON, false

	api := commandAPI()
	api.pages["/v2/filestores/fs-1/shares/sh-2?1"] = shareJSON("sh-2", "beta")
	cases := []struct {
		name string
		run  func()
		want string
	}{
		{"filestore show", func() { filestoreShowCmd.Run(filestoreShowCmd, []string{"mine"}) }, "fs-1"},
		{"share show", func() { shareShowCmd.Run(shareShowCmd, []string{"mine", "beta"}) }, "sh-2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout := runCommand(t, api, "", true, tc.run)
			var obj map[string]string
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Fatalf("stdout is not a JSON object: %v\n%s", err, stdout)
			}
			if obj["id"] != tc.want {
				t.Errorf("id = %q, want %q", obj["id"], tc.want)
			}
		})
	}
}

type exited int

func runExpectingExit(t *testing.T, api *fakeAPI, run func()) {
	t.Helper()
	runExpectingExitWith(t, api, "", true, run)
}

func runExpectingExitWith(t *testing.T, api *fakeAPI, stdin string, yes bool, run func()) {
	t.Helper()
	oldExit := exit
	exit = func(code int) { panic(exited(code)) }
	t.Cleanup(func() { exit = oldExit })
	runCommand(t, api, stdin, yes, func() {
		defer func() {
			if r := recover(); r != exited(1) {
				t.Errorf("command did not exit 1, recovered %v", r)
			}
		}()
		run()
	})
}

func TestBlankArgumentsFailBeforeAnyRequest(t *testing.T) {
	oldNetwork, oldMountIP := connectNetwork, connectMountIP
	oldSize, oldProtocols, oldPath := shareSizeGB, shareProtocols, sharePath
	t.Cleanup(func() {
		connectNetwork, connectMountIP = oldNetwork, oldMountIP
		shareSizeGB, shareProtocols, sharePath = oldSize, oldProtocols, oldPath
	})

	cases := []struct {
		name string
		set  func()
		run  func()
	}{
		{"connect blank network", func() { connectNetwork, connectMountIP = " ", "10.0.0.5" },
			func() { networkConnectCmd.Run(networkConnectCmd, []string{"mine"}) }},
		{"connect blank mount IP", func() { connectNetwork, connectMountIP = "net-a", "\t" },
			func() { networkConnectCmd.Run(networkConnectCmd, []string{"mine"}) }},
		{"filestore create blank label", func() {},
			func() { filestoreCreateCmd.Run(filestoreCreateCmd, []string{" "}) }},
		{"share create blank path", func() { shareSizeGB, shareProtocols, sharePath = "10", []string{"nfsv4"}, " " },
			func() { shareCreateCmd.Run(shareCreateCmd, []string{"mine"}) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.set()
			api := commandAPI()
			runExpectingExit(t, api, tc.run)
			if n := len(api.requests); n != 0 {
				t.Errorf("sent %d requests, want none", n)
			}
		})
	}
}
