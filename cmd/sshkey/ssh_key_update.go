package sshkey

import (
	"errors"
	"os"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var sshKeyUpdateCmd = &cobra.Command{
	Use:     "update",
	Aliases: []string{"modify", "rename"},
	Example: `civo ssh rename my-mac-keys my-dell-keys
civo ip rename "1234-68gyd-8knw9" new-keys`,
	Short: "Updates a SSH key record",
	Args:  cobra.MinimumNArgs(2),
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

		sshKey, err := client.FindSSHKey(args[0])
		if err != nil {
			if errors.Is(err, civogo.ZeroMatchesError) {
				utility.Error("sorry there is no %s SSH key in your account", utility.Red(args[0]))
				os.Exit(1)
			} else if errors.Is(err, civogo.MultipleMatchesError) {
				utility.Error("sorry we found more than one SSH keys with that value in your account")
				os.Exit(1)
			} else {
				utility.Error("%s", err)
				os.Exit(1)
			}
		}

		newName := args[1]
		renamedKey, err := client.UpdateSSHKey(newName, sshKey.ID)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := utility.NewOutputWriterWithMap(map[string]string{"id": renamedKey.ID, "name": renamedKey.Name})

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.SkipCustomFieldsExit().WriteCustomOutput(common.OutputFields)
		default:
			ow.WriteTable()
		}
	},
}
