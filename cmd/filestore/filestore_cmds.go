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
			printOne(filestoreOutput([]civogo.Filestore{*fs}, true))
		}
	},
}

var filestoreRemoveCmd = &cobra.Command{
	Use:     "remove",
	Aliases: []string{"rm", "delete", "destroy"},
	Example: "civo filestore rm FILESTORE_LABEL",
	Short:   "Remove a filestore",
	Long: `Remove a filestore, given its label or ID.
Removing a filestore also disconnects its networks, so clients on those networks can no longer mount it.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		if warning := removalWarning(client, fs.ID); warning != "" {
			utility.Warning("%s", warning)
		}
		if !utility.UserConfirmedDeletion("filestore", common.DefaultYes, fs.Label) {
			fmt.Println("Operation aborted.")
			return
		}
		if _, err := client.DeleteFilestore(fs.ID); err != nil {
			fail(err)
		}
		printDeleted("filestore", "filestore", fs.ID, fs.Label)
	},
}

// removalWarning is advisory: a failed listing is reported but never blocks the removal.
func removalWarning(client *civogo.Client, filestoreID string) string {
	if common.DefaultYes {
		return ""
	}
	conns, err := allConnections(client, filestoreID)
	if err != nil {
		return fmt.Sprintf("Could not list the filestore's network connections (%v); removing it may disconnect networks.", err)
	}
	if len(conns) == 0 {
		return ""
	}
	return fmt.Sprintf("This also disconnects %d network connection(s); clients on those networks can no longer mount it.", len(conns))
}

// printDeleted reports a delete in the format chosen with --output. field is
// the JSON key and column for value, which is the label or, for an unlabelled
// share, its path.
func printDeleted(kind, field, id, value string) {
	ow := utility.NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", id, "ID")
	ow.AppendDataWithLabel(field, value, field)
	if common.OutputFormat != common.OutputFormatHuman {
		printOne(ow)
		return
	}
	fmt.Printf("The %s %s (%s) has been deleted\n", kind, utility.Green(value), id)
}
