package domain

import (
	"fmt"
	"os"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var domainVerifyCmd = &cobra.Command{
	Use:     "verify",
	Args:    cobra.MinimumNArgs(1),
	Short:   "Verify ownership of a domain",
	Example: "civo domain verify DOMAIN/DOMAIN_ID",
	Long: `Verify ownership of a pending domain.
Before you run this, publish the TXT record from "civo domain show" at your current DNS provider.`,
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

		domain, err = client.VerifyDNSDomain(domain)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		if !domain.Verified {
			utility.Error("The domain %s is still pending. Publish this TXT record at your current DNS provider and try again:\nName:  %s\nValue: %s", domain.Name, domain.VerificationRecordName, domain.VerificationRecordValue)
			os.Exit(1)
		}

		ow := utility.NewOutputWriterWithMap(map[string]string{
			"id":       domain.ID,
			"name":     domain.Name,
			"verified": utility.BoolToYesNo(domain.Verified),
		})

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("The domain %s (%s) is verified\n", utility.Green(domain.Name), domain.ID)
		}
	},
}
