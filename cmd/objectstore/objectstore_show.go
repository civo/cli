package objectstore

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

var objectStoreShowCmd = &cobra.Command{
	Use:     "show",
	Aliases: []string{"get", "info"},
	Example: `civo objectstore show OBJECTSTORE_NAME`,
	Short:   "Prints information about an Object Store",
	Args:    cobra.MinimumNArgs(1),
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

		objectStore, err := client.FindObjectStore(args[0])
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		// Get the credentials for the object store
		var creds *civogo.ObjectStoreCredential
		if objectStore.OwnerInfo.Name != "" {
			creds, err = client.FindObjectStoreCredential(objectStore.OwnerInfo.Name)
			if err != nil {
				utility.Error("%s", err)
				os.Exit(1)
			}
		}

		// Get the stats for the object store
		stats, err := client.GetObjectStoreStats(objectStore.ID)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := utility.NewOutputWriter()

		ow.StartLine()
		fmt.Println()
		ow.AppendDataWithLabel("id", objectStore.ID, "ID")
		ow.AppendDataWithLabel("name", objectStore.Name, "Name")
		ow.AppendDataWithLabel("size", strconv.Itoa(objectStore.MaxSize), "Size")
		ow.AppendDataWithLabel("objectstore_endpoint", fmt.Sprintf("objectstore.%s.civo.com", strings.ToLower(client.Region)), "Object Store Endpoint")
		ow.AppendDataWithLabel("region", client.Region, "Region")
		ow.AppendDataWithLabel("accesskey", creds.AccessKeyID, "Access Key")
		ow.AppendDataWithLabel("status", objectStore.Status, "Status")
		sizeUsedBytes := int64(stats.SizeKBUtilised) * 1024
		humanSizeUsed := humanSize(sizeUsedBytes)

		ow.AppendDataWithLabel(
			"stats",
			fmt.Sprintf("Size: %d GB, Used: %s, Objects: %d", objectStore.MaxSize, humanSizeUsed, stats.NumObjects),
			"Stats",
		)

		switch common.OutputFormat {
		case "json":
			ow.WriteMultipleObjectsJSON(common.PrettySet)
		case "custom":
			ow.RequireValidCustomFields().WriteCustomOutput(common.OutputFields)
		default:
			ow.WriteKeyValues()
			fmt.Printf("To access the secret key run: civo objectstore credential secret --access-key=%s\n", utility.Green(creds.AccessKeyID))
		}
	},
}

func humanSize(bytes int64) string {
	const (
		_          = iota
		KB float64 = 1 << (10 * iota)
		MB
		GB
		TB
		PB
	)
	value := float64(bytes)

	switch {
	case value >= PB:
		return fmt.Sprintf("%.2f PB", value/PB)
	case value >= TB:
		return fmt.Sprintf("%.2f TB", value/TB)
	case value >= GB:
		return fmt.Sprintf("%.2f GB", value/GB)
	case value >= MB:
		return fmt.Sprintf("%.2f MB", value/MB)
	case value >= KB:
		return fmt.Sprintf("%.2f KB", value/KB)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
