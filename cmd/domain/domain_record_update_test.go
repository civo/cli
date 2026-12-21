package domain

import (
	"errors"
	"testing"

	"github.com/civo/civogo"
	"github.com/spf13/pflag"
)

func TestParseRecordType(t *testing.T) {
	cases := map[string]civogo.DNSRecordType{
		"A": "a", "alias": "a", "CNAME": "cname", "canonical": "cname", "Mx": "mx", "mail": "mx",
		"txt": "txt", "text": "txt", "SRV": "srv", "service": "srv", "NS": "ns", " nameserver ": "ns",
	}
	for in, want := range cases {
		got, err := parseRecordType(in)
		if err != nil || got != want {
			t.Errorf("parseRecordType(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	for _, in := range []string{"", "AAAA", "CAA", "cnmae"} {
		if _, err := parseRecordType(in); err == nil {
			t.Errorf("parseRecordType(%q) did not fail", in)
		}
	}
}

func updateFlags(t *testing.T, args ...string) *pflag.FlagSet {
	t.Helper()
	fs := pflag.NewFlagSet("update", pflag.ContinueOnError)
	recordUpdateFlags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestBuildRecordUpdate(t *testing.T) {
	record := &civogo.DNSRecord{ID: "rec-1", Name: "www", Value: "192.0.2.1", Type: "a", TTL: 300, Priority: 0}

	t.Run("no flags", func(t *testing.T) {
		if _, err := buildRecordUpdate(record, updateFlags(t)); err == nil {
			t.Error("expected an error when no flag is set")
		}
	})

	t.Run("keeps fields that are not set", func(t *testing.T) {
		got, err := buildRecordUpdate(record, updateFlags(t, "-v", "192.0.2.2"))
		if err != nil {
			t.Fatal(err)
		}
		want := civogo.DNSRecordConfig{Name: "www", Value: "192.0.2.2", Type: "a", TTL: 300, Priority: 0}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
	})

	t.Run("sets all fields", func(t *testing.T) {
		got, err := buildRecordUpdate(record, updateFlags(t, "-n", "mail", "-v", "mx.example.com", "-e", "MX", "-t", "600", "-p", "20"))
		if err != nil {
			t.Fatal(err)
		}
		want := civogo.DNSRecordConfig{Name: "mail", Value: "mx.example.com", Type: "mx", TTL: 600, Priority: 20}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
	})

	t.Run("sets fields to zero", func(t *testing.T) {
		got, err := buildRecordUpdate(&civogo.DNSRecord{Name: "@", Value: "mx.example.com", Type: "mx", TTL: 600, Priority: 10}, updateFlags(t, "-p", "0"))
		if err != nil {
			t.Fatal(err)
		}
		if got.Priority != 0 {
			t.Errorf("got priority %d, want 0", got.Priority)
		}
	})

	t.Run("invalid type", func(t *testing.T) {
		if _, err := buildRecordUpdate(record, updateFlags(t, "-e", "AAAA")); err == nil {
			t.Error("expected an error for an invalid type")
		}
	})
}

func TestFindDNSRecord(t *testing.T) {
	domain := &civogo.DNSDomain{ID: "dom-1", Name: "example.com"}
	client, err := civogo.NewFakeClient()
	if err != nil {
		t.Fatal(err)
	}
	client.DomainRecords = []civogo.DNSRecord{
		{ID: "rec-root", DNSDomainID: "dom-1", Name: "@", Type: "a"},
		{ID: "rec-www", DNSDomainID: "dom-1", Name: "www", Type: "a"},
		{ID: "rec-api-a", DNSDomainID: "dom-1", Name: "api", Type: "a"},
		{ID: "rec-api-txt", DNSDomainID: "dom-1", Name: "api", Type: "txt"},
	}

	for search, want := range map[string]string{
		"rec-www":          "rec-www",
		"www":              "rec-www",
		"www.example.com":  "rec-www",
		"WWW.example.com.": "rec-www",
		"@":                "rec-root",
		"example.com":      "rec-root",
		"rec-api-txt":      "rec-api-txt",
	} {
		got, err := findDNSRecord(client, domain, search)
		if err != nil || got.ID != want {
			t.Errorf("findDNSRecord(%q) = %+v, %v; want %s", search, got, err, want)
		}
	}

	if _, err := findDNSRecord(client, domain, "missing"); !errors.Is(err, civogo.ZeroMatchesError) {
		t.Errorf("got %v, want ZeroMatchesError", err)
	}
	if _, err := findDNSRecord(client, domain, "api.example.com"); !errors.Is(err, civogo.MultipleMatchesError) {
		t.Errorf("got %v, want MultipleMatchesError", err)
	}
}
