package cmd

import (
	"strconv"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var quotaCmd = &cobra.Command{
	Use:     "quota",
	Aliases: []string{"quotas"},
	Example: `civo quota show -o custom -f "instance_count_usage/instance_count_limit"`,
	Short:   "Show quota",
	Long: `Show your current quota and usage.
If you wish to use a custom format, the available fields are:

	* instance_count_limit
	* instance_count_usage
	* cpu_core_limit
	* cpu_core_usage
	* ram_mb_limit
	* ram_mb_usage
	* disk_gb_limit
	* disk_gb_usage
	* disk_volume_count_limit
	* disk_volume_count_usage
	* disk_snapshot_count_limit
	* disk_snapshot_count_usage
	* public_ip_address_limit
	* public_ip_address_usage
	* subnet_count_limit
	* subnet_count_usage
	* network_count_limit
	* network_count_usage
	* security_group_limit
	* security_group_usage
	* security_group_rule_limit
	* security_group_rule_usage
	* loadbalancer_count_limit
	* loadbalancer_count_usage
	* objectstore_gb_limit
	* objectstore_gb_usage
	* database_count_limit
	* database_count_usage
	* database_cpu_core_limit
	* database_cpu_core_usage
	* database_ram_mb_limit
	* database_ram_mb_usage
	* database_disk_gb_limit
	* database_disk_gb_usage
	* database_snapshot_count_limit
	* database_snapshot_count_usage`,
	Run: func(cmd *cobra.Command, args []string) {
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			return
		}

		quota, err := client.GetQuota()
		if err != nil {
			utility.Error("%s", err)
			return
		}

		ow := utility.NewOutputWriter()
		ow.StartLine()

		if common.OutputFormat == "json" || common.OutputFormat == "custom" {
			ow.AppendDataWithLabel("instance_count_limit", strconv.Itoa(quota.InstanceCountLimit), "InstanceCountLimit")
			ow.AppendDataWithLabel("instance_count_usage", strconv.Itoa(quota.InstanceCountUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("cpu_core_limit", strconv.Itoa(quota.CPUCoreLimit), "InstanceCountUsage")
			ow.AppendDataWithLabel("cpu_core_usage", strconv.Itoa(quota.CPUCoreUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("ram_mb_limit", strconv.Itoa(quota.RAMMegabytesLimit), "InstanceCountUsage")
			ow.AppendDataWithLabel("ram_mb_usage", strconv.Itoa(quota.RAMMegabytesUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_gb_limit", strconv.Itoa(quota.DiskGigabytesLimit), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_gb_usage", strconv.Itoa(quota.DiskGigabytesUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_volume_count_limit", strconv.Itoa(quota.DiskVolumeCountLimit), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_volume_count_usage", strconv.Itoa(quota.DiskVolumeCountUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_snapshot_count_limit", strconv.Itoa(quota.DiskSnapshotCountLimit), "InstanceCountUsage")
			ow.AppendDataWithLabel("disk_snapshot_count_usage", strconv.Itoa(quota.DiskSnapshotCountUsage), "InstanceCountUsage")
			ow.AppendDataWithLabel("public_ip_address_limit", strconv.Itoa(quota.PublicIPAddressLimit), "PublicIPAddressLimit")
			ow.AppendDataWithLabel("public_ip_address_usage", strconv.Itoa(quota.PublicIPAddressUsage), "PublicIPAddressUsage")
			ow.AppendDataWithLabel("subnet_count_limit", strconv.Itoa(quota.SubnetCountLimit), "SubnetCountLimit")
			ow.AppendDataWithLabel("subnet_count_usage", strconv.Itoa(quota.SubnetCountUsage), "SubnetCountUsage")
			ow.AppendDataWithLabel("network_count_limit", strconv.Itoa(quota.NetworkCountLimit), "NetworkCountLimit")
			ow.AppendDataWithLabel("network_count_usage", strconv.Itoa(quota.NetworkCountUsage), "NetworkCountUsage")
			ow.AppendDataWithLabel("security_group_limit", strconv.Itoa(quota.SecurityGroupLimit), "SecurityGroupLimit")
			ow.AppendDataWithLabel("security_group_usage", strconv.Itoa(quota.SecurityGroupUsage), "SecurityGroupUsage")
			ow.AppendDataWithLabel("security_group_rule_limit", strconv.Itoa(quota.SecurityGroupRuleLimit), "SecurityGroupRuleLimit")
			ow.AppendDataWithLabel("security_group_rule_usage", strconv.Itoa(quota.SecurityGroupRuleUsage), "SecurityGroupRuleUsage")
			ow.AppendDataWithLabel("loadbalancer_count_limit", strconv.Itoa(quota.LoadBalancerCountLimit), "LoadBalancerCountLimit")
			ow.AppendDataWithLabel("loadbalancer_count_usage", strconv.Itoa(quota.LoadBalancerCountUsage), "LoadBalancerCountUsage")
			ow.AppendDataWithLabel("objectstore_gb_limit", strconv.Itoa(quota.ObjectStoreGigabytesLimit), "ObjectStoreGigabytesLimit")
			ow.AppendDataWithLabel("objectstore_gb_usage", strconv.Itoa(quota.ObjectStoreGigabytesUsage), "ObjectStoreGigabytesUsage")
			ow.AppendDataWithLabel("database_count_limit", strconv.Itoa(quota.DatabaseCountLimit), "DatabaseCountLimit")
			ow.AppendDataWithLabel("database_count_usage", strconv.Itoa(quota.DatabaseCountUsage), "DatabaseCountUsage")
			ow.AppendDataWithLabel("database_cpu_core_limit", strconv.Itoa(quota.DatabaseCPUCoreLimit), "DatabaseCPUCoreLimit")
			ow.AppendDataWithLabel("database_cpu_core_usage", strconv.Itoa(quota.DatabaseCPUCoreUsage), "DatabaseCPUCoreUsage")
			ow.AppendDataWithLabel("database_ram_mb_limit", strconv.Itoa(quota.DatabaseRAMMegabytesLimit), "DatabaseRAMMegabytesLimit")
			ow.AppendDataWithLabel("database_ram_mb_usage", strconv.Itoa(quota.DatabaseRAMMegabytesUsage), "DatabaseRAMMegabytesUsage")
			ow.AppendDataWithLabel("database_disk_gb_limit", strconv.Itoa(quota.DatabaseDiskGigabytesLimit), "DatabaseDiskGigabytesLimit")
			ow.AppendDataWithLabel("database_disk_gb_usage", strconv.Itoa(quota.DatabaseDiskGigabytesUsage), "DatabaseDiskGigabytesUsage")
			ow.AppendDataWithLabel("database_snapshot_count_limit", strconv.Itoa(quota.DatabaseSnapshotCountLimit), "DatabaseSnapshotCountLimit")
			ow.AppendDataWithLabel("database_snapshot_count_usage", strconv.Itoa(quota.DatabaseSnapshotCountUsage), "DatabaseSnapshotCountUsage")
		} else {
			ow.AppendData("Instance Count", utility.CheckQuotaPercent(quota.InstanceCountLimit, quota.InstanceCountUsage))
			ow.AppendData("CPUCore", utility.CheckQuotaPercent(quota.CPUCoreLimit, quota.CPUCoreUsage))
			ow.AppendData("RAM Megabytes", utility.CheckQuotaPercent(quota.RAMMegabytesLimit, quota.RAMMegabytesUsage))
			ow.AppendData("Disk Gigabytes", utility.CheckQuotaPercent(quota.DiskGigabytesLimit, quota.DiskGigabytesUsage))
			ow.AppendData("Disk Volume Count", utility.CheckQuotaPercent(quota.DiskVolumeCountLimit, quota.DiskVolumeCountUsage))
			ow.AppendData("Disk Snapshot Count", utility.CheckQuotaPercent(quota.DiskSnapshotCountLimit, quota.DiskSnapshotCountUsage))
			ow.AppendData("Public IP Address", utility.CheckQuotaPercent(quota.PublicIPAddressLimit, quota.PublicIPAddressUsage))
			ow.AppendData("Subnet Count", utility.CheckQuotaPercent(quota.SubnetCountLimit, quota.SubnetCountUsage))
			ow.AppendData("Network Count", utility.CheckQuotaPercent(quota.NetworkCountLimit, quota.NetworkCountUsage))
			ow.AppendData("Security Group", utility.CheckQuotaPercent(quota.SecurityGroupLimit, quota.SecurityGroupUsage))
			ow.AppendData("Security Group Rule", utility.CheckQuotaPercent(quota.SecurityGroupRuleLimit, quota.SecurityGroupRuleUsage))
			ow.AppendData("LoadBalancer Count", utility.CheckQuotaPercent(quota.LoadBalancerCountLimit, quota.LoadBalancerCountUsage))
			ow.AppendData("ObjectStore Gigabytes", utility.CheckQuotaPercent(quota.ObjectStoreGigabytesLimit, quota.ObjectStoreGigabytesUsage))
			ow.AppendData("Database Count", utility.CheckQuotaPercent(quota.DatabaseCountLimit, quota.DatabaseCountUsage))
			ow.AppendData("Database CPUCore", utility.CheckQuotaPercent(quota.DatabaseCPUCoreLimit, quota.DatabaseCPUCoreUsage))
			ow.AppendData("Database RAM Megabytes", utility.CheckQuotaPercent(quota.DatabaseRAMMegabytesLimit, quota.DatabaseRAMMegabytesUsage))
			ow.AppendData("Database Disk Gigabytes", utility.CheckQuotaPercent(quota.DatabaseDiskGigabytesLimit, quota.DatabaseDiskGigabytesUsage))
			ow.AppendData("Database Snapshot Count", utility.CheckQuotaPercent(quota.DatabaseSnapshotCountLimit, quota.DatabaseSnapshotCountUsage))
		}

		switch common.OutputFormat {
		case "json":
			ow.WriteMultipleObjectsJSON(common.PrettySet)
		case "custom":
			ow.RequireValidCustomFields().WriteCustomOutput(common.OutputFields)
		default:
			ow.WriteKeyValues()
		}
	},
}

func init() {
	rootCmd.AddCommand(quotaCmd)
}
