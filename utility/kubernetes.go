package utility

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/civo/civogo"
)

// DefaultKubeConfigPath returns ~/.kube/config for the current user.
func DefaultKubeConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kube", "config"), nil
}

// ResolveKubeConfigWritePath picks a single file path to write or merge into.
// An explicit path from --local-path / -p is used as-is (it is one file, not a
// KUBECONFIG list — SplitList would wrongly truncate paths containing ":" on
// Unix). Otherwise kubectl's $KUBECONFIG may list several files
// (colon-separated on Unix, semicolon-separated on Windows); writes go to the
// first non-empty entry. Falls back to defaultPath (usually ~/.kube/config).
func ResolveKubeConfigWritePath(explicit, kubeconfigEnv, defaultPath string) string {
	if explicit != "" {
		return explicit
	}
	if kubeconfigEnv != "" {
		parts := filepath.SplitList(kubeconfigEnv)
		for _, p := range parts {
			if p != "" {
				return p
			}
		}
	}
	return defaultPath
}

// KubeConfigWritePath resolves where kubeconfig should be written for --save /
// update-kubeconfig. explicit is --local-path / -p (a single file). When empty,
// uses the first entry of $KUBECONFIG, then ~/.kube/config.
func KubeConfigWritePath(explicit string) (string, error) {
	defaultPath, err := DefaultKubeConfigPath()
	if err != nil {
		return "", err
	}
	return ResolveKubeConfigWritePath(explicit, os.Getenv("KUBECONFIG"), defaultPath), nil
}

// KubeConfigEnvContains reports whether path is one of the entries listed in
// kubeconfigEnv ($KUBECONFIG). Used to warn before overwriting those files.
func KubeConfigEnvContains(path, kubeconfigEnv string) bool {
	if path == "" || kubeconfigEnv == "" {
		return false
	}
	for _, p := range filepath.SplitList(kubeconfigEnv) {
		if p != "" && p == path {
			return true
		}
	}
	return false
}

// ObtainKubeConfig is the function to get the kubeconfig from the cluster
// and save to the file or merge with the existing one
func ObtainKubeConfig(KubeconfigFilename string, civoConfig string, merge bool, switchContext bool, clusterName string) error {

	kubeConfig := []byte(civoConfig)

	if merge {
		var err error
		kubeConfig, err = mergeConfigs(KubeconfigFilename, kubeConfig, switchContext, clusterName)
		if err != nil {
			return err
		}
	}

	if writeErr := writeConfig(KubeconfigFilename, kubeConfig, false, merge, switchContext, clusterName); writeErr != nil {
		return writeErr
	}

	if merge && switchContext {
		_, err := switchKubernetesContext(clusterName)
		if err != nil {
			YellowConfirm("%s\n", err)
			os.Exit(1)
		}
	}

	return nil
}

func mergeConfigs(localKubeconfigPath string, k3sconfig []byte, switchContext bool, clusterName string) ([]byte, error) {
	// Create a temporary kubeconfig to store the config of the newly create k3s cluster
	file, err := os.CreateTemp(os.TempDir(), "civo-temp-*")
	if err != nil {
		return nil, fmt.Errorf("could not generate a temporary file to store the kuebeconfig: %s", err)
	}
	defer file.Close()

	if writeErr := writeConfig(file.Name(), k3sconfig, true, true, switchContext, clusterName); writeErr != nil {
		return nil, writeErr
	}

	fmt.Printf("Merged with main kubernetes config: %s\n", Green(localKubeconfigPath))

	// Merge the two kubeconfigs and read the output into 'data'
	kubeconfig := strings.Join([]string{file.Name(), localKubeconfigPath}, string(os.PathListSeparator))
	cmd := exec.Command("kubectl", "config", "view", "--merge", "--flatten")
	cmd.Env = append(os.Environ(), "KUBECONFIG="+kubeconfig)

	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("could not merge kubeconfigs: %s", err)
	}

	// To be able to remove the file, it aught to be closed.
	err = file.Close()
	if err != nil {
		return nil, fmt.Errorf("could not close temporary kubeconfig file: %s, %s", file.Name(), err)
	}

	// Remove the temporarily generated file
	err = os.Remove(file.Name())
	if err != nil {
		return nil, fmt.Errorf("could not remove temporary kubeconfig file: %s, %s", file.Name(), err)
	}

	return data, nil
}

// Generates config files give the path to file: string and the data: []byte
func writeConfig(path string, data []byte, suppressMessage bool, mergeConfigs bool, switchConfig bool, clusterName string) error {
	if !suppressMessage {
		fmt.Print("\nAccess your cluster with:\n")
		if mergeConfigs {
			if !switchConfig {
				fmt.Printf("kubectl config use-context %s\n", strings.ToLower(clusterName))
			}
			fmt.Println("kubectl get node")
		} else {
			if strings.Contains(path, ".kube") {
				fmt.Print("kubectl get node\n")
			} else {
				fmt.Printf("KUBECONFIG=%s kubectl get node\n", path)
			}
		}
	}

	if err := checkKubeDir(); err != nil {
		return err
	}

	// $KUBECONFIG (or --local-path) may point at a file whose parent directory
	// does not exist yet; create it before writing.
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if mkdirErr := os.MkdirAll(dir, 0700); mkdirErr != nil {
			return mkdirErr
		}
	}

	if err := os.Chmod(path, 0600); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// checkAppPlan is the function to verify if the application to be installed in the cluster
// has a plan or not, in case it has a plan but does not specify it,
// we use the first one in the list
func checkAppPlan(appList []civogo.KubernetesMarketplaceApplication, requested string) (int, string, error) {
	foundIndex := -1
	parts := strings.SplitN(requested, ":", 2)
	appName := parts[0]

	var planName string
	if len(parts) > 1 {
		planName = parts[1]
	}

	for i, app := range appList {
		if strings.Contains(app.Name, appName) {
			if foundIndex != -1 {
				fmt.Printf("unable to find %s because there were multiple matches", appName)
			}
			foundIndex = i
		}
	}
	if foundIndex == -1 {
		YellowConfirm("you are trying to install the application %s, but this application does not exist\n", appName)
		os.Exit(1)
	}

	if len(appList[foundIndex].Plans) > 0 {
		allPlan := []string{}

		for pk := range appList[foundIndex].Plans {
			allPlan = append(allPlan, appList[foundIndex].Plans[pk].Label)
		}

		_, found := find(allPlan, planName)
		if !found {
			YellowConfirm("the plan you gave doesn't exist for %s; we've picked a default one for you\n", appName)
			return foundIndex, fmt.Sprintf("%s:%s", appName, appList[foundIndex].Plans[0].Label), nil
		}

		return foundIndex, requested, nil
	}

	if planName != "" {
		YellowConfirm("you are trying to install %s application with a plan but this application has no plans\n", appName)
		os.Exit(1)
	}

	return foundIndex, requested, nil
}

// RequestedSplit is a function to split all app requested to be installed
func RequestedSplit(appList []civogo.KubernetesMarketplaceApplication, requested, clusterType string) string {
	allsplit := strings.Split(requested, ",")
	allApp := []string{}

	for i := range allsplit {
		foundIdx, checkApp, err := checkAppPlan(appList, allsplit[i])
		if err != nil {
			fmt.Print(err)
			continue
		}

		if !isAppCompatibleWithClusterType(appList[foundIdx].Name, clusterType) {
			Error("%s cannot be installed via the marketplace on %s clusters", appList[foundIdx].Name, clusterType)
			os.Exit(1)
		}

		allApp = append(allApp, checkApp)
	}

	return strings.Join(allApp, ",")
}

// unsupportedAppsByClusterType lists marketplace apps that cannot be
// installed on a given cluster type.
//
// TODO: this table is hardcoded because civogo.KubernetesMarketplaceApplication
// does not expose the app's supported cluster_type. The marketplace manifest
// already declares it (e.g.
// https://github.com/civo/kubernetes-marketplace/blob/master/metrics-server/manifest.yaml),
// so once that field is surfaced through the API/civogo, this comparison should
// be replaced by checking the application's own cluster_type and this table removed.
var unsupportedAppsByClusterType = map[string][]string{
	"talos": {"metrics-server"},
}

func isAppCompatibleWithClusterType(requestedApp, clusterType string) bool {
	for _, app := range unsupportedAppsByClusterType[clusterType] {
		if app == requestedApp {
			return false
		}
	}
	return true
}

// RemoveApplicationFromInstalledList is a function to split all currently installed apps and remove one being uninstalled
func RemoveApplicationFromInstalledList(current []civogo.KubernetesInstalledApplication, uninstall string) string {
	appsToRemove := strings.Split(uninstall, ",")
	remainingApps := []string{}

	for i := range current {
		remove := false
		for j := range appsToRemove {
			if current[i].Name == appsToRemove[j] { // Caveat - won't work with plans...
				remove = true
			}
		}

		if !remove {
			remainingApps = append(remainingApps, current[i].Name)
		}
	}

	return strings.Join(remainingApps, ",")
}

// function to search if the string is in the slice
func find(slice []string, val string) (int, bool) {
	for i, item := range slice {
		if item == val {
			return i, true
		}
	}
	return -1, false
}

// switchKubernetesContext function to change automatic to the context
func switchKubernetesContext(context string) (bool, error) {
	_, err := exec.Command("kubectl", "config", "use-context", context).Output()
	if err != nil {
		return false, fmt.Errorf("could not change to the context: (%s) %s", context, err)
	}
	return true, nil
}

func checkKubeDir() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	if err := os.Mkdir(filepath.Join(home, ".kube"), 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// RemoveNodePool is a utility function to remove node pool from a kuberentes cluster
func RemoveNodePool(s []civogo.KubernetesClusterPoolConfig, id string, names []string) ([]civogo.KubernetesClusterPoolConfig, []string) {
	key := -1
	for k, v := range s {
		if strings.HasPrefix(v.ID, id) {
			key = k
			names = append(names, v.ID)
			break
		}
	}

	if key == -1 {
		return s, names
	}

	s[len(s)-1], s[key] = s[key], s[len(s)-1]
	return s[:len(s)-1], names
}

// UpdateNodePool is a utility function to update node pool from a kuberentes cluster
func UpdateNodePool(s []civogo.KubernetesClusterPoolConfig, id string, count int) []civogo.KubernetesClusterPoolConfig {
	for k, v := range s {
		if strings.Contains(v.ID, id) {
			s[k].Count = count
			break
		}
	}
	return s
}

// TrimID is a utility function to trim the ID to 6 characters
func TrimID(id string) string {
	if len(id) > 6 {
		return id[:6]
	}
	return id
}

// SizeType is a utility function to to return the type of the size given it's name.
// Possible types(case-sensitive) : Instance, Database, Kubernetes
func SizeType(size string) string {
	switch {
	case strings.Contains(size, ".db."):
		return "Database"
	case strings.Contains(size, ".k3s.") || strings.Contains(size, ".kube."):
		return "Kubernetes"
	default:
		return "Instance"
	}
}

// IsStandardSmallOrXSmallKubeSize returns true when the given node size is a
// "standard" tier (the "g4s" family) small or xsmall Kubernetes node, e.g.
// "g4s.kube.small" or "g4s.kube.xsmall". This works dynamically off the size
// name so it doesn't need updating if new standard node sizes are added -
// only small/xsmall standard nodes qualify, matching the resource-saving
// default requested for those specific sizes.
func IsStandardSmallOrXSmallKubeSize(size string) bool {
	if !strings.HasPrefix(size, "g4s.") {
		return false
	}

	parts := strings.Split(size, ".")
	if len(parts) == 0 {
		return false
	}

	switch parts[len(parts)-1] {
	case "small", "xsmall":
		return true
	default:
		return false
	}
}

// LogsCollectorDisabledMessage is shown to the user when the logs collector
// is automatically disabled on a standard small/xsmall node, so they know why
// and how to override it.
const LogsCollectorDisabledMessage = "Logs collector not installed by default to save resource on small and xsmall standard nodes. If you wish to enable logs collector create the cluster with LogsCollectorEnable set to true"

// ResolveLogsCollectorEnabled works out the value that should be sent to the
// API for a cluster's LogsCollectorEnabled setting, and an informational
// message to display to the user (empty if there's nothing to say).
//
//   - If the user explicitly passed --logs-collector-enabled, their choice is
//     always respected, regardless of node size.
//   - Otherwise, the logs collector is disabled by default on standard small
//     and xsmall nodes to save node resources.
//   - Otherwise, nil is returned so the API's own default applies (currently
//     enabled).
func ResolveLogsCollectorEnabled(size string, explicitlySet bool, value bool) (enabled *bool, message string) {
	if explicitlySet {
		v := value
		return &v, ""
	}

	if IsStandardSmallOrXSmallKubeSize(size) {
		v := false
		return &v, LogsCollectorDisabledMessage
	}

	return nil, ""
}
