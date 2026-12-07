// Package utility provides utility functionality that is used throughout
// the Civo CLI.
package utility

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"

	"github.com/olekukonko/tablewriter"
)

// OutputWriter is for printing structured data in various
// tabular formats
//
//	ow := utility.NewOutputWriter()
//	ow.StartLine()
//	ow.AppendData("ID", instance.ID)
//
//	# Then one of:
//	ow.WriteSingleObjectJSON()
//	ow.WriteMultipleObjectsJSON()
//	ow.WriteCustomOutput(common.OutputFields)
//	ow.WriteKeyValues()
//	ow.WriteTable()
type OutputWriter struct {
	Keys       []string
	Labels     []string
	Values     [][]string
	TempValues []string
	// customFieldsInvalid is set when WriteCustomOutput rejects --fields.
	customFieldsInvalid bool
	// skipCustomFieldsExit suppresses os.Exit(1) after a bad --fields value.
	// Mutation commands set this so a successful API write is not followed by
	// a non-zero exit that would make retries duplicate resources.
	skipCustomFieldsExit bool
}

// NewOutputWriter builds a new OutputWriter
func NewOutputWriter() *OutputWriter {
	ret := OutputWriter{}
	return &ret
}

// NewOutputWriterWithMap builds a new OutputWriter and automatically
// inserts the supplied map as a single line
func NewOutputWriterWithMap(data map[string]string) *OutputWriter {
	ow := OutputWriter{}
	ow.StartLine()

	for k, v := range data {
		ow.AppendData(k, v)
	}

	return &ow
}

// ToJSON is a function to show the output in json format
func (ow *OutputWriter) ToJSON(v interface{}, pretty bool) {
	value, _ := json.Marshal(v)

	switch pretty {
	case true:
		result, _ := prettyprint(value)
		fmt.Println(string(result))
	default:
		fmt.Println(string(value))
	}
}

// StartLine starts a new line of output
func (ow *OutputWriter) StartLine() {
	ow.finishExistingLine()
	ow.TempValues = make([]string, len(ow.Keys))
}

func (ow *OutputWriter) finishExistingLine() {
	if len(ow.TempValues) > 0 {
		ow.Values = append(ow.Values, ow.TempValues)
		ow.TempValues = nil
	}
}

// AppendDataWithLabel adds a line of data to the output writer
func (ow *OutputWriter) AppendDataWithLabel(key, value, label string) {
	found := -1
	for i, v := range ow.Keys {
		if v == key {
			found = i
		}
	}

	if found == -1 {
		ow.Keys = append(ow.Keys, key)
		ow.Labels = append(ow.Labels, label)
		ow.TempValues = append(ow.TempValues, value)
	} else {
		ow.TempValues[found] = value
	}
}

// AppendData adds a line of data to the output writer
func (ow *OutputWriter) AppendData(key, value string) {
	ow.AppendDataWithLabel(key, value, key)
}

// WriteSingleObjectJSON writes the JSON for a single object to STDOUT
func (ow *OutputWriter) WriteSingleObjectJSON(pretty bool) {
	ow.finishExistingLine()

	data := map[string]string{}

	for i, k := range ow.Keys {
		if ow.Values[0][i] != "" {
			data[k] = ow.Values[0][i]
		}
	}

	jsonString, err := json.Marshal(data)
	if err != nil {
		fmt.Println(err)
		os.Exit(-1)
	}

	switch pretty {
	case true:
		result, _ := prettyprint(jsonString)
		fmt.Println(string(result))
	default:
		fmt.Println(string(jsonString))
	}

}

// WriteMultipleObjectsJSON writes the JSON for multiple objects to STDOUT
func (ow *OutputWriter) WriteMultipleObjectsJSON(pretty bool) {
	ow.finishExistingLine()

	data := make([]map[string]string, len(ow.Values))
	for i, row := range ow.Values {
		dataRow := map[string]string{}
		for col, k := range ow.Keys {
			if row[col] != "" {
				dataRow[k] = row[col]
			}
		}
		data[i] = dataRow
	}

	jsonString, err := json.Marshal(data)
	if err != nil {
		fmt.Println(err)
		os.Exit(-1)
	}

	switch pretty {
	case true:
		result, _ := prettyprint(jsonString)
		fmt.Println(string(result))
	default:
		fmt.Println(string(jsonString))
	}

}

// WriteKeyValues prints a single object stored in the OutputWriter
// in key: value format
func (ow *OutputWriter) WriteKeyValues() {
	ow.finishExistingLine()

	longestLabelLength := 0
	for _, label := range ow.Labels {
		if len(label) > longestLabelLength {
			longestLabelLength = len(label)
		}
	}

	for i := range ow.Keys {
		value := ow.Values[0][i]
		label := ow.Labels[i]
		fmt.Printf("%"+strconv.Itoa(longestLabelLength)+"s : %s\n", label, value)
	}
}

// WriteTable prints multiple objects stored in the OutputWriter
// in tabular format
func (ow *OutputWriter) WriteTable() {
	ow.finishExistingLine()

	table := tablewriter.NewWriter(os.Stdout)
	if len(ow.Keys) > 0 {
		table.SetHeader(ow.Labels)
		table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
		table.SetAutoWrapText(false)
		table.SetAutoFormatHeaders(false)
		table.SetRowLine(true)
	} else {
		table.SetBorder(false)
	}

	table.AppendBulk(ow.Values)
	table.Render()
}

// replaceNthWholeToken replaces the nth whole-token occurrence of old in s by
// new (same boundaries as matchesKnownNameAt), so literal text like
// "middlename" is not rewritten when substituting the field "name".
func replaceNthWholeToken(s, old, new string, n int) string {
	if old == "" || n <= 0 {
		return s
	}
	count := 0
	for i := 0; i+len(old) <= len(s); {
		if matchesKnownNameAt(s, i, old) {
			count++
			if count == n {
				return s[:i] + new + s[i+len(old):]
			}
			i += len(old)
			continue
		}
		i++
	}
	return s
}

// matchesKnownNameAt reports whether name is a whole token at offset i in s.
// Boundaries ensure "id" does not match inside "idd".
func matchesKnownNameAt(s string, i int, name string) bool {
	if name == "" || i < 0 || i+len(name) > len(s) || s[i:i+len(name)] != name {
		return false
	}
	if i > 0 {
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		if prev == '_' || unicode.IsLetter(prev) || unicode.IsDigit(prev) {
			return false
		}
	}
	end := i + len(name)
	if end < len(s) {
		next, _ := utf8.DecodeRuneInString(s[end:])
		if next == '_' || unicode.IsLetter(next) || unicode.IsDigit(next) {
			return false
		}
	}
	return true
}

// InvalidCustomOutputFields reports a -f / --fields template that contains no
// known output name (key or label) as a whole token. -f is a template: literal
// words and escape sequences (\t, \n) are allowed, so we only reject values
// where nothing would be substituted (e.g. lefufu, idd). An empty fields
// string is always valid. When names is empty (no rows appended yet), the
// check is skipped.
func InvalidCustomOutputFields(fields string, names []string) []string {
	fields = strings.TrimSpace(fields)
	if fields == "" || len(names) == 0 {
		return nil
	}

	sorted := make([]string, 0, len(names))
	for _, n := range names {
		if n != "" {
			sorted = append(sorted, n)
		}
	}
	if len(sorted) == 0 {
		return nil
	}
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i]) > len(sorted[j])
	})

	found := false
	i := 0
	for i < len(fields) {
		// WriteCustomOutput turns \t / \n into real escapes; skip so the
		// following letter is not glued onto a neighbouring token.
		if fields[i] == '\\' {
			i++
			if i < len(fields) {
				i++
			}
			continue
		}
		matched := false
		for _, n := range sorted {
			if matchesKnownNameAt(fields, i, n) {
				i += len(n)
				found = true
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		i++
	}
	if found {
		return nil
	}
	return []string{fields}
}

// SkipCustomFieldsExit suppresses os.Exit(1) when WriteCustomOutput rejects
// --fields. Use after successful mutating API calls.
func (ow *OutputWriter) SkipCustomFieldsExit() *OutputWriter {
	ow.skipCustomFieldsExit = true
	return ow
}

type customFieldSub struct {
	name string
	idx  int
}

// WriteCustomOutput prints one or multiple objects using custom formatting
func (ow *OutputWriter) WriteCustomOutput(fields string) {
	ow.finishExistingLine()
	defaultKeys := make([]string, len(ow.Keys))
	copy(defaultKeys, ow.Keys)

	names := make([]string, 0, len(ow.Keys)+len(ow.Labels))
	names = append(names, ow.Keys...)
	names = append(names, ow.Labels...)

	if missing := InvalidCustomOutputFields(fields, names); len(missing) > 0 {
		available := strings.Join(defaultKeys, ", ")
		if available == "" {
			available = "(none)"
		}
		Error("unsupported --fields value %q; available fields: %s", missing[0], available)
		ow.customFieldsInvalid = true
		if ow.skipCustomFieldsExit {
			return
		}
		os.Exit(1)
	}

	// Substitute both keys and labels (same column), longest first, so
	// templates like "ID: Hostname (Public IP)" actually replace values.
	subs := make([]customFieldSub, 0, len(defaultKeys)*2)
	for i, key := range defaultKeys {
		subs = append(subs, customFieldSub{name: key, idx: i})
		if i < len(ow.Labels) {
			label := ow.Labels[i]
			if label != "" && label != key {
				subs = append(subs, customFieldSub{name: label, idx: i})
			}
		}
	}
	sort.Slice(subs, func(i, j int) bool {
		return len(subs[i].name) > len(subs[j].name)
	})

	// Transcribe Data
	customMap := make(map[string][]string)
	for i, key := range defaultKeys {
		for _, row := range ow.Values {
			customMap[key] = append(customMap[key], row[i])
		}
	}

	for i := range ow.Values {
		output := fields
		for _, sub := range subs {
			output = replaceNthWholeToken(output, sub.name, fmt.Sprintf("$%v$", sub.idx), 1)
		}

		for index, name := range defaultKeys {
			ph := fmt.Sprintf("$%v$", index)
			if strings.Contains(output, ph) {
				// ReplaceAll: key and label for the same column both become $idx$.
				output = strings.ReplaceAll(output, ph, customMap[name][i])
			}
		}
		output = strings.ReplaceAll(output, "\\t", "\t")
		output = strings.ReplaceAll(output, "\\n", "\n")
		fmt.Println(output)
	}
}

// WriteSubheader writes a centred heading line in to output
func (ow *OutputWriter) WriteSubheader(label string) {
	count := (72 - len(label) + 2) / 2
	fmt.Println(strings.Repeat("-", count) + " " + label + " " + strings.Repeat("-", count))
}

// WriteHeader WriteSubheader writes a centred heading line in to output
func (ow *OutputWriter) WriteHeader(label string) {
	fmt.Printf("%s:\n", label)
}

func prettyprint(b []byte) ([]byte, error) {
	var out bytes.Buffer
	err := json.Indent(&out, b, "", "  ")
	return out.Bytes(), err
}

func (ow *OutputWriter) FinishAndPrintOutput() {
	ow.finishExistingLine()
	if len(ow.Values) == 0 {
		var region string
		if common.RegionSet != "" {
			region = common.RegionSet
		} else {
			region = config.Current.Meta.DefaultRegion
		}
		fmt.Fprintf(os.Stderr, "No resources found in region %s. For a list of regions use the command 'civo region ls'\n", region)
	} else {
		switch common.OutputFormat {
		case "json":
			ow.WriteMultipleObjectsJSON(common.PrettySet)
		case "custom":
			ow.WriteCustomOutput(common.OutputFields)
			if ow.customFieldsInvalid {
				os.Exit(1)
			}
		default:
			ow.WriteTable()
		}
	}
}
