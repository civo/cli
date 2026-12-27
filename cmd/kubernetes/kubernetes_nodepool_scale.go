package kubernetes

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var numTargetNodesPoolScale int

var kubernetesNodePoolScaleCmd = &cobra.Command{
	Use:     "scale",
	Short:   "Scale a node pool in a Kubernetes cluster",
	Example: "civo kubernetes node-pool scale CLUSTER_NAME NODEPOOL_ID [flags]",
	Args:    cobra.MinimumNArgs(2),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return getAllKubernetesList(), cobra.ShellCompDirectiveNoFileComp
		}
		return getKubernetesList(toComplete), cobra.ShellCompDirectiveNoFileComp
	},
	Run: func(cmd *cobra.Command, args []string) {
		nodePoolID := args[1]
		if len(nodePoolID) < 6 {
			utility.Error("Please provide the node pool ID with at least 6 characters for %s", nodePoolID)
			os.Exit(1)
		}

		utility.EnsureCurrentRegion()

		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}
		if common.RegionSet != "" {
			client.Region = common.RegionSet
		}

		kubernetesFindCluster, err := client.FindKubernetesCluster(args[0])
		if err != nil {
			utility.Error("Kubernetes %s", err)
			os.Exit(1)
		}

		nodePoolID, err = resolveNodePoolToScale(kubernetesFindCluster.RequiredPools, nodePoolID)
		if err != nil {
			utility.Error("%s in cluster %s", err, kubernetesFindCluster.Name)
			os.Exit(1)
		}

		_, err = client.UpdateKubernetesClusterPool(kubernetesFindCluster.ID, nodePoolID, &civogo.KubernetesClusterPoolUpdateConfig{
			ID:     nodePoolID,
			Count:  &numTargetNodesPoolScale,
			Region: client.Region,
		})
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := utility.NewOutputWriterWithMap(map[string]string{"id": kubernetesFindCluster.ID, "name": kubernetesFindCluster.Name, "pool_id": nodePoolID})

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("The pool (%s) was scaled to (%s) in the cluster (%s)\n", utility.Green(nodePoolID), utility.Green(strconv.Itoa(numTargetNodesPoolScale)), utility.Green(kubernetesFindCluster.Name))
		}
	},
}

// resolveNodePoolToScale maps a full or partial node pool ID to the full ID of
// a pool in the cluster. It fails when it matches no pool or several.
func resolveNodePoolToScale(pools []civogo.RequiredPools, search string) (string, error) {
	poolIDs := make([]string, 0, len(pools))
	for _, p := range pools {
		poolIDs = append(poolIDs, p.ID)
	}

	matches := utility.MatchNodePools(poolIDs, search, strings.Contains)
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no node pool found matching %s", search)
	case 1:
		return matches[0], nil
	default:
		return "", ambiguousNodePoolError(search, matches)
	}
}
