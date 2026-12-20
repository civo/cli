package teams

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/civo/cli/config"
)

// TestTeamsListExitsWithoutAPIKey checks that "teams ls" exits non-zero with an
// error, instead of panicking on a nil client, when no API key is configured.
// The command calls os.Exit, so it runs in a child process.
func TestTeamsListExitsWithoutAPIKey(t *testing.T) {
	if os.Getenv("CIVO_TEST_TEAMS_LS_CHILD") == "1" {
		config.Current.Meta.CurrentAPIKey = ""
		config.Current.APIKeys = map[string]string{}
		teamsListCmd.Run(teamsListCmd, nil)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestTeamsListExitsWithoutAPIKey$")
	cmd.Env = append(os.Environ(), "CIVO_TEST_TEAMS_LS_CHILD=1", "CIVO_TOKEN=")
	out, err := cmd.CombinedOutput()

	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("want exit code 1, got err=%v\noutput:\n%s", err, out)
	}
	if strings.Contains(string(out), "panic") {
		t.Fatalf("command panicked:\n%s", out)
	}
}
