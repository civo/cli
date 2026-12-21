package domain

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

var recordName, recordType, recordValue string
var recordTTL, recordPriority int

var domainRecordCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"new", "add"},
	Short:   "Create a new domain record",
	Args:    cobra.MinimumNArgs(1),
	Example: "civo domain record create DOMAIN/DOMAIN_ID [flags]",
	Run: func(cmd *cobra.Command, args []string) {
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}

		domain, err := client.FindDNSDomain(args[0])
		if err != nil {
			utility.Error("Unable to find the domain for your search %s", err)
			os.Exit(1)
		}

		newRecordConfig := &civogo.DNSRecordConfig{
			Name:     recordName,
			Value:    recordValue,
			TTL:      recordTTL,
			Priority: recordPriority,
		}

		newRecordConfig.Type, err = parseRecordType(recordType)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		record, err := client.CreateDNSRecord(domain.ID, newRecordConfig)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := dnsRecordOutputWriter(record)

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("Created %s record %s for %s with a TTL of %s seconds and with a priority of %s with ID %s\n", utility.Green(strings.ToUpper(string(record.Type))), utility.Green(record.Name), utility.Green(domain.Name), utility.Green(strconv.Itoa(record.TTL)), utility.Green(strconv.Itoa(record.Priority)), utility.Green(record.ID))
		}
	},
}
