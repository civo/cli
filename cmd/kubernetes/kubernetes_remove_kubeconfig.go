package kubernetes

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/civo/cli/utility"
)

type kubeconfigCluster struct {
	Name    string `json:"name"`
	Cluster struct {
		Server string `json:"server"`
	} `json:"cluster"`
}

type kubeconfigContext struct {
	Name    string `json:"name"`
	Context struct {
		Cluster string `json:"cluster"`
		User    string `json:"user"`
	} `json:"context"`
}

// kubeconfigFile is the subset of a kubeconfig we need to verify and clean up.
type kubeconfigFile struct {
	Clusters []kubeconfigCluster `json:"clusters"`
	Contexts []kubeconfigContext `json:"contexts"`
}

// kubeconfigCleanupNames holds the kubeconfig entry names to remove together.
type kubeconfigCleanupNames struct {
	context string
	cluster string
	user    string
}

// removeClusterKubeconfigEntries removes the context, cluster, and user entries
// for clusterName when the context's server matches this cluster's API endpoint
// or master IP. No-ops quietly when kubectl is missing or the context is absent.
func removeClusterKubeconfigEntries(clusterName, apiEndpoint, masterIP string) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return
	}

	contextName := strings.ToLower(clusterName)
	cfg, err := loadKubeconfigJSON()
	if err != nil {
		utility.Warning("could not read kubeconfig to clean up context %s: %s", contextName, err)
		return
	}

	entries, server, ok := kubeconfigEntriesForCluster(cfg, contextName)
	if !ok {
		return
	}
	if !kubeconfigServerMatches(server, apiEndpoint, masterIP) {
		utility.Info("keeping kubeconfig context %s because its server (%s) does not match cluster %s", contextName, server, clusterName)
		return
	}

	_ = runKubectlConfig("delete-context", entries.context)
	if entries.cluster != "" {
		_ = runKubectlConfig("delete-cluster", entries.cluster)
	}
	if entries.user != "" {
		// Prefer delete-user (kubectl ≥1.20); fall back to unset for older clients.
		if err := runKubectlConfig("delete-user", entries.user); err != nil {
			_ = runKubectlConfig("unset", "users."+entries.user)
		}
	}

	if humanReadableOutput() {
		fmt.Fprintf(os.Stderr, "Removed kubeconfig context for cluster %s\n", utility.Green(clusterName))
	}
}

// kubeconfigEntriesForCluster finds the context named contextName and returns
// its linked cluster/user names plus the cluster server URL.
func kubeconfigEntriesForCluster(cfg *kubeconfigFile, contextName string) (kubeconfigCleanupNames, string, bool) {
	var names kubeconfigCleanupNames
	for _, ctx := range cfg.Contexts {
		if ctx.Name != contextName {
			continue
		}
		names = kubeconfigCleanupNames{
			context: ctx.Name,
			cluster: ctx.Context.Cluster,
			user:    ctx.Context.User,
		}
		break
	}
	if names.context == "" {
		return kubeconfigCleanupNames{}, "", false
	}

	var server string
	for _, c := range cfg.Clusters {
		if c.Name == names.cluster {
			server = c.Cluster.Server
			break
		}
	}
	return names, server, true
}

func loadKubeconfigJSON() (*kubeconfigFile, error) {
	cmd := kubectlCommand("config", "view", "-o", "json")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var cfg kubeconfigFile
	if err := json.Unmarshal(out, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func runKubectlConfig(args ...string) error {
	cmd := kubectlCommand(append([]string{"config"}, args...)...)
	return cmd.Run()
}

func kubectlCommand(args ...string) *exec.Cmd {
	if utility.CheckOS() == "windows" {
		return exec.Command("powershell", append([]string{"kubectl"}, args...)...)
	}
	return exec.Command("kubectl", args...)
}
