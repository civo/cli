package utility

import (
	"fmt"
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
	osResult := CheckOS()
	var cmd *exec.Cmd

	if osResult == "windows" {
		os.Setenv("KUBECONFIG", fmt.Sprintf("%s;%s", file.Name(), localKubeconfigPath))
		cmd = exec.Command("powershell", "kubectl", "config", "view", "--merge", "--flatten")
	} else {
		// Append KUBECONFIGS in ENV Vars
		appendKubeConfigENV := fmt.Sprintf("KUBECONFIG=%s:%s", file.Name(), localKubeconfigPath)
		cmd = exec.Command("kubectl", "config", "view", "--merge", "--flatten")
		cmd.Env = append(os.Environ(), appendKubeConfigENV)
	}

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

	// we check if the .kube dir is present
	checkKubeDir()

	// $KUBECONFIG (or --local-path) may point at a file whose parent directory
	// does not exist yet; create it before writing.
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if mkdirErr := os.MkdirAll(dir, 0700); mkdirErr != nil {
			return mkdirErr
		}
	}

	var _, err = os.Stat(path)

	// create file if not exists
	if os.IsNotExist(err) {
		var file, err = os.Create(path)
		if err != nil {
			Error("%s", err.Error())
		}
		defer file.Close()
	}

	writeErr := os.WriteFile(path, data, 0600)
	if writeErr != nil {
		return writeErr
	}
	return nil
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
	var cmd *exec.Cmd

	if CheckOS() == "windows" {
		cmd = exec.Command("powershell", "kubectl", "config", "use-context", context)
	} else {
		cmd = exec.Command("kubectl", "config", "use-context", context)
	}

	_, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("could not change to the context: (%s) %s", context, err)
	}
	return true, nil
}

func checkKubeDir() {
	home, err := os.UserHomeDir()
	if err != nil {
		Error("%s", err)
		os.Exit(1)
	}

	if _, err := os.Stat(fmt.Sprintf("%s/.kube/", home)); os.IsNotExist(err) {
		_ = os.Mkdir(fmt.Sprintf("%s/.kube/", home), 0755)
	}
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
