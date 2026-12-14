package filestore

import (
	"errors"
	"time"

	"github.com/spf13/cobra"
)

var (
	waitCreate  bool
	waitTimeout time.Duration

	connectNetwork, connectMountIP                      string
	shareLabel, sharePath, shareNFSv3Alias, shareSizeGB string
	shareProtocols                                      []string
)

// FilestoreCmd is the filestore command
var FilestoreCmd = &cobra.Command{
	Use:     "filestore",
	Aliases: []string{"filestores"},
	Short:   "Details of Civo filestores and their NFS shares",
	Long: `Filestore is only offered in a subset of Civo regions, and access is enabled per account.
Contact Civo sales or support to request access.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cmd.Help(); err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

var filestoreNetworkCmd = &cobra.Command{
	Use:     "network",
	Aliases: []string{"networks"},
	Short:   "Networks a filestore is connected to",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cmd.Help(); err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

var filestoreShareCmd = &cobra.Command{
	Use:     "share",
	Aliases: []string{"shares"},
	Short:   "NFS shares in a filestore",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cmd.Help(); err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

func init() {
	FilestoreCmd.AddCommand(filestoreListCmd)
	FilestoreCmd.AddCommand(filestoreShowCmd)
	FilestoreCmd.AddCommand(filestoreCreateCmd)
	FilestoreCmd.AddCommand(filestoreRemoveCmd)
	FilestoreCmd.AddCommand(filestoreNetworkCmd)
	FilestoreCmd.AddCommand(filestoreShareCmd)

	filestoreNetworkCmd.AddCommand(networkListCmd)
	filestoreNetworkCmd.AddCommand(networkConnectCmd)
	filestoreNetworkCmd.AddCommand(networkDisconnectCmd)

	filestoreShareCmd.AddCommand(shareListCmd)
	filestoreShareCmd.AddCommand(shareShowCmd)
	filestoreShareCmd.AddCommand(shareCreateCmd)
	filestoreShareCmd.AddCommand(shareUpdateCmd)
	filestoreShareCmd.AddCommand(shareResizeCmd)
	filestoreShareCmd.AddCommand(shareRemoveCmd)

	filestoreCreateCmd.Flags().BoolVarP(&waitCreate, "wait", "w", false, "wait until the filestore is ready")
	filestoreCreateCmd.Flags().DurationVar(&waitTimeout, "wait-timeout", defaultWait.timeout, "with --wait, give up after this long")

	networkConnectCmd.Flags().StringVarP(&connectNetwork, "network", "t", "", "The network name/ID to expose the filestore on (required)")
	networkConnectCmd.Flags().StringVar(&connectMountIP, "mount-ip", "", "The IP from the network's range that clients mount against (required)")
	networkConnectCmd.Flags().BoolVarP(&waitCreate, "wait", "w", false, "wait until the connection is ready")
	networkConnectCmd.Flags().DurationVar(&waitTimeout, "wait-timeout", defaultWait.timeout, "with --wait, give up after this long")
	_ = networkConnectCmd.MarkFlagRequired("network")
	_ = networkConnectCmd.MarkFlagRequired("mount-ip")

	shareCreateCmd.Flags().StringVarP(&sharePath, "path", "p", "", "The export path, such as /data, or / for the filestore root (required)")
	shareCreateCmd.Flags().StringVarP(&shareSizeGB, "size-gb", "s", "", "The share size in GiB, 1 to 102400 (required)")
	shareCreateCmd.Flags().StringSliceVar(&shareProtocols, "protocols", nil, "The NFS protocols to serve the share over: nfsv3, nfsv4 or both (required)")
	shareCreateCmd.Flags().StringVarP(&shareLabel, "label", "l", "", "A label for the share")
	shareCreateCmd.Flags().StringVar(&shareNFSv3Alias, "nfsv3-alias", "", "An export path alias for NFSv3 clients, needs the nfsv3 protocol")
	shareCreateCmd.Flags().BoolVarP(&waitCreate, "wait", "w", false, "wait until the share is ready")
	shareCreateCmd.Flags().DurationVar(&waitTimeout, "wait-timeout", defaultWait.timeout, "with --wait, give up after this long")
	_ = shareCreateCmd.MarkFlagRequired("path")
	_ = shareCreateCmd.MarkFlagRequired("size-gb")
	_ = shareCreateCmd.MarkFlagRequired("protocols")
	_ = shareCreateCmd.RegisterFlagCompletionFunc("protocols", cobra.FixedCompletions([]string{"nfsv3", "nfsv4"}, cobra.ShellCompDirectiveNoFileComp))

	shareUpdateCmd.Flags().StringSliceVar(&shareProtocols, "protocols", nil, "The NFS protocols to serve the share over: nfsv3, nfsv4 or both (required)")
	shareUpdateCmd.Flags().BoolVarP(&waitCreate, "wait", "w", false, "wait until the share is ready")
	shareUpdateCmd.Flags().DurationVar(&waitTimeout, "wait-timeout", defaultWait.timeout, "with --wait, give up after this long")
	_ = shareUpdateCmd.MarkFlagRequired("protocols")
	_ = shareUpdateCmd.RegisterFlagCompletionFunc("protocols", cobra.FixedCompletions([]string{"nfsv3", "nfsv4"}, cobra.ShellCompDirectiveNoFileComp))

	shareResizeCmd.Flags().StringVarP(&shareSizeGB, "size-gb", "s", "", "The new share size in GiB, 1 to 102400 (required)")
	shareResizeCmd.Flags().BoolVarP(&waitCreate, "wait", "w", false, "wait until the share is ready")
	shareResizeCmd.Flags().DurationVar(&waitTimeout, "wait-timeout", defaultWait.timeout, "with --wait, give up after this long")
	_ = shareResizeCmd.MarkFlagRequired("size-gb")
}
