package database

import (
	"fmt"
	"os"

	"github.com/adhocore/gronx"
	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

var dbBackupCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"new", "add"},
	Example: `	Scheduled: civo database backup create <DATABASE-NAME/ID> --name <BACKUP-NAME> --schedule <SCHEDULE>
	Manual:    civo database backup create <DATABASE-NAME/ID> --name <BACKUP_NAME> --type manual
	Off-site:  civo database backup create <DATABASE-NAME/ID> --name <BACKUP-NAME> --schedule <SCHEDULE> --destination-region FRA1
	External:  civo database backup create <DATABASE-NAME/ID> --name <BACKUP-NAME> --schedule <SCHEDULE> --s3-endpoint https://s3.example.com --s3-bucket my-bucket --s3-access-key KEY --s3-secret-key SECRET`,
	Short: "Create a new database backup",
	Args:  cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		utility.EnsureCurrentRegion()

		check, region, err := utility.CheckAvailability("dbaas", common.RegionSet)
		if err != nil {
			utility.Error("Error checking availability %s", err)
			os.Exit(1)
		}

		if !check {
			utility.Error("Sorry you can't create a database in the %s region", region)
			os.Exit(1)
		}

		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}

		if name == "" {
			utility.Error("Name must be specified")
			os.Exit(1)
		}

		db, err := client.FindDatabase(args[0])
		if err != nil {
			utility.Error("Database %s", err)
			os.Exit(1)
		}

		backupCreateConfig := civogo.DatabaseBackupCreateRequest{}
		if backupType != "manual" {
			if common.RegionSet != "" {
				client.Region = common.RegionSet
			}

			if schedule == "" {
				utility.Error("Schedule must be specified")
				os.Exit(1)
			}

			gron := gronx.New()
			if !gron.IsValid(schedule) {
				utility.Error("Invalid schedule, you have given: %s", schedule)
				os.Exit(1)
			}

			backupCreateConfig.Name = name
			backupCreateConfig.Schedule = schedule
		} else {
			backupCreateConfig.Name = name
			backupCreateConfig.Type = backupType
		}

		backupCreateConfig.Region = client.Region

		destination, err := backupDestinationFromFlags()
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		var bk *civogo.DatabaseBackup
		if destination != nil {
			// Destinations exist on the v3alpha1 API only, and only the
			// scheduled backup carries one: manual backups always land in the
			// database's own Civo Object Store.
			if backupType == "manual" {
				utility.Error("A destination can only be set on scheduled backups")
				os.Exit(1)
			}
			backupCreateConfig.Destination = destination
			bk, err = client.CreateDatabaseBackupV3alpha1(db.ID, &backupCreateConfig)
		} else {
			bk, err = client.CreateDatabaseBackup(db.ID, &backupCreateConfig)
		}
		if err != nil {
			utility.Error("Error creating database %s", err)
			os.Exit(1)
		}

		ow := &utility.OutputWriter{}
		if backupType != "manual" {
			ow = utility.NewOutputWriterWithMap(map[string]string{
				"database_id":   bk.DatabaseID,
				"database_name": bk.DatabaseName,
				"software":      bk.Software,
				"name":          bk.Name,
				"schedule":      bk.Schedule,
			})
		} else {
			ow = utility.NewOutputWriterWithMap(map[string]string{
				"database_id":   bk.DatabaseID,
				"database_name": bk.DatabaseName,
				"software":      bk.Software,
				"name":          name,
				"id":            bk.ID,
			})
		}

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.SkipCustomFieldsExit().WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("Database backup (%s) for database %s has been created\n", utility.Green(name), utility.Green(bk.DatabaseName))
		}
	},
}
