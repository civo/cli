package filestore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"golang.org/x/term"
)

// availabilityNote is shown when Filestore is not available to the user.
const availabilityNote = "Filestore is only offered in a subset of Civo regions, and access is enabled per account. Contact Civo sales or support to request access."

// maxShareSizeGB is the largest share the API accepts, in GiB.
const maxShareSizeGB = 102400

var newClient = func() *civogo.Client {
	utility.EnsureCurrentRegion()
	client, err := config.CivoAPIClient()
	if err != nil {
		utility.Error("Creating the connection to Civo's API failed with %s", err)
		os.Exit(1)
	}
	if common.RegionSet != "" {
		client.Region = common.RegionSet
	}
	return client
}

// listNetworks prints the network connections of the filestore ref, or says
// on stderr that there are none. Errors are returned, never read as empty.
func listNetworks(client *civogo.Client, ref string, stderr io.Writer) error {
	fs, err := resolveFilestore(client, ref)
	if err != nil {
		return err
	}
	items, err := allConnections(client, fs.ID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		_, err := fmt.Fprintf(stderr, "Filestore %s has no network connections.\n", ref)
		return err
	}
	connectionOutput(items).FinishAndPrintOutput()
	return nil
}

// listShares is listNetworks for shares.
func listShares(client *civogo.Client, ref string, stderr io.Writer) error {
	fs, err := resolveFilestore(client, ref)
	if err != nil {
		return err
	}
	items, err := allShares(client, fs.ID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		_, err := fmt.Fprintf(stderr, "Filestore %s has no shares.\n", ref)
		return err
	}
	shareOutput(items, false).FinishAndPrintOutput()
	return nil
}

var exit = os.Exit

// fail prints err and exits non-zero.
func fail(err error) {
	utility.Error("%s", describeError(err))
	exit(1)
}

// describeError explains the two errors the API gives when Filestore is not
// offered, and returns every other error's own text.
func describeError(err error) string {
	switch {
	case errors.Is(err, civogo.RegionFeatureNotSupportedError):
		return "Filestore is not available in this region. " + availabilityNote + "\nTry another region with --region.\nAPI response: " + err.Error()
	case errors.Is(err, civogo.AccountFeatureNotSupportedError):
		return "Filestore is not available for this account. " + availabilityNote + "\nAPI response: " + err.Error()
	}
	return err.Error()
}

// validateSizeGB checks a share size in GiB.
func validateSizeGB(n int64) error {
	if n < 1 || n > maxShareSizeGB {
		return fmt.Errorf("invalid size %d, must be between 1 and %d GiB", n, maxShareSizeGB)
	}
	return nil
}

// parseProtocols turns --protocols values such as "nfsv3,NFSv4" into API
// protocols, dropping duplicates.
func parseProtocols(values []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, v := range values {
		p := strings.ToLower(strings.TrimSpace(v))
		if p != civogo.FilestoreProtocolNFSv3 && p != civogo.FilestoreProtocolNFSv4 {
			return nil, fmt.Errorf("invalid protocol %q, use nfsv3 and/or nfsv4", v)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one protocol is required, use --protocols nfsv3 and/or nfsv4")
	}
	return out, nil
}

func hasProtocol(protocols []string, want string) bool {
	for _, p := range protocols {
		if p == want {
			return true
		}
	}
	return false
}

func formatProtocols(protocols []string) string {
	names := make([]string, 0, len(protocols))
	for _, p := range protocols {
		switch p {
		case civogo.FilestoreProtocolNFSv3:
			names = append(names, "NFSv3")
		case civogo.FilestoreProtocolNFSv4:
			names = append(names, "NFSv4")
		default:
			names = append(names, p)
		}
	}
	return strings.Join(names, ",")
}

func formatGB(gb int64) string {
	if gb == 0 {
		return ""
	}
	return strconv.FormatInt(gb, 10) + " GiB"
}

// resolveFilestore gets a filestore by label or ID; the API resolves both.
func resolveFilestore(client *civogo.Client, ref string) (*civogo.Filestore, error) {
	if err := requireRef("filestore", ref); err != nil {
		return nil, err
	}
	fs, err := client.GetFilestore(ref)
	if err != nil {
		if errors.Is(err, civogo.FilestoreNotFoundError) {
			return nil, fmt.Errorf("filestore %q not found in this region: %w", ref, err)
		}
		return nil, err
	}
	if fs.ID == "" {
		return nil, fmt.Errorf("filestore %q has no ID in the API response", ref)
	}
	return fs, nil
}

// requireRef rejects an empty or blank reference, which must never reach the
// API or match an unlabeled object.
func requireRef(kind, ref string) error {
	if strings.TrimSpace(ref) == "" {
		return fmt.Errorf("the %s must not be empty", kind)
	}
	return nil
}

// findShare resolves a share by ID, else by label. Labels are not unique, so
// more than one label match is an error rather than a guess.
func findShare(client *civogo.Client, filestoreID, ref string) (*civogo.FilestoreShare, error) {
	if err := requireRef("share", ref); err != nil {
		return nil, err
	}
	ref = strings.TrimSpace(ref)
	list, err := client.ListFilestoreShares(filestoreID)
	if err != nil {
		return nil, err
	}
	var matches []civogo.FilestoreShare
	for _, s := range list.Items {
		if s.ID == ref {
			matches = append(matches, s)
		}
	}
	if len(matches) == 0 {
		for _, s := range list.Items {
			if s.Label == ref {
				matches = append(matches, s)
			}
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("share %q not found in this filestore", ref)
	case 1:
		if matches[0].ID == "" {
			return nil, fmt.Errorf("share %q has no ID in the API response", ref)
		}
		return &matches[0], nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	return nil, fmt.Errorf("more than one share matches %q (%s), use the share ID", ref, strings.Join(ids, ", "))
}

// updateShare resolves the filestore and share by label or ID and sets the protocols the share is served over.
func updateShare(client *civogo.Client, filestoreRef, shareRef string, protocols []string) (*civogo.Filestore, *civogo.FilestoreShare, error) {
	fs, err := resolveFilestore(client, filestoreRef)
	if err != nil {
		return nil, nil, err
	}
	share, err := findShare(client, fs.ID, shareRef)
	if err != nil {
		return nil, nil, err
	}
	updated, err := client.UpdateFilestoreShare(fs.ID, share.ID, &civogo.UpdateFilestoreShareRequest{Protocols: protocols})
	if err != nil {
		return nil, nil, err
	}
	return fs, updated, nil
}

// resizeShare resolves the filestore and share by label or ID and sets the share's size in GiB.
func resizeShare(client *civogo.Client, filestoreRef, shareRef string, sizeGB int64) (*civogo.Filestore, *civogo.FilestoreShare, error) {
	fs, err := resolveFilestore(client, filestoreRef)
	if err != nil {
		return nil, nil, err
	}
	share, err := findShare(client, fs.ID, shareRef)
	if err != nil {
		return nil, nil, err
	}
	resized, err := client.ResizeFilestoreShare(fs.ID, share.ID, &civogo.ResizeFilestoreShareRequest{SizeGB: sizeGB})
	if err != nil {
		return nil, nil, err
	}
	return fs, resized, nil
}

// waitShareReady polls the share until it is ready and returns its latest state.
func waitShareReady(client *civogo.Client, filestoreID string, share *civogo.FilestoreShare, verb string) (*civogo.FilestoreShare, error) {
	stop := startSpinner(fmt.Sprintf("%s share %s ", verb, share.Path))
	defer stop()
	err := waitUntil(waitSettings{interval: defaultWait.interval, timeout: waitTimeout, sleep: defaultWait.sleep, now: defaultWait.now},
		"the share "+share.Path, civogo.FilestoreShareStatusReady, civogo.FilestoreShareStatusFailed,
		func() (string, error) {
			cur, err := client.GetFilestoreShare(filestoreID, share.ID)
			if err != nil {
				return "", err
			}
			share = cur
			return cur.Status, nil
		})
	return share, err
}

// findConnection resolves a network connection by its ID, its network ID or
// the exact name or label of its network.
func findConnection(client *civogo.Client, filestoreID, ref string) (*civogo.FilestoreNetworkConnection, error) {
	if err := requireRef("network connection", ref); err != nil {
		return nil, err
	}
	ref = strings.TrimSpace(ref)
	items, err := allConnections(client, filestoreID)
	if err != nil {
		return nil, err
	}
	matches := matchConnections(items, ref)
	if len(matches) == 0 {
		matches, err = matchConnectionsByNetworkName(client, items, ref)
		if err != nil {
			return nil, err
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("network connection %q not found on this filestore", ref)
	case 1:
		if matches[0].ID == "" {
			return nil, fmt.Errorf("network connection %q has no ID in the API response", ref)
		}
		return &matches[0], nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	return nil, fmt.Errorf("more than one network connection matches %q (%s), use the connection ID", ref, strings.Join(ids, ", "))
}

// matchingNetworks returns the network whose ID equals ref, else the networks
// whose name or label equals ref. A substring match would let a short ref reach
// an unrelated network.
func matchingNetworks(networks []civogo.Network, ref string) []civogo.Network {
	var matches []civogo.Network
	for _, n := range networks {
		if n.ID == ref {
			matches = append(matches, n)
		}
	}
	if len(matches) > 0 {
		return matches
	}
	for _, n := range networks {
		if n.Name == ref || n.Label == ref {
			matches = append(matches, n)
		}
	}
	return matches
}

// resolveNetwork finds the one network whose ID, name or label equals ref.
func resolveNetwork(client *civogo.Client, ref string) (*civogo.Network, error) {
	if err := requireRef("network", ref); err != nil {
		return nil, err
	}
	ref = strings.TrimSpace(ref)
	networks, err := client.ListNetworks()
	if err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	matches := matchingNetworks(networks, ref)
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("network %q not found, use its exact ID, name or label", ref)
	case 1:
		if matches[0].ID == "" {
			return nil, fmt.Errorf("network %q has no ID in the API response", ref)
		}
		return &matches[0], nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	return nil, fmt.Errorf("more than one network matches %q (%s), use the network ID", ref, strings.Join(ids, ", "))
}

func matchConnectionsByNetworkName(client *civogo.Client, items []civogo.FilestoreNetworkConnection, ref string) ([]civogo.FilestoreNetworkConnection, error) {
	networks, err := client.ListNetworks()
	if err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	named := make(map[string]bool)
	for _, n := range matchingNetworks(networks, ref) {
		named[n.ID] = true
	}
	var matches []civogo.FilestoreNetworkConnection
	for _, c := range items {
		if named[c.NetworkID] {
			matches = append(matches, c)
		}
	}
	return matches, nil
}

func matchConnections(items []civogo.FilestoreNetworkConnection, ref string) []civogo.FilestoreNetworkConnection {
	var matches []civogo.FilestoreNetworkConnection
	for _, c := range items {
		if c.ID == ref || c.NetworkID == ref {
			matches = append(matches, c)
		}
	}
	return matches
}

func allFilestores(client *civogo.Client) ([]civogo.Filestore, error) {
	list, err := client.ListFilestores()
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func allShares(client *civogo.Client, filestoreID string) ([]civogo.FilestoreShare, error) {
	list, err := client.ListFilestoreShares(filestoreID)
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func allConnections(client *civogo.Client, filestoreID string) ([]civogo.FilestoreNetworkConnection, error) {
	list, err := client.ListFilestoreNetworkConnections(filestoreID)
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// Output builders. Each adds one line per item; detail adds the long-form columns.

func filestoreOutput(items []civogo.Filestore, detail bool) *utility.OutputWriter {
	ow := utility.NewOutputWriter()
	for _, f := range items {
		ow.StartLine()
		ow.AppendDataWithLabel("id", f.ID, "ID")
		ow.AppendDataWithLabel("label", f.Label, "Label")
		ow.AppendDataWithLabel("region", f.Region, "Region")
		ow.AppendDataWithLabel("status", f.Status, "Status")
		ow.AppendDataWithLabel("used", formatGB(f.LogicalCapacityGB), "Used")
		ow.AppendDataWithLabel("created_at", f.CreatedAt, "Created")
		if detail {
			ow.AppendDataWithLabel("account_id", f.AccountID, "Account ID")
		}
	}
	return ow
}

func shareOutput(items []civogo.FilestoreShare, detail bool) *utility.OutputWriter {
	ow := utility.NewOutputWriter()
	for _, s := range items {
		ow.StartLine()
		ow.AppendDataWithLabel("id", s.ID, "ID")
		ow.AppendDataWithLabel("label", s.Label, "Label")
		ow.AppendDataWithLabel("path", s.Path, "Path")
		ow.AppendDataWithLabel("protocols", formatProtocols(s.Protocols), "Protocols")
		ow.AppendDataWithLabel("size", formatGB(s.SizeGB), "Size")
		ow.AppendDataWithLabel("used", formatGB(s.LogicalCapacityGB), "Used")
		ow.AppendDataWithLabel("status", s.Status, "Status")
		if detail {
			ow.AppendDataWithLabel("nfsv3_alias", s.NFSv3Alias, "NFSv3 Alias")
			ow.AppendDataWithLabel("mount_path", s.MountPath, "NFSv3 Mount Path")
			ow.AppendDataWithLabel("filestore_id", s.FilestoreID, "Filestore ID")
			ow.AppendDataWithLabel("region", s.Region, "Region")
			ow.AppendDataWithLabel("account_id", s.AccountID, "Account ID")
			ow.AppendDataWithLabel("created_at", s.CreatedAt, "Created")
			ow.AppendDataWithLabel("capacity_last_reported_at", s.CapacityLastReportedAt, "Capacity Reported")
		}
	}
	return ow
}

func connectionOutput(items []civogo.FilestoreNetworkConnection) *utility.OutputWriter {
	ow := utility.NewOutputWriter()
	for _, c := range items {
		ow.StartLine()
		ow.AppendDataWithLabel("id", c.ID, "ID")
		ow.AppendDataWithLabel("filestore_id", c.FilestoreID, "Filestore ID")
		ow.AppendDataWithLabel("network_id", c.NetworkID, "Network ID")
		ow.AppendDataWithLabel("mount_ip", c.MountIP, "Mount IP")
		ow.AppendDataWithLabel("status", c.Status, "Status")
		ow.AppendDataWithLabel("created_at", c.CreatedAt, "Created")
	}
	return ow
}

// printOne writes one record in the format chosen with --output; JSON is a
// single object.
func printOne(ow *utility.OutputWriter) {
	switch common.OutputFormat {
	case common.OutputFormatJSON:
		ow.WriteSingleObjectJSON(common.PrettySet)
	case common.OutputFormatCustom:
		ow.WriteCustomOutput(common.OutputFields)
	default:
		ow.WriteKeyValues()
	}
}

// waitSettings controls waitUntil.
type waitSettings struct {
	interval, timeout time.Duration
	sleep             func(time.Duration)
	now               func() time.Time
}

var defaultWait = waitSettings{interval: 3 * time.Second, timeout: 15 * time.Minute, sleep: time.Sleep, now: time.Now}

// waitUntil polls until status is ready, failing on "failed", a poll error or
// the timeout. A poll error is returned, never treated as "not ready yet".
func waitUntil(w waitSettings, what, ready, failed string, poll func() (string, error)) error {
	deadline := w.now().Add(w.timeout)
	for {
		status, err := poll()
		if err != nil {
			return fmt.Errorf("could not check whether %s is ready: %w", what, err)
		}
		switch status {
		case ready:
			return nil
		case failed:
			return fmt.Errorf("%s failed to become ready", what)
		}
		if !w.now().Before(deadline) {
			return fmt.Errorf("%s is still %s after %s", what, status, w.timeout)
		}
		w.sleep(w.interval)
	}
}

// startSpinner shows a spinner on stderr while waiting, only on a terminal.
// It returns the function that stops it.
func startSpinner(prefix string) func() {
	if !term.IsTerminal(int(os.Stderr.Fd())) {
		return func() {}
	}
	s := spinner.New(spinner.CharSets[9], 100*time.Millisecond)
	s.Writer = os.Stderr
	s.Prefix = prefix
	s.Start()
	return s.Stop
}
