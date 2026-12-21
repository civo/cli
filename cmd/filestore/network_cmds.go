package filestore

import (
	"fmt"
	"net"
	"os"
	"strings"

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
	Long: `Connect a filestore to a network so it can be mounted there.
The command exits 0 once the connection is created; its status is shown by 'civo filestore network ls FILESTORE'.
The exit code does not show that the connection is ready.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := requireRef("network", connectNetwork); err != nil {
			fail(err)
		}
		if err := requireRef("mount IP", connectMountIP); err != nil {
			fail(err)
		}
		mountIP := strings.TrimSpace(connectMountIP)
		if net.ParseIP(mountIP) == nil {
			fail(fmt.Errorf("invalid mount IP %q, use an IP address from the network's range", connectMountIP))
		}
		client := newClient()
		fs, err := resolveFilestore(client, args[0])
		if err != nil {
			fail(err)
		}
		network, err := resolveNetwork(client, connectNetwork)
		if err != nil {
			fail(err)
		}
		conn, err := client.ConnectFilestoreNetwork(fs.ID, &civogo.ConnectFilestoreNetworkRequest{NetworkID: network.ID, MountIP: mountIP})
		if err != nil {
			fail(err)
		}
		if common.OutputFormat == common.OutputFormatHuman {
			fmt.Printf("The connection from filestore %s to network %s (mount IP %s) was created: %s\n", utility.Green(fs.Label), utility.Green(network.Label), utility.Green(conn.MountIP), conn.Status)
			return
		}
		printOne(connectionOutput([]civogo.FilestoreNetworkConnection{*conn}))
	},
}

var networkDisconnectCmd = &cobra.Command{
	Use:     "disconnect",
	Aliases: []string{"remove", "rm", "detach"},
	Example: "civo filestore network disconnect FILESTORE_LABEL CONNECTION_ID_OR_NETWORK_ID_OR_NETWORK_NAME",
	Short:   "Disconnect a filestore from a network",
	Long:    "Disconnect a filestore from a network, given the connection ID, the network ID, or the exact network name or label (a part of a name does not match). The connection and network IDs are shown by 'civo filestore network ls'.",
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
		printDisconnected(conn)
	},
}

func printDisconnected(conn *civogo.FilestoreNetworkConnection) {
	if common.OutputFormat == common.OutputFormatHuman {
		fmt.Printf("The connection %s to network %s has been deleted\n", conn.ID, conn.NetworkID)
		return
	}
	ow := utility.NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", conn.ID, "ID")
	ow.AppendDataWithLabel("network_id", conn.NetworkID, "Network ID")
	printOne(ow)
}
