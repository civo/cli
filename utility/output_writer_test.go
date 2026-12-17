package utility

import (
	"bytes"
	"io"
	"os"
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

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() failed: %v", err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = orig
	}()

	fn()
	_ = w.Close()

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

func TestOutputWriter_WriteCustomOutput_SpecialCharsAndPlaceholders(t *testing.T) {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendData("CPU (Cores)", "4")
	ow.AppendData("Secret", "pass$1$word")
	ow.AppendData("Desc", "second")

	origKeys := append([]string(nil), ow.Keys...)
	out := captureStdout(t, func() {
		ow.WriteCustomOutput("Secret,Desc,CPU (Cores)")
	})

	want := "pass$1$word,second,4\n"
	if out != want {
		t.Errorf("WriteCustomOutput() = %q, want %q", out, want)
	}
	if !reflect.DeepEqual(ow.Keys, origKeys) {
		t.Errorf("WriteCustomOutput mutated ow.Keys: got %v, want %v", ow.Keys, origKeys)
	}
}

func TestOutputWriter_WriteMultipleObjectsJSON_RaggedRows(t *testing.T) {
	ow := NewOutputWriter()
	ow.StartLine()
	ow.AppendData("id", "1")
	ow.StartLine()
	ow.AppendData("id", "2")
	ow.AppendData("extra", "val")

	out := captureStdout(t, func() {
		ow.WriteMultipleObjectsJSON(false)
	})

	want := "[{\"id\":\"1\"},{\"extra\":\"val\",\"id\":\"2\"}]\n"
	if out != want {
		t.Errorf("WriteMultipleObjectsJSON() = %q, want %q", out, want)
	}
}
