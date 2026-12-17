package kubernetes

import (
	"errors"
	"os"

	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

const (
	// ControlPlaneReady is the condition type for the control plane being ready
	ControlPlaneReady = "ControlPlaneReady"
	// WorkerNodesReady is the condition type for the worker nodes being ready
	WorkerNodesReady = "WorkerNodesReady"
	// ClusterVersionSync is the condition type for the cluster version being in sync
	ClusterVersionSync = "ClusterVersionSync"
)

// KubernetesCmd manages Civo Kubernetes Clusters
var KubernetesCmd = &cobra.Command{
	Use:     "kubernetes",
	Aliases: []string{"k3s", "k8s", "kube", "talos"},
	Short:   "Details of Civo Kubernetes clusters",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cmd.Help()
		if err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

var kubernetesNodePoolCmd = &cobra.Command{
	Use:     "node-pool",
	Aliases: []string{"pool", "node-pool"},
	Short:   "Cluster node pool management",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cmd.Help()
		if err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

var kubernetesApplicationsCmd = &cobra.Command{
	Use:     "applications",
	Aliases: []string{"application", "app", "apps", "app", "application", "addon", "addons", "marketplace", "k8s-apps", "k8s-app", "k3s-apps", "k3s-app"},
	Short:   "Details of Civo Kubernetes applications",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cmd.Help()
		if err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

func init() {

	KubernetesCmd.AddCommand(kubernetesListCmd)
	KubernetesCmd.AddCommand(kubernetesSizeCmd)
	KubernetesCmd.AddCommand(kubernetesListVersionCmd)
	KubernetesCmd.AddCommand(kubernetesShowCmd)
	KubernetesCmd.AddCommand(kubernetesConfigCmd)
	KubernetesCmd.AddCommand(kubernetesCreateCmd)
	KubernetesCmd.AddCommand(kubernetesRenameCmd)
	KubernetesCmd.AddCommand(kubernetesUpgradeCmd)
	KubernetesCmd.AddCommand(kubernetesRemoveCmd)
	KubernetesCmd.AddCommand(kubernetesRecycleCmd)
	KubernetesCmd.AddCommand(kubernetesUpdateKubeconfigCmd)

	kubernetesConfigCmd.Flags().BoolVarP(&saveConfig, "save", "s", false, "save the config")
	kubernetesConfigCmd.Flags().BoolVarP(&switchConfig, "switch", "i", false, "switch context to newly-created cluster")
	_ = kubernetesConfigCmd.Flags().MarkDeprecated("switch", "this flag is deprecated, KUBECONFIG is automatically switched to the newly created cluster config if the --save flag is set")
	_ = kubernetesConfigCmd.Flags().MarkHidden("switch")
	kubernetesConfigCmd.Flags().BoolVarP(&overwriteConfig, "overwrite", "w", false, "overwrite the kubeconfig file")
	kubernetesConfigCmd.Flags().StringVarP(&localPathConfig, "local-path", "p", "", "local path to save the kubeconfig file (defaults to the first path in $KUBECONFIG when set — including a single-file value — otherwise ~/.kube/config). Do not use --config; that flag selects the Civo CLI config file")

	kubernetesCreateCmd.Flags().StringVarP(&targetNodesSize, "size", "s", "g4s.kube.medium", "the size of nodes to create. You can list available kubernetes sizes by `civo size list -s kubernetes`")
	kubernetesCreateCmd.Flags().StringVarP(&networkID, "network", "t", "default", "the name of the network to use in the creation")
	kubernetesCreateCmd.Flags().IntVarP(&numTargetNodes, "nodes", "n", 3, "the number of nodes to create (the master also acts as a node).")
	kubernetesCreateCmd.Flags().StringVarP(&kubernetesVersion, "version", "v", "latest", "the k3s version to use on the cluster. Defaults to the latest. Example - 'civo k3s create --version 1.21.2+k3s1'")
	kubernetesCreateCmd.Flags().StringVarP(&applications, "applications", "a", "", "optional, use names shown by running 'civo kubernetes applications ls'")
	kubernetesCreateCmd.Flags().StringVarP(&removeapplications, "remove-applications", "r", "", "optional, remove default application names shown by running  'civo kubernetes applications ls'")
	kubernetesCreateCmd.Flags().BoolVarP(&waitKubernetes, "wait", "w", false, "a simple flag (e.g. --wait) that will cause the CLI to spin and wait for the cluster to be ACTIVE")
	kubernetesCreateCmd.Flags().BoolVarP(&saveConfigKubernetes, "save", "", false, "save the config")
	kubernetesCreateCmd.Flags().BoolVarP(&mergeConfigKubernetes, "merge", "m", false, "merge the config with existing kubeconfig if it already exists.")
	_ = kubernetesCreateCmd.Flags().MarkDeprecated("merge", "this flag is deprecated, KUBECONFIG is automatically merged with the newly created cluster config if the --save flag is set")
	_ = kubernetesCreateCmd.Flags().MarkHidden("merge")
	kubernetesCreateCmd.Flags().BoolVarP(&switchConfigKubernetes, "switch", "", false, "switch context to newly-created cluster")
	kubernetesCreateCmd.Flags().StringVarP(&existingFirewall, "existing-firewall", "e", "", "optional, ID of existing firewall to use")
	kubernetesCreateCmd.Flags().StringVarP(&rulesFirewall, "firewall-rules", "u", "default", "optional, can be used if the --create-firewall flag is set, semicolon-separated list of ports to open")
	kubernetesCreateCmd.Flags().BoolVarP(&createFirewall, "create-firewall", "c", false, "optional, create a firewall for the cluster with all open ports")
	kubernetesCreateCmd.Flags().StringVarP(&cniPlugin, "cni-plugin", "p", "flannel", "optional, possible options: flannel,cilium.")
	kubernetesCreateCmd.Flags().StringVarP(&clusterType, "cluster-type", "", "k3s", "optional, possible options: k3s,talos.")
	kubernetesCreateCmd.Flags().StringVar(&volumeType, "volume-type", "", "optional, volume-type name as returned by 'civo volumetypes ls'")

	kubernetesRenameCmd.Flags().StringVarP(&kubernetesNewName, "name", "n", "", "the new name for the cluster.")

	kubernetesUpgradeCmd.Flags().StringVarP(&kubernetesNewVersion, "version", "v", "", "change the version of the cluster.")
	_ = kubernetesUpgradeCmd.MarkFlagRequired("version")

	kubernetesRecycleCmd.Flags().StringVarP(&kubernetesNode, "node", "n", "", "the node that needs to be recycled.")
	_ = kubernetesRecycleCmd.MarkFlagRequired("node")

	// Dependent-resource cleanup on delete (#406): matching kubeconfig entries
	// are removed by default; volumes are kept unless --delete-volumes.
	// Cluster-created firewalls (name equals the cluster, or
	// "Kubernetes cluster: <name>") are removed only after a wait
	// (--wait or --delete-volumes); the default path reports leftovers.
	kubernetesRemoveCmd.Flags().BoolVar(&deleteVolumes, "delete-volumes", false, "also delete volumes that belonged to the cluster (implies --wait)")
	kubernetesRemoveCmd.Flags().BoolVar(&waitForDelete, "wait", false, "wait for the cluster(s) to finish deleting; then remove cluster-created firewalls when eligible")
	kubernetesRemoveCmd.Flags().BoolVar(&keepFirewalls, "keep-firewalls", false, "never delete the cluster firewall (including a same-named --existing-firewall)")
	kubernetesRemoveCmd.Flags().BoolVar(&keepKubeconfig, "keep-kubeconfig", false, "do not remove the kubeconfig context/cluster/user for the cluster")
	kubernetesRemoveCmd.Flags().BoolVarP(&deleteKubeconfigContext, "delete-kubeconfig-context", "d", false, "delete the kubeconfig context for the cluster (default behaviour; prefer omitting --keep-kubeconfig)")
	_ = kubernetesRemoveCmd.Flags().MarkDeprecated("delete-kubeconfig-context", "kubeconfig context is removed by default; use --keep-kubeconfig to retain it")

	// Kubernetes Applications
	KubernetesCmd.AddCommand(kubernetesApplicationsCmd)
	kubernetesApplicationsCmd.AddCommand(kubernetesAppListCmd)
	kubernetesApplicationsCmd.AddCommand(kubernetesAppAddCmd)
	kubernetesApplicationsCmd.AddCommand(kubernetesAppShowCmd)
	kubernetesApplicationsCmd.AddCommand(kubernetesAppRemoveCmd)

	kubernetesAppAddCmd.Flags().StringVarP(&kubernetesClusterApp, "cluster", "c", "", "the name of the cluster to install the app.")
	_ = kubernetesAppAddCmd.MarkFlagRequired("cluster")

	kubernetesAppRemoveCmd.Flags().StringVarP(&kubernetesClusterApp, "cluster", "c", "", "the name of the cluster to remove the app.")
	_ = kubernetesAppRemoveCmd.MarkFlagRequired("cluster")

	// Kubernetes NodePool
	KubernetesCmd.AddCommand(kubernetesNodePoolCmd)
	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolCreateCmd)
	kubernetesNodePoolCreateCmd.Flags().StringVarP(&targetNodesPoolSize, "size", "s", "g4s.kube.medium", "the size of nodes to create.")
	kubernetesNodePoolCreateCmd.Flags().IntVarP(&numTargetNodesPool, "nodes", "n", 3, "the number of nodes to create for the pool.")
	kubernetesNodePoolCreateCmd.Flags().StringVarP(&nodePoolName, "name", "", "", "the name of the node pool.")
	kubernetesNodePoolCreateCmd.Flags().BoolVarP(&publicIpNodePool, "public-ip", "p", false, "assign public IP address for each node in the pool. Note: only applicable for private/supported regions")
	_ = kubernetesNodePoolCreateCmd.Flags().MarkHidden("public-ip")

	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolDeleteCmd)
	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolScaleCmd)
	kubernetesNodePoolScaleCmd.Flags().IntVarP(&numTargetNodesPoolScale, "nodes", "n", 3, "the number of nodes to scale for the pool.")
	_ = kubernetesNodePoolScaleCmd.MarkFlagRequired("nodes")

	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolInstanceDeleteCmd)
	kubernetesNodePoolInstanceDeleteCmd.Flags().StringVarP(&nodePoolID, "node-pool-id", "p", "", "the ID of the node pool.")
	_ = kubernetesNodePoolInstanceDeleteCmd.MarkFlagRequired("node-pool-id")
	kubernetesNodePoolInstanceDeleteCmd.Flags().StringVarP(&instanceID, "instance-id", "i", "", "the ID of the instance.")
	_ = kubernetesNodePoolInstanceDeleteCmd.MarkFlagRequired("instance-id")

	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolInstanceListCmd)
	kubernetesNodePoolInstanceListCmd.Flags().StringVarP(&nodePoolID, "node-pool-id", "p", "", "the ID of the node pool.")

	kubernetesNodePoolCmd.AddCommand(kubernetesNodePoolListCmd)

	// Kubernetes Update
	KubernetesCmd.AddCommand(kubernetesUpdateCmd)
	kubernetesUpdateCmd.Flags().StringVarP(&firewall, "firewall", "", "", "the Name or ID of the firewall.")
	_ = kubernetesUpdateCmd.MarkFlagRequired("firewall") // At present, only the firewall can be updated, this can be changed to not required if more options are added in the future.
}

func getKubernetesList(value string) []string {
	client, err := config.CivoAPIClient()
	if err != nil {
		utility.Error("Creating the connection to Civo's API failed with %s", err)
		os.Exit(1)
	}

	cluster, err := client.FindKubernetesCluster(value)
	if err != nil {
		utility.Error("Unable to list domains %s", err)
		os.Exit(1)
	}

	var clusterList []string
	clusterList = append(clusterList, cluster.Name)

	return clusterList

}

func getAllKubernetesList() []string {
	client, err := config.CivoAPIClient()
	if err != nil {
		utility.Error("Creating the connection to Civo's API failed with %s", err)
		os.Exit(1)
	}

	cluster, err := client.ListKubernetesClusters()
	if err != nil {
		utility.Error("Unable to list kubernetes cluster %s", err)
		os.Exit(1)
	}

	var clusterList []string
	for _, v := range cluster.Items {
		clusterList = append(clusterList, v.Name)
	}

	return clusterList

}
