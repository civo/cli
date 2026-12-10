package filestore

import (
	"fmt"
	"os"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var networkListCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list", "all"},
	Example: "civo filestore network ls FILESTORE_LABEL",
	Short:   "List the networks a filestore is connected to",
	Long: `List the network connections of a filestore, given its label or ID.
If you wish to use a custom format, the available fields are:

	* id
	* filestore_id
	* network_id
	* mount_ip
	* status
	* created_at`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		if err := listNetworks(client, args[0], os.Stderr); err != nil {
			fail(err)
		}
	},
}

var networkConnectCmd = &cobra.Command{
	Use:     "connect",
	Aliases: []string{"add", "attach"},
	Example: "civo filestore network connect FILESTORE_LABEL --network NETWORK_NAME --mount-ip 10.0.0.50",
	Short:   "Connect a filestore to a network so it can be mounted there",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		network, err := client.FindNetwork(connectNetwork)
		if err != nil {
			fail(fmt.Errorf("network %s", err))
		}
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		conn, err := client.ConnectFilestoreNetwork(fs.ID, &civogo.ConnectFilestoreNetworkRequest{NetworkID: network.ID, MountIP: connectMountIP})
		if err != nil {
			fail(err)
		}
		if waitCreate {
			stop := startSpinner(fmt.Sprintf("Connecting %s to %s ", fs.Label, network.Label))
			err = waitUntil(waitSettings{interval: defaultWait.interval, timeout: waitTimeout, sleep: defaultWait.sleep, now: defaultWait.now},
				"the connection to network "+network.Label, civogo.FilestoreConnectionStatusReady, civogo.FilestoreConnectionStatusFailed,
				func() (string, error) {
					cur, err := findConnection(client, fs.ID, conn.ID)
					if err != nil {
						return "", err
					}
					conn = cur
					return cur.Status, nil
				})
			stop()
			if err != nil {
				fail(err)
			}
		}
		if common.OutputFormat == common.OutputFormatHuman {
			fmt.Printf("The filestore %s is connected to network %s, mount IP %s (%s)\n", utility.Green(fs.Label), utility.Green(network.Label), utility.Green(conn.MountIP), conn.Status)
			return
		}
		printOne(connectionOutput([]civogo.FilestoreNetworkConnection{*conn}))
	},
}

var networkDisconnectCmd = &cobra.Command{
	Use:     "disconnect",
	Aliases: []string{"remove", "rm", "detach"},
	Example: "civo filestore network disconnect FILESTORE_LABEL CONNECTION_ID_OR_NETWORK_ID",
	Short:   "Disconnect a filestore from a network",
	Long:    "Disconnect a filestore from a network, given the connection ID or the network ID shown by 'civo filestore network ls'.",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		conn, err := findConnection(client, fs.ID, args[1])
		if err != nil {
			fail(err)
		}
		if !utility.UserConfirmedDeletion("network connection", common.DefaultYes, fmt.Sprintf("%s (network %s)", conn.ID, conn.NetworkID)) {
			fmt.Println("Operation aborted.")
			return
		}
		if _, err := client.DisconnectFilestoreNetwork(fs.ID, conn.ID); err != nil {
			fail(err)
		}
		printDeleted("connection", conn.ID, conn.NetworkID)
	},
}
