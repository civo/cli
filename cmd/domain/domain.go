package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/civo/civogo"
	"github.com/civo/cli/utility"
	"github.com/spf13/cobra"
)

// DomainCmd manages domains
var DomainCmd = &cobra.Command{
	Use:     "domain",
	Aliases: []string{"domains"},
	Short:   "Details of Civo domains",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cmd.Help()
		if err != nil {
			return err
		}
		return errors.New("a valid subcommand is required")
	},
}

var domainRecordCmd = &cobra.Command{
	Use:     "record",
	Aliases: []string{"records"},
	Short:   "Details of Civo domains records",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cmd.Help()
		if err != nil {
			return err
		}
		return errors.New("command is required")
	},
}

func init() {

	DomainCmd.AddCommand(domainListCmd)
	DomainCmd.AddCommand(domainCreateCmd)
	DomainCmd.AddCommand(domainRemoveCmd)
	DomainCmd.AddCommand(domainShowCmd)
	DomainCmd.AddCommand(domainVerifyCmd)

	// Domains record cmd
	DomainCmd.AddCommand(domainRecordCmd)
	domainRecordCmd.AddCommand(domainRecordListCmd)
	domainRecordCmd.AddCommand(domainRecordCreateCmd)
	domainRecordCmd.AddCommand(domainRecordShowCmd)
	domainRecordCmd.AddCommand(domainRecordRemoveCmd)
	domainRecordCmd.AddCommand(domainRecordUpdateCmd)

	/*
		Flags for domain record create cmd
	*/
	domainRecordCreateCmd.Flags().StringVarP(&recordName, "name", "n", "", "the name of the record")
	domainRecordCreateCmd.Flags().StringVarP(&recordType, "type", "e", "", "type of the record (A, CNAME, TXT, SRV, MX, NS)")
	domainRecordCreateCmd.Flags().StringVarP(&recordValue, "value", "v", "", "the value of the record")
	domainRecordCreateCmd.Flags().IntVarP(&recordTTL, "ttl", "t", 600, "The TTL of the record")
	domainRecordCreateCmd.Flags().IntVarP(&recordPriority, "priority", "p", 0, "the priority of record only for SRV and MX record")

	/*
		Flags for domain record update cmd
	*/
	recordUpdateFlags(domainRecordUpdateCmd.Flags())

}

// dnsRecordOutputWriter returns an OutputWriter populated with the full set of
// fields for a single DNS record, used by the show, create and update commands
// so their json/custom output stays consistent.
func dnsRecordOutputWriter(record *civogo.DNSRecord) *utility.OutputWriter {
	ow := utility.NewOutputWriter()
	ow.StartLine()

	ow.AppendDataWithLabel("id", record.ID, "ID")
	ow.AppendDataWithLabel("domain_id", record.DNSDomainID, "Domain ID")
	ow.AppendDataWithLabel("name", record.Name, "Name")
	ow.AppendDataWithLabel("value", record.Value, "Value")
	ow.AppendDataWithLabel("type", strings.ToUpper(string(record.Type)), "Type")
	ow.AppendDataWithLabel("ttl", strconv.Itoa(record.TTL), "TTL")
	ow.AppendDataWithLabel("priority", strconv.Itoa(record.Priority), "Priority")
	ow.AppendDataWithLabel("created_at", record.CreatedAt.Format(time.RFC1123), "Created At")
	ow.AppendDataWithLabel("updated_at", record.UpdatedAt.Format(time.RFC1123), "Updated At")

	return ow
}

// parseRecordType returns the record type for t, which can be a type (A, cname)
// or an alias (alias, canonical, mail, text, service, nameserver). The type is
// lowercase because the API validates lowercase types on update.
func parseRecordType(t string) (civogo.DNSRecordType, error) {
	switch strings.ToLower(strings.ReplaceAll(t, " ", "")) {
	case "a", "alias":
		return "a", nil
	case "cname", "canonical":
		return "cname", nil
	case "mx", "mail":
		return "mx", nil
	case "txt", "text":
		return "txt", nil
	case "srv", "service":
		return "srv", nil
	case "ns", "nameserver":
		return "ns", nil
	}
	return "", fmt.Errorf("invalid record type %q, valid types are A, CNAME, MX, TXT, SRV and NS", t)
}
