package filestore

import (
	"fmt"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var filestoreListCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list", "all"},
	Example: "civo filestore ls",
	Short:   "List filestores",
	Long: `List the filestores in the current region.
If you wish to use a custom format, the available fields are:

	* id
	* label
	* region
	* status
	* used
	* created_at

Example: civo filestore ls -o custom -f "id: label (status)"`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		items, err := allFilestores(client)
		if err != nil {
			fail(err)
		}
		filestoreOutput(items, false).FinishAndPrintOutput()
	},
}

var filestoreShowCmd = &cobra.Command{
	Use:     "show",
	Aliases: []string{"get", "info"},
	Example: "civo filestore show FILESTORE_LABEL",
	Short:   "Show a filestore",
	Long: `Show a filestore, given its label or ID.
If you wish to use a custom format, the available fields are:

	* id
	* label
	* region
	* status
	* used
	* created_at
	* account_id`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		printOne(filestoreOutput([]civogo.Filestore{*fs}, true))
	},
}

var filestoreCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"new", "add"},
	Example: "civo filestore create FILESTORE_LABEL --wait",
	Short:   "Create a filestore",
	Long: `Create a filestore in the current region. The label must be unique in the account and region.
It is 1 to 63 characters: letters, digits, '-', '_' and '.', starting and ending with a letter or digit.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := requireRef("filestore label", args[0]); err != nil {
			fail(err)
		}
		client := newClient()
		fs, err := client.NewFilestore(&civogo.CreateFilestoreRequest{Label: args[0]})
		if err != nil {
			fail(err)
		}
		if waitCreate {
			stop := startSpinner(fmt.Sprintf("Creating filestore %s ", fs.Label))
			err = waitUntil(waitSettings{interval: defaultWait.interval, timeout: waitTimeout, sleep: defaultWait.sleep, now: defaultWait.now},
				"the filestore "+fs.Label, civogo.FilestoreStatusReady, civogo.FilestoreStatusFailed,
				func() (string, error) {
					cur, err := client.GetFilestore(fs.ID)
					if err != nil {
						return "", err
					}
					fs = cur
					return cur.Status, nil
				})
			stop()
			if err != nil {
				fail(err)
			}
		}
		switch common.OutputFormat {
		case common.OutputFormatHuman:
			fmt.Printf("The filestore %s with ID %s is %s\n", utility.Green(fs.Label), utility.Green(fs.ID), fs.Status)
		default:
			printResult(filestoreOutput([]civogo.Filestore{*fs}, true))
		}
	},
}

var filestoreRemoveCmd = &cobra.Command{
	Use:     "remove",
	Aliases: []string{"rm", "delete", "destroy"},
	Example: "civo filestore rm FILESTORE_LABEL",
	Short:   "Remove a filestore",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		if !utility.UserConfirmedDeletion("filestore", common.DefaultYes, fs.Label) {
			fmt.Println("Operation aborted.")
			return
		}
		if _, err := client.DeleteFilestore(fs.ID); err != nil {
			fail(err)
		}
		printDeleted("filestore", fs.ID, fs.Label)
	},
}

// printDeleted reports a delete in the format chosen with --output.
func printDeleted(kind, id, label string) {
	ow := utility.NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", id, "ID")
	ow.AppendDataWithLabel(kind, label, kind)
	switch common.OutputFormat {
	case common.OutputFormatJSON:
		ow.WriteSingleObjectJSON(common.PrettySet)
	case common.OutputFormatCustom:
		ow.WriteCustomOutput(common.OutputFields)
	default:
		fmt.Printf("The %s %s (%s) has been deleted\n", kind, utility.Green(label), id)
	}
}
