package utility

import (
	"reflect"
	"testing"
)

func TestOutputWriter_WriteCustomOutput(t *testing.T) {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendData("A", "a")
	ow.AppendData("B", "b")
	ow.WriteCustomOutput("B")
}

// ExampleOutputWriter_WriteCustomOutput shows how to use the OutputWriter.WriteCustomOutput function
func ExampleOutputWriter_WriteCustomOutput() {
	ow := NewOutputWriter()
	// Write 3 lines and assert correct result
	ow.StartLine()
	ow.AppendData("ID", "1")
	ow.AppendData("Key", "Raspberry")
	ow.AppendData("Desc", "first")
	ow.StartLine()
	ow.AppendData("ID", "2")
	ow.AppendData("Key", "Pi")
	ow.AppendData("Desc", "second")
	ow.StartLine()
	ow.AppendData("ID", "3")
	ow.AppendData("Key", "Zero")
	ow.AppendData("Desc", "third")
	ow.WriteCustomOutput("Key,Desc")

	// Output:
	// Raspberry,first
	// Pi,second
	// Zero,third
}

func TestInvalidCustomOutputFields(t *testing.T) {
	keys := []string{"id", "hostname", "public_ip"}
	names := []string{"id", "hostname", "public_ip", "ID", "Hostname", "Public IP"}

	tests := []struct {
		name   string
		fields string
		names  []string
		want   []string
	}{
		{name: "empty fields", fields: "", names: names, want: nil},
		{name: "whitespace fields", fields: "  ", names: names, want: nil},
		{name: "exact key", fields: "hostname", names: names, want: nil},
		{name: "comma-separated keys", fields: "id,hostname", names: names, want: nil},
		{name: "spaces around keys", fields: " id , hostname ", names: names, want: nil},
		{name: "documented key template", fields: "id: hostname", names: names, want: nil},
		{name: "documented label template", fields: "ID: Hostname (Public IP)", names: names, want: nil},
		{name: "label alone", fields: "ID", names: names, want: nil},
		{name: "literal words in template", fields: "hostname is at public_ip", names: names, want: nil},
		{name: "tab escape between keys", fields: `id\thostname`, names: names, want: nil},
		{name: "newline escape between keys", fields: `id\nhostname`, names: names, want: nil},
		{name: "unknown single field", fields: "lefufu", names: names, want: []string{"lefufu"}},
		{name: "unknown with commas", fields: "lefufu,bogus", names: names, want: []string{"lefufu,bogus"}},
		// At least one known key/label → valid (lefufu remains literal template text).
		{name: "mixed list with a real key", fields: "id,lefufu,hostname", names: names, want: nil},
		{name: "typo containing a key is rejected", fields: "idd", names: names, want: []string{"idd"}},
		{name: "unrelated word containing a key is rejected", fields: "side", names: names, want: []string{"side"}},
		// No rows → no names yet; skip validation (nothing would print).
		{name: "no available names skips check", fields: "id", names: nil, want: nil},
		{name: "keys-only still works", fields: "id: hostname", names: keys, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := InvalidCustomOutputFields(tt.fields, tt.names)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("InvalidCustomOutputFields(%q, %v) = %v, want %v", tt.fields, tt.names, got, tt.want)
			}
		})
	}
}

func TestWriteCustomOutputSubstitutesLabels(t *testing.T) {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", "abc", "ID")
	ow.AppendDataWithLabel("public_ip", "1.2.3.4", "Public IP")

	names := append(append([]string{}, ow.Keys...), ow.Labels...)
	if missing := InvalidCustomOutputFields("ID: Public IP", names); missing != nil {
		t.Fatalf("label template should validate: %v", missing)
	}

	ow2 := NewOutputWriter()
	ow2.StartLine()
	ow2.AppendDataWithLabel("id", "abc", "ID")
	ow2.AppendDataWithLabel("public_ip", "1.2.3.4", "Public IP")
	ow2.SkipCustomFieldsExit().WriteCustomOutput("ID -> Public IP (id)")
	if ow2.customFieldsInvalid {
		t.Fatal("expected template with keys+labels to be accepted")
	}
}

func TestReplaceNthWholeToken(t *testing.T) {
	got := replaceNthWholeToken("id middlename", "name", "X", 1)
	if got != "id middlename" {
		t.Fatalf("literal middlename should not change, got %q", got)
	}
	got = replaceNthWholeToken("id name", "name", "X", 1)
	if got != "id X" {
		t.Fatalf("whole token name should replace, got %q", got)
	}
}
