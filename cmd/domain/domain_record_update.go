package domain

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/civo/civogo"
	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var domainRecordUpdateCmd = &cobra.Command{
	Use:     "update [DOMAIN|DOMAIN_ID] [RECORD_ID|RECORD_NAME]",
	Aliases: []string{"change", "modify"},
	Short:   "Update a domain record",
	Long: `Update a domain record. Find the record by its ID or by its name, for example "www" or "www.example.com".
If more than one record has that name, use the record ID.

Only the flags that you set are changed. The other fields keep their current values.

The API replaces an MX priority of 0 with 10, and changes a TTL of less than 60 seconds to 60.`,
	Args: cobra.ExactArgs(2),
	Example: `civo domain record update example.com RECORD_ID --value 192.0.2.1
civo domain record update example.com www.example.com --value 192.0.2.1 --ttl 300`,
	Run: func(cmd *cobra.Command, args []string) {
		client, err := config.CivoAPIClient()
		if err != nil {
			utility.Error("Creating the connection to Civo's API failed with %s", err)
			os.Exit(1)
		}

		domain, err := client.FindDNSDomain(args[0])
		if err != nil {
			if errors.Is(err, civogo.ZeroMatchesError) {
				utility.Error("sorry there is no %s domain in your account", utility.Red(args[0]))
				os.Exit(1)
			}
			if errors.Is(err, civogo.MultipleMatchesError) {
				utility.Error("sorry we found more than one domain with that name in your account")
				os.Exit(1)
			}
			utility.Error("Unable to find the domain for your search %s", err)
			os.Exit(1)
		}

		record, err := findDNSRecord(client, domain, args[1])
		if err != nil {
			if errors.Is(err, civogo.ZeroMatchesError) {
				utility.Error("sorry there is no %s domain record in your account", utility.Red(args[1]))
				os.Exit(1)
			}
			if errors.Is(err, civogo.MultipleMatchesError) {
				utility.Error("sorry more than one record is named %s, use the record ID instead: %s", utility.Red(args[1]), err)
				os.Exit(1)
			}
			utility.Error("%s", err)
			os.Exit(1)
		}

		recordConfig, err := buildRecordUpdate(record, cmd.Flags())
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		updatedRecord, err := client.UpdateDNSRecord(record, recordConfig)
		if err != nil {
			utility.Error("%s", err)
			os.Exit(1)
		}

		ow := dnsRecordOutputWriter(updatedRecord)

		switch common.OutputFormat {
		case "json":
			ow.WriteSingleObjectJSON(common.PrettySet)
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
		default:
			fmt.Printf("Updated %s record %s for %s with a TTL of %s seconds and with a priority of %s with ID %s\n", utility.Green(strings.ToUpper(string(updatedRecord.Type))), utility.Green(updatedRecord.Name), utility.Green(domain.Name), utility.Green(strconv.Itoa(updatedRecord.TTL)), utility.Green(strconv.Itoa(updatedRecord.Priority)), utility.Green(updatedRecord.ID))
		}
	},
}

// recordUpdateFlags defines the flags of the update command on fs.
func recordUpdateFlags(fs *pflag.FlagSet) {
	fs.StringP("name", "n", "", "the name of the record")
	fs.StringP("type", "e", "", "type of the record (A, CNAME, TXT, SRV, MX, NS)")
	fs.StringP("value", "v", "", "the value of the record")
	fs.IntP("ttl", "t", 0, "the TTL of the record, in seconds")
	fs.IntP("priority", "p", 0, "the priority of the record, only for SRV and MX records")
}

// findDNSRecord finds a record of domain by its ID or by its name. The name can
// be the name the API stores ("www", "@") or the full name ("www.example.com").
func findDNSRecord(client civogo.Clienter, domain *civogo.DNSDomain, search string) (*civogo.DNSRecord, error) {
	records, err := client.ListDNSRecords(domain.ID)
	if err != nil {
		return nil, err
	}

	search = strings.TrimSuffix(search, ".")
	var matches []civogo.DNSRecord
	for _, r := range records {
		if r.ID == search {
			return &r, nil
		}

		fullName := r.Name + "." + domain.Name
		if r.Name == "@" {
			fullName = domain.Name
		}
		if strings.EqualFold(r.Name, search) || strings.EqualFold(fullName, search) {
			matches = append(matches, r)
		}
	}

	switch len(matches) {
	case 0:
		return nil, civogo.ZeroMatchesError
	case 1:
		return &matches[0], nil
	}

	ids := make([]string, 0, len(matches))
	for _, r := range matches {
		ids = append(ids, fmt.Sprintf("%s (%s)", r.ID, strings.ToUpper(string(r.Type))))
	}
	return nil, fmt.Errorf("%w: %s", civogo.MultipleMatchesError, strings.Join(ids, ", "))
}

// buildRecordUpdate returns the config to send for record. The API call is a
// full-replace PUT, so the fields of record are kept unless their flag is set.
func buildRecordUpdate(record *civogo.DNSRecord, flags *pflag.FlagSet) (*civogo.DNSRecordConfig, error) {
	changed := false
	for _, name := range []string{"name", "value", "type", "ttl", "priority"} {
		changed = changed || flags.Changed(name)
	}
	if !changed {
		return nil, errors.New("nothing to update: set at least one of --name, --value, --type, --ttl or --priority")
	}

	recordConfig := &civogo.DNSRecordConfig{
		Type:     record.Type,
		Name:     record.Name,
		Value:    record.Value,
		TTL:      record.TTL,
		Priority: record.Priority,
	}

	if flags.Changed("name") {
		recordConfig.Name, _ = flags.GetString("name")
	}

	if flags.Changed("value") {
		recordConfig.Value, _ = flags.GetString("value")
	}

	if flags.Changed("ttl") {
		recordConfig.TTL, _ = flags.GetInt("ttl")
	}

	if flags.Changed("priority") {
		recordConfig.Priority, _ = flags.GetInt("priority")
	}

	if flags.Changed("type") {
		recordType, _ := flags.GetString("type")
		parsed, err := parseRecordType(recordType)
		if err != nil {
			return nil, err
		}
		recordConfig.Type = parsed
	}

	return recordConfig, nil
}
