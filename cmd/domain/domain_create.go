package domain

import (
	"fmt"
	"os"
	"time"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var domainCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"new", "add"},
	Short:   "Create a new domain",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}

		domain, err := client.CreateDNSDomain(args[0])
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		verifiedAt := ""
		if domain.VerifiedAt != nil {
			verifiedAt = domain.VerifiedAt.Format(time.RFC1123)
		}
		ow := utility.NewOutputWriterWithMap(map[string]string{
			"id":                        domain.ID,
			"name":                      domain.Name,
			"verified":                  utility.BoolToYesNo(domain.Verified),
			"verified_at":               verifiedAt,
			"verification_record_name":  domain.VerificationRecordName,
			"verification_record_value": domain.VerificationRecordValue,
		})

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.SkipCustomFieldsExit().WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("Created a domain called %s with ID %s\n", utility.Green(domain.Name), utility.Green(domain.ID))
			if !domain.Verified {
				fmt.Println("The domain is pending verification. Its records are not served until it is verified.")
				fmt.Println("To verify it, publish this TXT record at your current DNS provider:")
				fmt.Printf("Name:  %s\n", utility.Green(domain.VerificationRecordName))
				fmt.Printf("Value: %s\n", utility.Green(domain.VerificationRecordValue))
				fmt.Printf("Then run: civo domain verify %s\n", domain.Name)
				fmt.Println("After it is verified, point your domain registrar to Civo nameservers:")
			} else {
				fmt.Println("Please point your domain registrar to Civo nameservers:")
			}
			fmt.Printf("%s\n", utility.Green("ns0.civo.com"))
			fmt.Printf("%s\n", utility.Green("ns1.civo.com"))
		}
	},
}
