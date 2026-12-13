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

// ExampleOutputWriter_WriteCustomOutput_escapes shows that keys after \t / \n
// are still substituted (master behaviour).
func ExampleOutputWriter_WriteCustomOutput_escapes() {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", "1", "ID")
	ow.AppendDataWithLabel("name", "alpha", "Name")
	ow.WriteCustomOutput(`id\tname`)

	// Output:
	// 1	alpha
}

// ExampleOutputWriter_WriteCustomOutput_literalLabel shows that labels used as
// literal text are not substituted; only keys are.
func ExampleOutputWriter_WriteCustomOutput_literalLabel() {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", "1", "ID")
	ow.AppendDataWithLabel("name", "alpha", "Name")
	ow.WriteCustomOutput("ID: id")

	// Output:
	// ID: 1
}

// ExampleOutputWriter_WriteCustomOutput_underscoreJoined shows that two keys
// joined by an underscore are both substituted.
func ExampleOutputWriter_WriteCustomOutput_underscoreJoined() {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", "1", "ID")
	ow.AppendDataWithLabel("name", "alpha", "Name")
	ow.WriteCustomOutput("id_name")

	// Output:
	// 1_alpha
}

func TestInvalidCustomOutputFields(t *testing.T) {
	keys := []string{"id", "hostname", "public_ip"}

	tests := []struct {
		name   string
		fields string
		keys   []string
		want   []string
	}{
		{name: "empty fields", fields: "", keys: keys, want: nil},
		{name: "whitespace fields", fields: "  ", keys: keys, want: nil},
		{name: "exact key", fields: "hostname", keys: keys, want: nil},
		{name: "comma-separated keys", fields: "id,hostname", keys: keys, want: nil},
		{name: "spaces around keys", fields: " id , hostname ", keys: keys, want: nil},
		{name: "documented key template", fields: "id: hostname", keys: keys, want: nil},
		{name: "label text with a key", fields: "ID: id", keys: keys, want: nil},
		{name: "label-only template is rejected", fields: "ID: Hostname (Public IP)", keys: keys, want: []string{"ID: Hostname (Public IP)"}},
		{name: "label alone is rejected", fields: "ID", keys: keys, want: []string{"ID"}},
		{name: "literal words in template", fields: "hostname is at public_ip", keys: keys, want: nil},
		{name: "tab escape between keys", fields: `id\thostname`, keys: keys, want: nil},
		{name: "newline escape between keys", fields: `id\nhostname`, keys: keys, want: nil},
		{name: "underscore-joined keys", fields: "id_hostname", keys: keys, want: nil},
		{name: "unknown single field", fields: "lefufu", keys: keys, want: []string{"lefufu"}},
		{name: "unknown with commas", fields: "lefufu,bogus", keys: keys, want: []string{"lefufu,bogus"}},
		// At least one known key → valid (lefufu remains literal template text).
		{name: "mixed list with a real key", fields: "id,lefufu,hostname", keys: keys, want: nil},
		{name: "typo containing a key is rejected", fields: "idd", keys: keys, want: []string{"idd"}},
		{name: "unrelated word containing a key is rejected", fields: "side", keys: keys, want: []string{"side"}},
		// No rows → no keys yet; skip validation (nothing would print).
		{name: "no available keys skips check", fields: "id", keys: nil, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := InvalidCustomOutputFields(tt.fields, tt.keys)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("InvalidCustomOutputFields(%q, %v) = %v, want %v", tt.fields, tt.keys, got, tt.want)
			}
		})
	}
}

func TestWriteCustomOutputRejectsLabelOnlySoft(t *testing.T) {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendDataWithLabel("id", "abc", "ID")
	ow.AppendDataWithLabel("public_ip", "1.2.3.4", "Public IP")
	ow.WriteCustomOutput("ID -> Public IP")
	if !ow.customFieldsInvalid {
		t.Fatal("expected label-only template to be rejected")
	}
}
