package kubernetes

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/pkg/pluralize"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var (
	deleteVolumes           bool
	waitForDelete           bool
	keepFirewalls           bool
	keepKubeconfig          bool
	deleteKubeconfigContext bool // deprecated; kubeconfig context is removed by default
)

var kubernetesRemoveCmd = &cobra.Command{
	Use:     "remove",
	Aliases: []string{"rm", "delete", "destroy"},
	Example: "civo kubernetes remove CLUSTER_NAME",
	Short:   "Remove a Kubernetes cluster",
	Args:    cobra.MinimumNArgs(1),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return getAllKubernetesList(), cobra.ShellCompDirectiveNoFileComp
		}
		return getKubernetesList(toComplete), cobra.ShellCompDirectiveNoFileComp
	},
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

		targets := make([]clusterRemovalTarget, 0, len(args))
		if len(args) == 1 {
			kubernetesCluster, err := client.FindKubernetesCluster(args[0])
			if err != nil {
				if errors.Is(err, civogo.ZeroMatchesError) {
					utility.Error("sorry there is no %s Kubernetes cluster in your account", utility.Red(args[0]))
					os.Exit(1)
				}
				if errors.Is(err, civogo.MultipleMatchesError) {
					utility.Error("sorry we found more than one Kubernetes cluster with that name in your account")
					os.Exit(1)
				}
				utility.Error("%s", err)
				os.Exit(1)
			}
			targets = append(targets, buildRemovalTarget(client, kubernetesCluster))
		} else {
			for _, v := range args {
				kubernetesCluster, err := client.FindKubernetesCluster(v)
				if err != nil {
					utility.Warning("skipping %q: %s", v, err)
					continue
				}
				targets = append(targets, buildRemovalTarget(client, kubernetesCluster))
			}
		}

		if len(targets) == 0 {
			utility.Error("no matching Kubernetes clusters found")
			os.Exit(1)
		}

		if deleteVolumes {
			for _, t := range targets {
				if t.VolumesError != "" {
					utility.Error("could not list volumes for cluster %s before delete: %s. Refusing to proceed with --delete-volumes", t.Name, t.VolumesError)
					os.Exit(1)
				}
			}
		} else {
			for _, t := range targets {
				if t.VolumesError != "" {
					warnVolumesListFailed(t.Name, t.VolumesError)
				}
			}
		}

		printDeletionPlan(targets)

		kubernetesNameList := make([]string, 0, len(targets))
		for _, t := range targets {
			kubernetesNameList = append(kubernetesNameList, t.Name)
		}

		if !utility.UserConfirmedDeletion(fmt.Sprintf("Kubernetes %s", pluralize.Pluralize(len(targets), "cluster")), common.DefaultYes, strings.Join(kubernetesNameList, ", ")) {
			fmt.Println("Operation aborted.")
			return
		}

		// --delete-kubeconfig-context is deprecated and now a no-op: removal is
		// the default. --keep-kubeconfig is the only opt-out.
		removeKubeconfig := shouldRemoveKubeconfigContext(keepKubeconfig)
		doWait := shouldWaitForClusterGone(waitForDelete, deleteVolumes)

		// Request every delete first so multi-cluster --wait is bounded by the
		// slowest cluster, not the sum of per-cluster waits.
		for _, t := range targets {
			_, err = client.DeleteKubernetesCluster(t.ID)
			if err != nil {
				utility.Error("error deleting the kubernetes cluster: %s", err)
				os.Exit(1)
			}

			// Strip local kubeconfig after the API accepted the delete so a
			// failed delete leaves kubectl access intact. This does not need
			// the cluster to finish disappearing.
			if removeKubeconfig {
				removeClusterKubeconfigEntries(t.Name, t.APIEndPoint, t.MasterIP)
			}
		}

		for _, t := range targets {
			willDeleteFirewall := firewallWillAutoDelete(keepFirewalls, t.FirewallInspected, t.FirewallExclusive, t.FirewallClusterOwned)
			needsRemoteCleanup := (deleteVolumes && len(t.Volumes) > 0) || willDeleteFirewall

			if doWait {
				// --wait always waits, even when there is nothing to clean up.
				if err := waitForClusterGone(client, t.ID, t.Name); err != nil {
					utility.Warning("%s; skipping volume/firewall cleanup for this cluster. Delete leftovers manually once the cluster is gone", err)
					if len(t.Volumes) > 0 {
						fmt.Fprint(os.Stderr, leftBehindVolumesInfo(t.Name, t.Volumes, !deleteVolumes))
					}
					if willDeleteFirewall {
						fmt.Fprint(os.Stderr, leftBehindFirewallsInfo(t.Name, []string{firewallLabel(t.FirewallID, t.FirewallName)}))
					}
					continue
				}

				if !needsRemoteCleanup {
					if len(t.Volumes) > 0 {
						fmt.Fprint(os.Stderr, leftBehindVolumesInfo(t.Name, t.Volumes, true))
					}
					continue
				}

				if deleteVolumes {
					var failed []pendingVolume
					for _, vol := range t.Volumes {
						if err := deleteClusterVolume(client, vol); err != nil {
							utility.Warning("could not delete volume %s (%s): %s", vol.Name, vol.ID, err)
							failed = append(failed, vol)
							continue
						}
						if humanReadableOutput() {
							fmt.Fprintf(os.Stderr, "Deleted volume %s (%s)\n", utility.Green(vol.Name), vol.ID)
						}
					}
					if len(failed) > 0 {
						fmt.Fprint(os.Stderr, leftBehindVolumesInfo(t.Name, failed, false))
					}
				} else if len(t.Volumes) > 0 {
					fmt.Fprint(os.Stderr, leftBehindVolumesInfo(t.Name, t.Volumes, true))
				}

				cleanupFirewall(client, t)
				continue
			}

			// Default path: do not block waiting for the cluster. Report what
			// was left behind so the user can clean up (issue #406).
			if len(t.Volumes) > 0 {
				fmt.Fprint(os.Stderr, leftBehindVolumesInfo(t.Name, t.Volumes, !deleteVolumes))
			}
			if willDeleteFirewall {
				fmt.Fprint(os.Stderr, leftBehindFirewallsInfo(t.Name, []string{firewallLabel(t.FirewallID, t.FirewallName)}))
			}
		}

		ow := utility.NewOutputWriter()

		for _, t := range targets {
			ow.StartLine()
			ow.AppendDataWithLabel("id", t.ID, "ID")
			ow.AppendDataWithLabel("name", t.Name, "Name")
		}

		switch common.OutputFormat {
		case "json":
			if len(targets) == 1 {
				ow.WriteSingleObjectJSON(common.PrettySet)
			} else {
				ow.WriteMultipleObjectsJSON(common.PrettySet)
			}
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("The Kubernetes %s (%s) %s been deleted\n",
				pluralize.Pluralize(len(targets), "cluster"),
				utility.Green(strings.Join(kubernetesNameList, ", ")),
				pluralize.Has(len(targets)),
			)
		}
	},
}

func buildRemovalTarget(client *civogo.Client, cluster *civogo.KubernetesCluster) clusterRemovalTarget {
	target := clusterRemovalTarget{
		ID:          cluster.ID,
		Name:        cluster.Name,
		APIEndPoint: cluster.APIEndPoint,
		MasterIP:    cluster.MasterIP,
		FirewallID:  cluster.FirewallID,
	}

	if cluster.FirewallID != "" {
		fw, err := client.FindFirewall(cluster.FirewallID)
		if err != nil {
			utility.Warning("could not inspect firewall %s for cluster %s: %s; it will not be auto-deleted", cluster.FirewallID, cluster.Name, err)
		} else {
			target.FirewallInspected = true
			target.FirewallName = fw.Name
			target.FirewallExclusive = firewallSafeToDelete(fw.ClusterCount, fw.InstanceCount, fw.LoadBalancerCount)
			target.FirewallClusterOwned = firewallLooksClusterCreated(fw.Name, cluster.Name)
		}
	}

	vols, err := client.ListVolumesForCluster(cluster.ID)
	if err != nil {
		target.VolumesError = err.Error()
		return target
	}
	for _, v := range vols {
		target.Volumes = append(target.Volumes, pendingVolume{ID: v.ID, Name: v.Name})
	}
	return target
}

// printDeletionPlan tells the user what dependents will be removed or left
// behind before the confirmation prompt.
func printDeletionPlan(targets []clusterRemovalTarget) {
	clusterRef := "this cluster"
	if len(targets) > 1 {
		clusterRef = fmt.Sprintf("these %s", pluralize.Pluralize(len(targets), "cluster"))
	}

	var deletingVolumes []pendingVolume
	var keptVolumes []pendingVolume
	var deletingFirewalls []string
	doWait := shouldWaitForClusterGone(waitForDelete, deleteVolumes)
	for _, t := range targets {
		if deleteVolumes {
			deletingVolumes = append(deletingVolumes, t.Volumes...)
		} else {
			keptVolumes = append(keptVolumes, t.Volumes...)
		}
		if firewallWillAutoDelete(keepFirewalls, t.FirewallInspected, t.FirewallExclusive, t.FirewallClusterOwned) {
			deletingFirewalls = append(deletingFirewalls, firewallLabel(t.FirewallID, t.FirewallName))
		}
	}

	// Match master: warn about attached volumes before confirm when keeping them.
	if len(keptVolumes) > 0 {
		utility.YellowConfirm("There are volume(s) attached to %s. Consider deleting or detaching these before deleting the cluster:\n%s\n",
			clusterRef, utility.Green(strings.Join(volumeNames(keptVolumes), "\n")))
	}

	if len(deletingVolumes) > 0 {
		utility.YellowConfirm("The following volume(s) attached to %s will be permanently deleted with --delete-volumes:\n%s\n",
			clusterRef, utility.Green(strings.Join(volumeNames(deletingVolumes), "\n")))
	}

	if len(deletingFirewalls) > 0 {
		if doWait {
			utility.YellowConfirm("The following firewall(s) created for %s will also be deleted:\n%s\n",
				clusterRef, utility.Green(strings.Join(deletingFirewalls, "\n")))
		} else {
			utility.YellowConfirm("The following firewall(s) created for %s will be left behind (pass --wait or --delete-volumes to remove them after the cluster is gone):\n%s\n",
				clusterRef, utility.Green(strings.Join(deletingFirewalls, "\n")))
		}
	}
}

func cleanupFirewall(client *civogo.Client, t clusterRemovalTarget) {
	if !shouldDeleteFirewall(keepFirewalls) || t.FirewallID == "" {
		return
	}

	if !t.FirewallInspected {
		// Already warned at inventory time; do not claim it is "shared".
		return
	}

	if !t.FirewallExclusive {
		utility.Info("keeping firewall %s for cluster %s because it is shared with other resources; delete it later with 'civo firewall remove %s' if desired",
			firewallLabel(t.FirewallID, t.FirewallName), t.Name, t.FirewallID)
		return
	}

	if !t.FirewallClusterOwned {
		utility.Info("keeping firewall %s for cluster %s because it does not look like a firewall created for this cluster (name does not match); delete it later with 'civo firewall remove %s' if desired",
			firewallLabel(t.FirewallID, t.FirewallName), t.Name, t.FirewallID)
		return
	}

	if _, err := client.DeleteFirewall(t.FirewallID); err != nil {
		utility.Warning("could not delete firewall %s for cluster %s: %s. Delete it manually with 'civo firewall remove %s' once the cluster is gone, or pass --keep-firewalls to skip this step",
			firewallLabel(t.FirewallID, t.FirewallName), t.Name, err, t.FirewallID)
		return
	}
	if humanReadableOutput() {
		fmt.Fprintf(os.Stderr, "Deleted firewall %s\n", utility.Green(firewallLabel(t.FirewallID, t.FirewallName)))
	}
}
