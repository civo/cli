package kubernetes

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/civo/cli/common"
)

const (
	clusterDeleteWaitTimeout  = 5 * time.Minute
	clusterDeleteWaitInterval = 2 * time.Second
)

// pendingVolume is a volume attached to a cluster at the time of deletion.
// IDs are captured before DeleteKubernetesCluster so we can still delete them
// afterwards (ListVolumesForCluster requires the cluster to still exist).
type pendingVolume struct {
	ID   string
	Name string
}

// clusterRemovalTarget is one cluster queued for deletion, with the dependent
// resources we may clean up after the API accepts the delete.
type clusterRemovalTarget struct {
	ID           string
	Name         string
	APIEndPoint  string
	MasterIP     string
	FirewallID   string
	FirewallName string
	// FirewallExclusive is true when the firewall is not shared with other
	// clusters, instances, or load balancers. False when shared or unknown.
	FirewallExclusive bool
	// FirewallInspected is true when FindFirewall succeeded.
	FirewallInspected bool
	// FirewallClusterOwned is true when the firewall name matches the cluster
	// name — the convention for firewalls created with the cluster. User-supplied
	// --existing-firewall entries keep their own names and are not auto-deleted.
	FirewallClusterOwned bool
	Volumes              []pendingVolume
	VolumesError         string // non-empty when inventory failed before delete
}

// shouldRemoveKubeconfigContext reports whether the cluster's kubeconfig
// context should be removed. Removal is the default; --keep-kubeconfig opts out.
func shouldRemoveKubeconfigContext(keepKubeconfig bool) bool {
	return !keepKubeconfig
}

// shouldDeleteFirewall reports whether the cluster firewall should be considered
// for deletion. Deletion is the default; --keep-firewalls opts out.
func shouldDeleteFirewall(keepFirewalls bool) bool {
	return !keepFirewalls
}

// firewallLooksClusterCreated reports whether a firewall name matches the cluster
// name. Civo creates a same-named firewall with the cluster; --existing-firewall
// keeps the user's original name.
func firewallLooksClusterCreated(firewallName, clusterName string) bool {
	return firewallName != "" && clusterName != "" && strings.EqualFold(firewallName, clusterName)
}

// firewallWillAutoDelete is true only for exclusive, inspectable, cluster-owned
// firewalls when the user has not passed --keep-firewalls.
func firewallWillAutoDelete(keepFirewalls, inspected, exclusive, clusterOwned bool) bool {
	return shouldDeleteFirewall(keepFirewalls) && inspected && exclusive && clusterOwned
}

// volumeNames returns display names for confirmation / leftover messages.
func volumeNames(volumes []pendingVolume) []string {
	names := make([]string, 0, len(volumes))
	for _, v := range volumes {
		if v.Name != "" {
			names = append(names, v.Name)
			continue
		}
		names = append(names, v.ID)
	}
	return names
}

// leftBehindVolumesInfo is the stderr report when volumes remain after a
// cluster delete. suggestDeleteFlag adds the --delete-volumes hint (omit when
// that flag was already used and deletes failed).
func leftBehindVolumesInfo(clusterName string, volumes []pendingVolume, suggestDeleteFlag bool) string {
	if len(volumes) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Volumes left behind for Kubernetes cluster %s:\n", clusterName)
	for _, v := range volumes {
		label := v.Name
		if label == "" {
			label = v.ID
		}
		fmt.Fprintf(&b, "- %s (%s)\n", label, v.ID)
	}
	if suggestDeleteFlag {
		b.WriteString("Use '--delete-volumes' next time to delete them automatically.\n")
	}
	return b.String()
}

// firewallSafeToDelete reports whether a firewall looks exclusive to this
// cluster (not shared with other clusters, instances, or load balancers).
// Callers should evaluate this before requesting cluster deletion.
func firewallSafeToDelete(clusterCount, instanceCount, loadBalancerCount int) bool {
	return clusterCount <= 1 && instanceCount == 0 && loadBalancerCount == 0
}

// humanReadableOutput is true for the default human CLI format (not json/custom).
func humanReadableOutput() bool {
	switch common.OutputFormat {
	case "json", "custom":
		return false
	default:
		return true
	}
}

// kubeconfigServerMatches reports whether a kubeconfig cluster.server URL points
// at this Civo cluster (API endpoint and/or master IP). Comparison is host
// equality only (port stripped) to avoid substring false positives.
func kubeconfigServerMatches(server, apiEndpoint, masterIP string) bool {
	host := kubeconfigHost(server)
	if host == "" {
		return false
	}
	for _, candidate := range []string{apiEndpoint, masterIP} {
		if c := kubeconfigHost(candidate); c != "" && host == c {
			return true
		}
	}
	return false
}

func kubeconfigHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	host := raw
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host = u.Host
	} else if u, err := url.Parse("https://" + raw); err == nil && u.Host != "" {
		// Bare host:port values are not absolute URLs; still peel the port.
		host = u.Host
	}
	if h, _, err := netSplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(host)
}

// netSplitHostPort wraps net.SplitHostPort but also accepts host-only values.
func netSplitHostPort(hostport string) (host, port string, err error) {
	if _, _, err := net.SplitHostPort(hostport); err == nil {
		return net.SplitHostPort(hostport)
	}
	return hostport, "", nil
}

// firewallLabel returns a human label for confirmation prompts.
func firewallLabel(id, name string) string {
	if name != "" && name != id {
		return fmt.Sprintf("%s (%s)", name, id)
	}
	if name != "" {
		return name
	}
	return id
}
