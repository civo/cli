package domain

import (
	"os"
	"time"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var domainShowCmd = &cobra.Command{
	Use:     "show",
	Aliases: []string{"get", "inspect"},
	Args:    cobra.MinimumNArgs(1),
	Short:   "Show a domain",
	Example: "civo domain show DOMAIN/DOMAIN_ID",
	Long: `Show the specified domain.
If you wish to use a custom format, the available fields are:

	* id
	* name
	* verified
	* verified_at
	* verification_record_name
	* verification_record_value

Example: civo domain show DOMAIN -o custom -f "Name: Verified"`,
	Run: func(cmd *cobra.Command, args []string) {
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}

		domain, err := client.FindDNSDomain(args[0])
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := utility.NewOutputWriter()
		ow.StartLine()

		ow.AppendDataWithLabel("id", domain.ID, "ID")
		ow.AppendDataWithLabel("name", domain.Name, "Name")
		ow.AppendDataWithLabel("verified", utility.BoolToYesNo(domain.Verified), "Verified")
		verifiedAt := ""
		if domain.VerifiedAt != nil {
			verifiedAt = domain.VerifiedAt.Format(time.RFC1123)
		}
		ow.AppendDataWithLabel("verified_at", verifiedAt, "Verified At")
		ow.AppendDataWithLabel("verification_record_name", domain.VerificationRecordName, "Verification Record Name")
		ow.AppendDataWithLabel("verification_record_value", domain.VerificationRecordValue, "Verification Record Value")

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.RequireValidCustomFields().WriteCustomOutput(common.OutputFields)
		default:
			ow.WriteKeyValues()
		}
	},
}
