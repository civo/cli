package kubernetes

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

const marketplaceBaseURL = "https://raw.githubusercontent.com/civo/kubernetes-marketplace/master"

var kubernetesAppRemoveCmd = &cobra.Command{
	Use:     "remove",
	Example: "civo kubernetes application remove NAME --cluster CLUSTER_NAME",
	Aliases: []string{"rm", "uninstall"},
	Args:    cobra.MinimumNArgs(1),
	Short:   "Remove the marketplace application from a Kubernetes cluster",
	Run: func(cmd *cobra.Command, args []string) {
		utility.EnsureCurrentRegion()

		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}
		if common.RegionSet != "" {
			client.Region = common.RegionSet
		}
		kube, err := client.FindKubernetesCluster(kubernetesClusterApp)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}
		if !kube.Ready {
			utility.Error("The cluster isn't ready yet, so the KUBECONFIG isn't available.")
			os.Exit(1)
		}

		allApps := strings.Split(args[0], ",")
		tmpFile, err := os.CreateTemp(os.TempDir(), "kubeconfig-")
		if err != nil {
			utility.Error("Cannot create temporary file: %v", err)
			os.Exit(1)
		}
		if _, err = tmpFile.Write([]byte(kube.KubeConfig)); err != nil {
			utility.Error("Failed to write to temporary file: %v", err)
			os.Remove(tmpFile.Name())
			os.Exit(1)
		}
		defer os.Remove(tmpFile.Name())
		for _, split := range allApps {
			appName := split

			// TODO: Ideally this would come from the Civo API, but the Civo API doesn't currently return uninstall.sh
			// https://www.civo.com/api/kubernetes#listing-applications
			raw, err := getMarketplaceAppUninstallScript(marketplaceBaseURL, appName)
			if err != nil {
				utility.Error("Failed to get uninstall script: %v", err)
				os.Exit(1)
			}

			cmdConfig := exec.Command("/bin/bash", "-s")
			var b bytes.Buffer

			cmdConfig.Stdin = bytes.NewReader(raw)
			cmdConfig.Stdout = &b
			cmdConfig.Stderr = &b
			cmdConfig.Env = os.Environ()
			cmdConfig.Env = append(cmdConfig.Env, "KUBECONFIG="+tmpFile.Name())

			if err := cmdConfig.Run(); err != nil {
				if exitError, ok := err.(*exec.ExitError); ok {
					utility.Error("Failed to uninstall application %s (exited with code %d)\n", appName, exitError.ExitCode())
					fmt.Println("--------------- Uninstall script ---------------")
					fmt.Println(string(raw))
					fmt.Println("--------------- Uninstall output ---------------")
					if strings.Contains(b.String(), "command not found") {
						fmt.Printf("Uninstall script for application %s not found \n", appName)
					} else {
						fmt.Println(b.String())
					}
					os.Exit(1)
				} else {
					utility.Error("Failed to uninstall application %s because of %s\n", appName, err.Error())
					os.Exit(1)
				}
			}
		}

		result := utility.RemoveApplicationFromInstalledList(kube.InstalledApplications, args[0])
		configKubernetes := &civogo.KubernetesClusterConfig{
			Applications: result,
		}

		_, err = client.UpdateKubernetesCluster(kube.ID, configKubernetes)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

	},
}

func getMarketplaceAppUninstallScript(baseURL, appName string) ([]byte, error) {
	scriptURL := fmt.Sprintf("%s/%s/uninstall.sh", baseURL, url.PathEscape(appName))
	resp, err := http.Get(scriptURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch uninstall script for %s: %w", appName, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("uninstall script for application %s not found (HTTP %d)", appName, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
