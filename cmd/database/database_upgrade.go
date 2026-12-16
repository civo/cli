package database

import (
	"os"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var upgradeDryRun bool
var upgradePostgresVersion string
var upgradeAt string
var upgradeCancel bool

var dbUpgradeCmd = &cobra.Command{
	Use:   "upgrade",
	Short: "Upgrade a database in place to a newer PostgreSQL major version",
	Long: `Upgrades a PostgreSQL database in place to a newer major version, keeping its
data, endpoint and credentials. A backup is taken first and kept, the database
stops for a few minutes while its data is upgraded, its replicas re-sync
afterwards, and point-in-time restore starts again from the first backup on
the new version. There is no downgrade.

With --at the upgrade starts at that time instead of now. Until then nothing
about the database changes; running the command again replaces the schedule
(without --at it starts the upgrade now), and --cancel drops it.

"civo db show" reports the PostgreSQL majors the database can be upgraded to,
and the upgrade scheduled or running.`,
	Example: `civo db upgrade <DATABASE-NAME/ID> --postgres-version 18 --dry-run
civo db upgrade <DATABASE-NAME/ID> --postgres-version 18
civo db upgrade <DATABASE-NAME/ID> --postgres-version 18 --at 2026-12-06T02:00:00Z
civo db upgrade <DATABASE-NAME/ID> --cancel`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if !upgradeCancel && upgradePostgresVersion == "" {
			utility.Error("Give the PostgreSQL major version to upgrade to with --postgres-version, or --cancel to cancel a scheduled upgrade")
			os.Exit(1)
		}

		utility.EnsureCurrentRegion()
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}
		if common.RegionSet != "" {
			client.Region = common.RegionSet
		}

		db, err := client.FindDatabase(args[0])
		if err != nil {
			utility.Error("Database %s", err)
			os.Exit(1)
		}

		if upgradeCancel {
			runCancelVersionUpgrade(client, db)
			return
		}
		runMajorVersionUpgrade(client, db)
	},
}
