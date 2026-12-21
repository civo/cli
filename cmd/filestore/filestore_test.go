package filestore

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

// fakeAPI serves canned v2 JSON keyed by "path?page" and records requests.
type fakeAPI struct {
	mu       sync.Mutex
	requests []*http.Request
	pages    map[string]string
	status   map[string]int
	bodies   []string
	// dynamic is keyed "METHOD path" and takes precedence over pages.
	dynamic map[string]func() string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, r)
	f.bodies = append(f.bodies, string(body))
	f.mu.Unlock()
	page := r.URL.Query().Get("page")
	if page == "" {
		page = "1"
	}
	if fn, ok := f.dynamic[r.Method+" "+r.URL.Path]; ok {
		_, _ = w.Write([]byte(fn()))
		return
	}
	key := r.URL.Path + "?" + page
	if code, ok := f.status[key]; ok {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"code":"filestore_internal_error","reason":"boom"}`))
		return
	}
	respBody, ok := f.pages[key]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"filestore_not_found","reason":"not found"}`))
		return
	}
	_, _ = w.Write([]byte(respBody))
}

func clientFor(t *testing.T, api *fakeAPI) (*fakeAPI, *civogo.Client) {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	c, err := civogo.NewClientForTestingWithServer(srv)
	if err != nil {
		t.Fatal(err)
	}
	return api, c
}

func pageOf(page, pages int, items string) string {
	return fmt.Sprintf(`{"page":%d,"per_page":100,"pages":%d,"items":[%s]}`, page, pages, items)
}

func filestoreJSON(id, label string) string {
	return fmt.Sprintf(`{"account_id":"acc-1","created_at":"2026-01-02T03:04:05Z","id":%q,"label":%q,"logical_capacity_gb":7,"region":"lon1","status":"ready"}`, id, label)
}

func shareJSON(id, label string) string {
	return fmt.Sprintf(`{"account_id":"acc-1","capacity_last_reported_at":"2026-01-03T00:00:00Z","created_at":"2026-01-02T03:04:05Z","filestore_id":"fs-1","id":%q,"label":%q,"logical_capacity_gb":3,"mount_path":"/alias","nfsv3_alias":"/alias","path":"/data","protocols":["nfsv3","nfsv4"],"region":"lon1","size_gb":10,"status":"ready"}`, id, label)
}

func connJSON(id, net string) string {
	return fmt.Sprintf(`{"created_at":"2026-01-02T03:04:05Z","filestore_id":"fs-1","id":%q,"mount_ip":"10.0.0.5","network_id":%q,"status":"ready"}`, id, net)
}

func twoPageShares() *fakeAPI {
	return &fakeAPI{pages: map[string]string{
		"/v2/filestores/fs-1/shares?1": pageOf(1, 2, shareJSON("sh-1", "alpha")),
		"/v2/filestores/fs-1/shares?2": pageOf(2, 2, shareJSON("sh-2", "beta")+","+shareJSON("sh-3", "dup")+","+shareJSON("sh-4", "dup")+","+shareJSON("sh-5", "")),
	}}
}

func TestValidateSizeGB(t *testing.T) {
	for _, ok := range []int64{1, 10, 102400} {
		if err := validateSizeGB(ok); err != nil {
			t.Errorf("validateSizeGB(%d) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []int64{0, -5, 102401, 99999999999} {
		if err := validateSizeGB(bad); err == nil {
			t.Errorf("validateSizeGB(%d) = nil, want an error", bad)
		}
	}
}

func TestParseProtocols(t *testing.T) {
	got, err := parseProtocols([]string{"NFSv4", " nfsv3", "nfsv4"})
	if err != nil || len(got) != 2 || got[0] != civogo.FilestoreProtocolNFSv4 || got[1] != civogo.FilestoreProtocolNFSv3 {
		t.Errorf("unexpected protocols %v, %v", got, err)
	}
	for _, bad := range [][]string{nil, {}, {"nfsv5"}, {"nfsv4", ""}} {
		if got, err := parseProtocols(bad); err == nil {
			t.Errorf("parseProtocols(%v) = %v, want an error", bad, got)
		}
	}
}

func TestAllFilestoresPaginatesAndAuthenticates(t *testing.T) {
	api := &fakeAPI{pages: map[string]string{
		"/v2/filestores?1": pageOf(1, 2, filestoreJSON("fs-1", "one")),
		"/v2/filestores?2": pageOf(2, 2, filestoreJSON("fs-2", "two")),
	}}
	api, c := clientFor(t, api)
	items, err := allFilestores(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[1].Label != "two" {
		t.Fatalf("expected both pages, got %+v", items)
	}
	for _, r := range api.requests {
		if r.Header.Get("Authorization") != "bearer TEST-API-KEY" {
			t.Errorf("request without the API key: %s", r.URL)
		}
		if got := r.URL.Query().Get("region"); got != "TEST" {
			t.Errorf("region sent as %q, want TEST", got)
		}
	}
}

func TestFilestoreOutputCarriesWireFields(t *testing.T) {
	api := &fakeAPI{pages: map[string]string{
		"/v2/filestores?1": pageOf(1, 1, filestoreJSON("fs-1", "one")),
	}}
	_, c := clientFor(t, api)
	items, err := allFilestores(c)
	if err != nil {
		t.Fatal(err)
	}
	ow := filestoreOutput(items, true)
	want := map[string]string{"id": "fs-1", "label": "one", "region": "lon1", "status": "ready", "used": "7 GiB", "created_at": "2026-01-02T03:04:05Z", "account_id": "acc-1"}
	assertOutput(t, ow, want)
	if got := strings.Join(ow.Labels[:6], "|"); got != "ID|Label|Region|Status|Used|Created" {
		t.Errorf("unexpected table headers %q", got)
	}
}

func assertOutput(t *testing.T, ow *utility.OutputWriter, want map[string]string) {
	t.Helper()
	ow.StartLine()
	if len(ow.Values) != 1 {
		t.Fatalf("expected one row, got %d", len(ow.Values))
	}
	got := map[string]string{}
	for i, k := range ow.Keys {
		got[k] = ow.Values[0][i]
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s = %q, want %q", k, got[k], v)
		}
	}
}

func TestShareOutputCarriesWireFields(t *testing.T) {
	_, c := clientFor(t, twoPageShares())
	items, err := allShares(c, "fs-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("expected 5 shares across 2 pages, got %d", len(items))
	}
	ow := shareOutput(items[:1], true)
	assertOutput(t, ow, map[string]string{
		"id": "sh-1", "label": "alpha", "path": "/data", "protocols": "NFSv3,NFSv4", "size": "10 GiB", "used": "3 GiB", "status": "ready",
		"nfsv3_alias": "/alias", "mount_path": "/alias", "filestore_id": "fs-1", "region": "lon1", "account_id": "acc-1",
		"created_at": "2026-01-02T03:04:05Z", "capacity_last_reported_at": "2026-01-03T00:00:00Z",
	})
}

func TestFindShare(t *testing.T) {
	_, c := clientFor(t, twoPageShares())

	// The target is on page 2.
	s, err := findShare(c, "fs-1", "beta")
	if err != nil || s.ID != "sh-2" {
		t.Fatalf("by label: %+v, %v", s, err)
	}
	s, err = findShare(c, "fs-1", "sh-1")
	if err != nil || s.Label != "alpha" {
		t.Fatalf("by ID: %+v, %v", s, err)
	}
	if s, err := findShare(c, "fs-1", "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not found, got %+v, %v", s, err)
	}
	if s, err := findShare(c, "fs-1", ""); err == nil {
		t.Errorf("findShare(\"\") matched the unlabeled share %+v", s)
	}
	s, err = findShare(c, "fs-1", "dup")
	if err == nil || s != nil || !strings.Contains(err.Error(), "more than one") || !strings.Contains(err.Error(), "sh-3") || !strings.Contains(err.Error(), "sh-4") {
		t.Errorf("expected an ambiguity error naming both IDs, got %+v, %v", s, err)
	}
}

func TestFindShareListFailureIsNotNotFound(t *testing.T) {
	api := twoPageShares()
	api.status = map[string]int{"/v2/filestores/fs-1/shares?2": 500}
	_, c := clientFor(t, api)
	_, err := findShare(c, "fs-1", "alpha")
	if err == nil || strings.Contains(err.Error(), "not found in this filestore") {
		t.Errorf("a failed page must surface as the API error, got %v", err)
	}
}

func TestFindConnection(t *testing.T) {
	conn := connJSON
	api := &fakeAPI{pages: map[string]string{
		"/v2/filestores/fs-1/networks?1": pageOf(1, 2, conn("c-1", "net-a")),
		"/v2/filestores/fs-1/networks?2": pageOf(2, 2, conn("c-2", "net-b")+","+conn("c-3", "net-b")+","+conn("c-4", "")),
		"/v2/networks?1":                 `[{"id":"net-a","label":"alpha","name":"alpha"}]`,
	}}
	_, c := clientFor(t, api)
	if got, err := findConnection(c, "fs-1", "net-b"); err == nil {
		t.Errorf("two connections on one network must be ambiguous, got %+v", got)
	}
	got, err := findConnection(c, "fs-1", "c-2")
	if err != nil || got.NetworkID != "net-b" {
		t.Fatalf("by ID: %+v, %v", got, err)
	}
	got, err = findConnection(c, "fs-1", "net-a")
	if err != nil || got.ID != "c-1" {
		t.Fatalf("by network ID: %+v, %v", got, err)
	}
	if _, err := findConnection(c, "fs-1", "zzz"); err == nil || !strings.Contains(err.Error(), `network connection "zzz" not found on this filestore`) {
		t.Errorf("expected the not found error, got %v", err)
	}
	if got, err := findConnection(c, "fs-1", ""); err == nil {
		t.Errorf("findConnection(\"\") matched the connection without a network ID: %+v", got)
	}
	items, err := allConnections(c, "fs-1")
	if err != nil || len(items) != 4 {
		t.Fatalf("expected 4 connections, got %d, %v", len(items), err)
	}
	assertOutput(t, connectionOutput(items[:1]), map[string]string{"id": "c-1", "filestore_id": "fs-1", "network_id": "net-a", "mount_ip": "10.0.0.5", "status": "ready", "created_at": "2026-01-02T03:04:05Z"})
}

func TestFindConnectionConnectionIDBeatsNetworkName(t *testing.T) {
	api := &fakeAPI{pages: map[string]string{
		"/v2/filestores/fs-1/networks?1": pageOf(1, 1, connJSON("c-1", "net-a")+","+connJSON("c-2", "net-b")),
		"/v2/networks?1":                 `[{"id":"net-a","label":"c-2","name":"c-2"},{"id":"net-b","label":"bravo","name":"bravo"}]`,
	}}
	_, c := clientFor(t, api)
	got, err := findConnection(c, "fs-1", "c-2")
	if err != nil || got == nil || got.ID != "c-2" {
		t.Fatalf("connection ID must beat a network named c-2: got %+v, %v, want c-2", got, err)
	}
}

func TestFindConnectionByNetworkName(t *testing.T) {
	const networks = `[{"id":"net-a","label":"alpha-label","name":"alpha-net"},{"id":"net-b","label":"bravo","name":"bravo"},{"id":"net-c","label":"charlie","name":"charlie"},` +
		`{"id":"net-d","label":"shared","name":"dup-d"},{"id":"net-e","label":"shared","name":"dup-e"}]`
	tests := []struct {
		name, ref string
		conns     []string
		wantID    string
		wantErr   string
	}{
		{"connection ID", "c-2", []string{"c-1:net-a", "c-2:net-b"}, "c-2", ""},
		{"network ID", "net-a", []string{"c-1:net-a", "c-2:net-b"}, "c-1", ""},
		{"exact name", "alpha-net", []string{"c-1:net-a", "c-2:net-b"}, "c-1", ""},
		{"exact label", "alpha-label", []string{"c-1:net-a", "c-2:net-b"}, "c-1", ""},
		{"prefix of a name", "alp", []string{"c-1:net-a"}, "", "not found on this filestore"},
		{"suffix of a name", "net", []string{"c-1:net-a"}, "", "not found on this filestore"},
		{"prefix of a label", "alpha-lab", []string{"c-1:net-a"}, "", "not found on this filestore"},
		{"different case", "ALPHA-NET", []string{"c-1:net-a"}, "", "not found on this filestore"},
		{"prefix of a network ID", "net-", []string{"c-1:net-a"}, "", "not found on this filestore"},
		{"network without a connection", "charlie", []string{"c-1:net-a"}, "", `network connection "charlie" not found on this filestore`},
		{"unknown name", "zzz", []string{"c-1:net-a"}, "", `network connection "zzz" not found on this filestore`},
		{"blank", " ", []string{"c-1:net-a"}, "", "the network connection must not be empty"},
		{"label shared by two connected networks", "shared", []string{"c-1:net-d", "c-2:net-e"}, "", "more than one network connection matches"},
		{"label shared but only one connected", "shared", []string{"c-1:net-d"}, "c-1", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var conns []string
			for _, c := range tc.conns {
				id, net, _ := strings.Cut(c, ":")
				conns = append(conns, connJSON(id, net))
			}
			api := &fakeAPI{pages: map[string]string{
				"/v2/filestores/fs-1/networks?1": pageOf(1, 1, strings.Join(conns, ",")),
				"/v2/networks?1":                 networks,
			}}
			_, c := clientFor(t, api)
			got, err := findConnection(c, "fs-1", tc.ref)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got %+v, %v; want an error containing %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || got.ID != tc.wantID {
				t.Fatalf("got %+v, %v; want connection %s", got, err, tc.wantID)
			}
		})
	}
}

func TestFindConnectionListNetworksError(t *testing.T) {
	api := &fakeAPI{
		pages:  map[string]string{"/v2/filestores/fs-1/networks?1": pageOf(1, 1, connJSON("c-1", "net-a"))},
		status: map[string]int{"/v2/networks?1": 500},
	}
	_, c := clientFor(t, api)
	got, err := findConnection(c, "fs-1", "alpha")
	if err == nil || !strings.Contains(err.Error(), "list networks") || strings.Contains(err.Error(), "not found on this filestore") {
		t.Errorf("got %+v, %v; want a list networks error", got, err)
	}
}

func TestResolveFilestoreNotFound(t *testing.T) {
	_, c := clientFor(t, &fakeAPI{})
	if _, err := resolveFilestore(c, "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected a not found error, got %v", err)
	}
}

func TestResolveFilestoreBlankRefMakesNoRequest(t *testing.T) {
	for _, blank := range []string{"", " ", "\t\n"} {
		api, c := clientFor(t, &fakeAPI{})
		if fs, err := resolveFilestore(c, blank); err == nil || fs != nil {
			t.Errorf("resolveFilestore(%q) = %+v, %v; want an error", blank, fs, err)
		}
		if n := len(api.requests); n != 0 {
			t.Errorf("resolveFilestore(%q) sent %d requests", blank, n)
		}
	}
}

func TestHelpersRejectAPIObjectsWithoutID(t *testing.T) {
	api := &fakeAPI{pages: map[string]string{
		"/v2/filestores/ghost?1":         filestoreJSON("", "ghost"),
		"/v2/filestores/fs-1/shares?1":   pageOf(1, 1, shareJSON("", "ghost")),
		"/v2/filestores/fs-1/networks?1": pageOf(1, 1, connJSON("", "net-z")),
	}}
	_, c := clientFor(t, api)
	if fs, err := resolveFilestore(c, "ghost"); err == nil || fs != nil || !strings.Contains(err.Error(), "no ID") {
		t.Errorf("resolveFilestore: got %+v, %v", fs, err)
	}
	if s, err := findShare(c, "fs-1", "ghost"); err == nil || s != nil || !strings.Contains(err.Error(), "no ID") {
		t.Errorf("findShare: got %+v, %v", s, err)
	}
	if conn, err := findConnection(c, "fs-1", "net-z"); err == nil || conn != nil || !strings.Contains(err.Error(), "no ID") {
		t.Errorf("findConnection: got %+v, %v", conn, err)
	}
}

func TestResolveFilestoreWrapsNotFoundOnly(t *testing.T) {
	_, c := clientFor(t, &fakeAPI{status: map[string]int{"/v2/filestores/boom?1": 500}})
	if _, err := resolveFilestore(c, "boom"); err == nil || strings.Contains(err.Error(), "not found in this region") || errors.Is(err, civogo.FilestoreNotFoundError) {
		t.Errorf("a server error must not read as not found, got %v", err)
	}
	if _, err := resolveFilestore(c, "missing"); !errors.Is(err, civogo.FilestoreNotFoundError) {
		t.Errorf("expected the wrapped not-found error, got %v", err)
	}
}

func TestWaitUntil(t *testing.T) {
	now := time.Unix(0, 0)
	w := waitSettings{interval: time.Second, timeout: 5 * time.Second, sleep: func(d time.Duration) { now = now.Add(d) }, now: func() time.Time { return now }}
	seq := func(statuses ...string) func() (string, error) {
		i := 0
		return func() (string, error) {
			s := statuses[min(i, len(statuses)-1)]
			i++
			return s, nil
		}
	}
	if err := waitUntil(w, "x", "READY", "FAILED", seq("PENDING", "READY")); err != nil {
		t.Errorf("ready: %v", err)
	}
	if err := waitUntil(w, "x", "READY", "FAILED", seq("PENDING", "FAILED")); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("failed: %v", err)
	}
	if err := waitUntil(w, "x", "READY", "FAILED", seq("PENDING")); err == nil || !strings.Contains(err.Error(), "still") {
		t.Errorf("timeout: %v", err)
	}
	boom := errors.New("boom")
	if err := waitUntil(w, "x", "READY", "FAILED", func() (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Errorf("poll error must surface, got %v", err)
	}
}

// listAPI serves filestore "mine" (fs-1) with the given child list bodies;
// an empty body leaves that path unserved (404).
func listAPI(networks, shares string) *fakeAPI {
	api := &fakeAPI{pages: map[string]string{"/v2/filestores/mine?1": filestoreJSON("fs-1", "mine")}}
	if networks != "" {
		api.pages["/v2/filestores/fs-1/networks?1"] = networks
	}
	if shares != "" {
		api.pages["/v2/filestores/fs-1/shares?1"] = shares
	}
	return api
}

const (
	emptyNetworks = `{"page":1,"per_page":100,"pages":1,"items":[]}`
	emptyShares   = `{"page":1,"per_page":100,"pages":1,"items":[]}`
	genericEmpty  = "No resources found"
)

// capture runs fn with os.Stdout and os.Stderr redirected and returns both.
func capture(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = outW, errW
	done := make(chan [2]string)
	go func() {
		var o, e bytes.Buffer
		cp := make(chan struct{})
		go func() {
			if _, err := io.Copy(&e, errR); err != nil {
				t.Error(err)
			}
			close(cp)
		}()
		if _, err := io.Copy(&o, outR); err != nil {
			t.Error(err)
		}
		<-cp
		done <- [2]string{o.String(), e.String()}
	}()
	func() {
		defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
		fn()
	}()
	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	r := <-done
	return r[0], r[1]
}

func TestListEmptyNamesTheFilestore(t *testing.T) {
	cases := []struct {
		name string
		list func(*civogo.Client, string, io.Writer) error
		api  *fakeAPI
		want string
	}{
		{"network", listNetworks, listAPI(emptyNetworks, ""), "Filestore mine has no network connections.\n"},
		{"share", listShares, listAPI("", emptyShares), "Filestore mine has no shares.\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := clientFor(t, tc.api)
			var stderr bytes.Buffer
			stdout, _ := capture(t, func() {
				if err := tc.list(c, "mine", &stderr); err != nil {
					t.Error(err)
				}
			})
			if stderr.String() != tc.want {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.want)
			}
			if strings.Contains(stderr.String(), genericEmpty) || stdout != "" {
				t.Errorf("generic message or stdout output: stderr %q stdout %q", stderr.String(), stdout)
			}
		})
	}
}

func TestListFailureIsAnErrorNotEmpty(t *testing.T) {
	notFound := listAPI(emptyNetworks, emptyShares)
	delete(notFound.pages, "/v2/filestores/mine?1")
	netErr := listAPI("", emptyShares)
	netErr.status = map[string]int{"/v2/filestores/fs-1/networks?1": 500}
	shareErr := listAPI(emptyNetworks, "")
	shareErr.status = map[string]int{"/v2/filestores/fs-1/shares?1": 500}
	cases := []struct {
		name string
		list func(*civogo.Client, string, io.Writer) error
		api  *fakeAPI
	}{
		{"network filestore not found", listNetworks, notFound},
		{"share filestore not found", listShares, notFound},
		{"network list 500", listNetworks, netErr},
		{"share list 500", listShares, shareErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := clientFor(t, tc.api)
			var stderr bytes.Buffer
			if err := tc.list(c, "mine", &stderr); err == nil {
				t.Error("expected an error")
			}
			if stderr.Len() != 0 {
				t.Errorf("an error must not also print an empty-list message, got %q", stderr.String())
			}
		})
	}
}

func TestListNonEmptyUnchanged(t *testing.T) {
	api := listAPI(pageOf(1, 1, connJSON("c-1", "net-a")), pageOf(1, 1, shareJSON("sh-1", "alpha")))
	_, c := clientFor(t, api)
	for name, list := range map[string]func(*civogo.Client, string, io.Writer) error{"network": listNetworks, "share": listShares} {
		var stderr bytes.Buffer
		stdout, _ := capture(t, func() {
			if err := list(c, "mine", &stderr); err != nil {
				t.Error(err)
			}
		})
		if stderr.Len() != 0 || !strings.Contains(stdout, "ID") {
			t.Errorf("%s: want a table on stdout and nothing on stderr, got stdout %q stderr %q", name, stdout, stderr.String())
		}
	}
}

// The real commands, with the client pointed at the fake API.
func TestListCommandsEmptyThroughRun(t *testing.T) {
	_, c := clientFor(t, listAPI(emptyNetworks, emptyShares))
	old := newClient
	newClient = func() *civogo.Client { return c }
	t.Cleanup(func() { newClient = old })
	for _, format := range []string{common.OutputFormatHuman, common.OutputFormatJSON, common.OutputFormatCustom} {
		oldFormat := common.OutputFormat
		common.OutputFormat = format
		t.Cleanup(func() { common.OutputFormat = oldFormat })
		for cmd, want := range map[*cobra.Command]string{
			networkListCmd: "Filestore mine has no network connections.\n",
			shareListCmd:   "Filestore mine has no shares.\n",
		} {
			stdout, stderr := capture(t, func() { cmd.Run(cmd, []string{"mine"}) })
			if stdout != "" || stderr != want {
				t.Errorf("format %q: stdout %q stderr %q, want empty and %q", format, stdout, stderr, want)
			}
		}
	}
}

func shareWriteAPI(suffix string) *fakeAPI {
	api := twoPageShares()
	api.pages["/v2/filestores/mine?1"] = filestoreJSON("fs-1", "mine")
	api.pages["/v2/filestores/fs-1/shares/sh-2"+suffix+"?1"] = shareJSON("sh-2", "beta")
	return api
}

func lastWrite(t *testing.T, api *fakeAPI) (*http.Request, string) {
	t.Helper()
	n := len(api.requests)
	if n == 0 {
		t.Fatal("no requests")
	}
	return api.requests[n-1], api.bodies[n-1]
}

func TestUpdateShare(t *testing.T) {
	api, c := clientFor(t, shareWriteAPI(""))
	fs, share, err := updateShare(c, "mine", "beta", []string{civogo.FilestoreProtocolNFSv4})
	if err != nil || fs.ID != "fs-1" || share.ID != "sh-2" {
		t.Fatalf("got %+v, %+v, %v", fs, share, err)
	}
	req, body := lastWrite(t, api)
	if req.Method != http.MethodPut || req.URL.Path != "/v2/filestores/fs-1/shares/sh-2" || body != `{"protocols":["nfsv4"]}` {
		t.Errorf("unexpected request %s %s %s", req.Method, req.URL.Path, body)
	}
}

func TestResizeShare(t *testing.T) {
	api, c := clientFor(t, shareWriteAPI("/resize"))
	fs, share, err := resizeShare(c, "mine", "beta", 200)
	if err != nil || fs.ID != "fs-1" || share.ID != "sh-2" {
		t.Fatalf("got %+v, %+v, %v", fs, share, err)
	}
	req, body := lastWrite(t, api)
	if req.Method != http.MethodPut || req.URL.Path != "/v2/filestores/fs-1/shares/sh-2/resize" || body != `{"size_gb":200}` {
		t.Errorf("unexpected request %s %s %s", req.Method, req.URL.Path, body)
	}
}

func TestShareWriteErrors(t *testing.T) {
	writes := map[string]func(*civogo.Client, string) error{
		"update": func(c *civogo.Client, ref string) error {
			_, _, err := updateShare(c, "mine", ref, []string{civogo.FilestoreProtocolNFSv4})
			return err
		},
		"resize": func(c *civogo.Client, ref string) error {
			_, _, err := resizeShare(c, "mine", ref, 5)
			return err
		},
	}
	for name, write := range writes {
		t.Run(name+" share not found", func(t *testing.T) {
			api, c := clientFor(t, shareWriteAPI(""))
			err := write(c, "nope")
			if err == nil || !strings.Contains(err.Error(), "not found") {
				t.Errorf("expected not found, got %v", err)
			}
			if req, _ := lastWrite(t, api); req.Method == http.MethodPut {
				t.Errorf("no PUT may be sent for an unknown share, got %s", req.URL.Path)
			}
		})
		t.Run(name+" ambiguous label", func(t *testing.T) {
			_, c := clientFor(t, shareWriteAPI(""))
			if err := write(c, "dup"); err == nil || !strings.Contains(err.Error(), "more than one") {
				t.Errorf("expected an ambiguity error, got %v", err)
			}
		})
		t.Run(name+" filestore not found", func(t *testing.T) {
			_, c := clientFor(t, twoPageShares())
			if err := write(c, "beta"); err == nil || !strings.Contains(err.Error(), "filestore") {
				t.Errorf("expected a filestore not found error, got %v", err)
			}
		})
		t.Run(name+" API error", func(t *testing.T) {
			api := shareWriteAPI("")
			api.status = map[string]int{"/v2/filestores/fs-1/shares/sh-2?1": 500, "/v2/filestores/fs-1/shares/sh-2/resize?1": 500}
			_, c := clientFor(t, api)
			if err := write(c, "beta"); !errors.Is(err, civogo.FilestoreInternalError) {
				t.Errorf("expected the API error, got %v", err)
			}
		})
	}
}

func TestShareUpdateAndResizeFlags(t *testing.T) {
	for _, tc := range []struct {
		cmd  *cobra.Command
		flag string
	}{{shareUpdateCmd, "protocols"}, {shareResizeCmd, "size-gb"}} {
		f := tc.cmd.Flags().Lookup(tc.flag)
		if f == nil {
			t.Fatalf("%s has no --%s", tc.cmd.Use, tc.flag)
		}
		if f.Annotations[cobra.BashCompOneRequiredFlag] == nil {
			t.Errorf("--%s must be required on %s", tc.flag, tc.cmd.Use)
		}
	}
}

func TestDescribeError(t *testing.T) {
	region := fmt.Errorf("This feature is not supported in this region, Feature filestore is not supported in region fra1: %w", civogo.RegionFeatureNotSupportedError)
	account := fmt.Errorf("This feature is not supported for this account: %w", civogo.AccountFeatureNotSupportedError)
	other := errors.New("boom")
	tests := []struct {
		name     string
		err      error
		contains []string
		exact    string
	}{
		{"region", region, []string{"Filestore is not available in this region.", "subset of Civo regions", "Contact Civo sales or support", "--region", "region fra1"}, ""},
		{"account", account, []string{"Filestore is not available for this account.", "subset of Civo regions", "Contact Civo sales or support", "not supported for this account"}, ""},
		{"other", other, nil, "boom"},
		{"wrapped other", fmt.Errorf("network %w", other), nil, "network boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describeError(tt.err)
			if tt.exact != "" && got != tt.exact {
				t.Errorf("got %q, want %q", got, tt.exact)
			}
			for _, c := range tt.contains {
				if !strings.Contains(got, c) {
					t.Errorf("got %q, want it to contain %q", got, c)
				}
			}
			if tt.name == "region" && strings.Contains(got, "for this account") {
				t.Errorf("region message mentions the account: %q", got)
			}
			if tt.name == "account" && strings.Contains(got, "in this region") {
				t.Errorf("account message mentions the region: %q", got)
			}
		})
	}
}
