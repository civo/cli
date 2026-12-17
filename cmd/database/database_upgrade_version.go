package database

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/utility"
)

// errVersionUpgradeChecksFailed reports failed pre-flight checks, which are
// already printed in full.
var errVersionUpgradeChecksFailed = errors.New("pre-flight checks failed")

// runMajorVersionUpgrade upgrades one PostgreSQL database in place to the
// major given with --postgres-version, now or at the time given with --at,
// and exits non-zero when it does not.
func runMajorVersionUpgrade(client *civogo.Client, db *civogo.Database) {
	var at *time.Time
	if upgradeAt != "" {
		t, err := parseTargetTime(upgradeAt)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}
		at = &t
	}
	err := majorVersionUpgrade(client, db, upgradePostgresVersion, at, upgradeDryRun, confirmMajorVersionUpgrade)
	if err == nil {
		return
	}
	if !errors.Is(err, errVersionUpgradeChecksFailed) {
		utility.Error("%s", err)
	}
	os.Exit(1)
}

// majorVersionUpgrade runs the pre-flight checks first, so a failing check is
// shown in full before anything changes. The real request is only sent when
// every check passes, it is not a dry run and confirm agrees, and it asks for
// the major the checks were run against. With at the upgrade is scheduled for
// that time instead of started; the time is sent with the real request only,
// so the API is the one to judge it.
func majorVersionUpgrade(client *civogo.Client, db *civogo.Database, target string, at *time.Time, dryRun bool,
	confirm func(db *civogo.Database, plan *civogo.UpgradeDatabaseVersionResponse, at *time.Time) bool) error {
	plan, err := client.UpgradeDatabaseVersion(db.ID, &civogo.UpgradeDatabaseVersionRequest{TargetVersion: strings.TrimSpace(target), ValidateOnly: true})
	if err != nil {
		return fmt.Errorf("failed to check the upgrade: %w", err)
	}

	failed := failedVersionUpgradeChecks(plan.Checks)
	if dryRun || len(failed) > 0 {
		writeVersionUpgradeChecks(plan.Checks)
		if common.OutputFormat == "human" {
			fmt.Println(versionUpgradeVerdict(db.Name, plan))
		}
		if len(failed) > 0 {
			return errVersionUpgradeChecksFailed
		}
		return nil
	}

	if !confirm(db, plan, at) {
		fmt.Println("Aborted")
		return nil
	}

	result, err := client.UpgradeDatabaseVersion(db.ID, &civogo.UpgradeDatabaseVersionRequest{TargetVersion: plan.ToVersion, ScheduledAt: at})
	if err != nil {
		if at != nil {
			return fmt.Errorf("failed to schedule the upgrade: %w", err)
		}
		return fmt.Errorf("failed to upgrade the database: %w", err)
	}
	writeVersionUpgrade(db, result)
	return nil
}

// confirmMajorVersionUpgrade explains what the upgrade does and asks before
// it starts, unless --yes was given. The explanation goes to stderr for
// json and custom output so stdout stays machine-readable.
func confirmMajorVersionUpgrade(db *civogo.Database, plan *civogo.UpgradeDatabaseVersionResponse, at *time.Time) bool {
	if common.DefaultYes {
		return true
	}
	w := os.Stdout
	if common.OutputFormat != "human" {
		w = os.Stderr
	}
	fmt.Fprintln(w, majorVersionUpgradeWarning(plan.FromVersion, plan.ToVersion, at))
	msg := fmt.Sprintf("upgrade %s from PostgreSQL %s to %s", utility.Green(db.Name), utility.Green(plan.FromVersion), utility.Green(plan.ToVersion))
	if at != nil {
		msg += " at " + utility.Green(formatUpgradeTime(at))
	}
	return utility.AskForConfirm(msg) == nil
}

// runCancelVersionUpgrade cancels the scheduled major version upgrade of a
// database and exits non-zero when it cannot.
func runCancelVersionUpgrade(client *civogo.Client, db *civogo.Database) {
	updated, err := client.CancelDatabaseVersionUpgrade(db.ID)
	if err != nil {
		utility.Error("Failed to cancel the scheduled upgrade: %s", err)
		os.Exit(1)
	}
	ow := utility.NewOutputWriterWithMap(cancelledVersionUpgradeFields(db, updated))
	switch common.OutputFormat {
	case "json":
		ow.WriteSingleObjectJSON(common.PrettySet)
	case "custom":
		ow.WriteCustomOutput(common.OutputFields)
	default:
		fmt.Printf("The scheduled upgrade of %s is cancelled.\n", utility.Green(db.Name))
	}
}

// cancelledVersionUpgradeFields is the json and custom output of a cancelled
// upgrade: the database as the API returned it after the cancellation, so a
// script sees the resulting state without a second call. version_upgrade is
// empty when the database no longer reports an upgrade.
func cancelledVersionUpgradeFields(db, updated *civogo.Database) map[string]string {
	if updated == nil || updated.ID == "" {
		updated = db
	}
	return map[string]string{
		"id":               updated.ID,
		"name":             updated.Name,
		"status":           updated.Status,
		"software_version": updated.SoftwareVersion,
		"version_upgrade":  formatVersionUpgrade(updated.VersionUpgrade),
	}
}

// formatUpgradeTime renders the start of a scheduled upgrade.
func formatUpgradeTime(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

func writeVersionUpgrade(db *civogo.Database, result *civogo.UpgradeDatabaseVersionResponse) {
	ow := utility.NewOutputWriterWithMap(map[string]string{
		"id":           db.ID,
		"name":         db.Name,
		"from_version": result.FromVersion,
		"to_version":   result.ToVersion,
		"backup_name":  result.BackupName,
		"started":      fmt.Sprintf("%t", result.Started),
		"scheduled_at": formatUpgradeTime(result.ScheduledAt),
	})
	switch common.OutputFormat {
	case "json":
		ow.WriteSingleObjectJSON(common.PrettySet)
	case "custom":
		ow.WriteCustomOutput(common.OutputFields)
	default:
		fmt.Println(versionUpgradeSummary(db.Name, result))
	}
}

// versionUpgradeSummary is the human output once the upgrade was requested.
// The backup name is the one the API reports: it can carry a suffix when an
// earlier attempt kept its backup, so the CLI never guesses it.
func versionUpgradeSummary(name string, r *civogo.UpgradeDatabaseVersionResponse) string {
	if r.ScheduledAt != nil {
		return fmt.Sprintf("The upgrade of %s from PostgreSQL %s to %s starts at %s. Nothing changes until then; cancel it with civo db upgrade %s --cancel.",
			utility.Green(name), utility.Green(r.FromVersion), utility.Green(r.ToVersion), utility.Green(formatUpgradeTime(r.ScheduledAt)), name)
	}
	if !r.Started {
		return fmt.Sprintf("The upgrade of %s from PostgreSQL %s to %s did not start; check civo db show %s.",
			utility.Green(name), utility.Green(r.FromVersion), utility.Green(r.ToVersion), name)
	}
	backup := "A backup is taken first"
	if r.BackupName != "" {
		backup = fmt.Sprintf("A backup named %s is taken first", utility.Green(r.BackupName))
	}
	return fmt.Sprintf("Upgrading %s from PostgreSQL %s to %s. %s; follow progress with civo db show %s.",
		utility.Green(name), utility.Green(r.FromVersion), utility.Green(r.ToVersion), backup, name)
}

// writeVersionUpgradeChecks prints every pre-flight check.
func writeVersionUpgradeChecks(checks []civogo.DatabaseVersionUpgradeCheck) {
	ow := utility.NewOutputWriter()
	for _, ch := range checks {
		ow.StartLine()
		ow.AppendDataWithLabel("check", ch.Name, "Check")
		ow.AppendDataWithLabel("result", checkResult(ch.Passed), "Result")
		ow.AppendDataWithLabel("detail", ch.Message, "Detail")
	}
	switch common.OutputFormat {
	case "json":
		ow.WriteMultipleObjectsJSON(common.PrettySet)
	case "custom":
		ow.RequireValidCustomFields().WriteCustomOutput(common.OutputFields)
	default:
		ow.WriteTable()
	}
}

func checkResult(passed bool) string {
	if passed {
		return "passed"
	}
	return "failed"
}

func failedVersionUpgradeChecks(checks []civogo.DatabaseVersionUpgradeCheck) []civogo.DatabaseVersionUpgradeCheck {
	var failed []civogo.DatabaseVersionUpgradeCheck
	for _, ch := range checks {
		if !ch.Passed {
			failed = append(failed, ch)
		}
	}
	return failed
}

// versionUpgradeVerdict is the one-line summary under the checks table.
func versionUpgradeVerdict(name string, plan *civogo.UpgradeDatabaseVersionResponse) string {
	failed := len(failedVersionUpgradeChecks(plan.Checks))
	switch failed {
	case 0:
		return fmt.Sprintf("All checks passed: %s can be upgraded from PostgreSQL %s to %s.", name, plan.FromVersion, plan.ToVersion)
	case 1:
		return fmt.Sprintf("1 check failed: fix it before upgrading %s from PostgreSQL %s to %s.", name, plan.FromVersion, plan.ToVersion)
	default:
		return fmt.Sprintf("%d checks failed: fix them before upgrading %s from PostgreSQL %s to %s.", failed, name, plan.FromVersion, plan.ToVersion)
	}
}

// majorVersionUpgradeWarning spells out what the upgrade does before the
// confirmation prompt.
func majorVersionUpgradeWarning(from, to string, at *time.Time) string {
	title := fmt.Sprintf("Upgrading from PostgreSQL %s to %s:", from, to)
	backup := "  - a backup is taken first and kept; its name is shown once the upgrade starts"
	if at != nil {
		title = fmt.Sprintf("Upgrading from PostgreSQL %s to %s at %s; nothing changes until then, and the upgrade can be cancelled. Then:", from, to, formatUpgradeTime(at))
		backup = "  - a backup is taken first and kept; civo db show reports its name"
	}
	return strings.Join([]string{
		title,
		backup,
		"  - the database stops for a few minutes while its data is upgraded",
		"  - replicas re-sync afterwards; until then there is no high availability or read-only endpoint",
		fmt.Sprintf("  - point-in-time restore starts again from the first backup on PostgreSQL %s", to),
		"  - there is no downgrade; to go back, restore that backup into a new database",
	}, "\n")
}

// formatVersionUpgrade summarises the latest major upgrade, or the one
// scheduled, for civo db show.
func formatVersionUpgrade(u *civogo.DatabaseVersionUpgrade) string {
	if u == nil || u.Phase == "" {
		return ""
	}
	out := u.Phase
	if u.ScheduledAt != nil {
		out += " for " + formatUpgradeTime(u.ScheduledAt)
	}
	out += fmt.Sprintf(" (PostgreSQL %s to %s", u.FromVersion, u.TargetVersion)
	if u.BackupName != "" {
		out += ", backup " + u.BackupName
	}
	out += ")"
	if u.Message != "" {
		out += ": " + u.Message
	}
	return out
}
