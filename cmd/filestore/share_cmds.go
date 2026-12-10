package filestore

import (
	"errors"
	"fmt"
	"os"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

const shareFields = `
	* id
	* label
	* path
	* protocols
	* size
	* used
	* status`

const shareDetailFields = shareFields + `
	* nfsv3_alias
	* mount_path
	* filestore_id
	* region
	* account_id
	* created_at
	* capacity_last_reported_at`

var shareListCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list", "all"},
	Example: "civo filestore share ls FILESTORE_LABEL",
	Short:   "List the shares in a filestore",
	Long:    "List the shares in a filestore, given its label or ID.\nIf you wish to use a custom format, the available fields are:\n" + shareFields,
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		if err := listShares(client, args[0], os.Stderr); err != nil {
			fail(err)
		}
	},
}

var shareShowCmd = &cobra.Command{
	Use:     "show",
	Aliases: []string{"get", "info"},
	Example: "civo filestore share show FILESTORE_LABEL SHARE_LABEL_OR_ID",
	Short:   "Show a share",
	Long:    "Show a share, given its label or ID.\nIf you wish to use a custom format, the available fields are:\n" + shareDetailFields,
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		share, err := findShare(client, fs.ID, args[1])
		if err != nil {
			fail(err)
		}
		// The list item may lag the share; show the share itself.
		cur, err := client.GetFilestoreShare(fs.ID, share.ID)
		if err != nil {
			fail(err)
		}
		printOne(shareOutput([]civogo.FilestoreShare{*cur}, true))
	},
}

var shareCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"new", "add"},
	Example: "civo filestore share create FILESTORE_LABEL --path /data --size-gb 100 --protocols nfsv4 --label data",
	Short:   "Create a share in a filestore",
	Long: `Create an NFS share in a filestore, given its label or ID.

The path is where clients mount the share: "/data", "/users/bob", or "/" for the filestore root.
It cannot be changed afterwards. The size is in GiB, from 1 to 102400.
A share can be served over nfsv3, nfsv4 or both. An NFSv3 alias gives NFSv3 clients a different path.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		size, err := parseSizeGB(shareSizeGB)
		if err != nil {
			fail(err)
		}
		protocols, err := parseProtocols(shareProtocols)
		if err != nil {
			fail(err)
		}
		if shareNFSv3Alias != "" && !hasProtocol(protocols, civogo.FilestoreProtocolNFSv3) {
			fail(errors.New("--nfsv3-alias needs the nfsv3 protocol in --protocols"))
		}
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		share, err := client.NewFilestoreShare(fs.ID, &civogo.CreateFilestoreShareRequest{
			Label: shareLabel, Path: sharePath, NFSv3Alias: shareNFSv3Alias, Protocols: protocols, SizeGB: size,
		})
		if err != nil {
			fail(err)
		}
		if waitCreate {
			stop := startSpinner(fmt.Sprintf("Creating share %s ", share.Path))
			err = waitUntil(waitSettings{interval: defaultWait.interval, timeout: waitTimeout, sleep: defaultWait.sleep, now: defaultWait.now},
				"the share "+share.Path, civogo.FilestoreShareStatusReady, civogo.FilestoreShareStatusFailed,
				func() (string, error) {
					cur, err := client.GetFilestoreShare(fs.ID, share.ID)
					if err != nil {
						return "", err
					}
					share = cur
					return cur.Status, nil
				})
			stop()
			if err != nil {
				fail(err)
			}
		}
		printShareResult("created", fs, share)
	},
}

var shareRemoveCmd = &cobra.Command{
	Use:     "remove",
	Aliases: []string{"rm", "delete", "destroy"},
	Example: "civo filestore share rm FILESTORE_LABEL SHARE_LABEL_OR_ID",
	Short:   "Remove a share",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		share, err := findShare(client, fs.ID, args[1])
		if err != nil {
			fail(err)
		}
		if !utility.UserConfirmedDeletion("share", common.DefaultYes, shareName(share)) {
			fmt.Println("Operation aborted.")
			return
		}
		if _, err := client.DeleteFilestoreShare(fs.ID, share.ID); err != nil {
			fail(err)
		}
		printDeleted("share", share.ID, shareName(share))
	},
}

// shareName names a share for messages: its label, else its path.
func shareName(s *civogo.FilestoreShare) string {
	if s.Label != "" {
		return s.Label
	}
	return s.Path
}

// printShareResult reports a share create.
func printShareResult(verb string, fs *civogo.Filestore, share *civogo.FilestoreShare) {
	if common.OutputFormat == common.OutputFormatHuman {
		fmt.Printf("The share %s (%s) in filestore %s was %s: %s, %s, %s\n", utility.Green(shareName(share)), share.ID, utility.Green(fs.Label), verb,
			formatGB(share.SizeGB), formatProtocols(share.Protocols), share.Status)
		return
	}
	printOne(shareOutput([]civogo.FilestoreShare{*share}, true))
}
