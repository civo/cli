package utility

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/civo/cli/common"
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

func TestFieldsNameAKey(t *testing.T) {
	keys := []string{"id", "name", "hostname", "public_ip", "Created At", "volume-type"}
	tests := []struct {
		fields string
		want   bool
	}{
		{"lefufu", false},
		{"", false},
		{"idd", false},
		{"side", false},
		{"ID", false},
		{"Public IP", false},
		{"id", true},
		{"id,name", true},
		{"id,lefufu", true},
		{`id\thostname`, true},
		{`id\nhostname`, true},
		{`\thostname`, true},
		{"hostname is at public_ip", true},
		{"Created At", true},
		{"(id)", true},
		{"volume-type", true},
		{"volume", false},
		{"id_name", true},
		{"cluster_name", true},
		{"id-name", true},
		{"public_ip", true},
	}
	for _, tt := range tests {
		if got := fieldsNameAKey(tt.fields, keys); got != tt.want {
			t.Errorf("fieldsNameAKey(%q) = %v, want %v", tt.fields, got, tt.want)
		}
	}
}

// TestFinishAndPrintOutputCustomFields runs FinishAndPrintOutput in a
// child process, because a rejected --fields value exits the CLI.
func TestFinishAndPrintOutputCustomFields(t *testing.T) {
	// The value carries a "+" prefix so an empty --fields still sets the variable.
	if fields, ok := os.LookupEnv("CIVO_TEST_FIELDS"); ok {
		common.OutputFormat = "custom"
		common.OutputFields = strings.TrimPrefix(fields, "+")
		common.RegionSet = "TEST1"
		ow := NewOutputWriter()
		if os.Getenv("CIVO_TEST_NO_ROWS") == "" {
			ow.StartLine()
			ow.AppendDataWithLabel("id", "1", "ID")
			ow.AppendDataWithLabel("name", "first", "Name")
		}
		ow.FinishAndPrintOutput()
		os.Exit(0)
	}

	runWith := func(fields string, noRows bool) (string, string, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestFinishAndPrintOutputCustomFields$")
		cmd.Env = append(os.Environ(), "CIVO_TEST_FIELDS=+"+fields)
		if noRows {
			cmd.Env = append(cmd.Env, "CIVO_TEST_NO_ROWS=1")
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}
	run := func(fields string) (string, string, error) { return runWith(fields, false) }

	rejected := []struct{ fields, stderr string }{
		{"lefufu", `--fields "lefufu" has none of the available fields: id, name`},
		{`idd\tlefufu`, `--fields "idd\tlefufu" has none of the available fields: id, name`},
		{"", "-o custom needs --fields, see --help for the available fields"},
	}
	for _, tt := range rejected {
		stdout, stderr, err := run(tt.fields)
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Errorf("%q: want exit status 1, got %v", tt.fields, err)
			continue
		}
		if !strings.Contains(stderr, tt.stderr) {
			t.Errorf("%q: stderr %q does not contain %q", tt.fields, stderr, tt.stderr)
		}
		if stdout != "" {
			t.Errorf("%q: want no output, got %q", tt.fields, stdout)
		}
	}

	accepted := []struct{ fields, stdout string }{
		{"name is id", "first is 1\n"},
		{"id-name", "1-first\n"},
		{"id_name", "1_first\n"},
		{`id\tname`, "1\tfirst\n"},
		{"ID: id", "ID: 1\n"},
	}
	for _, tt := range accepted {
		stdout, stderr, err := run(tt.fields)
		if err != nil {
			t.Errorf("%q: want success, got %v (stderr %q)", tt.fields, err, stderr)
			continue
		}
		if stdout != tt.stdout {
			t.Errorf("%q: stdout %q, want %q", tt.fields, stdout, tt.stdout)
		}
	}

	// With no rows there are no keys to check against, so even a template
	// with no known field passes and the usual "No resources found" message
	// is shown, but an empty --fields is still an error.
	_, stderr, err := runWith("lefufu", true)
	if err != nil || !strings.Contains(stderr, "No resources found in region TEST1") {
		t.Errorf("no rows: want success with the no resources message, got %v (stderr %q)", err, stderr)
	}
	_, stderr, err = runWith("", true)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 || !strings.Contains(stderr, "-o custom needs --fields") {
		t.Errorf("no rows, empty --fields: want exit status 1, got %v (stderr %q)", err, stderr)
	}
}
